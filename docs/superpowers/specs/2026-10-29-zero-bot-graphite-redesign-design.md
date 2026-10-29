# Zero Bot Graphite redesign — design

Date: 2026-10-29 · Status: approved in brainstorming, awaiting written-spec review · Owner: Hemang Doshi

## Goal

Make Zero Bot, the agent workspace in the Electron app, calm and polished enough to choose over other Mac coding apps, without losing its current functionality. The user likes what Zero Bot does; the problem is the skin: cluttered, unpolished, and opening in a cramped compact mode.

Success means:
- Zero Bot is the app's main full window and opens in its full three-column layout.
- It passes the clutter checklist in [the redesign research](../../design/2026-10-29-zero-bot-redesign-research.md): one non-state accent, at most two levels of nested containers, at most three corner radii, spacing only on the 4/8 scale, at most five type sizes and three weights, each status shown once, no protocol internals outside the inspector, and WCAG 2.2 AA contrast in both themes.
- Every ACP agent update has one defined rendering, and there are no Codex-specific code paths.
- The existing capabilities keep working: send, stop, permission answers, Airlock holds, thread history and model choice.

## Context and decisions already made

- The native SwiftUI app was deleted on 2026-10-29. Electron is the only UI.
- The agent layer moves into the Go daemon, ACP-first, with Claude as the first adapter (`claude-agent-acp`). That work has its own spec. **This redesign depends on it**: the UI consumes ACP-shaped session events from the daemon instead of spawning Codex or OpenCode bridges in Electron main. Implementation follows, or ships together with, the agent-layer milestone that exposes those events.
- Visual direction **B, Graphite Native**, was chosen from three mockups. Its light version and inspector view are in `.superpowers/brainstorm/26541-1793216181/content/` (`visual-direction-v3.html`, `graphite-detail-v2.html`).
- **Zero Bot becomes the main full window** rather than a 560×480 window inside the desktop canvas.
- Research basis: `docs/design/2026-10-29-zero-bot-redesign-research.md`. It covers the HCI principles, the survey of coding-harness apps and the audit of the current code.

## Out of scope

- Restyling the other views (Desk, Runtime, Network, Flight Recorder, Airlock window, Skill Lab). They keep working inside the desktop view unchanged and adopt the tokens later.
- Voice input. The disabled Voice button is removed and comes back with the voice/router sub-project.
- Should-have and later harness features: follow-up queue, aggregated Changes review pane, checkpoints and rewind, worktree per session, parallel sessions, commit/PR/CI.
- The daemon agent layer itself.

## 1. Window model

- The main `BrowserWindow` opens on **Zero Bot**:
  - default size 1280×820, minimum 900×600
  - `titleBarStyle: 'hiddenInset'`, with the traffic lights sitting over the sidebar
  - sidebar vibrancy where Electron supports it, falling back to the token colour
  - a real application menu (File, Edit, View, Window), replacing `autoHideMenuBar`
- The window has two top-level views:
  - **Zero Bot** (default, ⌘1)
  - **Desktop** (⌘2): today's `DesktopCanvas` with its other routes, unchanged
- You switch views from:
  - a "Desktop" item at the bottom of the Zero Bot sidebar
  - the ⌘K palette
  - the View menu
- The Zero Bot entry in the desktop canvas switches to the Zero Bot view instead of opening a canvas window. The `zeroBot` canvas window type is retired.
- Electron keeps the window size and the last view in its existing prefs store.

## 2. Layout

Three columns:

| Region | Width | Notes |
|---|---|---|
| Sidebar | 232 px, resizable 200–320, collapsible (⌘⌥S) | Vibrancy surface |
| Main | flexible | Holds the top bar, transcript, plan strip and composer |
| Inspector | 280 px | Hidden by default, toggled with ⌘I; it overlays the main column below 1100 px window width |

- **Top bar**: thread title (semibold 13), one status line (secondary 12), then ⌘K and ⋯ icon buttons. A divider sits under the bar. The bar is the drag region.
- **Transcript**: one centred reading column, max 680 px, padding 24. It scrolls independently.
- **Plan strip**: shown only when the agent has sent a plan. It sits directly above the composer and reads `Plan 2/5 · ◐ <current entry>`. Clicking it opens a popover with the full list.
- **Composer**: floating, the same width as the column, radius 12, with one subtle shadow.

## 3. Sidebar

- **New thread** (⌘N) at the top.
- **Threads grouped by project.** The group header is the project name in 11 pt secondary text, not uppercase. Each row shows:
  - a state dot: orange = running, amber = waiting for you, small neutral = unread, none = idle
  - the title, ellipsised
  - a relative time
  - The selected row uses the selection fill.
- Threads with no registered project are listed under "Other".
- The project path and agent are not shown on rows. They appear in the inspector.
- **Bottom**: "Desktop" view switch and a settings gear.
- **Removed**: the bridge footer, the Projects/OpenCode segmented toggle, all-caps labels, and the "PROJECT ZERO — ZERO BOT" header.
- **Daemon unreachable**: a single banner appears at the top of the main column with a Retry action. It is the only connection UI, and it shows only when something is actually broken.

## 4. Transcript

All items come from a pure reducer: `applyAcpUpdate(state, update) → state`. It maps ACP `session/update` notifications and permission requests to `TranscriptItem`s.

| ACP input | Item | Rendering |
|---|---|---|
| user prompt (local echo + replay) | `user` | Right-aligned grey bubble, max 80%, radius 12 |
| `agent_message_chunk` (grouped by `messageId`) | `agent` | Plain markdown in the column. One meta line above the first chunk, e.g. "Claude · Sonnet 5.5". Styled markdown: headings, lists, inline code, code blocks with copy |
| `agent_thought_chunk` | `thought` | Collapsed as "Thought for Ns ›". Expanded: secondary text, max-height 240 with scroll |
| consecutive `tool_call` of kind read/search/fetch/think | `toolGroup` | One line: "Read 7 files, searched 2 patterns ✓". Expanding indents a list of entries |
| `tool_call` of kind edit/delete/move with `diff` content | `diff` | Card with path and +/− counts, first 12 changed lines, and an "Open full diff" control |
| `tool_call` of kind execute, or `terminal` content | `exec` | Card showing the command and a live tail of output (max 12 lines, expandable). Exit status is shown once |
| other `tool_call` kinds | `tool` | One line with the title and status. Expands to show input and output |
| `tool_call_update` with status failed | (same item) | Red ✕ status and the error text inline |
| `session/request_permission` | `permission` | Inline amber card: title, one-sentence explanation, the command or diff preview, then the agent's options in its order. The first allow option is primary (↵). Reject is Esc |
| answered permission | `permission` (resolved) | Collapses to one line, e.g. "✓ Ran `go test ./core/agents/...` · allowed once · 3.1s" |
| `plan` | (strip) | Updates the plan strip and is not repeated in the transcript |
| `available_commands_update`, `config_option_update`, `usage_update`, `session_info_update` | (no item) | Feed the composer, top bar or inspector |
| compaction, notices | `divider` | Thin centred divider with secondary text |
| unknown update type | (no item) | Counted in the inspector's Advanced section only |

- **Scrolling**: the view follows new output only when you are within 48 px of the bottom. Otherwise a "Jump to latest" pill appears above the composer.
- **Virtualization**: the transcript is virtualized above 200 items.
- **Cap**: the existing 400-item bound stays in place, with one "Earlier items not shown" divider when it trims.
- **Hover actions**: on hover a finished agent turn shows Copy and Retry, and a user turn shows Edit. Edit puts the text back in the composer; it does not rewind.

## 5. Composer, control and Airlock

- **Input**: one auto-growing text field (1–10 lines). Placeholder: "Reply, or type / for commands, @ for files".
  - `/` opens a palette built from `available_commands_update`.
  - `@` opens a file search over the session's project and sends a `resource_link`.
  - Pasting an image attaches it when the agent advertises image support.
- **Footer row**:
  - agent·model picker (from `configOptions` of category `model`, with the agent shown as a prefix)
  - mode picker (category `mode`, falling back to `modes`)
  - context meter (`usage_update` used/size, with a % label and a cost tooltip when the agent provides it)
  - Send, which turns into **Stop** while a turn runs
- **Keys**: Enter sends, Shift+Enter inserts a newline, Esc stops a running turn (`session/cancel`). Pickers only show options the current agent advertises; nothing is hard-coded.
- **Airlock**: the daemon applies Airlock before dispatch. When it holds a prompt, the hold renders as the same inline amber card as permission requests, placed under your pending message: "Possible secret in your message", the categories, then Send once / Edit / Cancel. The Airlock banner under the composer and the permanent explanatory line are removed.
- **Blocked sends** show one specific reason inline under the composer, for example "Claude is disconnected — Retry". This replaces the generic copy that hid the real cause.

## 6. Inspector (⌘I)

Its sections are spaced, not boxed:

| Section | Contents |
|---|---|
| Session | Agent, model, mode, project, branch, cwd |
| Context | Meter, tokens used/size, cost when known |
| Tools | Count by kind |
| Changes | Files touched with +/− counts; clicking a file jumps to its card |
| Advanced (collapsed) | Last 200 raw session events (method, time, size; no payloads) and the count of unknown update types |

## 7. Visual system: Graphite tokens

A new `tokens.css` defines CSS custom properties. Both themes follow `prefers-color-scheme`, with the existing manual override preserved. The values below come from the approved mockups, adjusted to pass contrast.

| Role | Dark | Light |
|---|---|---|
| bg | #1C1C1E | #FFFFFF |
| surface (sidebar, inspector) | #242426 | #F2F2F4 |
| raised (composer, popover) | #2A2A2D | #FFFFFF |
| text-primary | #ECECEE | #1D1D1F |
| text-secondary | #B4B4BA | #4A4A50 |
| text-muted | #92929A | #6E6E74 |
| divider | #333337 | #E5E5EA |
| fill (chip, input) | #2F2F33 | #EDEDF0 |
| selection | #36363B | #E3E3E8 |
| accent | #FF6A2B | #C2410C |
| on-accent (label on accent fill) | #1C1C1E | #FFFFFF |
| success / danger / warning | #4CC38A / #FF6B5E / #F5B83D | #157A3C / #C13527 / #8F5E00 |

Contrast was measured for these values on 2026-10-29 (WCAG 2.2):
- text-secondary is at least 7.5:1 on bg and surface in both themes, and text-muted at least 4.5:1 on bg, surface and raised (dark text-muted was #8A8A92, which measured 4.18:1 on raised; corrected to #92929A during implementation).
- Accent and state colours are at least 4.5:1 as text on bg and surface.
- on-accent is at least 5:1 on the accent fill.

Dark mode uses dark label text on the orange fill, because white on #FF6A2B measures only 2.9:1. The mockups' lighter muted grey, light orange (#F05A1A) and white-on-orange buttons failed AA and are corrected here.

- **Type**: `-apple-system, BlinkMacSystemFont, "SF Pro Text", system-ui, sans-serif`. Sizes: 11 (meta), 13 (body and UI), 15 (section), 17 (empty-state title). Weights 400/500/600. Prose line-height 1.5. Mono is `ui-monospace, SFMono-Regular, Menlo` at 12, for code and paths only.
- **Spacing**: 4, 8, 12, 16, 24, 32, 48. Within a turn 8, between turns 24, panel padding 16.
- **Radii**: 4 (chips, inline code), 8 (buttons, inputs, cards), 12 (composer, popovers, bubbles).
- **Motion**:
  - 90 ms for hover and fade
  - 150 ms for disclosure
  - 220 ms for the inspector and popovers
  - easing `cubic-bezier(0.2,0,0.38,0.9)`, with exits shorter than entrances
  - Under `prefers-reduced-motion`, everything becomes an opacity change or no animation.
- **Accent use**: Send, the primary option in a card, the selection indicator and the running dot only. Amber is used only for permission and Airlock cards and the waiting dot.
- **Styling**: components use class names from one `zero-bot.css` built on the tokens. They stop using inline `React.CSSProperties` objects, apart from dynamic values such as widths.

## 8. Code structure

All under `apps/desktop/src/renderer/src/zerobot/`, replacing `routes/ZeroBotRoute.tsx` and `ZeroBotChat.tsx`.

| Module | Responsibility |
|---|---|
| `acp.reducer.ts` | Pure `applyAcpUpdate` plus `TranscriptItem` types; no React |
| `useZeroBot.ts` | Subscribes to daemon session events, holds thread/session state, exposes actions (send, cancel, answer permission, answer hold, set config option) |
| `Sidebar.tsx`, `TopBar.tsx`, `Transcript.tsx`, `items/*.tsx`, `PlanStrip.tsx`, `Composer.tsx`, `Inspector.tsx`, `CommandPalette.tsx` | Presentation only; props in, callbacks out |
| `tokens.css`, `zero-bot.css` | Visual system |

Removed:
- the Codex/OpenCode bridge client code in the renderer: `chat.model.ts` Codex parsing, `opencodeTranscript.ts`, `HARNESS_MODELS`, and `codex.*`/`ocp.*` IPC usage
- the corresponding main-process bridges, once the daemon agent layer replaces them

The IPC surface becomes the daemon's session API, defined in the agent-layer spec.

## 9. Error handling

- Daemon unreachable: one banner with Retry. The composer is disabled with that reason.
- Agent process exits mid-turn: the turn ends with an inline red divider "Claude stopped unexpectedly", the last tool calls are marked failed, and Retry is offered.
- Permission request still pending when you press Stop: answered `cancelled` and collapsed as "Cancelled".
- Malformed or unknown updates never throw. They are dropped from the transcript and counted in Advanced.
- No prompt text, tool payloads or credentials go into logs or the Advanced list.

## 10. Testing and verification

- **Reducer**: table-driven unit tests for every row in section 4, including chunk grouping, tool grouping boundaries, permission → resolved, failed updates, unknown types and the 400-item cap.
- **Components**: React Testing Library tests by role and accessible name (e.g. "Send", "Stop", "Allow once"), keyboard flows (↵/Esc on permission cards, ⌘I, ⌘K, ⌘N, Esc to stop) and scroll-follow behaviour. They do not assert inline styles or exact explanatory copy. These replace `zeroBot.test.ts`, `zeroBotRoute.test.tsx` and `ZeroBotChat.test.tsx`.
- **Visual check**: Playwright screenshots of the dev build at 1280×820 and 900×600, in light and dark, for four states: empty, running with tools, waiting on permission, and inspector open. The clutter checklist is reviewed against them.
- **Contrast**: an automated check of token pairs (text on bg/surface/raised, input borders) against WCAG 2.2 AA.
- Full desktop suite, typecheck and lint pass.
- A live end-to-end check with Claude through the daemon belongs to the agent-layer milestone and is reported separately. Fixture-driven UI tests do not count as live acceptance.
