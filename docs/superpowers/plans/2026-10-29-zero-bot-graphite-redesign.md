# Zero Bot Graphite Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (AGENTS.md forbids delegation in this repo, so no subagents). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the Codex/OpenCode Zero Bot with the Graphite Zero Bot main window that consumes the daemon agent layer, close the open grant-matching hole, and delete the old Electron bridge code.

**Architecture:** A pure reducer (`applyAcpUpdate`) turns the daemon's stored/streamed agent events into transcript items. A zustand controller owns daemon state (sessions, per-session reduced views, pending sends) and talks to main through the existing `agents.*` IPC. Presentation components take props only and are styled by one token-based stylesheet. The main window opens on Zero Bot; the existing `DesktopCanvas` becomes a second view.

**Tech Stack:** Go 1.x (`core/agents`), Electron 39 + React 19 + zustand 5 + react-markdown 10, vitest 5 + jsdom (`createRoot` + `act`, as existing tests do), Playwright for screenshots.

**Spec:** `docs/superpowers/specs/2026-10-29-zero-bot-graphite-redesign-design.md` (UI) and `docs/superpowers/specs/2026-10-29-daemon-agent-layer-design.md` (event model, API). Work happens on branch `feat/agent-layer` in worktree `/Users/hemangdoshi/Developer/project-zero-agent-layer`.

## Global Constraints

- Paths below are relative to the worktree; desktop code is under `apps/desktop/src`, new UI under `apps/desktop/src/renderer/src/zerobot/`.
- One non-state accent; at most 2 nested container levels; radii only 4/8/12; spacing only 4, 8, 12, 16, 24, 32, 48; type sizes 11/13/15/17, weights 400/500/600; mono 12.
- Window: 1280×820 default, 900×600 minimum, `titleBarStyle: 'hiddenInset'`, real application menu. Sidebar 232 (200–320), inspector 280 (hidden by default, overlays below 1100 px), transcript column max 680 / padding 24, composer radius 12.
- Shortcuts: ⌘1 Zero Bot, ⌘2 Desktop, ⌘K palette, ⌘N new thread, ⌘I inspector, ⌘⌥S sidebar, Enter send, Shift+Enter newline, Esc stop (permission card: ↵ primary, Esc reject).
- Tokens exactly as spec section 7 (dark/light table); on-accent label is `#1C1C1E` dark / `#FFFFFF` light.
- Transcript cap 400 items (one "Earlier items not shown" divider); virtualize above 200; follow output only within 48 px of bottom; Advanced shows last 200 raw events (method/time/size, no payloads).
- No prompt text, tool payloads or credentials in logs or the Advanced list. Unknown updates never throw.
- Motion: 90/150/220 ms, `cubic-bezier(0.2,0,0.38,0.9)`; `prefers-reduced-motion` → opacity only.
- AGENTS.md: single agent, no delegation; do not start a second production daemon or touch production data; dev daemon uses `make dev-daemon` (dev-electron data). Live Claude is NOT run without explicit user approval; fixture UI tests are never reported as live acceptance.

## Review Focus

1. Agent text arriving as several rows with the same `messageId` (and `continued` user/thought rows) must concatenate with no gaps or duplicates (Task 3).
2. Duplicate / out-of-order `seq` after an SSE reconnect or replay must be ignored (Task 3).
3. `tool_update` for a `toolCallId` that was never seen (history pruned) must create a tool item, not throw (Task 3).
4. A held prompt whose text is gone (app reloaded while the hold is open) must offer Cancel only, never "Send once" with empty text; a stale permission answer ("unknown permission request") must show an inline error, not silently disappear (Tasks 5, 9).
5. Agent markdown containing raw HTML, `javascript:` links or remote images must render inert (Task 7).

---

### Task 1: Close the grant-matching hole

**Files:**
- Modify: `core/agents/policy.go` (`commandPattern`, `Decide`, `argsInside`, `relPaths` users)
- Test: `core/agents/policy_test.go` (already contains `TestExecuteQuotingNotGrantable` and `TestExecuteSymlinkEscapeAsks`, uncommitted)

**Interfaces:**
- Produces: unchanged signatures `Pattern(req PermissionRequest, projectRoot string) (capability, pattern string, ok bool)` and `Decide(grants []runtime.Grant, project string, req PermissionRequest, root string) Decision`.

- [ ] **Step 1: Run the two tests to confirm they fail**

Run: `go test ./core/agents -run 'TestExecuteQuotingNotGrantable|TestExecuteSymlinkEscapeAsks' -count=1`
Expected: FAIL (quoted/escaped commands grantable; `./link/...` matched).

- [ ] **Step 2: Make quoting/escapes/globs ungrantable.** In `commandPattern`, return `""` when `cmd` contains any of `'`, `"`, `\`, `{`, `}`, `*`, `?`, `[`, `]`, `~` (extend the existing `ContainsAny` set). Fix path tokens only.

- [ ] **Step 3: Resolve symlinks before the inside-root check.** Add `func resolveInside(root, rel string) bool` in `policy.go`: join, then `filepath.EvalSymlinks` the longest existing prefix (walk up with `os.Lstat`; a dangling symlink counts as escaping), re-append the non-existent tail, and require the result to be within `EvalSymlinks(root)`. Use it in `argsInside` (execute args) and in `relPaths` callers for `edit/delete/move`. Non-existent paths with no symlink on the way (`./notyet/x`) stay allowed.

- [ ] **Step 4: Run the full package**

Run: `go vet ./core/agents && go test -race ./core/agents -count=1`
Expected: PASS (new tests and all existing policy/hub tests).

- [ ] **Step 5: Commit**

```bash
git add core/agents/policy.go core/agents/policy_test.go
git commit -m "fix(agents): reject quoted/escaped/glob execute grants and resolve symlinks before the inside-root check"
```

---

### Task 2: Typed event model shared with the fixture

**Files:**
- Create: `apps/desktop/src/shared/agent-events.ts`, `apps/desktop/src/shared/agent-events.test.ts`
- Modify: `apps/desktop/src/main/agents-client.ts` (import and re-export the types instead of declaring them)

**Interfaces:**
- Produces (all exported from `shared/agent-events.ts`):
  `AGENT_EVENT_KINDS`, `AgentEventKind`, `SessionRecord`, `AdapterState`, `PlanEntry {content, priority, status}`, `ToolContent` (`{type:'text',text}` | `{type:'diff',path,oldText,newText}` | `{type:'terminal',output,exitCode?}`), `ToolData`, `PermissionOption {id,name,kind}`, `ConfigOption {id,name,category?,currentValue,values:{value,name}[]}`, `AgentCommand {name,description?,hint?}`, `AgentEvent` as a discriminated union on `kind` with typed `data` (`user|agent|thought|tool|tool_update|plan|permission|permission_answer|hold|hold_answer|usage|config|info|divider|turn_end|unknown` exactly the fields of Go `core/agents/event.go`), and `parseAgentEvent(v: unknown): AgentEvent | null` (null for malformed envelopes; unknown `kind` strings become `{kind:'unknown', data:{type:<kind>}}`).

- [ ] **Step 1: Write failing test** `agent-events.test.ts`: load `../../../../proto/fixtures/agent-events.json` (path relative to repo root; use `new URL`/`fs`), assert `parseAgentEvent` accepts all 16 rows, kinds equal `AGENT_EVENT_KINDS` in order, `parseAgentEvent({})` and `parseAgentEvent({session:'s',seq:'x'})` return `null`, and an event with `kind:'future'` parses to `unknown`.
- [ ] **Step 2:** Run `cd apps/desktop && npx vitest run src/shared/agent-events.test.ts` → FAIL (module missing).
- [ ] **Step 3: Implement** `shared/agent-events.ts` per the Interfaces block; move the type declarations out of `agents-client.ts` (keep `export type { ... } from '../shared/agent-events'` so existing imports and tests keep working).
- [ ] **Step 4:** Run `npx vitest run src/shared/agent-events.test.ts src/main/agents-client.test.ts && npm run typecheck` → PASS.
- [ ] **Step 5: Commit** `feat(desktop): typed agent event model shared with the Go fixture`.

---

### Task 3: The transcript reducer

**Files:**
- Create: `apps/desktop/src/renderer/src/zerobot/acp.reducer.ts`, `acp.reducer.test.ts`

**Interfaces:**
- Consumes: `AgentEvent` etc. from Task 2.
- Produces:
  ```ts
  export type DiffLine = { op: 'add' | 'del' | 'ctx'; text: string }
  export type ToolEntry = { toolCallId: string; title: string; kind: string; status: string }
  export type TranscriptItem =
    | { id: string; type: 'user'; text: string; attachments: Attachment[]; seq: number }
    | { id: string; type: 'agent'; messageId: string; text: string; seq: number }
    | { id: string; type: 'thought'; text: string; seq: number; startedAt: string; endedAt?: string }
    | { id: string; type: 'toolGroup'; entries: ToolEntry[] }
    | { id: string; type: 'diff'; toolCallId: string; title: string; path: string; added: number; removed: number; lines: DiffLine[]; status: string; truncated: boolean }
    | { id: string; type: 'exec'; toolCallId: string; command: string; output: string; exitCode?: number; status: string; truncated: boolean }
    | { id: string; type: 'tool'; toolCallId: string; title: string; status: string; text: string }
    | { id: string; type: 'permission'; request: string; toolCallId?: string; title: string; options: PermissionOption[]; preview?: { kind: 'command' | 'diff'; text: string }; resolved?: { option: string; label: string; by: string; summary: string } }
    | { id: string; type: 'hold'; hold: string; categories: string[]; resolved?: 'send_once' | 'cancel' }
    | { id: string; type: 'divider'; text: string }
  export type TranscriptState = {
    items: TranscriptItem[]; lastSeq: number; trimmed: boolean
    plan: PlanEntry[] | null; usage: { used: number; size: number; cost?: { amount: number; currency: string } } | null
    options: ConfigOption[]; commands: AgentCommand[]; title: string | null
    turnOpen: boolean; turnStartedAt: string | null; unknownCount: number
    changes: Record<string, { added: number; removed: number; itemId: string }>
    toolCounts: Record<string, number>
    raw: { seq: number; kind: string; time: string; size: number }[]   // last 200
  }
  export const EMPTY_TRANSCRIPT: TranscriptState
  export const MAX_ITEMS = 400
  export function applyAcpUpdate(state: TranscriptState, event: AgentEvent): TranscriptState   // pure
  ```
  Rules (spec section 4): events with `seq <= lastSeq` are ignored; `agent` rows with the same `messageId` and `user`/`thought` rows with `continued` append to the previous item; consecutive `tool`/`tool_update` of kind read/search/fetch/think group into one `toolGroup`, any other item breaks the group; `edit/delete/move` tools with a `diff` content become `diff` items (line diff of oldText→newText, first 12 changed lines kept, counts for all); `execute` or `terminal` content becomes `exec` (command = title, output tail kept to 12 lines in `output`); other kinds → `tool`; `tool_update` for an unknown `toolCallId` creates the item; a failed status is stored on the item; `permission` finds the tool item by `toolCallId` for `preview`; `permission_answer` sets `resolved` with `summary` like `Allowed once` / `Rejected` / `Cancelled` plus `by`; `plan`/`usage`/`config`/`info` update their fields and add no item; `info.title` sets `title`; `turn_end` sets `turnOpen=false` and stamps the open `thought.endedAt`; `user` sets `turnOpen=true`; `unknown` increments `unknownCount`; every event pushes a `raw` entry (cap 200); `items` capped at `MAX_ITEMS` dropping the oldest and setting `trimmed`.

- [ ] **Step 1: Write failing tests** `acp.reducer.test.ts`, table-driven, one case per spec section-4 row, built from the shared fixture plus hand-made events: chunk grouping (`agent` m1 ×3 rows → one item, text concatenated), `continued` thought, tool grouping boundary (read,read,agent,read → group,agent,group), edit with diff → `diff` item with `added/removed` counts and ≤12 `lines`, execute → `exec`, other kind → `tool`, failed `tool_update` keeps status `failed`, `tool_update` for unseen id, permission → resolved with `by:'grant'`, plan/usage/config/info update state without items, `unknown` counted, duplicate and older `seq` ignored (Review Focus 1–3), 450 events → 400 items with `trimmed`, reducer returns a new object and never mutates its input (`Object.freeze` deep-frozen input does not throw).
- [ ] **Step 2:** `npx vitest run src/renderer/src/zerobot/acp.reducer.test.ts` → FAIL.
- [ ] **Step 3: Implement** `acp.reducer.ts` to the Interfaces block (small pure helpers: `lineDiff(old,new)`, `tail(text,12)`; one `switch (event.kind)`).
- [ ] **Step 4:** same command → PASS; `npm run typecheck` clean.
- [ ] **Step 5: Commit** `feat(zerobot): pure ACP event reducer`.

---

### Task 4: Renderer daemon API and window typings

**Files:**
- Create: `apps/desktop/src/renderer/src/zerobot/daemon.ts`, `daemon.test.ts`
- Modify: `apps/desktop/src/renderer/src/env.d.ts` (add `subscribe(channel: 'agents', cb: (u: AgentPush) => void)`; `AgentPush` type-imported from `../../main/agents-client`)

**Interfaces:**
- Consumes: IPC ops `agents.list|sessions|events|command|watch|unwatch` and channel `agents` (already in main).
- Produces:
  ```ts
  export type DaemonApi = {
    agents(): Promise<AdapterState[]>
    sessions(q?: { project?: string; limit?: number; cursor?: string }): Promise<{ sessions: SessionRecord[]; cursor: string }>
    events(session: string, after?: number, limit?: number): Promise<AgentEvent[]>
    command(op: AgentCommandOp, body?: Record<string, unknown>): Promise<unknown>
    watchSession(session: string, after: number, onEvent: (e: AgentEvent) => void, onClosed: () => void): Promise<() => void>
    watchList(onRecord: (r: SessionRecord) => void, onClosed: () => void): Promise<() => void>
    projects(): Promise<ProjectListItem[]>
  }
  export function createDaemonApi(zero: Window['zero'] = window.zero): DaemonApi
  ```
  `watch*` calls `agents.watch`, filters pushes by the returned watch id, runs `parseAgentEvent` on events (drop null), and the returned function calls `agents.unwatch` and removes the listener.

- [ ] **Step 1: Failing test** with a fake `zero` (invoke spy + manual `subscribe` registry): `agents()` unwraps `{agents}`; `command('agent.prompt', {…})` calls `agents.command` with `{op, body}`; `watchSession` forwards only pushes whose `watch` matches, drops a malformed event, and the stop function unwatches and unsubscribes.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** run + typecheck → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): renderer daemon api`.

---

### Task 5: The controller store

**Files:**
- Create: `apps/desktop/src/renderer/src/zerobot/useZeroBot.ts`, `useZeroBot.test.ts`

**Interfaces:**
- Consumes: `DaemonApi` (Task 4), `applyAcpUpdate`/`EMPTY_TRANSCRIPT` (Task 3).
- Produces:
  ```ts
  export type SessionView = { transcript: TranscriptState; loading: boolean }
  export type PendingSend = { text: string; attachments: Attachment[]; hold?: string; categories?: string[] }
  export type ZeroBotState = {
    daemon: 'connecting' | 'ok' | 'unreachable'
    adapters: AdapterState[]; sessions: SessionRecord[]; projects: ProjectListItem[]
    selected: string | null; views: Record<string, SessionView>
    pending: Record<string, PendingSend | undefined>
    notice: Record<string, string | undefined>          // one specific blocked-send / answer-error reason per session
    unread: Record<string, boolean>
  }
  export function createZeroBotStore(api: DaemonApi): { store: StoreApi<ZeroBotState>; actions: ZeroBotActions }
  export type ZeroBotActions = {
    start(): () => void                       // loads adapters/sessions/projects, opens list watch, retries with backoff when unreachable
    select(id: string | null): Promise<void>  // loads events, opens session watch, closes the previous one
    newThread(project?: string): Promise<void>
    send(text: string, attachments?: Attachment[]): Promise<void>
    stop(): Promise<void>
    answerPermission(request: string, option: string, remember?: 'project'): Promise<void>
    answerHold(hold: string, decision: 'send_once' | 'cancel'): Promise<void>
    setConfig(option: string, value: string): Promise<void>
    retryAdapter(name: string): Promise<void>
    login(name: string): Promise<void>
    rename(id: string, title: string): Promise<void>
    remove(id: string): Promise<void>
  }
  export const useZeroBot: <T>(selector: (s: ZeroBotState) => T) => T   // bound to window.zero lazily
  export const zeroBotActions: () => ZeroBotActions
  ```
  `send`: no selected session → `newThread` first; `agent.prompt` result `{state:'held',hold,categories}` stores `pending[id]` including the text; `answerHold` re-sends the stored text with `agent.hold.answer {session, hold, decision, text, attachments}`; with no stored text it only allows `cancel`. A command rejection sets `notice[id]` to the daemon's message minus the `VALIDATION:`/`CONFLICT:` prefix (one specific reason; adapter `failed`/`auth_required` produce "<Agent> is unavailable — <reason>" / "Sign in to <agent>"). Selecting a session clears its unread flag; a session-list record whose `waiting`/`updated` changed while not selected sets `unread`.

- [ ] **Step 1: Failing tests** with a hand-written fake `DaemonApi`: start → `daemon:'ok'` and sessions loaded; unreachable (rejecting `agents()`) → `'unreachable'` then recovers after the injected timer; `select` replays stored events then applies live pushes and ignores a duplicate seq (Review Focus 2); `send` with no session creates one then prompts; held result stores `pending` and `answerHold('send_once')` sends the exact stored text; hold with no stored text (fresh controller, hold event only) rejects `send_once` and sets a notice (Review Focus 4); `answerPermission` rejection with `unknown permission request` sets `notice`; `stop` issues `agent.cancel`; selecting another session closes the first watch.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement `createZeroBotStore` (zustand `createStore`), with injectable `schedule` for backoff. **Step 4:** run + typecheck → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): daemon-backed controller store`.

---

### Task 6: Graphite tokens, styles and the contrast gate

**Files:**
- Create: `apps/desktop/src/renderer/src/zerobot/tokens.css`, `zero-bot.css`, `contrast.test.ts`
- Modify: `apps/desktop/src/renderer/src/index.css` (import both)

**Interfaces:**
- Produces: CSS custom properties `--zb-bg, --zb-surface, --zb-raised, --zb-text, --zb-text-2, --zb-text-3, --zb-divider, --zb-fill, --zb-selection, --zb-accent, --zb-on-accent, --zb-success, --zb-danger, --zb-warning` plus `--zb-r4/8/12`, `--zb-s4…s48`, `--zb-ease`, `--zb-t90/150/220`; dark values under `:root`/`@media (prefers-color-scheme: dark)`, with `:root[data-theme='light'|'dark']` overrides (the app already sets `data-theme`). Class names used by later tasks are prefixed `zb-` (`zb-app, zb-sidebar, zb-main, zb-topbar, zb-transcript, zb-composer, zb-inspector, zb-card, zb-card-permission, zb-btn, zb-btn-primary, zb-chip, zb-dot, zb-pill`). `zero-bot.css` contains no hex colours, only tokens.

- [ ] **Step 1: Failing test** `contrast.test.ts`: parse both theme blocks out of `tokens.css`, compute WCAG ratios, assert: text-2 ≥ 7.5 on bg and surface (both themes); text-3 ≥ 4.5 on bg/surface/raised; accent, success, danger, warning ≥ 4.5 on bg and surface; on-accent ≥ 5 on accent; and that `zero-bot.css` has no `#rrggbb` literals and uses only radii 4/8/12 (regex over `border-radius`).
- [ ] **Step 2:** run → FAIL. **Step 3:** write `tokens.css` with the spec's exact hex table and the layout/typography/motion rules for the `zb-*` classes in `zero-bot.css` (including `@media (prefers-reduced-motion: reduce)`). **Step 4:** run → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): Graphite tokens and styles with contrast gate`.

---

### Task 7: Transcript items

**Files:**
- Create: `apps/desktop/src/renderer/src/zerobot/Transcript.tsx`, `items/{UserBubble,AgentMessage,Thought,ToolGroup,DiffCard,ExecCard,ToolLine,PermissionCard,HoldCard,Divider}.tsx`, `Transcript.test.tsx`
- Modify: none

**Interfaces:**
- Consumes: `TranscriptItem` (Task 3), `zb-*` classes (Task 6), `react-markdown` + `remark-gfm` (already dependencies).
- Produces:
  ```ts
  export type TranscriptProps = {
    items: TranscriptItem[]; trimmed: boolean; running: boolean
    agentLabel: string                                   // "Claude · Sonnet 5.5"
    onPermission: (request: string, option: string, remember?: 'project') => void
    onHold: (hold: string, decision: 'send_once' | 'cancel') => void
    canSendOnce: (hold: string) => boolean               // false when the held text is gone
    notice?: string
    onRetry: () => void; onEdit: (text: string) => void; onJump?: (itemId: string) => void
  }
  export function Transcript(p: TranscriptProps): React.JSX.Element
  ```
  Behaviour: scroll container follows output only within 48 px of bottom, else shows a "Jump to latest" button; windowed rendering (render only a viewport slice plus 20 overscan) above 200 items; permission card: options rendered in agent order, first `allow_*` option is primary and bound to Enter, Reject (first `reject_*`) to Esc while the card is focused/last pending; resolved card collapses to a one-line `summary`; `PermissionCard` shows `preview` text; hold card shows "Possible secret in your message", categories, buttons Send once / Edit / Cancel (Send once absent when `canSendOnce` is false); agent markdown renders with `react-markdown` + `remark-gfm`, no raw HTML, links via `<a rel="noreferrer noopener" target="_blank">` only for `http(s)`, images replaced by their alt text; code blocks have a Copy button; thought collapsed as "Thought for Ns ›".

- [ ] **Step 1: Failing tests** `Transcript.test.tsx` (`// @vitest-environment jsdom`, `createRoot` + `act`; queries by role / accessible name): user bubble; agent markdown heading + inline code + code block with a "Copy" button; markdown containing `<script>`, `[x](javascript:alert(1))` and `![](https://evil/x.png)` renders no `script`, no `href` starting `javascript:`, no `img` (Review Focus 5); thought toggles with the "Thought for" button; tool group collapsed line "Read 2 files ✓" expands; diff card shows path and `+N −M`; exec card shows command and exit status once; permission card: buttons "Allow once"/"Reject" in order, Enter key triggers the primary option, Esc triggers reject, resolved card shows summary only; hold card hides "Send once" when `canSendOnce` false; "Jump to latest" appears when scrolled away from bottom; 450-item list renders far fewer than 450 DOM rows; `trimmed` shows "Earlier items not shown".
- [ ] **Step 2:** run → FAIL. **Step 3:** implement components; keep each file small and prop-driven. **Step 4:** run + typecheck → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): transcript and item components`.

---

### Task 8: Sidebar, top bar, plan strip, inspector

**Files:**
- Create: `zerobot/Sidebar.tsx`, `TopBar.tsx`, `PlanStrip.tsx`, `Inspector.tsx`, `Banner.tsx`, `chrome.test.tsx`

**Interfaces:**
- Consumes: `SessionRecord`, `ProjectListItem`, `TranscriptState`, `ConfigOption`.
- Produces:
  ```ts
  export function Sidebar(p: { sessions: SessionRecord[]; projects: ProjectListItem[]; selected: string | null; unread: Record<string, boolean>; onSelect(id: string): void; onNew(): void; onDesktop(): void; onSettings(): void; now?: number }): JSX.Element   // groups by project name, "Other" for none; state dot orange=running amber=waiting neutral=unread; relative time
  export function TopBar(p: { title: string; status: string; onPalette(): void; onMore(): void }): JSX.Element
  export function PlanStrip(p: { plan: PlanEntry[] | null }): JSX.Element | null     // "Plan 2/5 · ◐ <current>", click opens popover list
  export function Inspector(p: { session: SessionRecord | null; transcript: TranscriptState; onJump(itemId: string): void }): JSX.Element   // Session, Context, Tools, Changes, Advanced (collapsed)
  export function Banner(p: { message: string; onRetry(): void }): JSX.Element
  ```

- [ ] **Step 1: Failing tests** `chrome.test.tsx`: sidebar groups rows under project names with "Other" last, shows no project path/agent on rows, running row has a dot with accessible name "Running", "New thread" and "Desktop" buttons call back; top bar shows title + status and has "Command palette" and "More" buttons; plan strip hidden when `plan` null, shows `Plan 2/5` with current entry text, click shows full list; inspector sections present in order, Advanced collapsed by default and, when opened, lists raw method/time/size but no payload text, shows `unknownCount`; Changes item click calls `onJump`; banner shows message and Retry.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** run + typecheck → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): sidebar, top bar, plan strip, inspector`.

---

### Task 9: Composer

**Files:**
- Create: `zerobot/Composer.tsx`, `CommandPalette.tsx`, `Composer.test.tsx`

**Interfaces:**
- Produces:
  ```ts
  export type ComposerProps = {
    running: boolean; disabledReason?: string; notice?: string
    options: ConfigOption[]; agentName: string
    usage: { used: number; size: number; cost?: { amount: number; currency: string } } | null
    commands: AgentCommand[]; canAttachImage: boolean
    initialText?: string
    onSend(text: string, attachments: Attachment[]): void
    onStop(): void
    onConfig(option: string, value: string): void
    searchFiles?: (q: string) => Promise<{ name: string; uri: string }[]>
  }
  export function Composer(p: ComposerProps): JSX.Element
  export function CommandPalette(p: { open: boolean; items: { id: string; label: string; run(): void }[]; onClose(): void }): JSX.Element | null
  ```
  Behaviour: one auto-growing textarea (1–10 lines), placeholder "Reply, or type / for commands, @ for files"; Enter sends, Shift+Enter newline, Esc calls `onStop` while running; `/` opens a list built from `commands`; model picker from the option with `category:'model'` (agent name shown as prefix) and mode picker from `category:'mode'`, each showing only advertised values; context meter shows `%` with cost tooltip; Send button becomes "Stop" while `running`; `disabledReason` disables the field and is shown as the single reason line; `notice` is shown inline under the composer; Voice button absent.

- [ ] **Step 1: Failing tests:** Enter sends trimmed text and clears; Shift+Enter inserts newline; empty text does not send; Esc while running calls `onStop`; "Send" ↔ "Stop" label; `/co` opens a list containing `compact` and selecting inserts `/compact `; model picker lists only advertised values and calls `onConfig('model','deep')`; no mode picker when no `mode` option; meter text `1%` for 1200/200000 and tooltip contains `USD`; `disabledReason` shown and textarea disabled; no "Voice" button; palette opens, filters, runs an item on Enter, closes on Esc.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** run + typecheck → PASS.
- [ ] **Step 5: Commit** `feat(zerobot): composer and command palette`.

---

### Task 10: Window model and the Zero Bot view

**Files:**
- Create: `apps/desktop/src/main/window-options.ts`, `app-menu.ts`, `window-options.test.ts`, `zerobot/ZeroBotView.tsx`, `zerobot/ZeroBotView.test.tsx`
- Modify: `main/index.ts`, `main/prefs.ts` (+`view: 'zerobot' | 'desktop'`, `windowBounds`, validated in `applyPrefsPatch`, default `'zerobot'`), `shared/ipc.ts`, `renderer/src/App.tsx`, `renderer/src/store/prefs.ts`, `renderer/src/routes/registry.tsx`, `renderer/src/desktop/items.ts` + `main/desktop-items.json` (Zero Bot icon switches the view), `shared/desktop-windows.ts` (retire the `zeroBot` window id)

**Interfaces:**
- Produces: `mainWindowOptions(saved?: {width:number;height:number}): BrowserWindowConstructorOptions` (1280×820 default, min 900×600, `titleBarStyle:'hiddenInset'`, `trafficLightPosition:{x:16,y:16}`, `vibrancy:'sidebar'` on darwin, no `autoHideMenuBar`, sandboxed preload); `buildAppMenuTemplate(send: (cmd: 'view:zerobot'|'view:desktop'|'new-thread'|'toggle-inspector'|'toggle-sidebar'|'palette') => void): MenuItemConstructorOptions[]` with File/Edit/View/Window and the Global Constraints accelerators; `ZeroBotView(): JSX.Element` composing Sidebar, TopBar, Banner, Transcript, PlanStrip, Composer, Inspector, CommandPalette from `useZeroBot`; a `zero:menu` push channel → `window.zero.subscribe('menu', cb)` (add to preload + env.d.ts).
- App: `App` renders `ZeroBotView` when prefs `view==='zerobot'` else `DesktopCanvas`; `prefs.set {view}` persists; empty state: "What should we work on?" with project chips from `projects.list`.

- [ ] **Step 1: Failing tests:** `window-options.test.ts` asserts the option values and that the menu template has File/Edit/View/Window with ⌘1/⌘2/⌘N/⌘I/⌘K/⌘⌥S accelerators; `ZeroBotView.test.tsx` renders with a fake `window.zero` (fixture session events, one pending permission, one held prompt) and asserts: sidebar thread visible, permission "Allow once" click issues `agents.command {op:'agent.permission.answer'}`, ⌘I toggles inspector, ⌘K opens the palette, banner "Daemon unreachable" with Retry when `agents.list` rejects and the composer is disabled with that reason; prefs round-trip test for `view`.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement the files above; delete the `zeroBot` entry from the canvas window set (keep a prefs migration that drops a stale `zeroBot` window rect). **Step 4:** `npx vitest run && npm run typecheck && npm run lint` → PASS.
- [ ] **Step 5: Commit** `feat(desktop): Zero Bot is the main window; Desktop becomes a second view`.

---

### Task 11: Remove the Codex/OpenCode code

**Files:**
- Delete: `routes/ZeroBotRoute.tsx`, `ZeroBotChat.tsx`, `ZeroBotChat.test.tsx`, `zeroBotRoute.test.tsx`, `zeroBot.test.ts`, `zeroBot.presentation*.ts`, `chat.model*.ts`, `opencodeTranscript*.ts`, `main/bridges*.ts`, `provider-dispatch*.ts`, `prompt-gateway*.ts`, `opencode-sessions*.ts`, `opencode-export.ts`, `airlock-scanner*.ts` (only after the grep in Step 1 shows no remaining consumer)
- Modify: `main/ipc.ts`, `main/ipc.test.ts`, `shared/ipc.ts` (drop `codex.*`, `ocp.*`, `prompt.*`, `conversation.new`, `provider.permission.decide` ops and payload types), `preload/index.ts` (drop `bridge` channel), `env.d.ts`, `main/index.ts`, `routes/runtime.types.ts` (+tests) and `AirlockRoute.tsx` only where they referenced the deleted code

- [ ] **Step 1: Find consumers.** Run `grep -rnE "bridges|provider-dispatch|prompt-gateway|opencode-|airlock-scanner|chat\.model|HARNESS_|codex\.|ocp\.|opencodeTranscript|zeroBot\.presentation" apps/desktop/src --include='*.ts' --include='*.tsx' -l`; for any non-Zero-Bot consumer (expected: `AirlockRoute.tsx` for hold display, `runtime.types.ts`), port it to the daemon data or delete the dead branch. Record the list in the commit message.
- [ ] **Step 2:** Delete the files and the IPC branches; update `OPS`/`validateOp` and the ipc tests to assert the removed ops now throw `Unknown op`.
- [ ] **Step 3:** `cd apps/desktop && npx vitest run && npm run typecheck && npm run lint && npm run build` → PASS. Also `grep -rniE "codex|opencode" apps/desktop/src` returns only comments/skills-catalog unrelated hits (list any left in the handoff).
- [ ] **Step 4: Commit** `refactor(desktop): remove Codex/OpenCode bridges, prompt gateway and TS Airlock`.

---

### Task 12: Visual and live verification, docs

**Files:**
- Create: `apps/desktop/tools/zerobot-screens.mjs` (Playwright script: starts the Vite renderer, injects a fake `window.zero` through `addInitScript` driven by `proto/fixtures/agent-events.json` plus synthetic running/permission states, screenshots to the scratchpad)
- Modify: `snapshot.md`, `handoff.md`, `docs/runbooks/agent-live-check.md` (UI steps), `README.md` (v0.2 text only if it describes the removed UI)

- [ ] **Step 1:** Run the script for 1280×820 and 900×600, light and dark, states empty / running-with-tools / waiting-on-permission / inspector-open; Read each screenshot and check against the clutter checklist (one accent, ≤2 nested containers, ≤3 radii, each status once, no protocol internals outside inspector). Fix any miss in `zero-bot.css` and re-shoot.
- [ ] **Step 2:** Real-daemon smoke (no live Claude): `make dev-daemon` in a background terminal, `npm run dev` in `apps/desktop`; confirm the window opens on Zero Bot, the sidebar is empty, adapters show `claude: failed: not installed` as the single specific reason, ⌘2/⌘1 switch views, closing and reopening keeps the view; then stop both processes.
- [ ] **Step 3:** Run the full suites: `go vet ./... && go test -race ./...`, `python3 tools/release-gen.py --check && python3 tools/schema-gen.py --check`, `cd apps/desktop && npx vitest run && npm run typecheck && npm run lint`.
- [ ] **Step 4:** Update `snapshot.md` (timestamp, branch/commit, dirty work, versions, verification, running processes, next step) and `handoff.md` (decisions, remaining: live Claude acceptance, packaging/install host spec, execute-grant exact-match owner decision, desk footer staleness, merge), replacing stale claims.
- [ ] **Step 5: Commit** `docs: Zero Bot redesign verification, snapshot and handoff`.

---

## Self-review

- **Spec coverage:** window model → T10; layout/sidebar/top bar/plan/inspector → T8; transcript table → T3+T7; composer/Airlock/blocked sends → T5+T7+T9; tokens/contrast → T6; code structure and removed bridges → T10+T11; error handling → T5, T7, T10; testing section → each task plus T12. Gaps noted: spec lists "Hover actions: Copy/Retry on agent turns, Edit on user turns" — covered by `onRetry`/`onEdit` props in T7 (add hover buttons there). `@` file search needs a daemon route that does not exist; `searchFiles` is optional and the `@` picker stays hidden until the daemon provides it (stated in T9 behaviour via the optional prop, recorded in the handoff).
- **Out of this plan (stated plainly):** Electron-as-installed-host/packaging is a separate spec and is not started here; live Claude acceptance needs explicit user approval.
- **Type consistency:** `TranscriptItem`, `TranscriptState`, `SessionView`, `PendingSend`, `DaemonApi`, `ZeroBotActions` are defined once (Tasks 3–5) and only consumed later.
