# Zero Desktop + Conversational Chat Program Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:subagent-driven-development` (recommended) or `superpowers:executing-plans` to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the cockpit shell into a real desktop (floating movable/resizable route windows with functional corner traffic lights over the keycap wallpaper) and rebuild Zero Bot as an inline conversational chat surface (inline provider+model selectors, no session-policy selector, full Codex+OpenCode thread discovery) in the PostHog theme at Stitch 1:1 fidelity.

**Architecture:** `zerod` stays the sole state authority over the owner Unix socket; no daemon changes in this plan (thread discovery surfaces data both bridges already fetch). Swift-only except one firmware-free Go no-op: none. The shell becomes a freeform window manager (one desktop window per route, persisted geometry, z-order by focus); Zero Bot becomes message-first with inline selectors; thread registries stay provider-namespaced with read-only discovered sessions clearly badged.

**Tech Stack:** Swift 5.9 / SwiftUI (standard `WindowGroup` outer window; in-app desktop windows are custom views with drag/resize gestures + `standardWindowButton` traffic lights, NOT borderless OS windows), existing `ProviderBridge`/`CodexAppServer`/`OpenCodeACP` clients, `UserDefaults` geometry persistence.

**Spec:** `docs/superpowers/specs/2026-09-10-stitch-cockpit-design.md` + `docs/superpowers/specs/2026-09-10-stitch-screen-anatomy.md` (PostHog tokens, Stitch 1:1 truth) + owner captures: Codex-app layout set (4 shots, chat) + `assets/` Airlock capture 2026-09-10 (alignment truth) + `assets/desktop/keycap-wallpaper` (background truth, owner-supplied file).

## Global Constraints

- Keep `zerod` the sole durable-state authority and use only the owner Unix socket for its UI API.
- Use custom themed controls built on semantic SwiftUI controls; do not use stock macOS button, picker, segmented-control, or tab styling as visible UI.
- Do not observe desktop-owned Codex tasks, inspect private Codex data, or start any provider turn automatically. Discovered (non-Zero-owned) threads/sessions are READ-ONLY: viewable, never executable, never steerable; execution stays in Zero-owned sessions only.
- Never claim rendered desk-display state without a matching protocol receipt; never present fixture values as live facts.
- The outer OS window keeps native behavior (real titlebar actions, fullscreen, Spaces). In-app desktop windows use `standardWindowButton(.closeButton/.miniaturizeButton/.zoomButton)` equivalents wired to real hide/maximize behavior — never decorative buttons.
- No provider credential, token, skill secret, or approval payload is ever logged by the UI.
- Screenshots cannot be captured in the agent shell — every visual gate requires owner captures (wide ~1450×900 + compact per affected surface) before it counts.
- PostHog light theme throughout (cream `#FAF8F5`/`#FFFFFF`, cream strips `#F3ECDF`, ink `#191C20`, authority `#F54E00`/pressed `#A83300`, green dotted-field language retired in favor of the keycap wallpaper with a legibility scrim). No dark-theme leakage.

## Asset intake (blocks visual tasks, not Task 1 logic)

Owner saves into the repo before Task 4's review and Task 2's wallpaper work:
- `assets/desktop/keycap-nature.png` (the moss/keycap/stream image, original resolution; build pipeline downscales — never commit multi-hundred-MB originals blindly, confirm size first).
- `assets/captures/2026-09-10-airlock-wide.png` (the supplied Airlock screenshot).
- `assets/captures/2026-09-10-zerobot-wide.png` (a fresh Zero Bot capture from the current build, for the 1:1 gap list).

---

### Task 0: Thread-discovery + chat-shape spikes (no product changes except tests)

**Files:**
- Create: `apps/macos/Tests/ZeroCockpitTests/ChatDiscoveryTests.swift`
- Modify: none in production code.

**Interfaces:**
- Produces: proof of what each bridge already retains (listed-but-unowned Codex threads; ACP session list/load shapes) and the exact explorer grouping rule.
- Consumes: `CodexEventStore` thread list, `OpenCodeEventStore` sessions, registered-project registry.

- [ ] **Step 1: Write discovery characterization tests that fail on missing API.**

```swift
func testDiscoveredCodexThreadsAreVisibleButNotExecutable() throws {
    let store = CodexEventStore.fixture(withListedThread: "ext-1", owned: [])
    let explorer = ChatExplorerProjection(store: store, owned: [], registry: .fixture)
    XCTAssertTrue(explorer.row(id: "ext-1").isReadOnly)
    XCTAssertFalse(explorer.row(id: "ext-1").canSend)
}

func testDiscoveredThreadsGroupByWorkingDirectory() throws {
    let explorer = ChatExplorerProjection.fixtureTwoDirs()
    XCTAssertEqual(explorer.sectionTitles, ["project-zero", "other-dir"])
}
```

(Cover: unowned thread visible + read-only, owned thread actionable, OpenCode session rows from the ACP store with the same read-only rule, grouping by directory basename with full-path tooltip value, empty registry → unregistered section labeled as such.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter ChatDiscoveryTests`
Expected: `ChatExplorerProjection` unresolved.

- [ ] **Step 3: Record the bridge-retention facts in the SDD ledger (no code).**

Confirm by reading (not changing) `CodexEventStore` (thread/list retention), `OpenCodeEventStore` (session list/load retention), and the v0.3-line catalog approach in `.worktrees/codex-v03-native-app` (read-only reference: 247 tasks across 59 dirs grouped from task metadata — do NOT touch that worktree). Ledger one line per provider: what is retained, what identifies ownership, what is missing for full chats (message history backfill per selected thread).

- [ ] **Step 4: Commit test file only.**

Run: `git add apps/macos/Tests/ZeroCockpitTests/ChatDiscoveryTests.swift && git commit -m "test: chat discovery read-only projections"`
Expected: one file.

### Task 1: Conversational Zero Bot (inline selectors, discovery, no policy selector)

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift` (chat recomposition; projection/action predicates unchanged in logic)
- Modify: `apps/macos/Sources/ZeroCockpit/ProviderPicker.swift` (inline provider ▸ model row: harness mode derives from the selected model — Codex models → Codex mode, OpenCode models → OpenCode mode; read-only policy caption replaces the selector)
- Modify: `apps/macos/Tests/ZeroCockpitTests/ZeroBotViewTests.swift`, `ZeroBotLayoutTests.swift`
- Delete-from-view: Assist/Work segmented selector + `ZeroBotPolicyRow` selector UI (policy derivation stays in the bridge layer; the composer shows a read-only caption such as "Workspace-write · on-request" sourced from the active provider defaults — never editable, never fixture)

**Interfaces:**
- Consumes: `ProviderBridge` (both conformances), `ChatExplorerProjection` (Task 0), `CockpitModel` thread registries.
- Produces: message-first ZeroBot — inline transcript bubbles (operator/agent/reasoning/plan/tool/diff/error as today, collapsible work cards with Undo/Review equivalents where the provider supports them), input row with inline provider ▸ model dropdowns, attach only where supported (disabled with reason otherwise), NO mic control (no transcription layer exists — absence is honest), NO session-policy selector; explorer lists Zero-owned chats (full: open, send, steer-per-provider-capability) plus discovered Codex/OpenCode chats (read-only badge, view-only, zero actions).

- [ ] **Step 1: Write chat-shape tests.**

```swift
func testModelSelectionDerivesHarnessMode() throws {
    XCTAssertEqual(ProviderPicker.harness(for: "gpt-5.6-sol"), .codex)
    XCTAssertEqual(ProviderPicker.harness(for: "opencode-model-x"), .opencode)
}

func testExplorerShowsBothProvidersChatsInProject() throws {
    let explorer = ChatExplorerProjection.fixtureMixed()
    XCTAssertTrue(explorer.threads(project: "project-zero").containsCodexAndOpenCode)
}

func testDiscoveredChatHasZeroActions() throws {
    XCTAssertTrue(ChatActions(for: .discovered).isEmpty)
}
```

(Cover: harness derivation table for every advertised model shape, mixed-provider project contents, discovered-row zero actions, policy caption text matches bridge defaults, composer Send gating unchanged incl. binding rule.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter 'ZeroBotViewTests|ZeroBotLayoutTests|ChatDiscoveryTests'`
Expected: missing harness/explorer/actions APIs.

- [ ] **Step 3: Recompose ZeroBotView to conversational chat.**

Message list first (bubbles, inline deltas, collapsible work cards), input row with inline provider ▸ model dropdowns + attach + Send/Stop, explorer with search + owned/discovered sections + workspace paths, right dock unchanged in content (Task 2 pop-out reused). Remove the Assist/Work selector and policy-row selector UI; keep the read-only policy caption. All approval/send/interrupt predicates and retained-only labeling stay byte-identical in logic. No fixture chats, no fake threads, no auto-connect.

- [ ] **Step 4: Run focused + full + build.**

Run: `swift test --package-path apps/macos --filter 'ZeroBotViewTests|ZeroBotLayoutTests|ChatDiscoveryTests|ProviderBridgeTests|CockpitModelTests|CodexAppServerTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: all pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `feat: conversational Zero Bot with inline selectors and full chat discovery`.

### Task 2: Zero-as-desktop shell (floating windows, corner lights, keycap wallpaper)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/DesktopWindow.swift` (floating window chrome + drag/resize/z-order/persisted geometry)
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift` (desktop canvas: wallpaper + window layer + route-strip launcher; rails retired or become the launcher — implementer picks the smaller diff and justifies it)
- Modify: `apps/macos/Sources/ZeroCockpit/Theme.swift` (or `ZeroControls.swift`): thicker workstation/window shadows, keycap wallpaper + legibility scrim tokens (exact scrim color/opacity in code, verified by contrast test)
- Create: `apps/macos/Tests/ZeroCockpitTests/DesktopWindowTests.swift`

**Interfaces:**
- Consumes: existing route views (content untouched — each route renders INSIDE a desktop window), Task 1 ZeroBot, Task 2-v2-plan ResizablePane drag math (reuse, don't duplicate), UserDefaults geometry store.
- Produces: per-route desktop windows that move (drag titlebar), resize (edges + corner, min sizes per route), overlap with focus z-order, hide via corner close (relaunch from the route strip — close never destroys state), zoom toggles maximize/restore; NO minimize (explicitly out of scope — hidden windows relaunch from the strip); geometry persists per route across launches; keycap wallpaper fills the canvas with a scrim keeping workstation contrast ≥ 4.5:1 (asserted in tests).

Corner traffic lights: use `standardWindowButton`-equivalent AppKit standard buttons hosted in SwiftUI (`NSViewRepresentable` wrapping `window.standardWindowButton(.closeButton/.miniaturizeButton/.zoomButton)` look/behavior via the real window for the OUTER window is already native; for IN-app desktop windows, draw the three dots with `standardWindowButton` styling and wire close→hide, zoom→maximize toggle; miniaturize button is OMItTED by design since minimize is out of scope — the corner shows close + zoom only, and the plan explicitly blesses this deviation with the reason recorded). No decorative non-functional buttons anywhere.

- [ ] **Step 1: Write desktop-window tests.**

```swift
func testWindowGeometryPersists() throws {
    var geo = DesktopWindowGeometry(route: .desk, frame: CGRect(x: 40, y: 60, width: 1000, height: 700))
    geo.frame.origin = CGPoint(x: 120, y: 90)
    XCTAssertEqual(DesktopWindowGeometry(route: .desk).frame.origin, CGPoint(x: 120, y: 90))
}

func testCloseHidesWithoutDestroyingSelection() throws {
    let model = CockpitModel.preview()
    model.selection.route = .desk
    DesktopWindows.shared.hide(.desk, model: model)
    XCTAssertEqual(model.selection.route, .desk)
}
```

(Cover: geometry round-trip, min-size clamps, z-order-on-focus, close-hides-not-destroys, zoom toggles maximized flag, scrim contrast assertion on wallpaper samples.)

- [ ] **Step 2: Run and confirm failure.**

Run: `swift test --package-path apps/macos --filter DesktopWindowTests`
Expected: `DesktopWindowGeometry` unresolved.

- [ ] **Step 3: Implement the desktop shell.**

Canvas: keycap image (`assets/desktop/keycap-nature.png`, downscaled at build like the icon pipeline — add the downscale to the build script ONLY if the committed file exceeds 5 MB, otherwise reference directly) + scrim + thick shadows (shadow radius/opacity as named theme constants, not magic numbers). Route strip becomes the window launcher showing open/hidden state per route. Each route view renders unchanged inside its window. Existing pop-out OS windows and ResizablePane columns keep working (dock panels reuse them).

- [ ] **Step 4: Run tests + build; owner capture review.**

Run: `swift test --package-path apps/macos --filter 'DesktopWindowTests|ShellLayoutTests|ThemeStateTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass. Owner moves/resizes/overlaps/hides/relaunches windows and confirms against the desktop metaphor.

- [ ] **Step 5: Commit owned files only (+ wallpaper asset if supplied).**

Commit message: `feat: Zero desktop shell with floating route windows`.

### Task 3: Airlock alignment audit + Stats rename + font adoption

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/AirlockView.swift` (grid alignment only — equal gutters, aligned tops, consistent right-column widths per the owner capture; no content/action change)
- Modify: every `Telemetry`/`telemetry` user-visible string in `apps/macos/Sources/ZeroCockpit/` → `Stats` (code identifiers unchanged; grep-verify zero user-facing leftovers)
- Modify: `apps/macos/Sources/ZeroCockpit/Theme.swift` (+ `ZeroControls.swift` font sites): adopt the owner-picked display/body/mono fonts from the specimen sheet below
- Modify affected tests only where copy assertions name the old strings

**Interfaces:**
- Consumes: owner Airlock capture (alignment truth), font specimen decision (owner picks from the sheet this task produces first).
- Produces: aligned Airlock grid, `Stats` copy everywhere user-facing, specimen-backed font pairing with Dynamic Type preserved.

- [ ] **Step 1: Produce the font specimen sheet (owner decision first).**

Render three in-app specimen rows (display headline + body + mono evidence, at 3 sizes, light PostHog theme): (A) SF Pro + SF Pro Rounded display + SF Mono (all system, zero licensing risk — recommended); (B) SF Pro + New York serif display accents + SF Mono; (C) current pairing as control. Owner picks by reply; implementer proceeds only after the pick is ledgered. No network font downloads, no bundled binaries without an OFL license file committed alongside.

- [ ] **Step 2: Write alignment + copy tests.**

```swift
func testAirlockGuttersAreUniform() throws {
    XCTAssertEqual(AirlockLayout.gridGutter, AirlockLayout.rightColumnGutter)
}

func testNoTelemetryCopyRemains() throws {
    XCTAssertTrue(ZeroCockpitCopy.userFacingStrings.noneContains("telemetry"))
}
```

(If a copy-registry helper does not exist, the second test is a repo grep step recorded in the report instead — grep `Telemetry|telemetry` over `Sources/ZeroCockpit` must hit code identifiers only.)

- [ ] **Step 3: Implement alignment, rename, fonts.**

Fix the exact misalignments visible in the owner capture (measure against it: KPI row, request/inspector columns, ledger/policy columns — tops and gutters). Rename user-facing copy. Apply picked fonts to display/body/mono roles with relative text styles (Dynamic Type intact, accessibility sizes intact).

- [ ] **Step 4: Run tests + build.**

Run: `swift test --package-path apps/macos --filter 'AirlockInspectorViewTests|ThemeStateTests' && swift test --package-path apps/macos && swift build --package-path apps/macos -c release`
Expected: pass.

- [ ] **Step 5: Commit owned files only.**

Commit message: `fix: Airlock alignment, Stats copy, theme fonts`.

### Task 4: Seven-surface visual review + verification + delivery gates

**Files:**
- Modify: `snapshot.md`, `handoff.md` (final state only). Everything else read-only except owner-approved install.

- [ ] **Step 1: Run code verification.**

Run: `go test ./core/runtime ./core/api && swift test --package-path apps/macos && python3 tools/release-gen.py --check && git diff --check`
Expected: pass (protocol files restored; if the Apple toolchain mismatch recurs, use the ledgered SDKROOT workaround and record it — do not modify the pipeline).

- [ ] **Step 2: Build the complete bundle without installing it.**

Run: `python3 tools/build-macos.py && plutil -p .runtime/v02-build/Zero.app/Contents/Info.plist && test -f .runtime/v02-build/Zero.app/Contents/Resources/ProjectZero.icns`
Expected: complete bundle with fresh binaries + Helpers + icon.

- [ ] **Step 3: Owner visual review — Zero Bot chat, desktop windows, Airlock, Stats.**

Owner captures from the running build and checks: conversational chat with inline provider ▸ model selectors and no policy selector; full Codex+OpenCode chats under project-zero with read-only badges on discovered ones; desktop windows move/resize/overlap/hide/relaunch with corner close+zoom; keycap wallpaper legible; Airlock aligned; Stats copy; picked fonts; H:MM:SS; honest empty/offline states; no fixture content. Every mismatch routes to its owning task for fix + scoped re-review.

- [ ] **Step 4: Update durable context and stop at delivery gates.**

Record state, then STOP: production install, `main` integration, publication, and ESP32 flash each need separate explicit owner approval.
