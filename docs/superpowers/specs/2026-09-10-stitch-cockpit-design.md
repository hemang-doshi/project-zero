# Stitch Cockpit Design

**Status:** approved implementation design from the owner's 10 September 2026 goal

## Intent and precedence

Project Zero becomes a regular native macOS application with a compact menu-bar companion. The supplied Stitch screens are the visual source of truth: cream workstation panels within a muted-green dotted environment, orange authority/actions, dense but legible evidence, and left/right instrument rails. The supplied app icon is the application icon source. The native window, keyboard system, accessibility tree, and process lifecycle remain SwiftUI/AppKit responsibilities; the UI must not embed the exported HTML or pretend that a browser mock is the product.

The owner explicitly does not want stock macOS button or selector appearance. Every visible action, tab, filter, rail item, and selector uses a custom themed SwiftUI style. The underlying controls remain semantic `Button`, `TextField`, and focusable views so VoiceOver, Full Keyboard Access, disabled state, and keyboard activation are retained.

`zerod` remains the only authority for durable Project Zero state. A Project Zero-owned Codex app-server session is the only supported way to show live Codex work. The app never reads a desktop-owned Codex task, private Codex database, credentials, or transcript. Starting Codex is manual; sending a prompt is an explicit owner action.

## Asset manifest

| Screen ID | Route | Screenshot | HTML reference |
| --- | --- | --- | --- |
| `a6626f710995451cbba0e99e714d36e2` | Desk / overview | `assets/stitch/project-zero-cockpit-interface/screens/project-zero-posthog-desktop-edition.png` | `assets/stitch/project-zero-cockpit-interface/screens/project-zero-posthog-desktop-edition.html` |
| `a7ba325ab5c348e0a11e6f49db8ee2bd` | Runtime | `assets/stitch/project-zero-cockpit-interface/screens/the-desk-system-cockpit-posthog-edition.png` | `assets/stitch/project-zero-cockpit-interface/screens/the-desk-system-cockpit-posthog-edition.html` |
| `54e4c9d5ca734e65b29d04603259d302` | Network | `assets/stitch/project-zero-cockpit-interface/screens/network-spatial-topology-node-authority.png` | `assets/stitch/project-zero-cockpit-interface/screens/network-spatial-topology-node-authority.html` |
| `d3c4b7010ccb45abb846dd31b5ed7429` | Flight Recorder | `assets/stitch/project-zero-cockpit-interface/screens/flight-recorder-dense-event-evidence-explorer.png` | `assets/stitch/project-zero-cockpit-interface/screens/flight-recorder-dense-event-evidence-explorer.html` |
| `fa7ffe31fd43480eafbcc1f0b1cad4c2` | Airlock | `assets/stitch/project-zero-cockpit-interface/screens/airlock-boundary-egress-approvals.png` | `assets/stitch/project-zero-cockpit-interface/screens/airlock-boundary-egress-approvals.html` |
| `59e453ad8df940a78c8f92c1172107da` | Zero Bot / work surface | `assets/stitch/project-zero-cockpit-interface/screens/zero-bot-project-chat-live-execution-workspace.png` | `assets/stitch/project-zero-cockpit-interface/screens/zero-bot-project-chat-live-execution-workspace.html` |

`assets/stitch/project-zero-cockpit-interface/app-icon/project-zero-app-icon.png` is converted at build time into the `ProjectZero.icns` bundle icon. `manifest.json` remains the provenance index and retains the hosted URLs; no network download occurs during a build.

## Visual and interaction contract

The outer environment is `#8C9E82` with a low-contrast 24-point dot field. The workstation is `#FFFFFF` or `#FAF8F5`, with `#F3ECDF` navigation strips and `#CED8C4` window-frame bands. Ink is `#191C20`, secondary ink is `#5C4038`, borders are `#DED7CA`, authority orange is `#F54E00` with pressed `#A83300`, and healthy/attention/error states use green, amber, and red with accompanying text and SF Symbols.

The app uses a real macOS titlebar and toolbar; inside it, the workspace reproduces the Stitch desktop composition: left environment rail, central elevated workstation, optional right instrument rail, narrow frame header, custom route strip, and dense content cards. The visible navigation order is Desk, Runtime, Network, Flight Recorder, Airlock, and Zero Bot. Unimplemented durable spaces are not simulated; their route gives an honest empty state explaining the missing runtime primitive.

`ZeroButtonStyle`, `ZeroRailItem`, `ZeroTabStrip`, and `ZeroFilterChip` provide the custom theme. They implement hover, pressed, selected, disabled, and keyboard-focus states with color, border, icon, and text rather than relying on native chrome. They keep a 28-point minimum visual control and a 44-point hit target where layout permits. `accessibilityLabel`, `accessibilityValue`, selected traits, and shortcuts are explicit. Reduce Motion replaces bounce/scale effects with a 100–160 ms opacity/border transition.

## Application shell and state

`ZeroMenu` remains the executable name for release compatibility but becomes a normal `WindowGroup` application with `MenuBarExtra`, Settings, and custom commands. The main window opens at 1450×900 points, permits resizing, retains the Dock presence, and does not turn the menu extra into the primary workflow. The menu shows only runtime health, current focus H:MM:SS, delivery state, attention count, Open Zero, and Quit.

`CockpitModel` is the single UI state owner. It receives a typed `CockpitSnapshot` from `zerod`, runs one local event stream while the app is active, maintains explicit optimistic action state, and owns a manually connected `CodexAppServer`. It never fabricates health, node delivery, approval, or model activity. Each page derives its content from that model:

- Desk: active project, focus state/timer, runtime health, attention, node delivery, and active Codex work.
- Runtime: committed Project Zero integrations, policies, automation/firing state, and state summaries.
- Network: real nodes, profiles, last-seen freshness, capabilities, pending invocations, and delivery trace.
- Flight Recorder: bounded durable events/audit/invocations plus the current Codex bridge event timeline; historical state is visibly labelled.
- Airlock: pending Project Zero approvals and live Codex approval requests, each with exact action/target/payload summary and approve/deny controls.
- Zero Bot: real thread tree, message stream, tool cards, terminal output, patches, plan updates, diffs, token usage, interruption, approvals, and raw protocol details for supported-but-not-special-cased notifications.

## Runtime streaming contract

The backend adds a versioned, owner-local cockpit snapshot and SSE stream rather than reusing the two-second menu polling loop.

- `GET /v0.1/cockpit` returns a bounded, display-safe snapshot containing `revision`, runtime release/status, session, projects, integrations, policies, context, nodes, node profiles, pending approvals, firings, invocations, and recent events/audit.
- `GET /v0.1/cockpit/stream` emits `ready`, `runtime.changed`, and `keepalive` SSE records. A record contains only revision, timestamp, and changed domains; the Swift client refetches the authoritative snapshot after a change.
- A `runtime.Updates` broker increments its revision only after a transaction commits. It has bounded subscriber buffers and coalesces domains, so slow UI clients cannot delay the daemon.
- `Execute`, integration observation, node enrollment/advertisement/seen/result, and durable state mutations publish after commit. The stream explicitly communicates reconnect/transport loss; it never marks a node display as rendered without protocol evidence.

The native `UnixEventStream` uses the existing owner-only Unix socket and parses the SSE framing on a dedicated connection. It retries with bounded exponential backoff, emits a visible offline/degraded state rather than silently switching to stale polling, and calls the ordinary snapshot endpoint after reconnect.

## Codex bridge contract

`CodexAppServer` is a Swift actor that starts the configured local `codex app-server --stdio` process only after the owner presses Connect Codex. It sends JSON-RPC `initialize`, validates response IDs, tracks pending requests, reads one JSON message per line, and forwards every server notification as a typed `CodexEvent`. The app first calls `model/list` and `thread/list`; it does not start a model turn automatically.

Starting a thread selects a registered Project Zero project as its working directory. Assist mode uses `gpt-5.6-luna` at medium reasoning with a read-only sandbox. Work mode uses `gpt-5.6-sol` at medium reasoning and defaults to workspace-write plus `on-request` approval. The picker is custom themed, and a request cannot be sent without an explicit project/thread selection. The selected policy, model, reasoning effort, sandbox, and project path are visible before sending.

The bridge special-cases `thread/*`, `turn/*`, `item/*`, approval, output-delta, diff, plan, error, token-usage, model, and MCP status notifications for rich UI cards. It also stores every valid but unknown notification as a redacted raw protocol event and exposes it in the Flight Recorder/Zero Bot inspector. This keeps the UI forward-compatible with the full app-server surface without pretending unsupported actions succeeded. Codex approval requests resolve only through the app-server response method; Project Zero approvals resolve only through `zerod` commands.

## Safety and error behaviour

No Codex event or runtime snapshot is written to a general log by the UI. The visible timeline is bounded in memory and uses the daemon's durable evidence for Project Zero history. JSON-RPC protocol errors, process exit, stream parse errors, and response timeouts appear as concrete cards with reconnect/retry controls. Reconnection never resubmits an ambiguous coding turn or an approval; it reloads thread state first.

The Desk's delivery badges retain the existing truth layers: committed locally, awaiting delivery, delivered, rendered, queued, stale/uncertain, and offline. Current firmware does not prove rendered receipts for all focus actions, so the UI never displays `Rendered` unless an actual matching receipt exists.

## Verification

Tests prove the event broker only emits post-commit changes, the cockpit snapshot is bounded, SSE framing survives partial input, and an owner socket rejects non-owner access. Swift tests prove custom theme state mapping, H:MM:SS formatting, SSE parsing/reconnect state, JSON-RPC request/response correlation, Codex event reduction, and no turn starts during bridge connection. Build verification proves the app icon is present in `Zero.app`, the regular app is not `LSUIElement`, the release generator is current, and the native package/test suite compiles. Visual acceptance uses the actual app window against the six supplied screenshots at wide and compact widths; it must use truthful empty/offline data when a backing primitive is unavailable.
