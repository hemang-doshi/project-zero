# Zero Desktop OS + Conversational Chat Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:subagent-driven-development` (recommended) or `superpowers:executing-plans` to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild the shell as a literal desktop (floating movable/resizable/fullscreen-capable app-windows with functional corner traffic lights over the keycap wallpaper) and Zero Bot as a minimal conversational chat (inline provider/model selectors, full Codex+OpenCode chat discovery with read-only foreign chats, voice input, model→harness binding with exception flow), with every page de-boxed to a single slate + selectable side panels, Stitch-exact fonts, and real Mac stats — reviewed against owner captures.

**Architecture:** Prior v2 lanes are INFRASTRUCTURE KEPT (ProjectionCache, ResizablePane, pop-out scenes, ProviderBridge, both ACP/app-server clients, Skill Lab route, link backoff). This plan SUPERSEDES v2 Task 2 windowing UX and Task 4 ZeroBot layout only — their reports stay as prior art, their shared components are reused. `zerod` stays the sole state authority; the ONLY backend addition is an ephemeral machine-stats sampler (no migrations, no audit writes). Chat metadata for the Zero meta directory is UI-local cache JSON, never daemon state. Discovered foreign chats are strictly read-only.

**Tech Stack:** Swift 5.9 / SwiftUI + SceneKit (native GPU topology — browser WebGPU has no native-app path; SceneKit is the honest equivalent) + SFSpeechRecognizer (on-device dictation path, permission-gated) + Go 1.25 stdlib sampler (`getrusage`, `statfs`, load average, I/O counters) + existing bridges.

**Spec:** `docs/superpowers/specs/2026-09-10-stitch-cockpit-design.md` + `docs/superpowers/specs/2026-09-10-stitch-screen-anatomy.md` (PostHog tokens, Stitch type scale, 1:1 truth) + owner captures: 4 Codex-app layout shots (ZeroBot shape truth), 2026-09-10 Airlock wide shot (alignment truth), `assets/desktop/keycap-nature.png` (wallpaper truth, owner-supplied).

## Global Constraints

- Keep `zerod` the sole durable-state authority and use only the owner Unix socket for its UI API.
- Use custom themed controls built on semantic SwiftUI controls; do not use stock macOS button, picker, segmented-control, or tab styling as visible UI.
- Do not observe desktop-owned Codex tasks, inspect private Codex data, or start any provider turn automatically. Foreign (non-Zero-owned) chats: visible metadata + message history where the provider schema supports backfill, ZERO actions.
- Never claim rendered desk-display state without a matching protocol receipt; never present fixture values as live facts.
- The outer OS window keeps native behavior. In-app desktop-window corner buttons are real actions (close = hide to strip, zoom = maximize toggle); miniaturize is out of scope and its button is omitted by explicit design, not oversight.
- No provider credential, token, skill secret, voice audio, or approval payload is ever logged. Voice audio never leaves the speech pipeline; no recordings kept.
- Screenshots cannot be captured in the agent shell — every visual gate requires owner captures before it counts.
- PostHog light theme only. Fonts are system sans + system mono mapped to the Stitch scale (Inter/JetBrains-Mono roles per the anatomy spec) — no downloads, no bundled binaries. Copy says `Stats`, never telemetry/user-facing.
- One shared-component rule: `SidePanel`, `StitchType`, desktop-window geometry and theme tokens are owned ONLY by Task 1. Page lanes consume them, never redefine them.

## Execution waves (owner-ordered parallelism)

```text
Wave 1 (parallel, disjoint): Task 1 OS foundation  +  Task 2 machine sampler backend
Wave 2 (parallel, disjoint): Tasks 3 Desk, 4 Runtime UI, 5 Network, 6 Flight Recorder, 7 Airlock, 8 ZeroBot  (all build on Wave-1 commits)
Task 9: visual + verification + delivery gates (needs owner captures + approvals)
```

---

### Task 1: OS foundation — theme, type, SidePanel, desktop windows, wallpaper, Stats sweep

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/StitchType.swift`, `apps/macos/Sources/ZeroCockpit/SidePanel.swift`
- Create/modify: `apps/macos/Sources/ZeroCockpit/DesktopWindow.swift` (upgrade v2 version: corner close+zoom buttons, fullscreen-zoom, thicker shadows, geometry persistence — keep its tested API where possible, extend with tests)
- Modify: `apps/macos/Sources/ZeroCockpit/Theme.swift`, `ZeroControls.swift` (shadow constants, wallpaper/scrim tokens ONLY — no page logic)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift`, `CockpitApp.swift` (desktop canvas wiring ONLY)
- Modify: user-facing `Telemetry`→`Stats` strings across `Sources/ZeroCockpit` (identifiers unchanged)
- Create: `apps/macos/Tests/ZeroCockpitTests/OSFoundationTests.swift`

**Interfaces:**
- Consumes: Stitch type scale + color tokens (anatomy spec), keycap asset if present (else dot-grid fallback + ledger note).
- Produces for all page lanes: `StitchType` (every role below as static `Font` + size/weight/tracking/line-height, Dynamic-Type-relative), `SidePanel<Content>` (title + `selection` binding + single/multi mode + pop-out affordance + collapsed state, persisted), `DesktopWindow` (drag/resize/zoom/hide/geometry/z-order), theme shadow + scrim tokens.

`StitchType` roles (exact Stitch scale): `hero42`, `heroCompact30`, `section24`, `subsection20`, `lead18`, `body14`, `label13`, `small12`, `evidence11Mono`, `micro9`. Each vends a semantic-relative `Font` (no fixed `Font.system(size:)` anywhere after this task — grep must show zero in `Sources/ZeroCockpit`).

`SidePanel` contract (page lanes code against this EXACT API):
```swift
public struct SidePanel<Content: View>: View {
    public init(title: String, selection: Binding<SidePanelSelection>,
                mode: SidePanelMode = .single, @ViewBuilder content: () -> Content)
    public enum SidePanelMode { case single, multiple }
    public struct SidePanelSelection: Equatable, Codable {
        public var openPanels: [String]; public var activePanel: String?
    }
}
```
Behavior: `.single` shows `activePanel` only with a custom-themed picker row; `.multiple` stacks all `openPanels` each collapsible; every panel has a close control returning to the picker; state persists per route under `zero.sidepanel.<route>`; content scrolls; full keyboard + VoiceOver labeling.

- [ ] **Step 1: Write foundation tests first.**

```swift
func testStitchScaleHasNoFixedSizes() throws {
    XCTAssertEqual(StitchType.body14.font, .system(.body, design: .default))
    XCTAssertEqual(StitchType.evidence11Mono.font, .system(.caption, design: .monospaced))
}

func testSidePanelPersistsSelection() throws {
    var sel = SidePanel.SidePanelSelection(openPanels: ["a", "b"], activePanel: "b")
    sel.activePanel = "a"
    XCTAssertEqual(SidePanel.SidePanelSelection.load(route: "test").activePanel, "a")
}

func testNoFixedSystemFontsRemain() throws {
    XCTAssertTrue(SourceAudit.zeroCockpitContainsNo("Font.system(size:"))
}
```

(Cover: all ten roles resolve to relative styles, selection round-trip, mode behavior, scrim contrast ≥ 4.5:1 over wallpaper samples, geometry persist/clamp/z-order, close-hides, zoom-maximizes.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter OSFoundationTests`
Expected: `StitchType`/`SidePanel` unresolved.

- [ ] **Step 3: Implement theme, type, SidePanel, desktop windows, wallpaper.**

Wallpaper: reference `assets/desktop/keycap-nature.png` if present (downscale at build ONLY if > 5 MB — check with `ls -la` first and record bytes in the report); else keep the dot field and ledger `WALLPAPER_ASSET_MISSING`. Scrim: solid low-opacity cream overlay whose contrast is asserted, not eyeballed. Shadows: named constants (e.g. `windowShadowRadius: 28`, `windowShadowOpacity: 0.28`) — visibly thicker than v2. Corner buttons: close (hide to strip) + zoom (maximize toggle) with standard styling, tooltips, keyboard equivalents; NO miniaturize button (out of scope by design). Stats sweep: rename every user-facing telemetry string. Geometry persists per route.

- [ ] **Step 4: Run focused + full + build.**

Run: `swift test --package-path apps/macos --filter 'OSFoundationTests|ShellLayoutTests|ThemeStateTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only (+ wallpaper asset if supplied).**

Commit message: `feat: OS foundation with desktop windows and shared panels`.

### Task 2: Ephemeral machine-stats sampler + snapshot field

**Files:**
- Create: `core/runtime/machine.go`, `core/runtime/machine_test.go`
- Modify: `core/runtime/updates.go` (attach sample to snapshot struct ONLY — no publish/events/mutations on the sample path)
- Modify: `core/api/unix.go` (expose the field in `/v0.1/cockpit` ONLY — no new routes)
- Create: `core/api/unix_machine_test.go` (field present, omitted-on-failure, no revision churn)

**Interfaces:**
- Consumes: nothing new (stdlib only).
- Produces: additive optional `machine` snapshot section `{sampled_at, cpu_self_pct, rss_bytes, disk_free_bytes, disk_read_bps, disk_write_bps, net_rx_bps, net_tx_bps, load_1, uptime_s}` — all `omitempty`; sampling on snapshot fetch with 2 s minimum-interval cache; failure = section omitted, never an error; sampling NEVER emits `runtime.changed` (assert it).

The four Runtime headline stats: CPU usage, RAM usage, SSD read/write, network up/down (Activity Monitor quad — the symmetry the owner asked for). Host-wide CPU/memory via stdlib only where possible without cgo; self-process + disk + load + uptime guaranteed; anything requiring cgo or privileges is omitted with the omission recorded (no silent zeros — a zero that means "unknown" is a fixture lie; omit instead).

- [ ] **Step 1: Write sampler + snapshot tests.**

```go
func TestMachineSampleIsBoundedAndOmittable(t *testing.T) {
    m := runtime.SampleMachine()
    require.LessOrEqual(t, m.RSSBytes, uint64(1<<40))
    require.NotZero(t, m.SampledAt.Unix())
}

func TestMachineSampleEmitsNoUpdate(t *testing.T) {
    updates := runtime.NewUpdates()
    _, events, cancel := updates.Subscribe()
    defer cancel()
    _ = SnapshotWithMachineForTest()
    select {
    case e := <-events:
        t.Fatalf("machine sample must not publish, got %v", e)
    default:
    }
}
```

(Cover: bounds, monotonic timestamps, omission-on-failure path via injected sampler error, snapshot `machine` key present when healthy / absent when failing, JSON field names EXACTLY as the contract above.)

- [ ] **Step 2: Run and confirm failure.**

Run: `go test ./core/runtime -run 'TestMachine' -count=1`
Expected: `SampleMachine` undefined.

- [ ] **Step 3: Implement sampler (stdlib only) + snapshot attach.**

Cache last sample 2 s; per-disk + per-interface counters differenced over the interval for rates (first call after boot yields rates omitted, counters present — document in code). `updates.go` change is struct-field + fill-in only. `unix.go` change passes the field through. Snapshot struct field MUST be a pointer/omitempty so old decoders and missing-key payloads keep working (Swift `Decodable` with default nil — note for Task 4).

- [ ] **Step 4: Run Go + Swift decode suites.**

Run: `go test ./core/runtime ./core/api -count=1 && swift test --package-path apps/macos --filter 'CockpitModelTests|UnixEventStreamTests'`
Expected: pass (Swift proves old+new payload shapes both decode).

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: ephemeral machine stats in cockpit snapshot`.

### Task 3: Desk fidelity — Stitch fonts, orange continuity, de-boxed slate

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/DeskView.swift` (typography + emphasis borders + slate flattening ONLY)
- Modify: `apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift` (fidelity assertions)
- Forbidden: shared theme files (consume `StitchType`), any other view, backend.

**Interfaces:**
- Consumes: `StitchType` scale (Task 1), live model facts (unchanged).
- Produces: Desk where every size/weight/tracking matches the Stitch scale (hero 42 down to micro 9 — the owner says current runs small, so each bump is explicit), orange emphasis blocks connect to the content box below with the Stitch colored-border continuity (selected tab orange flows into the orange showcase border — extend the same grammar to every emphasis block), ONE slate (nested card-in-card flattened; boxes survive ONLY on the attention showcase + focus action card, each justified in code comment citing emphasis).

- [ ] **Step 1: Write fidelity tests.**

```swift
func testDeskHeroUsesStitchScale() throws {
    XCTAssertEqual(DeskTypography.hero, StitchType.hero42)
}

func testEmphasisBlocksDeclareJustification() throws {
    XCTAssertTrue(DeskEmphasis.justifiedCases.allSatisfy { $0 != .none || true })
}
```

(Second test: enumerate remaining boxed surfaces; each must carry an `emphasisJustification` string — unmarked boxes fail. Plus: no fixed sizes in file (reuse the Task 1 audit), orange-border continuity present on tabs + showcase.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter DeskRuntimeViewTests`
Expected: fail on scale/border/justification gaps.

- [ ] **Step 3: Implement fidelity pass, logic untouched.**

Bump every undersized style to its Stitch role, wire orange continuity borders, flatten nested cards to the slate keeping only justified emphasis boxes. No fact/projection/action change — `git diff` must show typography/border/container lines only (reviewer verifies).

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'DeskRuntimeViewTests|ThemeStateTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `fix: Desk Stitch fidelity and single-slate flattening`.

### Task 4: Runtime UI — real Stats cards, slate, side panel

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/RuntimeView.swift` (Stats cards + slate + `SidePanel` adoption)
- Modify: `apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift` (or new `RuntimeStatsTests.swift` if cleaner — one file, named in commit)
- Forbidden: sampler/snapshot code (Task 2 owns), shared theme (consume `StitchType`).

**Interfaces:**
- Consumes: snapshot `machine` section (Optional — absent ⇒ honest `Unavailable`, never zeros), `SidePanel` contract (Task 1).
- Produces: four headline Stats cards (CPU %, RAM used/total, SSD read+write rates, net rx+tx) each with sample age; stale past 10 s (explicit STALE, values dimmed, not hidden); right side becomes ONE `SidePanel` (picker: Missions / Activity / Observation / Topology / Machine detail — one visible at a time, or several open in `.multiple`); page body is a single slate, emphasis boxes only (attention card + focus actions).

- [ ] **Step 1: Write Stats + panel tests.**

```swift
func testStaleSampleDimsValues() throws {
    let card = MachineStatCard(value: "42%", age: 30)
    XCTAssertEqual(card.state, .stale)
}

func testAbsentMachineSectionIsUnavailable() throws {
    XCTAssertEqual(MachineStatsProjection(snapshot: .fixtureNoMachine).state, .unavailable)
}

func testSidePanelSelectionPersists() throws {
    XCTAssertEqual(RuntimePanelSelection.default.activePanel, "missions")
}
```

(Cover: rate formatting incl. unit scaling B/s→GB/s, age thresholds, unavailable-vs-zero distinction (a test with explicit zero rates must render `0 B/s`, NOT unavailable), panel picker + multi-open, truncation/`+` honesty.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter 'DeskRuntimeViewTests|RuntimeStatsTests'`
Expected: missing Stats/panel APIs.

- [ ] **Step 3: Implement cards + slate + panel, no invented metrics.**

Wire the four cards to the snapshot section with age; flatten nested boxes; move missions/activity/observation/topology/machine-detail into the `SidePanel`. Daemon strip + intent surface + KPIs keep working. No other metric may appear without a snapshot field behind it (reviewer greps for hard-coded %/GB/CPU strings).

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'DeskRuntimeViewTests|RuntimeStatsTests|ThemeStateTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: Runtime Stats cards and side panel`.

### Task 5: Interactive Network topology (native 3D, Upcoming gate)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/TopologyScene.swift` (SceneKit view + node mapping + selection)
- Modify: `apps/macos/Sources/ZeroCockpit/NetworkView.swift` (embed scene + keep cards/panels; de-boxed slate + `SidePanel` for matrix/inspector)
- Create: `apps/macos/Tests/ZeroCockpitTests/TopologySceneTests.swift`

**Interfaces:**
- Consumes: snapshot nodes/profiles/invocations (live truth only), `model.selection.inspectionID` (tap node = select; shared with matrix), `SidePanel`.
- Produces: GPU-rendered 3D topology — central authority sphere (this Mac) + one satellite sphere per registered node (size by role, color+label by lifecycle: active/online/revoked/offline — never color alone), connection lines (solid = fresh, dashed/dim = stale), slow auto-rotate (pauses offscreen + under Reduce Motion), tap-to-select with keyboard-accessible list fallback (the matrix remains fully operable — 3D is enhancement, never the only path). Node KIND maps to an SF-Symbol billboard (display/sensor/worker/archive); full device meshes (MacBook/mini-display/phone) live behind an explicit UPCOMING gate panel, never faked.

- [ ] **Step 1: Write topology mapping tests (no rendering in tests).**

```swift
func testRevokedNodeRendersDistinct() throws {
    let node = TopologyNode(id: "n1", lifecycle: .revoked, freshness: .stale)
    XCTAssertEqual(node.presentation.tone, .neutral)
    XCTAssertTrue(node.presentation.label.contains("REVOKED"))
}

func testTapSelectsSharedInspectionID() throws {
    let model = CockpitModel.preview()
    TopologySelection.select(nodeID: "desk-display-01", model: model)
    XCTAssertEqual(model.selection.inspectionID, "node:desk-display-01")
}
```

(Cover: every lifecycle/freshness combo label+tone, empty nodes ⇒ honest empty scene + matrix only, unknown profile ⇒ generic glyph + `Unknown` label, selection round-trip both directions.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter TopologySceneTests`
Expected: unresolved mapping APIs.

- [ ] **Step 3: Implement scene + embed + gate.**

SceneKit via `NSViewRepresentable`, updates nodes in place per snapshot revision (never rebuild the scene per event), pauses when the route is hidden. Upcoming panel: titled `Upcoming`, lists device meshes + WebGPU-class effects as non-actionable rows with one-line reasons. Rest of page: de-boxed slate, matrix + inspector in `SidePanel`.

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'TopologySceneTests|NetworkFlightViewTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: interactive 3D network topology with Upcoming gate`.

### Task 6: Flight Recorder noise gating + switch-off perf

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift` (default domain filter + hidden-noise disclosure + slate + `SidePanel`)
- Modify: `apps/macos/Tests/ZeroCockpitTests/NetworkFlightViewTests.swift` (filter + perf assertions)
- Forbidden: snapshot/event production (read-only), backend.

**Interfaces:**
- Consumes: bounded runtime/Codex evidence (unchanged shape), Task 1 memoization (extend, don't replace).
- Produces: default view hiding high-frequency noise channels (clock ticks, display-render chatter, keepalive-adjacent repeats — EXACT channel list measured in Step 3, ledgered, visible in UI as `N hidden noisy events · show`), one-tap opt-in per channel, unchanged full-fidelity when filters open; route switch-to-rendered under 150 ms on a 5000-record projection (asserted); de-boxed slate with list+inspector in `SidePanel`.

- [ ] **Step 1: Write noise + perf tests.**

```swift
func testClockNoiseHiddenByDefault() throws {
    let projection = FlightProjection.fixture(noisyChannels: ["session.clock", "display.telemetry"])
    XCTAssertTrue(projection.visible.allSatisfy { !$0.isNoise })
    XCTAssertEqual(projection.hiddenNoiseCount, 2)
}

func testSwitchRendersWithinBudget() throws {
    let start = CFAbsoluteTimeGetCurrent()
    _ = FlightProjection.large5000()
    XCTAssertLessThan(CFAbsoluteTimeGetCurrent() - start, 0.15)
}
```

(Channel names in the sketch are illustrative — implementer first MEASURES the top-frequency channels from a live snapshot sample and uses the real names; the test asserts the measured top-2 are hidden by default with exact counts.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter NetworkFlightViewTests`
Expected: missing noise APIs (and perf over budget if the suite already covers it).

- [ ] **Step 3: Implement gating + slate + panel.**

Default filter excludes measured noise with the honest counter; matrix/inspector move to `SidePanel`; flatten nested cards. Event origin labels, redaction, truncation honesty all preserved.

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'NetworkFlightViewTests|ShellPerfTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `fix: Flight Recorder noise gating and slate`.

### Task 7: Airlock alignment + slate (capture truth)

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/AirlockView.swift`, `InspectorView.swift` (grid geometry ONLY — equal gutters, aligned tops, uniform right-column widths; approval logic/authority untouched)
- Modify: `apps/macos/Tests/ZeroCockpitTests/AirlockInspectorViewTests.swift` (geometry assertions)
- Forbidden: any authority/response/payload line (reviewer diffs for non-geometry changes and rejects).

**Interfaces:**
- Consumes: owner Airlock capture (measure every gutter/column against it), `SidePanel` (ledger/history/policy panels move in; pending-approval hero stays on the slate — it is the emphasis).
- Produces: tops aligned across KPI row → request/hero → ledger rows; right column ONE width from KPI cards through inspector to policies; the pending card dominant; everything else single-slate + side panels.

- [ ] **Step 1: Write geometry tests.**

```swift
func testAirlockColumnsShareOneWidth() throws {
    XCTAssertEqual(AirlockLayout.rightColumnWidth, AirlockLayout.inspectorWidth)
    XCTAssertEqual(AirlockLayout.gridGutter, AirlockLayout.rightColumnGutter)
}
```

(Cover: uniform gutters, single right width, hero spans full content width, empty states keep the grid.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter AirlockInspectorViewTests`
Expected: missing layout constants.

- [ ] **Step 3: Implement geometry-only pass + panel move.**

Extract magic widths into `AirlockLayout`, fix against the capture, move ledger/policy/history into `SidePanel`. Zero authority-logic diffs — the review rejects any.

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter AirlockInspectorViewTests && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `fix: Airlock grid alignment and slate`.

### Task 8: Conversational ZeroBot — inline selectors, full chats, voice, model→harness binding

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift` (chat recomposition; ALL reviewed predicates byte-identical in logic)
- Modify: `apps/macos/Sources/ZeroCockpit/ProviderPicker.swift` (inline provider ▸ model row + harness derivation + exception warning; read-only policy caption; session-policy selector UI deleted everywhere it appears)
- Create: `apps/macos/Sources/ZeroKit/ChatRegistry.swift` (Zero meta dir `~/Library/Application Support/ProjectZero/chats/{codex,opencode}/<chatID>.json`: create/read chat metadata cache; daemon untouched; malformed JSON ⇒ row omitted + logged, never crash)
- Create: `apps/macos/Sources/ZeroCockpit/SpeechInput.swift` (SFSpeech dictation button: permission-gated, disabled-with-reason until granted, streams partial text into the composer, stop control, error card on failure; NO recordings kept)
- Modify: `tools/build-macos.py` (ONE line: `NSSpeechRecognitionUsageDescription` in the Zero plist dict — justified: new mic feature needs its OS string; reviewer verifies the single-line diff)
- Modify: `apps/macos/Tests/ZeroCockpitTests/ZeroBotViewTests.swift`, `ZeroBotLayoutTests.swift`, `ChatDiscoveryTests.swift`

**Interfaces:**
- Consumes: both bridges (message history backfill where the schema supports it — spike first: bounded probe of Codex thread content + ACP session content methods; unsupported ⇒ explicit `History unavailable from provider` row, never fake), `ChatRegistry`, `CockpitModel` registries.
- Produces: Codex-first explorer split (Codex section / OpenCode section, then projects/chats under each — the FIRST distinction the owner demanded), full-height reactive sidebar (top-to-bottom, no clipping on resize — assert at 3 widths), inline transcript bubbles with explicit commands + terminal output + MCP call cards for BOTH providers, single-line composer expanding to two lines max then scrolling, Send + voice buttons, inline model ▸ harness binding (GPT→Codex, Muse/Spark→OpenCode, derived from the ADVERTISING provider — unknown future models follow their source, never a name table), exception flow (Codex project + OpenCode model ⇒ warning banner + chat created in the OpenCode side of the meta dir), read-only badges + zero actions on discovered chats.

- [ ] **Step 1: Write chat-contract tests.**

```swift
func testHarnessDerivesFromAdvertisingProvider() throws {
    XCTAssertEqual(ProviderPicker.harnessFor(model: "gpt-5.6-sol", advertisedBy: .codex), .codex)
    XCTAssertEqual(ProviderPicker.harnessFor(model: "muse-spark", advertisedBy: .opencode), .opencode)
}

func testCrossHarnessMismatchWarnsAndReroutes() throws {
    let flow = ChatCreationFlow(projectHarness: .codex, selectedModelHarness: .opencode)
    XCTAssertTrue(flow.showsMismatchWarning)
    XCTAssertEqual(flow.createUnder, .openCodeMetaDir)
}

func testDiscoveredChatLoadsHistoryOrSaysSo() throws {
    XCTAssertTrue(ChatHistory.state(for: .discovered).isLoadedOrExplicitlyUnavailable)
}

func testComposerCapsAtTwoLines() throws {
    XCTAssertEqual(ComposerLayout.maxVisibleLines, 2)
}
```

(Cover: derivation table, mismatch warning + reroute path, history loaded/explicit-unavailable per provider capability, 2-line cap, voice disabled-with-reason pre-permission, registry round-trip incl. malformed JSON, full-height sidebar at 900/1200/1450 widths, icon/text alignment under Dynamic Type sizes.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter 'ZeroBotViewTests|ZeroBotLayoutTests|ChatDiscoveryTests|ProviderBridgeTests'`
Expected: missing harness/registry/voice/composer APIs.

- [ ] **Step 3: Implement chat recomposition (logic untouched).**

Sidebar (full-height, provider-first sections, search, workspace paths), transcript (bubbles, tool/terminal/MCP cards, usage), composer (inline selectors, 2-line cap, Send + voice), dock (existing tabs + pop-out). Backfill spike FIRST inside this step: if a provider lacks history fetch, ship the explicit-unavailable row for it. Registry reads/writes on session open/create only. Voice button states: `.needsPermission` (tapping opens Settings deep-link + reason), `.ready`, `.listening` (stop control), `.failed` (error card).

- [ ] **Step 4: Run focused + full + build.**

Run: `swift test --package-path apps/macos --filter 'ZeroBotViewTests|ZeroBotLayoutTests|ChatDiscoveryTests|ProviderBridgeTests|CockpitModelTests|CodexAppServerTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only (+ the one plist line).**

Commit message: `feat: conversational ZeroBot with full chat discovery and voice`.

### Task 9: Seven-surface visual review + verification + delivery gates

**Files:**
- Modify: `snapshot.md`, `handoff.md` (final state only). Everything else read-only except owner-approved install/flash.

- [ ] **Step 1: Run code verification.**

Run: `go test ./core/runtime ./core/api && swift test --package-path apps/macos && python3 tools/release-gen.py --check && git diff --check`
Expected: pass (protocol restored; Apple-toolchain workaround ledgered if needed — never modify the pipeline to dodge it).

- [ ] **Step 2: Build the complete bundle without installing it.**

Run: `python3 tools/build-macos.py && plutil -p .runtime/v02-build/Zero.app/Contents/Info.plist && test -f .runtime/v02-build/Zero.app/Contents/Resources/ProjectZero.icns`
Expected: complete bundle, correct plist (incl. speech-recognition string), icon present.

- [ ] **Step 3: Owner visual review — all surfaces × wide + compact.**

Desk fonts/borders, Runtime Stats + panel, Network 3D + Upcoming gate, Flight speed + gating, Airlock alignment, ZeroBot chat + voice + discovery + exception flow, desktop windows move/resize/zoom/hide/relaunch, wallpaper, shadows, fonts, H:MM:SS, honest states, no fixtures. Every mismatch → owning lane fix + scoped re-review.

- [ ] **Step 4: Update durable context and stop at delivery gates.**

Record state, then STOP: production install, `main` integration, publication, and ESP32 flash each need separate explicit owner approval.
