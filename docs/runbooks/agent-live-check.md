# Claude agent live check

Gated manual check of the real Claude adapter through the daemon. **It requires explicit user approval before any step runs, and its results must be reported separately from the fake-agent tests.** It uses the isolated dev data dir only; never production.

Dev data: `D="$HOME/Library/Application Support/ProjectZero/dev-electron"`; socket `$D/zero.sock`.

## 1. Install the pinned adapter (dev data dir)

    python3 tools/install-claude-acp.py --data "$D" --dry-run   # review first
    python3 tools/install-claude-acp.py --data "$D"

Installs `@agentclientprotocol/claude-agent-acp@0.99.0` under `$D/toolchains/claude-agent-acp-0.99.0` and checks `--version` contains `0.99.0` (a name prefix is tolerated; the check gives up after 10 s). Re-running is a no-op. The daemon clears `failed / not installed` once the binary exists.

The adapter is a Node script: `node` must be on the `PATH` the daemon runs with (check `command -v node` in the daemon's environment), or the adapter exits at start.

## 2. Start the dev daemon

    make dev-daemon        # separate terminal; stop with Ctrl-C when done

Register `project-zero` as a project in the dev data first if it is not (session creation needs a registered project).

## 3. Adapter status

    A() { curl -sS --unix-socket "$D/zero.sock" -H 'Content-Type: application/json' "$@"; }
    A http://zero/v0.1/agents

Expect `claude` with `status` `auth_required` or `ready`. Anything else: stop and record the `reason`. After fixing a `crashed 5 times in 5m; retry required` cause, clear it with `{"op":"agent.adapter.retry","body":{"adapter":"claude"}}`.

## 4. Login (only if `auth_required`)

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-1","op":"agent.login","body":{"adapter":"claude"}}'

The user completes the claude.ai login in the adapter's flow. Re-check step 3.

## 5. Create a session

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-2","op":"agent.session.new","body":{"adapter":"claude","project":"project-zero"}}'

Response carries `session` (call it `S`). Use `"cwd":"/abs/path"` to pick a directory inside a registered project.

## 6. Prompt

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-3","op":"agent.prompt","body":{"session":"S","text":"Say hi in five words"}}'
    A "http://zero/v0.1/agents/sessions/S/events?after=0"

Expect streamed message events then a turn end. Record the first and last `seq`.

If the response is `{"state":"held","hold":"H",...}` the Airlock held the prompt; answer it (same text) with:

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-3b","op":"agent.hold.answer","body":{"session":"S","hold":"H","decision":"send_once","text":"Say hi in five words"}}'

## 7. Permission request

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-4","op":"agent.prompt","body":{"session":"S","text":"Run `go version` in the shell"}}'
    A "http://zero/v0.1/agents/sessions/S/events?after=<last seq>"

**Verify the request reaches Zero:** the events must contain a `"kind":"permission"` event. If the tool runs without one, Claude's own settings pre-approved it (permission mode or `.claude` allow rules, outside Zero's control); record that as a fail of this step and do not continue to the answer.

The permission event's fields: `data.request` is the request id `R`; `data.options[]` lists the choices, each with `id` (use as `O`) and `kind` (`allow_once`, `allow_always`, `reject_once`, `reject_always`). Zero never sends an `*_always` option to the agent: choosing one answers with the matching once option and records a Zero grant for the project when the request is grantable.

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-5","op":"agent.permission.answer","body":{"session":"S","request":"R","option":"O"}}'

(`"remember":"project"` is the only accepted remember value; omit it for a one-off answer.) Expect the tool to run and the turn to end. Record the `seq` range.

## 8. Cancel

    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-6","op":"agent.prompt","body":{"session":"S","text":"Count slowly from 1 to 500, one number per line"}}'
    A -X POST http://zero/v0.1/agents/commands -d '{"id":"live-7","op":"agent.cancel","body":{"session":"S"}}'
    A "http://zero/v0.1/agents/sessions/S/events?after=<seq>"

Expect the turn to end as cancelled and the session to return to idle.

## 9. In the app (after steps 3-8 pass over the socket)

With `make dev-daemon` running, start the app with `cd apps/desktop && npm run dev`. It opens on Zero Bot, and the session created in step 5 appears in the sidebar under `project-zero`.

- Send a message from the composer (Enter). Expect streamed text, tool cards, and Stop in place of Send while the turn runs.
- Ask for `go version`: expect an amber permission card with Allow once / Always allow / Reject. Enter answers the primary option, Esc rejects.
- Paste a fake secret (`AKIA` + 16 characters, not a real key): expect the "Possible secret in your message" card with Send once / Edit / Cancel.
- ⌘I opens the inspector, ⌘K the palette, ⌘2 switches to the Desktop view and ⌘1 back.
- Stop the daemon: expect the single "Can't reach the Zero daemon" banner with Retry and a disabled composer; restart it and Retry reconnects.

Record these as UI observations, separate from the socket results.

## Record

For each of steps 3-8: pass/fail, the command id, event `seq` range, and any `reason`/error text. Report as "live check (real adapter)", separate from the fake-agent test results. Do not paste credentials or login URLs/tokens.
