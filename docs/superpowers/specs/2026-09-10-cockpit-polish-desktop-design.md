# Project Zero Cockpit Polish + Desktop — Design (v1, approved approach A)

Date: 2026-09-10. Owner-approved approach: **A. Polish-then-system, incremental**.
Precedence: AGENTS.md + snapshot/handoff over skill defaults; no auto-commit, no daemon/hardware change in this slice.

## 0. Source of truth

- Stitch HTML/CSS exports under `assets/stitch/project-zero-cockpit-interface/screens/*.html` are exact for fonts/colors/treatment. PNGs are visual cross-check only.
- Measured tokens (Desk + Zero Bot exports): body `Inter 400..900`, code `JetBrains Mono 400..700`, icons `Material Symbols Outlined`; `brand-orange #f54e00` (hover `#e04700` / `#e04c13`), `primary #a83300`, `card-cream #faf8f5`, `canvas-tan #e9e3d7`, `window-canvas #dbe3d3`, `desktop-grass #8c9e82`, `nav-cream #f3ecdf`, `nav-border #ded7ca`.
- Current Swift: `apps/macos/Sources/ZeroCockpit/{Theme,DeskView,RuntimeView,NetworkView,FlightRecorderView,AirlockView,ZeroBotView,CockpitShell,ResizablePane,PopoutWindows}.swift`, `ZeroKit/{CockpitSnapshot,UnixEventStream,CodexAppServer,CodexEventStore,OpenCodeEventStore,OpenCodeACP,ProviderBridge}.swift`.

## 1. Architecture

One shared theme + shell, per-app migration in polish order:
`ZeroTheme` (exact Stitch tokens, larger base sizes) → `SingleSlate + PanelHost` (one selectable side-panel slot + native pop-out) → per-route de-boxing → Zero Bot harness split → in-window desktop canvas → local telemetry → SceneKit network → Flight filter.
No `zerod`/protocol/schema change in this slice. No WebKit/Three.js/WebGPU dependency. No second production daemon. Dev data stays isolated.

## 2. Components

1. **Theme fidelity (`Theme.swift`):** add exact Inter/JetBrains Mono stacks (fallback `-apple-system`), `brandOrange`, `primaryAuthority`, cream/canvas/nav tokens; bump Desk base sizes (body 13→15, header 20→24, mono 11→12.5); orange reserved for authority/emphasis only; orange header block connects to slate below via 2px top-border continuity (no gap, matching Stitch connected-border).
2. **Slate + PanelHost (`CockpitShell.swift`, `ResizablePane.swift`, new `PanelHost.swift`):** each route renders one slate; boxes allowed only for emphasis (approvals, intercepts, active run). Right-side broken boxes collapse into one `PanelHost` with picker (e.g. Runtime: Session/Delivery/Health; Network: Node detail/Authority; Flight: Evidence; Airlog: Rule detail). Extra view opens via existing `PopoutWindows.swift`, not stacked inline.
3. **Runtime telemetry (local-only Swift, new `MachineTelemetry.swift`):** 1 s cadence, in-memory only; CPU + memory via `host_statistics64`, SSD R/W via IOKit disk counters (bytes/s deltas), GPU utilization via Metal/GPU counters with graceful `unavailable` fallback. Four symmetric tiles: CPU / RAM pressure / SSD read+write / GPU. Never persisted, never sent to daemon, paused when window hidden.
4. **Network (`NetworkView.swift`, new `TopologyScene.swift`):** native SceneKit 2.5D: central Zero node + MacBook + mini-display + phone nodes; live edges for enrolled nodes; Upcoming nodes dimmed behind `GATED — UPCOMING` bar, non-interactive. No WebKit process, no network fetch for models (SF Symbols / drawn nodes).
5. **Flight Recorder (`FlightRecorderView.swift`, `CockpitModel.swift`):** default filter hides `display.*`, clock-tick, `SSE keepalive/ready` noise; keeps approvals/focus/session/node/policy/model/evidence; `Show all` toggle restores full stream. Keeps existing list virtualization from `dd84bd3`; tab switch must not re-subscribe the SSE stream.
6. **Airlog/Airlock (`AirlockView.swift`, `InspectorView.swift`):** same slate+panel pass; alignment audit for text/icon baselines under Dynamic Type; stats (not telemetry) row.
7. **Zero Bot (`ZeroBotView.swift`, `CodexEventStore`, `OpenCodeEventStore`, `ProviderBridge`):** left sidebar full-height: harness sections `Codex` / `OpenCode` first, then projects/chats under each; filter field. Main: conversational bubbles, inline tool/MCP/terminal/diff rendering from both event stores. Composer: 1-line expanding to 2, send + voice buttons, inline harness-scoped model selector (Codex harness lists GPT-5.6 Luna/Sol/Terra + Astra advertised models; OpenCode harness lists Muse 1.3 Spark + OpenCode models). Strict lock: GPT→Codex only, Muse Spark→OpenCode only; mismatch shows warning and creates mirrored chat under `~/Library/Application Support/ProjectZero/zero-meta/{codex,opencode}/` (default; owner Codex screenshots / alternate meta path, if supplied later, override via plan config). Sidebar spans full height; reactive layout must not break baselines. Never touches desktop-owned Codex DB.
8. **In-window desktop (`CockpitApp.swift`, `CockpitShell.swift`, new `DesktopCanvas.swift`):** wallpaper canvas inside `project-zero-cockpit` WindowGroup (owner-supplied wallpaper asset; default grass `#8c9e82` dot-grid fallback); app cards draggable/resizable/fullscreen within canvas; native pop-out/fullscreen via existing window IDs; Desk/Runtime/Network/Flight/Airlog/Zero Bot/Skill Lab as apps. No custom window manager process.

## 3. Data flow

- Theme: static tokens, no runtime fetch.
- PanelHost: pure SwiftUI selection state per route, persisted per-window only.
- Telemetry: `Timer(1s) → host_statistics/IOKit/Metal → @Published tiles → views`; errors surface as `Unavailable` tile, never throw.
- Network: existing `CockpitSnapshot` nodes → SceneKit nodes; Upcoming = static gated config.
- Flight: `UnixEventStream` → `CockpitModel` filter (`isNoise` predicate) → virtualized list; toggle flips predicate.
- Zero Bot: `CodexAppServer` (stdio, manual Connect) + `OpenCodeACP` → respective event stores → unified thread view with harness badge; composer routes by active harness + selected model; mismatch path creates mirror file + warning row.
- Desktop: local layout state only; no daemon writes.

## 4. Error handling

- Missing wallpaper asset → fallback grass/dot-grid, no crash.
- Telemetry counter failure → `—` tile + log, retry next tick; GPU unsupported → `Unavailable` chip.
- SceneKit unavailable → 2D canvas fallback list.
- SSE resubscribe on tab switch is a bug; filter toggle must not restart stream.
- Zero Bot mismatch/model-list failure → inline warning, composer stays enabled for the correct harness; never auto-switch harness, never read desktop Codex private DB.
- Dynamic Type sizes: icon+text baselines locked via fixed line-height + centered SF Symbols; reactive resize keeps alignment.

## 5. Testing

- Swift: theme token test (hex values, font stacks), `PanelHost` selection/pop-out test, telemetry sampler test (mock counters, 1 s cadence, unavailable paths), Flight noise-filter test (render/clock/keepalive hidden, approvals kept, toggle restores), Zero Bot harness-lock test (GPT in OpenCode warns+mirrors, Spark in Codex warns+mirrors, model lists harness-scoped), shell perf test (tab switch without SSE resubscribe).
- Manual: 12-capture visual session still required (6 routes × wide/compact) comparing orange connected-border, slate, panel, chat bubbles, topology, tiles.
- Gates: `swift test --package-path apps/macos`, `release-gen.py --check`, `git diff --check`; no install/launch/daemon/hardware/model-turn side effects.

## 6. Order (polish-then-system)

1. Theme + Desk fidelity + slate/panel abstraction. 2. Runtime/Airlog/Network/Flight de-box + Flight filter. 3. SceneKit topology. 4. Local telemetry tiles. 5. Zero Bot split (largest). 6. Desktop canvas + wallpaper. Each step independently reviewable; shared Theme/Shell changes land first to avoid conflicts.

## 7. Non-goals

No daemon endpoint, no protocol/schema change, no WebGPU/Three.js, no wallpaper discovery outside registered repos, no desktop Codex session scraping, no auto model calls, no second production daemon, no firmware/flash.
