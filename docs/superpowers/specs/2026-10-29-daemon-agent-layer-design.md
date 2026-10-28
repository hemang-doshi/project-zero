# Daemon agent layer — design

Date: 2026-10-29 · Status: approved in brainstorming, awaiting written-spec review · Owner: Hemang Doshi

## Goal

Zero's coding-agent integration should work like a plug-in. Switching from Claude to another agent, or adding one, should be a config change plus at most one adapter definition. It should never mean rewriting the UI or the daemon.

To get there, `zerod` owns the agent runtime:
- it starts and supervises agent processes
- it persists conversation history in Zero's own database
- it enforces Airlock and Zero's grants
- it streams one provider-neutral event model to the Electron app

Success means:
- Claude, through `claude-agent-acp` with the user's Claude subscription, and OpenCode, through `opencode acp`, both run through the same code path. They differ only in configuration.
- Conversations are readable without a running agent, survive a provider switch, and survive daemon restarts.
- Every prompt passes Airlock before dispatch. Every permission request is decided by Zero's grants or by the user, and audited.
- No Codex-specific or provider-specific code remains in Electron main or the renderer.
- Agents keep working when the Electron window is closed, because they belong to the daemon.

## Decisions

| Decision | Choice |
|---|---|
| Where the agent layer lives | The Go daemon (approach A, a daemon-owned ACP hub), not Electron main or a separate sidecar process |
| Protocol | Agent Client Protocol (ACP) v1 over stdio, using `github.com/coder/acp-go-sdk` pinned to an exact version |
| Claude authentication | The user's Claude subscription (claude.ai login), handled entirely by the adapter. Zero never reads or stores Claude credentials |
| History ownership | Zero keeps its own bounded copy of every session in SQLite. The agent's store is not authoritative for Zero |
| Permission authority | Zero's existing grants, approvals and audit. "Always for this project" becomes a Zero grant that the daemon applies itself |

Related documents:
- UI that consumes this layer: [Zero Bot Graphite redesign](2026-10-29-zero-bot-graphite-redesign-design.md)
- Research: [redesign research](../../design/2026-10-29-zero-bot-redesign-research.md), which includes the ACP feature mapping

## Out of scope

- Packaging the Electron app as the installed host for `zerod` and its helpers. That is the next spec. Until it lands there is no production install path, and development runs use isolated data (section 9).
- Voice input, the router (deterministic parser, then optional Jev, then agent), and decision systems. They will plug in later as additional routes (section 7).
- Client-side file and terminal capabilities, follow-up queues, checkpoints and rewind, worktrees, sub-agent views.
- Codex. The Codex adapter, hook and integration stubs are removed, not ported.

## 1. Package `core/agents`

| Unit | Responsibility | Depends on |
|---|---|---|
| `adapter.go` | `Adapter` and `Session` interfaces, `Capabilities`, and the provider-neutral `Event` type | none |
| `acp.go` | The one ACP implementation of `Adapter`. It spawns the configured command, performs `initialize`, maps ACP calls and notifications to `Event`s, and implements the client-side `Client` interface (`SessionUpdate`, `RequestPermission`) | `acp-go-sdk` |
| `config.go` | Loads and validates `agents.json`: adapters and routes | none |
| `supervisor.go` | One process per adapter, started on first use. Restarts with exponential backoff (1 s up to 60 s), and gives up after 5 crashes in 5 minutes until the user retries. Stops processes on daemon shutdown | `acp.go` |
| `hub.go` | Sessions, prompt dispatch, cancellation, event fan-out to subscribers, and the policy hooks | supervisor, store, policy |
| `store.go` | SQLite persistence and bounds (section 2) | `core/storage` |
| `policy.go` | Airlock scan and grant matching (section 5) | `core/runtime` grants/audit |

The `Adapter` interface:

```go
type Adapter interface {
    Start(ctx context.Context) (Capabilities, error)
    NewSession(ctx context.Context, cwd string) (AgentSessionID, error)
    LoadSession(ctx context.Context, id AgentSessionID, cwd string) error // only when Capabilities.LoadSession
    Prompt(ctx context.Context, id AgentSessionID, blocks []Block) (StopReason, error)
    Cancel(ctx context.Context, id AgentSessionID) error
    SetConfigOption(ctx context.Context, id AgentSessionID, option, value string) error
    Close() error
}
```

- Updates and permission requests reach the hub through callbacks registered at construction. They are not return values.
- **Client capabilities:** Zero advertises `fs` and `terminal` as **false**. Agents use their own built-in tools, and Zero never executes commands on an agent's behalf.
- **Unknown updates:** an ACP update type the hub does not recognise becomes an `Event{Kind: "unknown"}` that records only its type name.

## 2. Storage (database migration 3)

`core/release/manifest.json` changes `database_version` from 2 to 3, and the generated bindings are regenerated. The migration only adds tables, so existing data is untouched.

```sql
CREATE TABLE agent_sessions(
  id TEXT PRIMARY KEY,           -- Zero session id (UUIDv7)
  adapter TEXT NOT NULL,         -- e.g. "claude"
  agent_session_id TEXT,         -- ACP sessionId, null until created
  project TEXT,                  -- registered project id, nullable
  cwd TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  mode TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,          -- idle | running | waiting | interrupted | failed
  bytes INTEGER NOT NULL DEFAULT 0,
  created TEXT NOT NULL, updated TEXT NOT NULL);
CREATE TABLE agent_events(
  session TEXT NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  kind TEXT NOT NULL,            -- user | agent | thought | tool | tool_update | plan | permission | permission_answer | hold | hold_answer | usage | config | info | divider | turn_end | unknown
  data BLOB NOT NULL,            -- normalized JSON, ≤ 64 KiB
  time TEXT NOT NULL,
  PRIMARY KEY(session, seq));
```

**Normalization**
- Text chunks are merged per message: consecutive `agent_message_chunk`s with the same `messageId` update one `agent` event.
- Tool output and diff text over 64 KiB is truncated, and the event is flagged as truncated.

**Write path**
- The hub has its own writer that commits every 250 ms or every 64 events, whichever comes first. It does not go through the daemon's serialized command transaction, so streaming text cannot hold up focus or display commands.
- Stored rows never change after they are written. Live subscribers receive each row when its batch is flushed, so live latency is at most 250 ms.
- A long agent message can span several rows that share a `messageId`, and clients concatenate them. Merging happens only within one unflushed batch.
- A subscriber that reconnects resumes from the last `seq` it received, with no gaps and no duplicates.

**Bounds**
- Each session holds up to 20,000 events or 32 MiB. Beyond that the oldest events are pruned and replaced with one `divider` event that reads "Earlier history removed".
- Total agent history is capped at 512 MiB. Above that, the least recently updated sessions are pruned first.
- `agent.session.delete` removes a session and its events. A checkpoint runs afterwards.

**Never stored**: credentials, environment values, or raw payloads of unknown updates.

## 3. Socket API

These routes are on the existing owner-restricted Unix socket. The wire protocol stays `0.1`, and all endpoints are additive.

| Endpoint | Purpose |
|---|---|
| `GET /v0.1/agents` | Adapters with status (`stopped`, `starting`, `ready`, `auth_required`, `failed`), capabilities and advertised config options |
| `GET /v0.1/agents/sessions?project=&limit=&cursor=` | Session list, newest first |
| `GET /v0.1/agents/sessions/{id}/events?after=&limit=` | Page of stored events |
| `GET /v0.1/agents/sessions/{id}/stream?after=` | SSE stream: stored events after `after`, then live events. 15 s keep-alive, bounded write deadline per frame (as in the cockpit stream) |
| `GET /v0.1/agents/stream` | SSE stream of session-list changes (title, status, waiting, unread) for the sidebar |

Commands go through a dedicated `POST /v0.1/agents/commands`. It accepts the same `{id, op, body}` request envelope and uses the same idempotency, principal and audit handling, via the `commands` table and the audit chain. It is a separate route because `/v0.1/commands` caps bodies at 8 KiB on the wire and 4 KiB inside `Execute`, which is too small for prompts. Its body limit is 64 MiB.

| Op | Body | Effect |
|---|---|---|
| `agent.session.new` | `adapter?, project?, cwd?` | Creates a Zero session. The adapter defaults to the `code` route. `cwd` defaults to the project path and must be a registered project path or below one |
| `agent.prompt` | `session, text, attachments?` | Airlock scan. Either dispatches the prompt or returns `{state:"held", hold}` |
| `agent.hold.answer` | `session, hold, decision: send_once\|cancel` | Resolves an Airlock hold. The hold is bound to the exact text and expires after 10 minutes |
| `agent.cancel` | `session` | ACP `session/cancel`, then follow-up handling (section 8) |
| `agent.permission.answer` | `session, request, option, remember?: project` | Answers the pending request. `remember` writes a grant |
| `agent.config.set` | `session, option, value` | ACP `session/set_config_option`. Only values the agent advertised are accepted |
| `agent.session.rename` / `agent.session.delete` | `session, title?` | Rename or delete a session |
| `agent.login` | `adapter` | Calls the adapter's advertised `authenticate` method, which runs the adapter's own claude.ai login flow. Zero never sees the tokens |

Each op validates its body strictly with the existing `decodeStrict`, and errors use the existing `VALIDATION:` / `AUTHORIZATION:` prefixes.

## 4. Event model streamed to clients

Every event has the shape `{session, seq, kind, time, data}`, and `kind` is one of the values in the `agent_events` table. The fields in `data` follow ACP closely, and the Zero Bot reducer maps them one to one:

| kind | data |
|---|---|
| `user` | `{text, attachments}` |
| `agent` | `{messageId, text}` |
| `thought` | `{text}` |
| `tool` / `tool_update` | `{toolCallId, title, kind, status, locations, content[]}`, where `content` items are `text`, `diff{path, oldText, newText}` or `terminal{output, exitCode}` |
| `plan` | `{entries[]}` |
| `permission` | `{request, toolCallId, title, options[]}` |
| `permission_answer` | `{request, option, by: user\|grant, grantId?}` |
| `hold` | `{hold, categories[]}` |
| `hold_answer` | `{hold, decision}` |
| `usage` | `{used, size, cost?}` |
| `config` | `{options[]}` |
| `info` | `{title?, commands[]?}` |
| `turn_end` | `{stopReason, durationMs}` |
| `divider` | `{text}` |
| `unknown` | `{type}` |

A shared fixture file, `proto/fixtures/agent-events.json`, holds one example of every kind. The Go tests round-trip it through the Go types, and the desktop TypeScript tests parse it with the TypeScript types, so the two languages cannot drift. `tools/schema-gen.py` is envelope-specific and is not extended.

## 5. Policy: Airlock and grants

**Airlock**
- The secret and sensitive-data scanner moves from Electron (`airlock-scanner.ts`) to Go (`core/agents/airlock.go`) with the same categories. The existing TypeScript tests become a shared fixture file that both implementations must pass during the migration. The TypeScript copy is then deleted.
- A held prompt is never sent until `agent.hold.answer` arrives with `send_once`, an unchanged text digest and an unexpired hold.

**Grants for permission requests**
- **Capability**: `agent.tool.<kind>`, for example `agent.tool.execute`.
- **Target**: `<project>:<pattern>`:
  - For `execute`, the pattern is the command's first token plus its literal arguments up to the first path or flag value. For example, `go test` matches `go test ./...`.
  - For `edit`, `delete` and `move`, the pattern is a path glob relative to the project root.
- **Matching order for an incoming request**: an explicit DENIED grant rejects it. Otherwise an ALWAYS_ALLOWED or SESSION_ALLOWED match answers with the agent's matching allow option. Otherwise the user is asked.
- **"Always for this project"** writes an ALWAYS_ALLOWED grant using the exact pattern derived from the request, which the card shows before you confirm.
- **Agent options**: Zero only ever picks one of the agent's offered options. If the agent offers no allow option, a grant cannot auto-answer.

**Audit**: these are recorded in the hash-chained audit log, without prompt text:
- prompt dispatch: session, adapter, model and the text's byte length
- hold decisions
- permission decisions, with whether the user or a grant decided
- grant writes
- logins

## 6. Agent configuration (`agents.json`)

The file lives in the daemon data directory and is validated on load. An invalid file keeps the last valid configuration and reports the error in `GET /v0.1/agents`.

```json
{
  "adapters": {
    "claude":   { "command": "<absolute path to claude-agent-acp>", "args": [], "env": {} },
    "opencode": { "command": "/opt/homebrew/bin/opencode", "args": ["acp"], "env": {} }
  },
  "routes": {
    "chat": { "adapter": "claude", "model": "" },
    "code": { "adapter": "claude", "model": "" }
  }
}
```

- **Commands** must be absolute paths to existing executables.
- **Environment** values are copied from the file only. The daemon's own environment is not inherited beyond `PATH`, `HOME`, `USER`, `LANG` and `TMPDIR`.
- **Model**: an empty `model` means the agent's default.
- **Installing the adapter**: `claude-agent-acp` is installed as a pinned npm package in a Zero-managed toolchain directory. The exact package name and version are pinned in the implementation plan after checking the official registry.
- **Defaults**: a missing file is created with the `opencode` adapter (if installed) and a `claude` entry that reports `failed: not installed` until the adapter is present.

## 7. Future routes

New capabilities attach without changing the agent layer:
- **Voice**: a transcript enters as `agent.prompt` on the `chat` route.
- **Router**: a future `router` component decides between a deterministic Zero command and an agent prompt before `agent.prompt` is called.
- **Jev**: a hosted decision API. If adopted, it is an optional router stage with a confidence threshold, behind the local deterministic parser.

## 8. Errors and lifecycle

- **Adapter missing or failing to start**: status `failed` with a reason. `agent.prompt` returns `VALIDATION: adapter <name> unavailable: <reason>`.
- **Login needed**: an ACP `authRequired` error or an advertised auth status sets `auth_required`. The UI offers `agent.login`.
- **Agent process exits mid-turn**:
  - running tool calls are marked failed
  - a `turn_end{stopReason:"agent_exited"}` and a `divider` are written
  - the session status becomes `failed`
  - the supervisor restarts the process
  - the next prompt calls `LoadSession` when the capability exists. Otherwise it starts a fresh agent session and writes a divider saying "Agent context restarted".
- **`agent.cancel`**:
  - sends `session/cancel`
  - answers any pending permission request as `cancelled`
  - marks unfinished tool calls cancelled once the agent's `turn_end` arrives, or after a 10 s timeout
- **Daemon restart**: sessions marked running become `interrupted`, and their stored history stays readable. The agent session is resumed on the next prompt, as in the mid-turn exit case.
- **Malformed agent messages**: rejected by the SDK or counted as `unknown`. The hub never panics on agent input.
- **Prompt limits**: one active prompt per session, at most 1 MiB of text, and at most 10 attachments of up to 5 MiB each.

## 9. Electron changes

- **Main process**:
  - Adds a socket client for the endpoints in section 3, following the existing `socket.ts`.
  - Forwards the agent streams to the renderer over a typed IPC channel that has no write access to the daemon beyond the listed command ops.
  - Removes `bridges.ts`, `provider-dispatch.ts`, the Codex/OpenCode parts of `ipc.ts` and `prompt-gateway.ts`, `opencode-sessions.ts`, `opencode-export.ts`, and the `codex.*` / `ocp.*` IPC ops and their tests.
- **Renderer**: Zero Bot consumes the event model in section 4, as designed in the Graphite spec. Until the redesign lands, the existing Zero Bot is not adapted to the new API. The two specs ship together as one milestone.
- **Development run**:
  - A `make dev-daemon` target runs `zerod --local-only --data "$HOME/Library/Application Support/ProjectZero/dev-electron"`. `--local-only` means no Keychain identity or node listener is needed.
  - Its socket `dev-electron/zero.sock` is the path the Electron dev profile already uses (`runtime-paths.ts`).
  - Production data and services are never touched by development runs.

## 10. Codex removal in the daemon

- Remove the `codex` integration, the `codex-completion` automation and the "Codex parsing is not connected" intent text from `core/runtime`.
- Rename the ESP32 footer label from `CODEX` to `AGENT`. It shows the most recent agent session's status from the hub.
- The `integrations`/`automations` IDs exposed over the socket change accordingly, and the tests are updated.

## 11. Testing and verification

- **Fake agent**: `core/agents/internal/fakeagent`, a scripted ACP agent built on the SDK's agent side, run as a test subprocess. Scripts cover:
  - streamed messages and thoughts
  - grouped tool calls with diff and terminal content
  - permission requests (allow/always/reject)
  - plans and usage
  - config options
  - auth required
  - a crash mid-turn
  - slow cancel
  - malformed frames
  - an oversized payload
- **Unit tests** (table-driven):
  - config validation
  - grant pattern derivation and matching order
  - Airlock against the shared fixture file
  - the store's normalization, chunk merging, batching and every bound
  - the supervisor's backoff and give-up
- **Hub integration tests with the fake agent**:
  - prompt → events → `turn_end`
  - hold → `send_once` and → `cancel`, plus expired or changed text
  - a grant auto-answering a permission request
  - cancel with a pending permission request
  - crash and restart with and without `LoadSession`
  - daemon restart marking sessions interrupted
- **Socket tests** following `unix_stream_test.go`: SSE resume after `after=seq` without gaps or duplicates, strict body validation, idempotent command replay.
- **Migration test**: a version 2 database upgrades to 3 with existing rows intact. A version 4 database is still rejected.
- **Checks**: `go vet`, `go test -race ./...`, `tools/release-gen.py --check`, `tools/schema-gen.py --check`, the Electron suite and the typecheck all pass.
- **Live acceptance**, only on explicit user approval: one real Claude session through `claude-agent-acp` with the user's subscription. It sends one prompt, receives one permission request and cancels once. It is reported separately from the fake-agent results. Fake-agent passes are not reported as live compatibility.
