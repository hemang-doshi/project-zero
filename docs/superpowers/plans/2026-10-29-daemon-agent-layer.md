# Daemon Agent Layer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `zerod` owns coding-agent sessions over ACP. It persists bounded history, applies Airlock and Zero grants, and exposes one provider-neutral API and event stream on its Unix socket.

**Architecture:** A new Go package `core/agents` does the work:
- **Adapter:** one ACP implementation of the `Adapter` interface, built on `github.com/coder/acp-go-sdk`.
- **Supervisor:** one agent process per configured adapter, restarted with backoff.
- **Store:** a batched SQLite store that publishes rows after they are flushed.
- **Policy:** Airlock and grant matching.
- **Hub:** sessions, prompts, cancel, permissions and fan-out.

`core/api/agents.go` serves the hub on the existing owner-only socket. Electron main gets a thin client and IPC ops. The old Codex/OpenCode bridges are removed by the Zero Bot redesign plan, not here.

**Tech Stack:** Go 1.25, modernc SQLite, `github.com/coder/acp-go-sdk v0.13.5` (tagged 2026-06-02), `@agentclientprotocol/claude-agent-acp@0.99.0` (npm `latest` on 2026-10-29), Electron/TypeScript with Vitest.

**Spec:** `docs/superpowers/specs/2026-10-29-daemon-agent-layer-design.md`

## Global Constraints

- **ACP:** protocol v1 over stdio. Zero advertises client capabilities `fs` and `terminal` as **false**.
- **Database:** `database_version` 2 → **3**. Migration 3 is additive. A database at version 4 or later is rejected.
- **Event row size:** at most **64 KiB** of normalized JSON. Longer tool output or diff text is truncated and marked `"truncated": true`.
- **Store flush:** every **250 ms** or **64 events**, whichever comes first.
- **History bounds:**
  - per session: **20,000 events** or **32 MiB**, then prune the oldest and write one `divider` reading `Earlier history removed`
  - total: **512 MiB**, then prune the least recently updated sessions first
- **Supervisor backoff:** **1 s doubling to 60 s**. After **5 crashes in 5 minutes**, give up until the user retries.
- **Prompt limits:** one active prompt per session, text at most **1 MiB**, at most **10 attachments** of **5 MiB** each. The `/v0.1/agents/commands` body limit is **64 MiB**.
- **Timeouts:** an Airlock hold expires after **10 minutes**. After `agent.cancel`, unfinished tool calls are marked cancelled once `turn_end` arrives, or after **10 s**.
- **Agent environment:** only `PATH`, `HOME`, `USER`, `LANG` and `TMPDIR` are inherited, plus the config's `env`. Adapter commands must be absolute paths.
- **Never stored or logged:** credentials, environment values, raw payloads of unknown updates, and prompt text in the audit log. Audit records the byte length only.
- **Errors:** use the existing prefixes `VALIDATION:`, `AUTHORIZATION:` and `CONFLICT:`.
- **Data isolation:** dev runs use `$HOME/Library/Application Support/ProjectZero/dev-electron` and never touch production data. No live Claude prompt is sent without explicit user approval (Task 14).

## Review Focus

1. **Stop pressed while the agent is waiting on a permission.** The pending request is answered `cancelled` at once, `turn_end` still arrives, and nothing hangs. Covered in Task 10, `TestCancelWhilePermissionPending`.
2. **SSE client reconnects while a batch is unflushed.** It receives every row exactly once, in `seq` order. Covered in Task 11, `TestStreamResumeNoGapNoDup`.
3. **One agent message streams more than 64 KiB in chunks of the same `messageId`.** Each row stays within 64 KiB and concatenating the rows gives the text, up to the truncation marker. Covered in Task 4, `TestLongMessageSpansRowsWithinBound`.
4. **Daemon killed mid-turn.** After restart the session is `interrupted`, not `running`, and its history is readable. Covered in Task 10, `TestRestartMarksRunningInterrupted`.
5. **`cwd` reaches outside a registered project through a symlink.** `agent.session.new` rejects it with `VALIDATION:`. Covered in Task 10, `TestNewSessionRejectsSymlinkEscape`.

---

### Task 1: Add the SDK and adapter configuration

**Files:**
- Modify: `go.mod`, `go.sum`
- Create: `core/agents/config.go`, `core/agents/config_test.go`

**Interfaces:**
- Produces:
  - `type AdapterConfig struct { Command string; Args []string; Env map[string]string }`
  - `type Route struct { Adapter, Model string }`
  - `type Config struct { Adapters map[string]AdapterConfig; Routes map[string]Route }`
  - `func LoadConfig(path string, lookPath func(string) (string, error)) (Config, error)`
  - `func DefaultConfig(lookPath func(string) (string, error), toolchains string) Config`
  - `func (c AdapterConfig) Environ(base []string) []string`

- [ ] **Step 1: Write the failing tests** in `config_test.go`:
  - `TestLoadConfigRejectsRelativeCommand`: a command of `"opencode"` → error containing `VALIDATION: adapter opencode command must be absolute`.
  - `TestLoadConfigRejectsUnknownRouteAdapter`: route `code` → `{"adapter":"nope"}` → error containing `unknown adapter nope`.
  - `TestDefaultConfigUsesInstalledOpenCode`: `lookPath` returns `/opt/homebrew/bin/opencode` → `Adapters["opencode"]` has `Args == []string{"acp"}`. `Routes["code"].Adapter == "claude"` and `Routes["chat"].Adapter == "claude"`. `Adapters["claude"].Command == filepath.Join(toolchains, "claude-agent-acp-0.99.0/node_modules/.bin/claude-agent-acp")`.
  - `TestEnvironKeepsOnlyAllowlist`: base `PATH=/a`, `HOME=/h`, `SECRET=x`, `LANG=en`, plus config env `FOO=1` → exactly `PATH=/a`, `HOME=/h`, `LANG=en`, `FOO=1`, order-insensitive.
  - `TestLoadConfigMissingFileReturnsErrNotExist`: `errors.Is(err, fs.ErrNotExist)`.
- [ ] **Step 2: Run** `go test ./core/agents/ -run Config`. Expected: FAIL (package missing).
- [ ] **Step 3: Implement** `config.go`. Decode strictly (`DisallowUnknownFields`). An empty `Model` is allowed.
- [ ] **Step 4: Add the dependency** with `go get github.com/coder/acp-go-sdk@v0.13.5`, then `go mod tidy`. Expected: `go.mod` lists it as a direct requirement.
- [ ] **Step 5: Run** `go test ./core/agents/ -run Config`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(agents): add adapter configuration`.

### Task 2: Event model and cross-language fixture

**Files:**
- Create: `core/agents/event.go`, `core/agents/event_test.go`, `proto/fixtures/agent-events.json`

**Interfaces:**
- Produces:
  - `type SessionID string`, `type AgentSessionID string`
  - `type Kind string`, with constants `KindUser`, `KindAgent`, `KindThought`, `KindTool`, `KindToolUpdate`, `KindPlan`, `KindPermission`, `KindPermissionAnswer`, `KindHold`, `KindHoldAnswer`, `KindUsage`, `KindConfig`, `KindInfo`, `KindDivider`, `KindTurnEnd`, `KindUnknown`. Their string values match the spec's `kind` column exactly.
  - `type Event struct { Session SessionID \`json:"session"\`; Seq int64 \`json:"seq"\`; Kind Kind \`json:"kind"\`; Time time.Time \`json:"time"\`; Data json.RawMessage \`json:"data"\` }`
  - One data struct per kind, with field names and JSON tags copied from the spec's section 4 table: `UserData`, `AgentData{MessageID, Text}`, `ToolData{ToolCallID, Title, Kind, Status string; Locations []Location; Content []ToolContent; Truncated bool}`, `ToolContent{Type, Text, Path, OldText, NewText, Output string; ExitCode *int}`, `PlanData`, `PermissionData{Request, ToolCallID, Title string; Options []PermissionOption}`, `PermissionOption{ID, Name, Kind string}`, `PermissionAnswerData{Request, Option, By, GrantID string}`, `HoldData{Hold string; Categories []string}`, `HoldAnswerData`, `UsageData{Used, Size int64; Cost *Cost}`, `ConfigData`, `InfoData`, `DividerData{Text}`, `TurnEndData{StopReason string; DurationMS int64}`, `UnknownData{Type}`
  - `func DataFor(k Kind) any`, which returns a pointer to that kind's zero struct

- [ ] **Step 1: Write the fixture** `proto/fixtures/agent-events.json`: a JSON array with one complete `Event` per kind (16 entries). Include one `tool` with diff content, one with terminal content, and one `permission` with all four option kinds.
- [ ] **Step 2: Write the failing test** `TestFixtureRoundTrip`. For each fixture entry: unmarshal it into `Event`, unmarshal `Data` into `DataFor(kind)` with unknown fields disallowed, re-marshal, and compare semantically equal JSON. Also assert that the set of fixture kinds equals the set of `Kind` constants.
- [ ] **Step 3: Run** `go test ./core/agents/ -run Fixture`. Expected: FAIL.
- [ ] **Step 4: Implement** `event.go`.
- [ ] **Step 5: Run** the test. Expected: PASS.
- [ ] **Step 6: Commit** `feat(agents): define provider-neutral event model`.

### Task 3: Database migration 3

**Files:**
- Modify: `core/release/manifest.json` (`"database_version": 3`), `core/storage/storage.go`, `core/storage/storage_test.go`

**Interfaces:**
- Produces: the tables `agent_sessions` and `agent_events`, exactly as in spec section 2, plus `CREATE INDEX agent_sessions_updated ON agent_sessions(updated)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestMigrationThreeAddsAgentTablesPreservingData`. Build a version 2 database with the pre-change statements: copy today's `schema` constant and migration-2 transaction into the test as `legacyV2`. Insert an `events` row and an `entities` row. Run `Open`. Assert the `migrations` max is 3, both agent tables exist, and the old rows are unchanged.
  - `TestRejectVersionFour`. Insert `migrations` version 4 → `Open` errors with `CONFLICT:`.
  - `TestAgentEventsCascadeOnSessionDelete`.
- [ ] **Step 2: Run** `go test ./core/storage`. Expected: FAIL.
- [ ] **Step 3: Implement.** In the existing migration transaction, append the two `CREATE TABLE IF NOT EXISTS` statements, the index, and `INSERT OR IGNORE INTO migrations VALUES(3)`. Then set the manifest to 3.
- [ ] **Step 4: Run** `go test ./core/storage ./core/release/... && python3 tools/release-gen.py --check`. Expected: PASS. If `release-gen` reports stale bindings, run `python3 tools/release-gen.py` and include the regenerated files.
- [ ] **Step 5: Commit** `feat(storage): add agent session tables (migration 3)`.

### Task 4: Batched session store

**Files:**
- Create: `core/agents/store.go`, `core/agents/store_test.go`

**Interfaces:**
- Consumes: `Event`, `Kind`, `AgentData` (Task 2), tables (Task 3)
- Produces:
  - `type SessionRecord struct { ID SessionID; Adapter string; AgentSessionID AgentSessionID; Project, Cwd, Title, Model, Mode, Status string; Bytes int64; Created, Updated time.Time }`
  - `type StoreLimits struct { SessionEvents int; SessionBytes, TotalBytes int64; RowBytes int; FlushEvery time.Duration; FlushBatch int }`
  - `var DefaultLimits = StoreLimits{20000, 32<<20, 512<<20, 64<<10, 250*time.Millisecond, 64}`
  - `func NewStore(db *sql.DB, now func() time.Time, lim StoreLimits, onFlush func([]Event)) *Store`
  - `func (s *Store) CreateSession(ctx context.Context, r SessionRecord) error`
  - `func (s *Store) UpdateSession(ctx context.Context, id SessionID, f func(*SessionRecord)) (SessionRecord, error)`
  - `func (s *Store) Session(ctx context.Context, id SessionID) (SessionRecord, error)`
  - `func (s *Store) ListSessions(ctx context.Context, project string, limit int, cursor string) ([]SessionRecord, string, error)`
  - `func (s *Store) Append(session SessionID, kind Kind, data any) Event`
  - `func (s *Store) Flush(ctx context.Context) error`
  - `func (s *Store) Run(ctx context.Context)`
  - `func (s *Store) Events(ctx context.Context, id SessionID, after int64, limit int) ([]Event, error)`
  - `func (s *Store) Delete(ctx context.Context, id SessionID) error`
  - `func (s *Store) MarkRunningInterrupted(ctx context.Context) (int, error)`

**Behaviour:**
- `Append` assigns the next `seq` for the session. The counter starts at `MAX(seq)` loaded lazily.
- If the last *unflushed* event of that session is `agent`/`thought` with the same `MessageID` (thoughts have an empty ID), `Append` concatenates the text into that event, unless that would exceed `RowBytes`. In that case it starts a new event.
- `Flush` writes the pending events in one transaction, updates `bytes`/`updated`, enforces the bounds, and then calls `onFlush` with the rows written. `Events` reads committed rows only.

- [ ] **Step 1: Write the failing tests** (`now` and limits injected):
  - `TestAppendMergesChunksWithinBatch`: three `agent` chunks with the same `messageId` → after `Flush`, one row whose text is the concatenation and whose `seq` is 1.
  - `TestChunksAcrossFlushesBecomeSeparateRows`: chunk, Flush, chunk → two rows, `seq` 1 and 2, same `messageId`.
  - `TestLongMessageSpansRowsWithinBound`: 300 chunks of 1 KiB with `RowBytes=64<<10` → every row's JSON is at most 65,536 bytes, and concatenated texts equal the input.
  - `TestToolOutputTruncatedAtRowBound`: a 200 KiB terminal output → `Truncated == true` and the row is at most 64 KiB.
  - `TestFlushOnBatchSize`: with `FlushBatch=64`, the 64th `Append` triggers `onFlush` without waiting for the ticker. Run the store with a ticker of 1 hour.
  - `TestSessionEventBoundPrunesOldest`: `SessionEvents=10`, 15 rows → 10 rows remain, the oldest is a `divider` reading `Earlier history removed`, and the `seq` values stay strictly increasing.
  - `TestTotalBoundPrunesLeastRecentlyUpdated`.
  - `TestDeleteRemovesEvents`.
  - `TestMarkRunningInterrupted`: sessions with status `running` and `waiting` become `interrupted`, and the function returns 2.
- [ ] **Step 2: Run** `go test ./core/agents -run Store`. Expected: FAIL.
- [ ] **Step 3: Implement** `store.go`. Use `uuid.NewV7` for IDs in callers, not here. Guard pending state with a mutex. `Flush` must not hold the mutex during SQL.
- [ ] **Step 4: Run** `go test -race ./core/agents -run Store`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agents): add bounded batched session store`.

### Task 5: Scripted fake ACP agent

**Files:**
- Create: `core/agents/internal/fakeagent/fakeagent.go`, `core/agents/internal/fakeagent/scripts.go`, `core/agents/fakeagent_main_test.go`

**Interfaces:**
- Produces:
  - `func fakeagent.Serve(script string, in io.Reader, out io.Writer) error`, which implements `acp.Agent` with `acp.NewAgentSideConnection`
  - In the `agents` test package: `func fakeAgentCommand(t *testing.T, script string) AdapterConfig`. It re-executes the test binary (`os.Args[0]`) with env `ZERO_FAKE_AGENT=<script>`. `TestMain` checks that variable and calls `fakeagent.Serve` on stdio.
- Scripts are names, each with fixed behaviour:
  - `echo`: one prompt → two `agent_message_chunk`s sharing a messageId, then end_turn
  - `tools`: three read tool calls, one edit with diff content, one execute with terminal content
  - `permission`: an execute tool call `go test ./...`, then `request_permission` with all four option kinds, then output depending on the answer
  - `plan_usage`: a plan, a `usage_update` (used 76000 / size 200000) and a config update
  - `auth`: `initialize` advertises auth methods, and `session/new` returns the ACP `authRequired` error
  - `crash`: exits with status 3 after the first chunk
  - `slow_cancel`: ignores the first `session/cancel` for 12 s
  - `malformed`: writes one invalid JSON line, then behaves like `echo`
  - `huge`: one 200 KiB terminal output
  - `load`: advertises `loadSession`, records the session IDs it is asked to load, and replays one message
- [ ] **Step 1: Write a smoke test** `TestFakeAgentEchoOverSDK`. It uses the SDK's `ClientSideConnection` directly against the `echo` script and asserts two chunks, then `StopReasonEndTurn`.
- [ ] **Step 2: Run** it. Expected: FAIL.
- [ ] **Step 3: Implement** `fakeagent` and `TestMain`.
- [ ] **Step 4: Run** `go test ./core/agents -run FakeAgent`. Expected: PASS.
- [ ] **Step 5: Commit** `test(agents): add scripted fake ACP agent`.

### Task 6: ACP adapter

**Files:**
- Create: `core/agents/adapter.go`, `core/agents/acp.go`, `core/agents/acp_test.go`

**Interfaces:**
- Consumes: `AdapterConfig` (1), `Kind` and the data structs (2), fake agent (5)
- Produces:
  - The `Adapter` interface exactly as in spec section 1.
  - `type Capabilities struct { LoadSession, Image bool; AuthMethods []string }`
  - `type Block struct { Type, Text, URI, MimeType string; Data []byte }`
  - `type StopReason string`
  - `type PermissionRequest struct { ID, ToolCallID, Title, ToolKind, Command string; Paths []string; Options []PermissionOption }`
  - `type Callbacks struct { Update func(AgentSessionID, Kind, any); Permission func(context.Context, AgentSessionID, PermissionRequest) (optionID string, cancelled bool) }`
  - `var ErrAuthRequired = errors.New("auth required")`
  - `func NewACPAdapter(name string, cfg AdapterConfig, cb Callbacks) *ACPAdapter`, which implements `Adapter`
  - `func (a *ACPAdapter) Exited() <-chan error`
  - `func (a *ACPAdapter) Authenticate(ctx context.Context, method string) error`

**Behaviour:**
- `Start` spawns the command with `cfg.Environ(os.Environ())`, connects with `acp.NewClientSideConnection`, and calls `Initialize` with `ProtocolVersion: acp.ProtocolVersionNumber`, client capabilities with fs and terminal false, and `ClientInfo{Name:"project-zero", Version:<manifest version>}`.
- `SessionUpdate` maps each SDK variant to a `Kind` and its data struct:
  - `UserMessageChunk` → `user`
  - `AgentMessageChunk` → `agent`
  - `AgentThoughtChunk` → `thought`
  - `ToolCall` → `tool`
  - `ToolCallUpdate` → `tool_update`
  - `Plan`, `PlanUpdate` → `plan`
  - `AvailableCommandsUpdate` → `info{commands}`
  - usage and config updates → `usage` and `config`
  - anything else → `unknown{type}`
- `ReadTextFile`, `WriteTextFile` and the terminal methods return an ACP method-not-found error.
- An `authRequired` error from the SDK maps to `ErrAuthRequired`.
- [ ] **Step 1: Write the failing tests** against the fake agent:
  - `TestAdapterEchoEmitsAgentChunks`
  - `TestAdapterMapsToolDiffAndTerminal`: on the `tools` script, the diff content has `Path`, `OldText` and `NewText`, and the terminal content has `Output` and `ExitCode`.
  - `TestAdapterPermissionRoundTrip`: the callback returns the `allow_once` option → the fake reports the selected ID.
  - `TestAdapterPermissionCancelled`: the callback returns `cancelled=true` → the fake receives a cancelled outcome.
  - `TestAdapterAuthRequired`: `errors.Is(err, ErrAuthRequired)`.
  - `TestAdapterMalformedLineDoesNotPanic`: the echo still completes.
  - `TestAdapterUnknownUpdateType`: emits `KindUnknown` with only the type name.
  - `TestAdapterAdvertisesNoFsOrTerminal`: the fake records the client capabilities it received.
- [ ] **Step 2: Run** `go test ./core/agents -run Adapter`. Expected: FAIL.
- [ ] **Step 3: Implement** `adapter.go` and `acp.go`.
- [ ] **Step 4: Run** `go test -race ./core/agents -run Adapter`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(agents): add ACP adapter on acp-go-sdk`.

### Task 7: Supervisor

**Files:**
- Create: `core/agents/supervisor.go`, `core/agents/supervisor_test.go`

**Interfaces:**
- Consumes: `NewACPAdapter` (6)
- Produces:
  - `type AdapterStatus string`, with values `stopped`, `starting`, `ready`, `auth_required`, `failed`
  - `type AdapterState struct { Name string; Status AdapterStatus; Reason string; Capabilities Capabilities }`
  - `func NewSupervisor(cfg Config, cb func(adapter string) Callbacks, now func() time.Time, sleep func(time.Duration)) *Supervisor`. Each adapter gets its own callbacks, so the hub can tell agent session IDs apart across adapters.
  - `func (s *Supervisor) Get(ctx context.Context, name string) (Adapter, error)`, which starts the adapter on first use
  - `func (s *Supervisor) States() []AdapterState`
  - `func (s *Supervisor) Retry(name string)`
  - `func (s *Supervisor) Exits() <-chan string`, which emits the adapter name after an unexpected exit
  - `func (s *Supervisor) Close() error`
- [ ] **Step 1: Write the failing tests:**
  - `TestSupervisorBackoffSequence`: the crash script with recorded `sleep` durations → 1s, 2s, 4s, 8s, then the 5th crash inside 5 minutes gives `failed` with the reason `crashed 5 times in 5m; retry required`.
  - `TestSupervisorRetryResetsAfterGiveUp`.
  - `TestSupervisorMissingCommand` → `failed` with reason `not installed`.
  - `TestSupervisorAuthRequiredStatus`.
  - `TestSupervisorCloseKillsChildren`: the process is gone, checked with `syscall.Kill(pid, 0)` returning ESRCH.
- [ ] **Step 2: Run** and expect FAIL. **Step 3: Implement.** **Step 4: Run** `go test -race ./core/agents -run Supervisor` and expect PASS.
- [ ] **Step 5: Commit** `feat(agents): supervise adapter processes with backoff`.

### Task 8: Port Airlock to Go with a shared fixture

**Files:**
- Create: `core/agents/airlock.go`, `core/agents/airlock_test.go`, `proto/fixtures/airlock-cases.json`
- Modify: `apps/desktop/src/main/airlock-scanner.test.ts`, so that it also runs every case in the shared fixture

**Interfaces:**
- Produces:
  - `type ScanHit struct { Category, DetectorID, Confidence string; Start, End int }`
  - `type ScanResult struct { State string; Hits []ScanHit; Reason string }`, where `State` is `clear`, `held` or `blocked`
  - `func ScanPrompt(text string) ScanResult`
- Port each detector from `apps/desktop/src/main/airlock-scanner.ts` with identical regexes, categories and detector IDs: `pem-private-key`, `known-token-prefix`, `secret-assignment` (including its placeholder exclusion), `bearer-token` and `contextual-luhn-card`, plus every detector after line 80 of that file. Keep `MAX_HITS=20` and the overlap rule. Offsets are **UTF-16 code units**, so the fixture compares the same across languages. The spec's 1 MiB prompt limit replaces the TS 32,000-byte limit: `blocked/too-large` applies above 1 MiB.
- [ ] **Step 1: Write the fixture.** Take each existing `airlock-scanner.test.ts` case as `{name, text, state, hits}`, and add a 1 MiB + 1 byte case → `blocked`.
- [ ] **Step 2: Write the failing test** `TestAirlockSharedFixture`, plus the TS loop `it.each(cases)` in the existing test file. In TS, skip the size-limit case; TS keeps its own limit until the Zero Bot plan deletes the file.
- [ ] **Step 3: Run** `go test ./core/agents -run Airlock` and expect FAIL. Run `cd apps/desktop && npx vitest run src/main/airlock-scanner.test.ts` and expect PASS.
- [ ] **Step 4: Implement** `airlock.go`. **Step 5: Run** both. Expected: PASS.
- [ ] **Step 6: Commit** `feat(agents): port Airlock scanner to the daemon`.

### Task 9: Grant policy and runtime hooks

**Files:**
- Create: `core/agents/policy.go`, `core/agents/policy_test.go`, `core/runtime/agents_hooks.go`, `core/runtime/agents_hooks_test.go`

**Interfaces:**
- Produces in `runtime`:
  - `func (r *Runtime) DB() *sql.DB`
  - `func (r *Runtime) RecordAudit(ctx context.Context, principal, action, target, decision, correlation string) error`, which takes `r.mu`, opens its own transaction, calls `audit`, and publishes `"audit"`
  - `type Grant struct { Capability, Target, State, Expires string }`
  - `func (r *Runtime) OwnerGrants(ctx context.Context, capability, targetPrefix string) ([]Grant, error)`, which returns `SESSION_ALLOWED` grants only while unexpired
  - `func (r *Runtime) PutOwnerGrant(ctx context.Context, capability, target, state, correlation string) error`, which validates like `grants.set` and audits `grants.set`
  - `func (r *Runtime) Idempotent(ctx context.Context, principal string, q Request, run func() (Response, error)) (Response, error)`, which reuses the `commands` table (hash conflict → `CONFLICT: id reused for different effect`, replay returns the stored response). It must not hold `r.mu` while `run` executes.
  - `func (r *Runtime) ProjectByID(ctx context.Context, id string) (Project, error)`
- Produces in `agents`:
  - `func Pattern(req PermissionRequest, projectRoot string) (capability, pattern string, ok bool)`
  - `type Decision struct { Option string; By string; GrantTarget string; Ask bool }`
  - `func Decide(grants []runtime.Grant, project string, req PermissionRequest, root string) Decision`

**Pattern rules (from the spec):**
- The capability is `agent.tool.<ToolKind>`.
- For `execute`: the pattern is the command's first token plus the following literal tokens, stopping at the first token that starts with `-` or contains `/`, `.` or `=`. For example, `go test ./core/agents/...` → `go test`.
- For `edit`, `delete` and `move`: the pattern is each path relative to the project root. A grant target's glob uses `path.Match` semantics. Paths outside the root never match.
- The target is `<project>:<pattern>`.

**Matching order in `Decide`:**
1. Any `DENIED` match → pick the agent's first `reject_once`, `By: "grant"`.
2. Otherwise any `ALWAYS_ALLOWED` or `SESSION_ALLOWED` match → pick the agent's first `allow_once`, falling back to `allow_always`, with `By: "grant"`. If the agent offers no allow option → `Ask: true`.
3. Otherwise → `Ask: true`.

- [ ] **Step 1: Write the failing tests:**
  - `TestPatternExecute`, a table: `go test ./...` → `go test`; `npm run build -- --x` → `npm run build`; `rm -rf /` → `rm`.
  - `TestPatternEditOutsideRootRejected`.
  - `TestDecideDenyBeatsAllow`.
  - `TestDecideNoAllowOptionAsks`.
  - `TestDecideExpiredSessionGrantAsks`.
  - `TestIdempotentReplayAndConflict`.
  - `TestRecordAuditChains`: two entries, and the second `previous_hash` equals the first `hash`.
- [ ] **Step 2: Run** and expect FAIL. **Step 3: Implement.** **Step 4: Run** `go test -race ./core/agents ./core/runtime` and expect PASS.
- [ ] **Step 5: Commit** `feat(agents): apply Zero grants to permission requests`.

### Task 10: Hub

**Files:**
- Create: `core/agents/hub.go`, `core/agents/hub_test.go`

**Interfaces:**
- Consumes: Store (4), Supervisor (7), `ScanPrompt` (8), `Decide`/`Pattern` and the runtime hooks (9)
- Produces:
  - `type Runtime interface { RecordAudit(...) error; OwnerGrants(...) ([]runtime.Grant, error); PutOwnerGrant(...) error; ProjectByID(ctx, id) (runtime.Project, error); Projects(ctx) ([]runtime.Project, error) }`, with signatures exactly as in Task 9. `Projects` already exists.
  - `func NewHub(store *Store, sup *Supervisor, rt Runtime, routes map[string]Route, now func() time.Time) *Hub`
  - `func (h *Hub) Start(ctx context.Context) error`, which calls `MarkRunningInterrupted` and runs the store
  - `func (h *Hub) Execute(ctx context.Context, principal string, op string, body json.RawMessage) (any, error)`, which handles the ops in spec section 3
  - `func (h *Hub) Subscribe(session SessionID) (<-chan Event, func())`
  - `func (h *Hub) SubscribeList() (<-chan SessionRecord, func())`
  - `func (h *Hub) Agents() []AdapterState`
  - `func (h *Hub) Sessions(ctx context.Context, project string, limit int, cursor string) ([]SessionRecord, string, error)`
  - `func (h *Hub) Events(ctx context.Context, id SessionID, after int64, limit int) ([]Event, error)`
  - `func (h *Hub) Close() error`

**Op bodies:** decode strictly.

| Op | Response |
|---|---|
| `agent.session.new` | `{session}` |
| `agent.prompt` | `{state:"dispatched"}` or `{state:"held", hold, categories}` |
| `agent.hold.answer` | `{state}` |
| `agent.cancel` | `{}` |
| `agent.permission.answer` | `{}` |
| `agent.config.set` | `{}` |
| `agent.session.rename` | `{}` |
| `agent.session.delete` | `{}` |
| `agent.login` | `{status}` |

**Behaviour:**
- The prompt goroutine records a `user` event, sets status `running`, calls `Adapter.Prompt`, and on return appends `turn_end{stopReason, durationMs}` and sets status `idle`.
- A permission callback consults `Decide`:
  - if a grant decides, append `permission` and `permission_answer{by:"grant"}` and return at once
  - otherwise append `permission`, set status `waiting`, and block until `agent.permission.answer`, cancel, or context end
- `agent.session.new` defaults: `adapter` comes from `routes["code"]`, and `cwd` from the project path. `filepath.EvalSymlinks(cwd)` must equal a registered project's resolved path or lie below it.
- Audit actions: `agent.prompt` (target is the session, decision is `DISPATCH:<bytes>` or `HOLD`), `agent.hold.<decision>`, `agent.permission` (decision is the option kind, plus `:grant` when a grant decided), and `agent.login`.
- On an unexpected exit from `Supervisor.Exits`: mark running tool calls `failed`, append `turn_end{stopReason:"agent_exited"}` and a `divider`, and set status `failed`. On the next prompt: if `LoadSession` is supported, use it. Otherwise call `NewSession` and append the divider `Agent context restarted`.

- [ ] **Step 1: Write the failing tests** with the fake agent and a fake `Runtime`:
  - `TestPromptEchoProducesUserAgentTurnEnd`
  - `TestPromptHeldThenSendOnce`
  - `TestHoldCancelNeverDispatches`
  - `TestHoldExpiredOrTextChanged`: the clock advances 10m + 1s → `VALIDATION: hold expired`
  - `TestGrantAutoAnswersPermission`
  - `TestRememberWritesGrant`
  - `TestCancelWhilePermissionPending`: the fake sees a cancelled outcome, `turn_end` arrives within 1 s, and the status ends `idle`
  - `TestSlowCancelMarksToolsCancelledAfter10s`: injected clock
  - `TestCrashMidTurnThenFreshSession` and `TestCrashMidTurnThenLoadSession`
  - `TestRestartMarksRunningInterrupted`
  - `TestNewSessionRejectsSymlinkEscape`
  - `TestSecondPromptWhileRunningRejected`: `CONFLICT: prompt already running`
  - `TestPromptLimits`: text over 1 MiB, 11 attachments, an attachment over 5 MiB → `VALIDATION:`
  - `TestAuditNeverContainsPromptText`
  - `TestConfigSetRejectsUnadvertisedValue`
- [ ] **Step 2: Run** and expect FAIL. **Step 3: Implement.** **Step 4: Run** `go test -race ./core/agents` and expect PASS.
- [ ] **Step 5: Commit** `feat(agents): add session hub with Airlock and grant policy`.

### Task 11: Socket API and daemon wiring

**Files:**
- Create: `core/api/agents.go`, `core/api/agents_test.go`
- Modify: `core/api/unix.go` (signature and route registration), `core/cmd/zerod/main.go`, `Makefile`

**Interfaces:**
- Consumes: the Hub (10), `Runtime.Idempotent` (9)
- Produces:
  - `func ServeUnix(ctx context.Context, r *runtime.Runtime, hub *agents.Hub, path string, ca *identity.Authority) (*http.Server, error)`. A `nil` hub serves 503 `UNAVAILABLE: agents disabled` on the agent routes.
  - The routes in spec section 3, with `POST /v0.1/agents/commands`.
  - Command responses use the existing `runtime.Response{Version:"0.1", ID, Status:"SUCCEEDED", Data}` envelope.
- In `zerod`:
  - Load `agents.json` from `--data`. If it is missing, write `DefaultConfig` with mode 0600.
  - The toolchains directory is `<data>/toolchains`.
  - Build the store, supervisor and hub from `r.DB()`, then call `hub.Start`, and `hub.Close` on shutdown before the database closes.
  - An invalid config keeps the defaults and reports the error as `Reason` on every adapter.
- `Makefile`: a `dev-daemon` target that runs `go run ./core/cmd/zerod --local-only --data "$$HOME/Library/Application Support/ProjectZero/dev-electron"`.
- [ ] **Step 1: Write the failing tests**, following `unix_stream_test.go`:
  - `TestAgentsCommandIdempotentReplay`
  - `TestAgentsCommandBodyLimit`: 64 MiB + 1 → 413 or `VALIDATION:`
  - `TestAgentsCommandStrictBody`: an unknown field → `VALIDATION:`
  - `TestStreamResumeNoGapNoDup`: append 10, connect with `after=4`, append 10 more during the stream with flushes interleaved → received `seq` values are exactly 5..20
  - `TestListStreamEmitsStatusChanges`
  - `TestAgentsRoutesUnavailableWithoutHub`
- [ ] **Step 2: Run** and expect FAIL. **Step 3: Implement.** In the SSE handler, subscribe first, read stored rows after `after`, and forward live rows with `seq > lastSent`. Reuse the cockpit stream's write-deadline and 15 s keep-alive pattern.
- [ ] **Step 4: Run** `go vet ./... && go test -race ./...`. Expected: PASS.
- [ ] **Step 5: Run** `make dev-daemon` in the background, then `curl --unix-socket "$HOME/Library/Application Support/ProjectZero/dev-electron/zero.sock" http://zero/v0.1/agents`. Expected: JSON with `claude` (`failed`, `not installed`, until Task 14) and `opencode`. Stop the daemon afterwards.
- [ ] **Step 6: Commit** `feat(api): serve agent sessions over the owner socket`.

### Task 12: Remove Codex from the daemon and relabel the desk footer

**Files:**
- Modify: `core/runtime/integrations.go`, `core/runtime/automations.go`, `core/runtime/intents.go`, their tests, `nodes/esp32-desk/main/display.c:189`, `tests/test_desk_layout.py` (if it asserts `CODEX`), and the cockpit snapshot field that feeds `v->agent`

**Interfaces:**
- Produces:
  - Integration IDs are `git` and `spotify` only.
  - Automation IDs are `git-refresh` and `focus-break` only.
  - The intent fallback reason is `Use a known focus command or clarify the registered project`.
  - The firmware footer prints `AGENT %.33s`, where the text is the most recently updated agent session's status (`IDLE`, `RUNNING`, `WAITING`, `FAILED`) or `NONE`.
- [ ] **Step 1: Update or add the failing tests:**
  - `TestIntegrationsListExcludesCodex`
  - `TestAutomationsListExcludesCodexCompletion`
  - `TestIntentFallbackReason`
  - in `tests/test_desk_layout.py`, a rendered footer starting with `AGENT`
- [ ] **Step 2: Run** and expect FAIL. **Step 3: Implement.** For the display, the runtime reads the latest `agent_sessions.status` through a `Runtime.LatestAgentStatus(ctx) string` query (empty → `NONE`) and supplies it as the existing agent display field.
- [ ] **Step 4: Run** `go test -race ./... && python3 tests/test_desk_layout.py && bash tools/test-firmware.sh`. Expected: PASS. If the ESP-IDF toolchain is unavailable, report the firmware build as not run; do not count it as passing.
- [ ] **Step 5: Commit** `refactor: remove Codex from the daemon; show agent status on desk`.

### Task 13: Electron main client and IPC ops

**Files:**
- Create: `apps/desktop/src/main/agents-client.ts`, `apps/desktop/src/main/agents-client.test.ts`
- Modify: `apps/desktop/src/shared/ipc.ts`, `apps/desktop/src/shared/ipc.test.ts`, `apps/desktop/src/main/ipc.ts`, `apps/desktop/src/main/ipc.test.ts`, `apps/desktop/src/preload/index.ts`

**Interfaces:**
- Consumes: the socket API (11) and the fixture `proto/fixtures/agent-events.json` (2)
- Produces:
  - In `agents-client.ts`:
    - `export type AgentEvent = { session: string; seq: number; kind: AgentEventKind; time: string; data: unknown }`
    - `AgentEventKind`, a union of the 16 kind strings
    - `listAgents(socket)`, `listSessions(socket, q)`, `sessionEvents(socket, id, after, limit)`, `agentCommand(socket, op, body)`
    - `streamSession(socket, id, after, onEvent): () => void` and `streamSessionList(socket, onRecord): () => void`. Both use `SSEParser`, reconnect with 1 s → 30 s backoff, and resume from the last `seq` seen.
  - New `OPS`: `agents.list`, `agents.sessions`, `agents.events`, `agents.command`, `agents.watch`, `agents.unwatch`. Push channel `zero:agents` carries `{type:'event', event}` or `{type:'session', record}`.
  - `agents.command` accepts only the op names in spec section 3, and anything else is rejected in main.
- [ ] **Step 1: Write the failing tests:**
  - `agents-client.test.ts`: a fake Unix-socket HTTP server. `streamSession resumes after disconnect from last seq` (a dropped connection reconnects with `after=<last>`). `fixture kinds match AgentEventKind` (reads the fixture). `agentCommand surfaces daemon error text`.
  - `ipc.test.ts`: `agents.command rejects ops outside allowlist`, `agents.watch pushes zero:agents events`.
- [ ] **Step 2: Run** `cd apps/desktop && npx vitest run src/main/agents-client.test.ts src/main/ipc.test.ts src/shared/ipc.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement.** The existing `codex.*`/`ocp.*` ops stay until the Zero Bot redesign plan replaces the UI.
- [ ] **Step 4: Run** `npx vitest run && npm run typecheck && npx eslint src/main/agents-client.ts src/main/ipc.ts src/shared/ipc.ts`. Expected: all pass.
- [ ] **Step 5: Commit** `feat(desktop): add daemon agent client and IPC ops`.

### Task 14: Pinned Claude adapter install and gated live check

**Files:**
- Create: `tools/install-claude-acp.py`, `tests/test_install_claude_acp.py`, `docs/runbooks/agent-live-check.md`

**Interfaces:**
- Produces: `python3 tools/install-claude-acp.py --data <dir> [--dry-run]`. It installs `@agentclientprotocol/claude-agent-acp@0.99.0` with `npm install --prefix <data>/toolchains/claude-agent-acp-0.99.0 --no-audit --no-fund --ignore-scripts=false` and verifies that `<prefix>/node_modules/.bin/claude-agent-acp --version` prints `0.99.0`. It is idempotent, and with `--dry-run` it prints the commands without running them.
- [ ] **Step 1: Write the failing test** `test_dry_run_prints_pinned_package`, which checks for the exact version string and the prefix path.
- [ ] **Step 2: Run** `python3 tests/test_install_claude_acp.py`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run** it. Expected: PASS.
- [ ] **Step 5: Write `docs/runbooks/agent-live-check.md`.** Steps: install to the dev data dir, `make dev-daemon`, check that `GET /v0.1/agents` shows `claude` as `auth_required` or `ready`, run `agent.login` if needed (the user completes the claude.ai login in the adapter's flow), create a session on `project-zero`, send `Say hi in five words`, trigger one permission request by asking it to run `go version`, answer it, then `agent.cancel` a second long prompt. Record each result and the event `seq` range. Note that the run requires explicit user approval and must be reported separately from the fake-agent tests.
- [ ] **Step 6: Commit** `feat(tools): pin Claude ACP adapter install; add live-check runbook`.
- [ ] **Step 7: Stop and ask the user** for approval before running the live check. Do not run it as part of this plan's verification.

### Task 15: Final verification and documentation

- [ ] **Step 1: Run** `go vet ./... && make test && python3 tools/release-gen.py --check && python3 tools/schema-gen.py --check && (cd apps/desktop && npx vitest run && npm run typecheck) && (cd apps/macos && swift test)`. Expected: everything passes. Report exact counts.
- [ ] **Step 2: Update `snapshot.md` and `handoff.md`.** Record the commits, migration 3, the pinned versions, that the live check has not run (or its result, if the user approved it), and that the Zero Bot redesign plan is next.
- [ ] **Step 3: Commit** `docs: record agent layer implementation state`.
