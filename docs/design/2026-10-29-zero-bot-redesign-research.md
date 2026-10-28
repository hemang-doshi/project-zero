# Zero Bot redesign research — 2026-10-29

Input to the Zero Bot reskin brainstorm. Three parallel research passes: HCI/visual principles, coding-harness UX survey (incl. the ACP spec), and a read-only audit of the current Electron Zero Bot code. The user likes current functionality; the problem is the skin (cluttered, unpolished). The backend is moving to a daemon-owned, ACP-only agent layer, so the UI should be built around ACP primitives.

## 1. Governing principles (ranked)

1. **Content beats chrome.** Transcript ≥ 60% of width at default size; sidebar + toolbar + inspector never outweigh it (Nielsen #8; Linear redesign).
2. **Whitespace before borders, borders before boxes.** Containers only for real objects: composer, a permission/Airlock card, a collapsed tool group (NN/g common region).
3. **One accent; colour only for state.** Accent = primary action + selection. Red/amber/green mean error/waiting/success only. No provider brand colours.
4. **Progressive disclosure, max two levels.** Tool calls collapse to one line; raw JSON, IDs, protocol events live in the inspector (NN/g).
5. **Overview → zoom/filter → details on demand.** Sidebar = overview, ⌘K/search = filter, inspector = details, hidden by default (Shneiderman).
6. **One specific status line per thread** plus one sidebar dot. "Editing runtime.go · 3 tools · 0:42", not spinners everywhere (Nielsen #1; Apple GenAI HIG).
7. **Always interruptible.** Stop in a fixed place + Esc; Retry/Edit on hover of finished turns (Nielsen #3; Microsoft HAI G17).
8. **Approvals are structured decisions,** inline where the agent paused: what, why, consequence, then the agent's own options (allow once / always / reject). The only amber thing on screen (HAI G11/G16; PAIR).
9. **Don't fake certainty.** Label agent/model quietly per turn; mark failures inline; no invented confidence.
10. **Recognition over recall; keyboard-first.** ⌘K palette for threads, models, projects, commands, with shortcuts shown.
11. **Fewer simultaneous choices** (Hick). Composer = one agent/model/mode control + Send.
12. **Frequent targets big and near attention** (Fitts; WCAG 2.5.8 ≥ 24 px).
13. **macOS-native feel:** sidebar vibrancy, hidden-inset titlebar, real app menu, ≤ 2 sidebar levels, borderless symbols (Apple HIG).
14. **Restrained type:** one family (SF via `-apple-system`), 13 pt base, three weights; mono only for code/paths.
15. **No redundant labels;** remember last model per project (NN/g cognitive load; HAI G12).
16. **Information scent:** "Approve file write", not "AIRLOCK"; threads named by task.
17. **Motion brief and optional:** 70–240 ms, exits shorter than entrances, honour reduced motion.
18. **Light/dark parity at WCAG 2.2 AA** (text 4.5:1, input borders 3:1, visible focus).

Clutter checklist (run on any screenshot): squint test; ≤ 1 non-state accent; ≤ 2 container nesting levels; ≤ ~8 borders in main pane; chrome area < transcript area; no always-visible rarely-used controls; ≤ 3 badges; ≤ 3 radii; spacing only on 4/8 scale; ≤ 5 sizes / 3 weights; no label repeating its control; each status shown once; one icon set; no raw internals inline; AA contrast.

Baseline visual system: spacing 4/8/12/16/24/32/48 (8 within a turn, 24 between turns, 16 panel padding); type 11 meta / 13 body / 15 section / 17 thread title / 22 empty state, weights 400/500/600, prose line-height ~1.5, mono 12; radii 4/8/12; colour roles bg, surface, raised, text-primary, text-secondary, divider, accent, danger, warning, success, info (light + dark each); motion 70–110 ms micro, 150 ms disclosure, 240 ms panels, easing `cubic-bezier(0.2,0,0.38,0.9)`.

Key sources: NN/g heuristics, progressive disclosure, common region, cognitive load, information scent, animation duration; Amershi et al. CHI 2019 (Guidelines for Human-AI Interaction); Google PAIR; Apple HIG (sidebars, toolbars, typography, motion, generative AI); WCAG 2.2; Atlassian spacing; IBM Carbon motion; Linear UI redesign; Electron BrowserWindow docs.

## 2. Coding-harness features and how they are displayed

Converged layout across Claude desktop, Codex app, Zed, Cursor 3, Conductor: **sessions sidebar grouped by project · transcript · contextual right pane (diff/plan/terminal/tasks)**. Converged patterns: one-line tool rows by kind/status that expand; runs of read/search grouped ("Read 7 files"); inline diff card (+12 −1) linking to a full review pane; review comments sent back as one batch; composer footer holds mode/model/effort + context meter; Stop always reachable, Esc; sticky/docked todo-plan; OS notification on completion. Contested: inline vs modal approvals, inline vs side-pane diffs, queue vs steer when typing mid-run, context-meter placement, how much thinking to show.

ACP primitives the UI must render: `agent_message_chunk`, `agent_thought_chunk`, `tool_call`/`tool_call_update` (kind, status, diff, terminal, locations), `plan`, `available_commands_update`, `configOptions` (mode, model, thought level), `usage_update` (used/size/cost), `session_info_update`, `session/request_permission`, `session/cancel`, `session/list|load|resume`, compaction and notices (capability-gated). Not in ACP (client-built): checkpoints/rewind, aggregated review, per-hunk accept, follow-up queue, worktrees, sub-agent view.

Anti-patterns to avoid: auto-scroll that yanks a reader (use "jump to latest" + virtualization); approval fatigue from identical-looking prompts; tool-call spam; spinner without current step; hidden cost/context; rewind that silently skips shell changes; showing controls the current agent does not support (gate on capabilities); modals that cover the transcript needed for the decision.

Tiering for a personal harness:
- **Must:** streaming + collapsible thoughts with sane scroll; grouped tool rows; inline diff and live terminal cards; inline keyboard-answerable permission cards; Stop; sticky plan; composer with @file, slash palette, image paste, grouped config selectors; context meter + cost; sidebar by project with titles and resume; one status line.
- **Should:** follow-up queue; Changes pane with batch comments; git-snapshot checkpoints labelled honestly; compaction/notices; elicitation forms; click-to-open locations; completion notifications + waiting badges; always-allow rules viewer.
- **Later:** worktree per session, parallel/tiled sessions, background tasks/sub-agents pane, commit/PR/CI, voice, predictions, cross-session search, fork/edit earlier turns.

## 3. Audit of current Zero Bot (apps/desktop, 2026-10-29)

- Default window 560×480 forces compact mode (inspector auto-collapses < 820 px, compact < 620 px): the designed three-pane layout is never seen by default.
- Styling is ~120 inline style objects; no spacing/radius/type/shadow tokens. In Zero Bot alone: 9 font sizes (8.5–13), 3 weights with 700 used heavily, 5 letter-spacings, 7 radii, 16 paddings, 7 gaps, 5 border styles. Markdown has no styles (browser defaults).
- ~14 always-on uppercase section labels; connection state shown 4 ways; provider/model shown 5 ways; dropped-item count twice.
- Long explanatory copy always on screen (send-blocked/Airlock notice, four inspector "unavailable/pending" paragraphs, mono protocol lines in empty states, verbose notices).
- Permanently disabled Voice button; Send disabled in most states; a spurious model-not-advertised warning before discovery (`HARNESS_MODELS` empty, default `gpt-5.6-luna`).
- Three nested bordered rounded boxes in the composer; dashed tool cards with inner tinted boxes; each reasoning item its own bordered row; no grouping of consecutive tools.
- Raw internals inline: JSON-RPC method table, "PROTOCOL ITEM · type", absolute paths on every project/folder.
- Inconsistent rows (Codex vs OpenCode thread rows), bare native buttons for permission/Airlock actions, `--z-marker-yellow` used as text colour (fails contrast in light mode).
- Transcript model: `ChatItem` = message | thinking | exec | tool | notice; live updates only handle Codex methods keyed by `threadId`. No ACP `session/update` reducer; no plan or diff item kinds; `fileChange` keeps paths only.
- Structure: `ZeroBotRoute.tsx` is 1,604 lines (state, IPC, Airlock, permissions and all JSX). Pure helpers (`chat.model.ts`, `zeroBot.presentation.ts`) are separable and well tested; `zeroBot.test.ts`, `zeroBotRoute.test.tsx`, `ZeroBotChat.test.tsx` pin copy, labels, inline styles and DOM order and will need rewriting with a reskin.
