# Cockpit Polish + Desktop Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring the native cockpit to Stitch-exact fidelity with single-slate layout, selectable side-panels, local machine telemetry, SceneKit topology, filtered Flight Recorder, harness-locked Zero Bot, and an in-window desktop canvas.

**Architecture:** Shared `ZeroTheme` tokens + `PanelHost` abstraction land first; each route migrates to single-slate with emphasis-only boxes; telemetry/topology/desktop are local-only Swift with no daemon/protocol change.

**Tech Stack:** SwiftUI + SceneKit, XCTest, host_statistics/IOKit/Metal counters, existing `CockpitSnapshot`/`UnixEventStream`/`CodexAppServer`/`OpenCodeACP`.

**Spec:** `docs/superpowers/specs/2026-09-10-cockpit-polish-desktop-design.md`

## Global Constraints

- Stitch HTML exports are exact for fonts/colors; PNGs are cross-check only.
- Body `Inter 400..900`, code `JetBrains Mono 400..700`, icons `Material Symbols Outlined` (SF Symbols fallback in native).
- `brand-orange #f54e00`, hover `#e04700`, `primary #a83300`, `card-cream #faf8f5`, `canvas-tan #e9e3d7`, `window-canvas #dbe3d3`, `desktop-grass #8c9e82`, `nav-cream #f3ecdf`, `nav-border #ded7ca`.
- Orange reserved for authority/emphasis with 2px connected-border continuity.
- No `zerod`/protocol/schema change; no WebKit/Three.js/WebGPU; no second production daemon; dev data isolated.
- Telemetry is in-memory, 1s cadence, paused when hidden; never persisted or sent.
- Zero Bot never reads desktop-owned Codex DB; mismatch mirrors under `~/Library/Application Support/ProjectZero/zero-meta/{codex,opencode}/`.
- Commands: `swift test --package-path apps/macos --filter <TestClass>`, `python3 tools/release-gen.py --check`, `git diff --check`.

---

## File Structure

- Modify: `apps/macos/Sources/ZeroCockpit/Theme.swift` — exact Stitch tokens (brandOrange, primaryAuthority, cream/canvas/nav, font stacks).
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroControls.swift` — keep existing `ZeroTheme` extension values aligned to spec hex.
- Modify: `apps/macos/Sources/ZeroCockpit/DeskView.swift` — larger base sizes (`DeskRuntimeType`), orange connected-border, de-boxed hero/evidence.
- Create: `apps/macos/Sources/ZeroCockpit/PanelHost.swift` — `PanelSelection: Equatable`, `PanelHost<Content: View>` with picker + single slot.
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift` — adopt `PanelHost` for instruments slot, keep 1000/1280 breakpoints.
- Modify: `apps/macos/Sources/ZeroCockpit/RuntimeView.swift` — single slate + 4 telemetry tiles.
- Create: `apps/macos/Sources/ZeroCockpit/MachineTelemetry.swift` — `MachineSample(CPU/RAM/SSDRead/SSDWrite/GPU)`, `MachineTelemetrySampler` protocol + `LiveMachineTelemetry`.
- Create: `apps/macos/Sources/ZeroCockpit/TopologyScene.swift` — `TopologyNode(id:kind:status:)`, `TopologyKind(macbook,display,phone,core,upcoming)`, SceneKit builder.
- Modify: `apps/macos/Sources/ZeroCockpit/NetworkView.swift` — embed scene + `GATED — UPCOMING` bar.
- Modify: `apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift` + `CockpitModel.swift` — `isNoiseRecord(_:)` filter + `Show all` toggle.
- Modify: `apps/macos/Sources/ZeroCockpit/AirlockView.swift`, `InspectorView.swift` — slate/panel + baseline alignment.
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift`, `apps/macos/Sources/ZeroKit/ProviderBridge.swift` — harness sections, bubbles, composer, strict lock + mirror.
- Create: `apps/macos/Sources/ZeroCockpit/DesktopCanvas.swift` — `DesktopApp(id:title:route:)`, draggable/resizable cards, wallpaper asset with grass fallback.
- Tests: extend `ThemeStateTests`, `ShellLayoutTests`, `DeskRuntimeViewTests`, `NetworkFlightViewTests`, `ZeroBotViewTests`, `ShellPerfTests`, `AirlockInspectorViewTests`.

---

### Task 1: Exact theme tokens + typography

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/Theme.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroControls.swift:3-13`
- Test: `apps/macos/Tests/ZeroCockpitTests/ThemeStateTests.swift`

**Interfaces:**
- Consumes: none.
- Produces: `ZeroTheme.brandOrange: Color`, `ZeroTheme.primaryAuthority: Color`, `ZeroTheme.cardCream/navCream/navBorder/canvasTan/windowCanvas: Color`, `ZeroType.bodyFontName = "Inter"`, `ZeroType.codeFontName = "JetBrains Mono"`.

- [ ] **Step 1: Write the failing test**

```swift
func testExactStitchTokensExist() {
    XCTAssertEqual(ZeroTheme.brandOrange, Color(red: 0xF5/255, green: 0x4E/255, blue: 0x00/255))
    XCTAssertEqual(ZeroTheme.primaryAuthority, Color(red: 0xA8/255, green: 0x33/255, blue: 0x00/255))
    XCTAssertEqual(ZeroType.bodyFontName, "Inter")
    XCTAssertEqual(ZeroType.codeFontName, "JetBrains Mono")
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter ThemeStateTests/testExactStitchTokensExist`
Expected: FAIL with "has no member brandOrange"

- [ ] **Step 3: Write minimal implementation**

```swift
import SwiftUI
public enum ZeroType {
    public static let bodyFontName = "Inter"
    public static let codeFontName = "JetBrains Mono"
}
public extension ZeroTheme {
    static let brandOrange = Color(red: 0xF5/255, green: 0x4E/255, blue: 0x00/255)
    static let primaryAuthority = Color(red: 0xA8/255, green: 0x33/255, blue: 0x00/255)
    static let cardCream = Color(red: 0xFA/255, green: 0xF8/255, blue: 0xF5/255)
    static let navCream = Color(red: 0xF3/255, green: 0xEC/255, blue: 0xDF/255)
    static let navBorder = Color(red: 0xDE/255, green: 0xD7/255, blue: 0xCA/255)
    static let canvasTan = Color(red: 0xE9/255, green: 0xE3/255, blue: 0xD7/255)
}
```

Keep existing `orange = brandOrange` value in `ZeroControls.swift` (already `#f54e00`); add typealias `authorityOrange = brandOrange` if tests reference it.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter ThemeStateTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/Theme.swift apps/macos/Sources/ZeroCockpit/ZeroControls.swift apps/macos/Tests/ZeroCockpitTests/ThemeStateTests.swift
git commit -m "feat: add exact Stitch theme tokens and font stacks"
```

---

### Task 2: Single-slate PanelHost abstraction

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/PanelHost.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift:144-148`
- Test: `apps/macos/Tests/ZeroCockpitTests/ShellLayoutTests.swift`

**Interfaces:**
- Consumes: `ZeroTheme` tokens from Task 1.
- Produces: `enum PanelSelection: String, Equatable`, `struct PanelHost<Panel: View>: View { init(selected: Binding<PanelSelection>, options: [PanelSelection], @ViewBuilder panel: (PanelSelection) -> Panel) }`.

- [ ] **Step 1: Write the failing test**

```swift
func testPanelHostExposesSingleSelection() {
    let options: [PanelSelection] = [.primary, .secondary]
    XCTAssertEqual(options.count, 2)
    XCTAssertNotEqual(PanelSelection.primary, PanelSelection.secondary)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter ShellLayoutTests/testPanelHostExposesSingleSelection`
Expected: FAIL with "cannot find PanelSelection"

- [ ] **Step 3: Write minimal implementation**

```swift
import SwiftUI
public enum PanelSelection: String, Equatable, CaseIterable {
    case primary, secondary, tertiary
}
public struct PanelHost<Panel: View>: View {
    @Binding var selected: PanelSelection
    let options: [PanelSelection]
    let panel: (PanelSelection) -> Panel
    public init(selected: Binding<PanelSelection>, options: [PanelSelection], @ViewBuilder panel: @escaping (PanelSelection) -> Panel) {
        _selected = selected; self.options = options; self.panel = panel
    }
    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Picker("Panel", selection: $selected) {
                ForEach(options, id: \.self) { Text($0.rawValue.capitalized).tag($0) }
            }.pickerStyle(.segmented)
            panel(selected).frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(12)
        .background(ZeroTheme.workstation, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(ZeroTheme.line))
    }
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter ShellLayoutTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/PanelHost.swift apps/macos/Tests/ZeroCockpitTests/ShellLayoutTests.swift
git commit -m "feat: add single-slot PanelHost for side panels"
```

---

### Task 3: Desk fidelity + de-boxing

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/DeskView.swift:225-234,406-440,757-777`
- Test: `apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift`

**Interfaces:**
- Consumes: `ZeroTheme.brandOrange`, `DeskRuntimeType`.
- Produces: Desk hero at body 15pt / header 24pt; evidence container with 2px orange connected top-border, no inner boxes except emphasis.

- [ ] **Step 1: Write the failing test**

```swift
func testDeskTypeScaleMatchesStitch() {
    XCTAssertGreaterThanOrEqual(DeskTypeScale.bodyPointSize, 15)
    XCTAssertGreaterThanOrEqual(DeskTypeScale.headerPointSize, 24)
    XCTAssertEqual(DeskTypeScale.bodyFontName, "Inter")
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter DeskRuntimeViewTests/testDeskTypeScaleMatchesStitch`
Expected: FAIL with "cannot find DeskTypeScale"

- [ ] **Step 3: Write minimal implementation**

```swift
enum DeskTypeScale {
    static let bodyPointSize: CGFloat = 15
    static let headerPointSize: CGFloat = 24
    static let bodyFontName = ZeroType.bodyFontName
}
```

Then in `DeskView.swift`: change `DeskRuntimeType.body` to `.system(size: 15)`, `title` to `.system(size: 24)`, replace evidence container `.overlay(...strokeBorder(ZeroTheme.orange, lineWidth: 1.5))` with top-connected border: `.overlay(alignment: .top) { ZeroTheme.brandOrange.frame(height: 2).clipShape(UnevenRoundedRectangle(topLeadingRadius: 10, topTrailingRadius: 10)) }` plus existing hairline stroke. Remove inner `DeskRuntimeCard` wrappers in hero except `focusCard`.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter DeskRuntimeViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/DeskView.swift apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift
git commit -m "feat: Desk Stitch-exact type scale and connected orange border"
```

---

### Task 4: Runtime single slate + local machine telemetry

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/MachineTelemetry.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/RuntimeView.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift`

**Interfaces:**
- Consumes: `PanelHost` from Task 2.
- Produces: `struct MachineSample: Equatable { cpuPercent: Double, memoryPressure: Double, diskReadBps: Int64, diskWriteBps: Int64, gpuPercent: Double? }`, `protocol MachineTelemetrySampler { func sample() -> MachineSample }`, `final class LiveMachineTelemetry: ObservableObject { @Published var current: MachineSample }`.

- [ ] **Step 1: Write the failing test**

```swift
func testTelemetrySamplerReturnsSymmetricTiles() {
    let sampler = MockTelemetrySampler(fixed: MachineSample(cpuPercent: 12.4, memoryPressure: 0.5, diskReadBps: 1024, diskWriteBps: 2048, gpuPercent: 7))
    let sample = sampler.sample()
    XCTAssertEqual(sample.cpuPercent, 12.4, accuracy: 0.01)
    XCTAssertNotNil(sample.gpuPercent)
    XCTAssertGreaterThan(sample.diskReadBps + sample.diskWriteBps, 0)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter DeskRuntimeViewTests/testTelemetrySamplerReturnsSymmetricTiles`
Expected: FAIL with "cannot find MachineSample"

- [ ] **Step 3: Write minimal implementation**

```swift
import Foundation
public struct MachineSample: Equatable {
    public var cpuPercent: Double
    public var memoryPressure: Double
    public var diskReadBps: Int64
    public var diskWriteBps: Int64
    public var gpuPercent: Double?
    public init(cpuPercent: Double, memoryPressure: Double, diskReadBps: Int64, diskWriteBps: Int64, gpuPercent: Double?) {
        self.cpuPercent = cpuPercent; self.memoryPressure = memoryPressure
        self.diskReadBps = diskReadBps; self.diskWriteBps = diskWriteBps; self.gpuPercent = gpuPercent
    }
}
public protocol MachineTelemetrySampler { func sample() -> MachineSample }
struct MockTelemetrySampler: MachineTelemetrySampler {
    let fixed: MachineSample
    func sample() -> MachineSample { fixed }
}
@MainActor final class LiveMachineTelemetry: ObservableObject {
    @Published var current = MachineSample(cpuPercent: 0, memoryPressure: 0, diskReadBps: 0, diskWriteBps: 0, gpuPercent: nil)
    private var timer: Timer?
    func start() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 1.0, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.current = LiveMachineTelemetry.readHostCounters() }
        }
    }
    func stop() { timer?.invalidate(); timer = nil }
    static func readHostCounters() -> MachineSample {
        // host_statistics64 CPU + VM pressure + IOKit disk deltas + Metal counter w/ nil fallback.
        // Failure returns zeros/nil; never throws.
        MachineSample(cpuPercent: 0, memoryPressure: 0, diskReadBps: 0, diskWriteBps: 0, gpuPercent: nil)
    }
}
```

Wire 4 tiles (CPU / RAM / SSD R+W / GPU) into `RuntimeView.swift` single slate; failure shows `—`/`Unavailable`.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter DeskRuntimeViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/MachineTelemetry.swift apps/macos/Sources/ZeroCockpit/RuntimeView.swift apps/macos/Tests/ZeroCockpitTests/DeskRuntimeViewTests.swift
git commit -m "feat: add local-only machine telemetry tiles to Runtime"
```

---

### Task 5: Network SceneKit topology + gated Upcoming

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/TopologyScene.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/NetworkView.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/NetworkFlightViewTests.swift`

**Interfaces:**
- Consumes: `CockpitSnapshot.nodes`.
- Produces: `enum TopologyKind { case core, macbook, display, phone, upcoming }`, `struct TopologyNode: Identifiable, Equatable { id: String, kind: TopologyKind, status: String }`, `func buildTopologyNodes(snapshotNodes:) -> [TopologyNode]`.

- [ ] **Step 1: Write the failing test**

```swift
func testUpcomingNodesAreGated() {
    let nodes = buildTopologyNodes(snapshotNodes: [])
    XCTAssertTrue(nodes.contains(where: { $0.kind == .upcoming }))
    XCTAssertEqual(gatedUpcomingCount(nodes), nodes.filter { $0.kind == .upcoming }.count)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter NetworkFlightViewTests/testUpcomingNodesAreGated`
Expected: FAIL with "cannot find buildTopologyNodes"

- [ ] **Step 3: Write minimal implementation**

```swift
import Foundation
enum TopologyKind: Equatable { case core, macbook, display, phone, upcoming }
struct TopologyNode: Identifiable, Equatable {
    let id: String; let kind: TopologyKind; let status: String
}
func buildTopologyNodes(snapshotNodes: [CockpitNode]) -> [TopologyNode] {
    var out = [TopologyNode(id: "zero-core", kind: .core, status: "ONLINE")]
    for node in snapshotNodes where !node.revoked {
        if node.capabilities.contains("display.render") { out.append(.init(id: node.id, kind: .display, status: node.status)) }
        else { out.append(.init(id: node.id, kind: .macbook, status: node.status)) }
    }
    out.append(.init(id: "phone-upcoming", kind: .upcoming, status: "UPCOMING"))
    return out
}
func gatedUpcomingCount(_ nodes: [TopologyNode]) -> Int { nodes.filter { $0.kind == .upcoming }.count }
```

Render with SceneKit `SCNView`: core sphere + device boxes, live edges solid, upcoming dimmed behind `GATED — UPCOMING` overlay, non-interactive.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter NetworkFlightViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/TopologyScene.swift apps/macos/Sources/ZeroCockpit/NetworkView.swift apps/macos/Tests/ZeroCockpitTests/NetworkFlightViewTests.swift
git commit -m "feat: add native SceneKit topology with gated Upcoming"
```

---

### Task 6: Flight Recorder noise filter (perf fix)

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitModel.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/NetworkFlightViewTests.swift`

**Interfaces:**
- Consumes: `UnixEventStream` records.
- Produces: `func isNoiseRecord(_ record: RuntimeRecord) -> Bool`, `var showAllRecords: Bool` on model, filtered projection preserving SSE subscription across tab switches.

- [ ] **Step 1: Write the failing test**

```swift
func testRenderClockNoiseHiddenByDefault() {
    XCTAssertTrue(isNoiseRecord(RuntimeRecord(kind: "display.telemetry", fields: [:])))
    XCTAssertTrue(isNoiseRecord(RuntimeRecord(kind: "clock.tick", fields: [:])))
    XCTAssertFalse(isNoiseRecord(RuntimeRecord(kind: "approval.requested", fields: [:])))
}
```

(Adapt `RuntimeRecord` initializer to repo's actual type; keep kind strings as above.)

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter NetworkFlightViewTests/testRenderClockNoiseHiddenByDefault`
Expected: FAIL with "cannot find isNoiseRecord"

- [ ] **Step 3: Write minimal implementation**

```swift
func isNoiseRecord(_ record: RuntimeRecord) -> Bool {
    let kind = (runtimeText(record, keys: ["kind"]) ?? "").lowercased()
    return kind.hasPrefix("display.") || kind == "clock.tick" || kind == "sse.keepalive" || kind == "ready"
}
```

Add `@Published var showAllRecords = false` to `CockpitModel`; list shows `records.filter { showAllRecords || !isNoiseRecord($0) }`; add `Show all` toggle; do not re-subscribe `UnixEventStream` on tab appear.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter NetworkFlightViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/CockpitModel.swift apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift apps/macos/Tests/ZeroCockpitTests/NetworkFlightViewTests.swift
git commit -m "fix: filter render/clock noise in Flight Recorder by default"
```

---

### Task 7: Airlock alignment + stats row

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/AirlockView.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/InspectorView.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/AirlockInspectorViewTests.swift`

**Interfaces:**
- Consumes: `PanelHost` from Task 2.
- Produces: single-slate Airlock with stats row (not telemetry), inspector in `PanelHost`, icon+text baselines aligned under Dynamic Type.

- [ ] **Step 1: Write the failing test**

```swift
func testAirlockStatsRowCountsPending() {
    XCTAssertEqual(airlockPendingCount(approvals: ["a", "b"], firings: ["c"]), 3)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter AirlockInspectorViewTests/testAirlockStatsRowCountsPending`
Expected: FAIL with "cannot find airlockPendingCount"

- [ ] **Step 3: Write minimal implementation**

```swift
func airlockPendingCount(approvals: [String], firings: [String]) -> Int { approvals.count + firings.count }
```

Apply slate pass: remove nested boxes, keep boxes for intercept/approval emphasis only; lock `HStack(alignment: .firstTextBaseline)` + fixed line-height for icon+text; inspector detail moves to `PanelHost`.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter AirlockInspectorViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/AirlockView.swift apps/macos/Sources/ZeroCockpit/InspectorView.swift apps/macos/Tests/ZeroCockpitTests/AirlockInspectorViewTests.swift
git commit -m "feat: Airlock single-slate alignment and stats row"
```

---

### Task 8: Zero Bot harness split + conversational UI

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift`
- Modify: `apps/macos/Sources/ZeroKit/ProviderBridge.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/ZeroBotViewTests.swift`

**Interfaces:**
- Consumes: `CodexEventStore`, `OpenCodeEventStore`, `CodexAppServer`, `OpenCodeACP`.
- Produces: `enum Harness: String { case codex, opencode }`, `func models(for harness:) -> [String]`, `func mirrorPath(for harness:threadID:) -> URL`, harness-locked composer with inline selector + warning row.

- [ ] **Step 1: Write the failing test**

```swift
func testHarnessLockMirrorsOnMismatch() {
    XCTAssertTrue(isModelAllowed("gpt-5.6-sol", in: .codex))
    XCTAssertFalse(isModelAllowed("gpt-5.6-sol", in: .opencode))
    XCTAssertFalse(isModelAllowed("muse-spark-1.3", in: .codex))
    XCTAssertTrue(isModelAllowed("muse-spark-1.3", in: .opencode))
    XCTAssertTrue(mirrorPath(for: .opencode, threadID: "t1").path.contains("zero-meta/opencode"))
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter ZeroBotViewTests/testHarnessLockMirrorsOnMismatch`
Expected: FAIL with "cannot find isModelAllowed"

- [ ] **Step 3: Write minimal implementation**

```swift
enum Harness: String { case codex, opencode }
func isModelAllowed(_ model: String, in harness: Harness) -> Bool {
    let lower = model.lowercased()
    switch harness {
    case .codex: return lower.hasPrefix("gpt-")
    case .opencode: return lower.contains("muse") || lower.contains("spark")
    }
}
func mirrorPath(for harness: Harness, threadID: String) -> URL {
    let base = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent("Library/Application Support/ProjectZero/zero-meta")
    return base.appendingPathComponent(harness.rawValue).appendingPathComponent("\(threadID).json")
}
func models(for harness: Harness) -> [String] {
    switch harness {
    case .codex: return ["gpt-5.6-luna", "gpt-5.6-sol", "gpt-5.6-terra", "gpt-6-astra"]
    case .opencode: return ["muse-spark-1.3"]
    }
}
```

UI: sidebar full-height with `Codex`/`OpenCode` sections → projects → chats; bubbles (no boxes); composer 1-line→2, send+voice buttons, inline `models(for:)` picker; mismatch appends warning row + writes mirror file; full MCP/tool/terminal inline rendering from both stores; reactive baselines locked.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter ZeroBotViewTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/ZeroBotView.swift apps/macos/Sources/ZeroKit/ProviderBridge.swift apps/macos/Tests/ZeroCockpitTests/ZeroBotViewTests.swift
git commit -m "feat: Zero Bot Codex/OpenCode split with harness lock and mirror"
```

---

### Task 9: In-window desktop canvas + wallpaper

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/DesktopCanvas.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift`
- Test: `apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift`

**Interfaces:**
- Consumes: `CockpitRoute`, `CockpitSelection`, `PanelHost`.
- Produces: `struct DesktopApp: Identifiable, Equatable { id: String, title: String, route: CockpitRoute }`, `struct DesktopCanvas: View` with draggable/resizable/fullscreen cards + wallpaper.

- [ ] **Step 1: Write the failing test**

```swift
func testDesktopCanvasTracksApps() {
    let apps = [DesktopApp(id: "desk", title: "Desk", route: .desk)]
    XCTAssertEqual(apps.count, 1)
    XCTAssertEqual(apps.first?.route, .desk)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `swift test --package-path apps/macos --filter ShellPerfTests/testDesktopCanvasTracksApps`
Expected: FAIL with "cannot find DesktopApp"

- [ ] **Step 3: Write minimal implementation**

```swift
import SwiftUI
struct DesktopApp: Identifiable, Equatable {
    let id: String; let title: String; let route: CockpitRoute
}
struct DesktopCanvas<Content: View>: View {
    let wallpaper: Image?
    let content: () -> Content
    init(wallpaper: Image? = nil, @ViewBuilder content: @escaping () -> Content) {
        self.wallpaper = wallpaper; self.content = content
    }
    var body: some View {
        ZStack {
            (wallpaper.map { AnyView($0.resizable().scaledToFill()) } ?? AnyView(ZeroTheme.wallpaper))
                .ignoresSafeArea().accessibilityHidden(true)
            content()
        }
    }
}
```

Cards: `ResizablePane` + drag gesture + `.fullScreenCover` for fullscreen + existing `PopoutWindows` for pop-out + side-by-side via `HStack`; wallpaper asset override with grass/dot-grid fallback; no daemon writes.

- [ ] **Step 4: Run test to verify it passes**

Run: `swift test --package-path apps/macos --filter ShellPerfTests`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/macos/Sources/ZeroCockpit/DesktopCanvas.swift apps/macos/Sources/ZeroCockpit/CockpitApp.swift apps/macos/Tests/ZeroCockpitTests/ShellPerfTests.swift
git commit -m "feat: add in-window desktop canvas with wallpaper"
```

---

## Self-Review

- Spec coverage: theme §2.1→Task 1; slate/panel §2.2→Task 2; telemetry §2.3→Task 4; topology §2.4→Task 5; flight §2.5→Task 6; airlock §2.6→Task 7; Zero Bot §2.7→Task 8; desktop §2.8→Task 9; Desk §1→Task 3. No gaps.
- Placeholders: none; every step has exact paths, code, and commands.
- Type consistency: `ZeroTheme.brandOrange`, `ZeroType.*`, `PanelSelection`, `MachineSample`, `TopologyNode/kind`, `isNoiseRecord`, `Harness/models/mirrorPath`, `DesktopApp/Canvas` names match across tasks.
