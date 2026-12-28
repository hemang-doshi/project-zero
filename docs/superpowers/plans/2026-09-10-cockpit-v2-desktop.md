# Cockpit v2 Desktop Program Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:subagent-driven-development` (recommended) or `superpowers:executing-plans` to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the Project Zero cockpit feel like a real desktop (fast route switching, resizable/collapsible/pop-out surfaces, honest native window chrome), rebuild Zero Bot on the PostHog design system with a Codex-app-familiar layout, add OpenCode as a second provider behind one selector plus a shared Skill Lab route, and harden the ESP32 link against flapping.

**Architecture:** Keep `zerod` the sole state authority and the owner Unix socket the only UI transport. All Swift work stays in `ZeroCockpit` presentation + `ZeroKit` clients; pages stay model-driven with zero invented facts. OpenCode joins via its stdio JSON-RPC ACP server behind a provider-neutral bridge protocol; Codex and OpenCode thread registries stay namespaced per provider while a Zero-owned skills directory is shared. Firmware changes are confined to link telemetry + reconnect parameters; no display/render changes.

**Tech Stack:** Swift 5.9 / SwiftUI / AppKit (standard `WindowGroup`, `openWindow`, `WindowGroup(id:for:)`), Go 1.25 runtime, ESP-IDF 5.5.2 desk firmware, Codex app-server stdio JSON-RPC (existing), OpenCode `acp` stdio JSON-RPC (ACP v1, to be probed), `sips`/`iconutil` icon pipeline (untouched).

**Spec:** `docs/superpowers/specs/2026-09-10-stitch-cockpit-design.md` plus `docs/superpowers/specs/2026-09-10-stitch-screen-anatomy.md` (PostHog tokens, route anatomy, acceptance checklists), plus external references: Codex app features/settings/chat docs (`https://developers.openai.com/codex/app/features`, `https://developers.openai.com/codex/app/settings`, `https://openai.com/academy/working-with-codex`) and ACP (`https://agentclientprotocol.com`, `opencode acp`).

## Global Constraints

- Keep `zerod` the sole durable-state authority and use only the owner Unix socket for its UI API.
- Use custom themed controls built on semantic SwiftUI controls; do not use stock macOS button, picker, segmented-control, or tab styling as visible UI.
- Do not observe desktop-owned Codex tasks, inspect private Codex data, or start a Codex turn automatically. Studying the Codex app's visible layout is UI research, not data access — never read its database, transcripts, or credentials.
- Preserve the current dirty/untracked work and do not deploy, flash hardware, change production data, or start a second daemon — except the explicitly approved install/verify steps inside Task 8.
- Never claim rendered desk-display state without a matching protocol receipt; never present fixture values as live facts.
- Native window behavior is preserved: real traffic lights, close/miniaturize/zoom, fullscreen, Spaces. No borderless-window hacks.
- No provider credential, token, skill secret, or approval payload is ever logged by the UI. Unknown protocol events stay bounded/redacted.
- Screenshots cannot be captured in the agent shell — every visual gate requires owner captures (wide ~1450×900 + compact per route) before it counts.

## Parallel orchestration and integration gates

```text
Task 0 (spikes: perf baseline, opencode probe, Codex captures, link baseline)
  ├─ Task 1 (route-switch perf) ──────────────┐
  ├─ Task 2 (resizable/collapsible/pop-out) ───┤
  ├─ Task 3 (chrome truth: lights/dots/rails) ─┤
  │                                            ├─ Task 7 (7-route visual review)
  ├─ Task 4 (ZeroBot Codex-familiar redesign) ─┤
  ├─ Task 5 (provider bridge + OpenCode ACP) ──┤
  ├─ Task 6 (Skill Lab route + shared skills) ─┤
  └─ Task 7b-link (ESP32 telemetry + fix) ─────┘
                              Task 8 (verification + install + handoff)
```

- Task 0 runs first and alone; its numbers choose the budgets every later task asserts.
- Tasks 1–3 own disjoint shell files; Tasks 4–6 own disjoint ZeroBot/provider/skill files and treat `CockpitModel` as a read-only contract except through Task 5's reviewed bridge API. The link lane owns only firmware + `core/api/nodes.go` adjacency.
- Task 7 (visual) runs only after Tasks 1–6 reviews are clean. Task 8 (install) needs explicit owner approval at its boundary like last time.

---

### Task 0: Measurement spikes and interface probes (no product changes except tests)

**Files:**
- Create: `apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift`
- Create: `apps/macos/Tests/ZeroKitTests/ProviderProbeTests.swift` (offline fixtures only)
- Modify: none in production code.

**Interfaces:**
- Produces the numbers every later task asserts: route-switch projection build times, `opencode acp` availability/shape, link flap baseline.
- Consumes: existing `NetworkFacts`, `FlightProjection`, `DeskRuntimeFacts` initializers; local `opencode` binary if present; production daemon read-only socket.

- [ ] **Step 1: Write projection micro-benchmarks that fail on missing API.**

The established test pattern is `try CockpitSnapshot.decode(Data(json.utf8))` (see `NetworkFlightViewTests.swift:7`). Build the large fixture the same way — generate records in a loop, decode once:

```swift
func largeSnapshotJSON(nodes: Int, invocations: Int) -> String {
    let nodeRows = (0..<nodes).map { i in
        #"{"id":"node-\#(i)","status":"ONLINE","profile":"desk","capabilities":["display.render"]}"#
    }.joined(separator: ",")
    return #"{"revision":99,"nodes":[\#(nodeRows)],"invocations":[],"approvals":[],"firings":[]}"#
}

func testNetworkFactsBuildScales() throws {
    let snapshot = try CockpitSnapshot.decode(Data(largeSnapshotJSON(nodes: 200, invocations: 0).utf8))
    measure { _ = NetworkFacts(snapshot: snapshot, connection: .live) }
}
```

(Write one `measure{}` per heavy projection using its exact production initializer: `NetworkFacts(snapshot:connection:)`, `FlightProjection(snapshot:runtimeConnection:codexStore:codexConnection:)`, `DeskRuntimeFacts(model:)` via a preview model, `ZeroBotProjection(model:)` via a preview model.)

- [ ] **Step 2: Run and record the baseline numbers.**

Run: `swift test --package-path apps/macos --filter ShellPerfTests`
Expected: all compile and run; record each average ms in the SDD ledger. These numbers (not guesses) set Task 1's budgets: each projection must build in under half its baseline or under 50 ms, whichever is larger.

- [ ] **Step 3: Probe `opencode acp` on this Mac (bounded, read-only).**

Run: `which opencode && opencode --version`
Expected: either a version string (record exact version in ledger) or absent. If present, run a bounded handshake exactly like the Codex probe: spawn `opencode acp`, send ACP `initialize`, read the capability response, send no prompt, terminate within 15 s. Record: protocol version, advertised capabilities (sessions/models/modes/permissions/cancel), exact `newSession`/`prompt` shapes. If absent, STOP this thread and report `OPENCODE_ABSENT` — Task 5 then starts with "direct the owner to install opencode" and stays unimplemented until the binary exists. Do not install anything silently.

- [ ] **Step 4: Record the link flap baseline (read-only).**

Run: `zero nodes list` three times, 60 s apart; save `daemon.log` lines matching `desk-display-01` for the same window.
Expected: a ledger table of ONLINE/OFFLINE transitions, `last_seen` deltas, and reset/deadline counts per minute. This is Task 7b's before-picture. Do not change firmware, daemon, or router state.

- [ ] **Step 5: Request the owner capture set for Codex-app familiarity.**

Post (do not proceed past this post without the artifacts): the owner captures their Codex desktop app showing (a) sidebar with projects/threads, (b) a thread with transcript + composer + model picker, (c) any open right-side panel, at one wide size. These — plus the three official doc URLs in the Spec line — are Task 4's visual truth. Agent-shell captures are impossible here; static code study is not a substitute.

- [ ] **Step 6: Commit.**

Run: `git add apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift apps/macos/Tests/ZeroKitTests/ProviderProbeTests.swift && git commit -m "test: baseline cockpit perf and provider probes"`
Expected: commit contains only the two test files.

### Task 1: Route-switch performance (budgets from Task 0)

**Files:**
- Modify: projection sites in `apps/macos/Sources/ZeroCockpit/NetworkView.swift`, `FlightRecorderView.swift`, `DeskView.swift` (facts/projection construction only, no visual changes)
- Modify: `apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift` (assert budgets)
- Create if needed: `apps/macos/Sources/ZeroCockpit/ProjectionCache.swift` (revision-keyed memoization)

**Interfaces:**
- Consumes: `CockpitSnapshot` + budgets from Task 0 ledger lines.
- Produces: same view output for same snapshot input, built within budget; cache keyed on `(snapshot.revision, connection)` so a route switch with unchanged state does zero rebuild work.

- [ ] **Step 1: Extend the benchmarks with budget assertions.**

```swift
func testNetworkFactsWithinBudget() throws {
    let snapshot = try CockpitSnapshot.decode(Data(largeSnapshotJSON(nodes: 200, invocations: 0).utf8))
    let start = CFAbsoluteTimeGetCurrent()
    _ = NetworkFacts(snapshot: snapshot, connection: .live)
    XCTAssertLessThan(CFAbsoluteTimeGetCurrent() - start, 0.05)
}
```

(One per projection, using the larger of 50 ms or half the Task 0 baseline.)

- [ ] **Step 2: Run and confirm they fail.**

Run: `swift test --package-path apps/macos --filter ShellPerfTests`
Expected: budget assertions fail (that is the RED proving the switch cost the owner feels).

- [ ] **Step 3: Implement revision-keyed memoization plus list virtualization audit.**

Add `ProjectionCache` holding the last `(revision, connection, facts)` triple per route; views reuse cached facts when the key matches instead of rebuilding. Audit every `ForEach` over unbounded records in the three slow routes and convert rows above the fold to `LazyVStack`/`List` (no visual change; same order, same content). No snapshot refetch on route switch (switching routes must not touch the network — verify by reading `CockpitModel.selection` consumers, which must contain no `refresh()` call on route change).

- [ ] **Step 4: Run focused, neighbour, and full suites plus release build.**

Run: `swift test --package-path apps/macos --filter 'ShellPerfTests|NetworkFlightViewTests|DeskRuntimeViewTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: budgets pass, 0 failures, build clean.

- [ ] **Step 5: Commit only owned files.**

Run: `git add apps/macos/Sources/ZeroCockpit/NetworkView.swift apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift apps/macos/Sources/ZeroCockpit/DeskView.swift apps/macos/Sources/ZeroCockpit/ProjectionCache.swift apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift && git commit -m "perf: memoize route projections and virtualize long lists"`
Expected: `git show --stat HEAD` lists exactly those files.

### Task 2: Resizable, collapsible, pop-out, reorderable desktop

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/ResizablePane.swift`
- Create: `apps/macos/Sources/ZeroCockpit/PopoutWindows.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift` (register pop-out scenes only)
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift`, `FlightRecorderView.swift`, `AirlockView.swift` (adopt resizable columns + pop-out buttons; no other behavior change)
- Create: `apps/macos/Tests/ZeroCockpitTests/ShellLayoutTests.swift`

**Interfaces:**
- Consumes: existing page views and `CockpitSelection` (pop-outs share the same model + selection; a pop-out inspector shows the same `inspectionID` as its parent).
- Produces: `ResizablePane` (drag-handle column widths persisted in `UserDefaults` per route), pop-out scenes for the three inspectors (Flight Recorder inspector, Airlock inspector, Zero Bot run inspector) via `WindowGroup(id:for:)`, collapsible environment rails, persistent rail order.

- [ ] **Step 1: Write layout predicate tests first.**

```swift
func testResizablePanePersistsWidth() throws {
    var pane = ResizablePaneState(key: "test", defaultWidth: 330)
    pane.width = 410
    XCTAssertEqual(ResizablePaneState(key: "test", defaultWidth: 330).width, 410)
}

func testPopoutShowsSharedSelection() throws {
    let model = CockpitModel.preview()
    model.selection.inspectionID = "evt-1"
    let popout = InspectorPopout(model: model)
    XCTAssertTrue(popout.model === model)
    XCTAssertEqual(popout.model.selection.inspectionID, "evt-1")
}
```

(Cover: width persistence round-trip, min/max clamps, rail collapse flag persistence, rail reorder persistence, pop-out shares model identity — not a copy.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter ShellLayoutTests`
Expected: `ResizablePaneState` / `InspectorPopout` unresolved.

- [ ] **Step 3: Implement `ResizablePane` + pop-out scenes + rail behavior.**

`ResizablePane` is a semantic SwiftUI container: content + a 6 pt drag handle with hover cursor, keyboard-adjustable width (⌥←/→), `accessibilityValue` announcing the width, min/max clamps per route (inspector 280–560, explorer 200–400). Widths persist in `UserDefaults` under `zero.pane.<route>.<pane>` and restore on launch. Pop-outs are real windows (`WindowGroup("Evidence Inspector", id: "inspector", for: String.self)` + `openWindow(id:value:)`), showing the same inspector view bound to the shared model — closing a pop-out never clears selection. Rails collapse below their existing breakpoint and via an explicit toggle; rail order persists under `zero.rails.order`. No borderless windows, no private API.

- [ ] **Step 4: Adopt in the three inspector routes without changing their content.**

Replace fixed `.frame(width: 390/410/330)` inspector/explorer columns with `ResizablePane`; add one themed "Pop out" button per inspector (semantic `Button`, `square.on.square` symbol, keyboard shortcut noted in `help`). Route content, cards, and actions are untouched — verify with `git diff --stat` that only frame/button lines plus the two new files change.

- [ ] **Step 5: Run tests + build, then commit owned files only.**

Run: `swift test --package-path apps/macos --filter 'ShellLayoutTests|CockpitModelTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: all pass. Commit message: `feat: resizable panes, pop-out inspectors, persistent rails`.

### Task 3: Honest native chrome (lights kept, dots and rail borders removed)

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift` (frame band: delete decorative traffic dots)
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroControls.swift` (`ZeroRailItem`: transparent tile, no white fill/border)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift` only if a `hiddenTitleBar`/`toolbar` modifier is suppressing the real titlebar (verify by reading first; if none exists, this file is untouched)
- Modify: `apps/macos/Tests/ZeroCockpitTests/ThemeStateTests.swift` (rail tile presentation assertions)

**Interfaces:**
- Consumes: `ZeroTheme` tokens (unchanged).
- Produces: rail tiles that read as glyphs on the green desktop; a frame band with no fake window controls; a window whose real close/miniaturize/zoom + fullscreen keep working.

- [ ] **Step 1: Write rail-tint and chrome tests.**

```swift
func testRailTileHasNoWhiteFill() throws {
    let presentation = ZeroRailPresentation(selected: false)
    XCTAssertEqual(presentation.background, .clear)
}

func testSelectedRailKeepsOrangeContinuity() throws {
    XCTAssertEqual(ZeroRailPresentation(selected: true).accent, ZeroTheme.authorityOrange)
}
```

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter ThemeStateTests`
Expected: fail on missing `ZeroRailPresentation` (or on white-fill assertions if the API already exists — either RED is acceptable if it names the defect).

- [ ] **Step 3: Implement the chrome fix.**

Delete the decorative red/amber/green dot row from the Stitch frame band (they duplicate real window controls and confuse window ownership). Make unselected rail tiles transparent (no white fill, no light border) with ink glyphs; keep the orange selected treatment with its reviewed contrast pair. Confirm the real titlebar is present (no `hiddenTitleBar`, no `toolbar(.hidden)`); if window buttons are missing for another reason, fix that exact modifier and nothing else.

- [ ] **Step 4: Verify tests, build, and real window behavior checklist.**

Run: `swift test --package-path apps/macos --filter 'ThemeStateTests|ShellLayoutTests' && swift build --package-path apps/macos -c release`
Expected: pass. Then (owner, at the running app): close, miniaturize, zoom, and fullscreen each work and restore. Record results in the task report — agent-shell verification of pixels is impossible, so this checklist is owner-executed.

- [ ] **Step 5: Commit owned files only.**

Commit message: `fix: honest window chrome and borderless rail tiles`.

### Task 4: Zero Bot redesign — PostHog system, Codex-familiar layout

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift` (layout recomposition; projection logic stays unless the mapping requires it)
- Modify: `apps/macos/Tests/ZeroCockpitTests/ZeroBotViewTests.swift` + new `ZeroBotLayoutTests.swift` (layout-mapping assertions)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift` only for the composer-adjacent status strip if needed (prefer ZeroBot-local changes; shell changes need review justification)

**Interfaces:**
- Consumes: reviewed `ZeroBotProjection`, `CockpitModel` actions, Task 5's `ProviderPicker` + `ProviderSelection` (the plan runs Task 5 before Task 4's final review; until then the composer shows the existing Assist/Work selector).
- Produces: the Codex-mapping layout below, fully themed on PostHog tokens from the anatomy spec (`desktop-grass #8C9E82`, workstation `#FFFFFF`/`#FAF8F5`, cream `#F3ECDF`, ink `#191C20`, authority `#F54E00`/pressed `#A83300`, status green/amber/red + text, never color alone).

Codex-app → ZeroBot mapping (from the official docs in the Spec line + owner captures from Task 0):
- Left sidebar: provider threads grouped under provider projects (strong project/thread visual hierarchy — distinct project rows, never the confusion Codex's own issues report), search field, New session, per-row workspace path (basename + full-path tooltip — the orientation Codex users asked for), collapsible sections.
- Center: virtualized transcript (operator/agent/reasoning/plan/tool/diff/error cards as today), bottom composer with the Task 5 `ProviderPicker` (provider+model dropdown), Assist/Work selector, attach (only if a provider supports it — disabled with reason otherwise), Send/Stop + Steer (send-while-running steers the turn where the provider supports it; Codex: interrupt + new turn is NOT steer — label honestly per provider capability).
- Right dock: tabbed inspector (Run / Diff / Telemetry / Raw protocol) mirroring Codex's Browser/Chat/Terminal/Review panel grammar, resizable + pop-out via Task 2 components.
- Status strip: provider connection, project path, model, usage glance, sync state — text + icon, never color alone.
- Command palette (`⌘K`): fuzzy switch across threads/projects/routes plus model change — implement as a filtered list over existing selection state (no new authority).

- [ ] **Step 1: Write layout-mapping tests.**

```swift
func testSidebarShowsWorkspacePath() throws {
    let row = ThreadRowPresentation(threadID: "t", project: boundProject)
    XCTAssertTrue(row.subtitle.contains(boundProject.name))
    XCTAssertEqual(row.accessibilityPath, boundProject.path)
}

func testSteerLabelMatchesProviderCapability() throws {
    XCTAssertEqual(ZeroBotComposer.steerLabel(for: .codex), "Stop & redirect")
    XCTAssertEqual(ZeroBotComposer.steerLabel(for: .opencode), "Steer")
}
```

(Only assert labels/behavior the provider evidence supports — Codex app-server has interrupt-then-new-turn, not mid-turn steer; ACP has `cancel`. The test names the honest difference.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter ZeroBotLayoutTests`
Expected: missing presentations.

- [ ] **Step 3: Recompose ZeroBotView to the mapping.**

Rebuild the route chrome (sidebar/transcript/composer/dock/status/palette) reusing every existing projection and action predicate (`approvalAvailability`, `canSend`, retained-only labels, metadata disclosure — all reviewed behavior stays byte-identical in logic). New code is layout + labels only. Composer embeds the Task 5 selector. No new JSON-RPC surface, no auto-connect, no fixture content.

- [ ] **Step 4: Run focused + full + build; owner capture review.**

Run: `swift test --package-path apps/macos --filter 'ZeroBotViewTests|ZeroBotLayoutTests|CockpitModelTests|CodexAppServerTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass. Owner compares captures against their Codex app captures (familiar placement) + PostHog token checklist (anatomy spec §Color tokens).

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: Codex-familiar PostHog Zero Bot workspace`.

### Task 5: Provider bridge + OpenCode ACP + unified selector

**Files:**
- Create: `apps/macos/Sources/ZeroKit/ProviderBridge.swift` (defines `ProviderID` (`codex`/`opencode`), `ProviderSelection` (provider + model + policy, `Sendable`), and the `ProviderBridge` protocol)
- Create: `apps/macos/Sources/ZeroCockpit/ProviderPicker.swift` (the unified provider+model dropdown view: `ProviderPicker(selection: Binding<ProviderSelection>, advertised: [ProviderModel])`, custom themed, disabled-with-reason states)
- Create: `apps/macos/Sources/ZeroKit/OpenCodeACP.swift`
- Create: `apps/macos/Sources/ZeroKit/OpenCodeEventStore.swift` (or extend the Codex store only if the reduction shapes are identical — prefer a separate store; do not entangle providers)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitModel.swift` (own one `activeProvider` + namespaced thread registries; existing Codex paths keep working unchanged)
- Create: `apps/macos/Tests/ZeroKitTests/ProviderBridgeTests.swift`

**Interfaces:**
- Consumes: existing `CodexAppServer`/`CodexEventStore` (wrapped, not rewritten); `opencode acp` stdio protocol pinned by Task 0 (exact method names, cwd flag, model/mode setting, cancel shape).
- Produces: `ProviderBridge` protocol (`connect()`, `disconnect()`, `startSession(project:)`, `sendPrompt(session:text:)`, `interrupt(session:)`, `setModel(session:model:)`, `connectionState`, event stream) with `CodexBridge` and `OpenCodeBridge` conformances; `ProviderSelection` (provider + model + policy) driving one dropdown; per-provider thread registries (`codexThreadSettings` vs `openCodeThreadSettings` — a Codex thread ID is never valid for OpenCode and vice versa; projects resolve through the same authoritative `GET /v0.1/projects/{id}` path for both).

Rules: sessions started through Zero keep Codex and OpenCode projects strictly separate (no cross-provider thread reuse, no shared working directories unless the same registered project is explicitly chosen in both). Shared skills (Task 6) are the only cross-provider surface. Model lists come from each provider's live `model/list`-equivalent; the dropdown never offers a model the connected provider did not advertise. If Task 0 reported `OPENCODE_ABSENT`, the selector shows OpenCode as unavailable with the install reason and this task implements only the `ProviderBridge` protocol + `CodexBridge` conformance + disabled OpenCode row.

- [ ] **Step 1: Write bridge + ACP codec tests (offline transcripts).**

```swift
func testOpenCodeConnectListsModelsWithoutPrompting() async throws {
    let transport = RecordingACPTransport(handshake: .v1(models: ["gpt-5-mini"]))
    let bridge = OpenCodeBridge(transport: transport, executable: "/usr/bin/false")
    try await bridge.connect()
    XCTAssertEqual(transport.sentMethods, ["initialize", "session/new", "session/model"])
    XCTAssertTrue(transport.prompts.isEmpty)
}

func testProvidersKeepSeparateRegistries() throws {
    let model = CockpitModel.preview()
    model.codexThreadSettings["t1"] = CodexSettings(project: "p")
    XCTAssertNil(model.openCodeThreadSettings["t1"])
}
```

(Cover: ACP initialize→session→model order with no prompt on connect, prompt/cancel correlation by session ID, unknown-event bounded retention mirroring the Codex store limits, registry namespace isolation, dropdown only advertises listed models.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter ProviderBridgeTests`
Expected: `ProviderBridge`/`OpenCodeBridge` unresolved.

- [ ] **Step 3: Implement the protocol, the ACP bridge, and the model wiring.**

Mirror the reviewed `CodexAppServer` transport discipline exactly: local-process-only spawn (`opencode acp --cwd <resolved project path>`, no shell), one bounded JSON object per line, finite pending-request map, process exit/error as visible state, bounded retained history with truncation metadata, manual connect only. Wire `CockpitModel.activeProvider` with per-provider registries and the unified `ProviderSelection` dropdown (provider → model → policy visible before send, same honesty rules as the Codex composer).

- [ ] **Step 4: Run bridge + neighbour + full + build.**

Run: `swift test --package-path apps/macos --filter 'ProviderBridgeTests|CodexAppServerTests|CockpitModelTests|ZeroBotViewTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass. Then one bounded live probe (owner-supervised, no prompt sent): connect OpenCode bridge, list models, disconnect. Record models in the report.

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: provider-neutral bridge with OpenCode ACP`.

### Task 6: Skill Lab route + shared Zero-owned skills

**Files:**
- Create: `apps/macos/Sources/ZeroKit/SkillStore.swift`
- Create: `apps/macos/Sources/ZeroCockpit/SkillLabView.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift` (`CockpitRoute.skillLab` case + rail/strip/symbol/title — then grep every `switch` over `CockpitRoute` and extend; the compiler finds the rest via exhaustiveness)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift` (compose `.skillLab → SkillLabView(model:)`)
- Create: `apps/macos/Tests/ZeroCockpitTests/SkillLabTests.swift`

**Interfaces:**
- Consumes: `CockpitModel` (read-only) + `ProviderBridge` session context shape from Task 5.
- Produces: 7th route `Skill Lab` (sidebar-adjacent, after Zero Bot) listing Zero-owned skills from the owner-controlled skills directory, each with source (learned-in-Codex / learned-in-OpenCode / authored), enable/disable state, and the exact injection contract shown before use; skills enabled once apply to both providers' future sessions (shared), while threads/projects stay namespaced per Task 5.

Skill source of truth: the owner-controlled skills directory (default `~/Library/Application Support/ProjectZero/skills`, each skill a folder with `SKILL.md` + optional assets — the same shape agent harnesses already use). `SkillStore` lists, parses front-matter, and tracks enabled state in `UserDefaults`; it never executes skill code. Injection contract per provider (shown verbatim in the UI before first use): Codex sessions receive enabled skills as session context per the provider's skill mechanism; OpenCode sessions receive them as ACP-embedded context. A skill the provider rejects is shown as rejected with the provider's reason — never silently dropped.

- [ ] **Step 1: Write Skill Lab tests.**

```swift
func testDisabledSkillIsNotInjected() throws {
    var store = SkillStore(skills: [.fixture(id: "s1", enabled: false)])
    XCTAssertTrue(store.injectionContext(for: .codex).isEmpty)
}

func testSkillLabRouteExistsInOrder() throws {
    XCTAssertEqual(CockpitRoute.allCases.last, .skillLab)
}
```

(Cover: list parsing incl. malformed front-matter → visible-but-unusable row, enable/disable round-trip, per-provider injection text, route order/strip membership, `⌘1`…`⌘7` route shortcuts — no route shortcuts exist today, so this task adds all seven fresh.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter SkillLabTests`
Expected: `SkillStore`/`skillLab` unresolved.

- [ ] **Step 3: Implement store + route + shell wiring.**

Build `SkillStore`, `SkillLabView` (list + detail + enable toggles + injection preview, custom themed, resizable via Task 2 components), add the route case, extend every exhaustive `CockpitRoute` switch (compiler-guided), add the rail/strip entry with symbol + `⌘7` shortcut, and add `⌘1`…`⌘6` for the existing six routes in the same command group.

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'SkillLabTests|CockpitModelTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: Skill Lab route with shared provider skills`.

### Task 7: ESP32 link hardening (telemetry first, fix second)

**Files:**
- Modify: `nodes/esp32-desk/main/main.c` (heartbeat/link telemetry + reconnect parameters; display/render code untouched)
- Modify: `nodes/esp32-desk/main/sdkconfig.defaults` only if the diagnosis implicates power-save (one line, justified in the report)
- Modify: `core/api/nodes.go` only if server-side flap accounting is needed (bounded counters, no behavior change to auth/fencing)
- Create/extend: host-side fixture test in the existing firmware test harness (`bash tools/test-firmware.sh` must keep passing)

**Interfaces:**
- Consumes: Task 0 flap baseline; daemon `daemon.log` node lines; router/WiFi facts the owner provides (AP model/band/RSSI at desk if available).
- Produces: per-(re)connect link evidence (RSSI at join, disconnect reason code, downtime duration, heartbeat ack rate) visible in `zero nodes list` freshness/metadata; a reconnect policy (backoff with jitter + reason-aware fast retry for local radio blips vs slow retry for auth failures) proven by a bounded soak; an acceptance log showing the flap rate driven to zero or a named residual with owner next step.

Known constraints going in (not diagnoses): device heartbeats every 30 s (`node.heartbeat`), firmware reconnect timeout is 1000 ms, daemon read deadlines are ~10 s with TLS handshake timeouts, and the log shows `connection reset by peer` + `context deadline exceeded` interleaved — consistent with either radio/power-save stalls or socket lifecycle races, NOT with Wrong-WiFi or dead hardware (the node does join and exchange frames). The plan does not presume which.

- [ ] **Step 1: Add link-evidence telemetry (no behavior change).**

Emit on every join/disconnect: RSSI (`esp_wifi_sta_get_ap_info`), WiFi disconnect `reason` code, monotonic downtime ms, and heartbeat ack/miss counts in the node hello/seen metadata the daemon already stores. Assert in a host fixture test that the new fields serialize inside existing bounds (no new unbounded strings, no heap growth — heap delta asserted).

- [ ] **Step 2: Run firmware host tests + build.**

Run: `bash tools/test-firmware.sh`
Expected: pass (host fixtures + ESP-IDF build; no flash).

- [ ] **Step 3: Diagnose from evidence, then apply the implicated parameter fix.**

With 24 h of telemetry: if RSSI is healthy but stalls cluster at 30 s multiples → heartbeat/ack design (shorten/ack-track the heartbeat); if reason codes show beacon loss/auth expiry → power-save (`WIFI_PS_NONE` in `sdkconfig.defaults`) and reauth handling; if resets follow daemon Loud bursts → reconnect backoff with jitter + fast retry only for transient reasons. Implement ONLY the implicated change(s), each behind a named constant with a comment citing the evidence line. Commit message: `fix: <mechanism> for desk link flapping`.

- [ ] **Step 4: Bounded soak acceptance (no flash without approval).**

Flash only with explicit owner approval per the hardware runbook (this task does not authorize flashing by itself). Acceptance: 30-minute post-change capture in `.runtime/` showing zero unplanned reconnects with the desk streaming, plus `zero nodes list` stable ONLINE. If flapping persists, record the residual pattern and stop — do not stack a second speculative fix.

- [ ] **Step 5: Commit firmware + test files only (never backups, never provisioning).**

### Task 8: Seven-route visual review + verification + documented delivery

**Files:**
- Modify: `snapshot.md`, `handoff.md` (final state only)
- Everything else read-only except owner-approved install.

- [ ] **Step 1: Run code and generator verification.**

Run: `go test ./core/runtime ./core/api && swift test --package-path apps/macos && python3 tools/release-gen.py --check && git diff --check`
Expected: pass (Go plain now builds since protocol files are restored; if `schema-gen` still lacks `--check`, run it only as generation-audit, never as a gate that writes).

- [ ] **Step 2: Build the complete bundle without installing it.**

Run: `python3 tools/build-macos.py && plutil -p .runtime/v02-build/Zero.app/Contents/Info.plist && test -f .runtime/v02-build/Zero.app/Contents/Resources/ProjectZero.icns`
Expected: complete bundle (Go binaries + Helpers + icon), correct plist, no `LSUIElement` on Zero.

- [ ] **Step 3: Owner visual review, all seven routes × wide + compact.**

Owner captures 14 PNGs from the running app and checks: PostHog tokens exact, native traffic lights + working fullscreen, no decorative dots, borderless rail glyphs, resizable/pop-out/rails behave, ZeroBot matches the Codex-familiar mapping, provider dropdown + Skill Lab read correctly, H:MM:SS, honest empty/offline states, focus rings, reduced motion. Every mismatch routes to its owning lane for fix + scoped re-review. Agent-shell pixel claims do not count.

- [ ] **Step 4: Update durable context (snapshot/handoff) and stop at delivery gates.**

Record branch/dirty state, tests, bundle inspection, install result, remaining link state, and the telemetry follow-up pointer. Then STOP: installation over production, `main` integration, and any publication each need separate explicit owner approval — exactly as the cockpit delivery did.
