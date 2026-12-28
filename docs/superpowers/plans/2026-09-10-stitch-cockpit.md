# Stitch Cockpit Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:executing-plans` to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the Stitch-derived Project Zero cockpit, real owner-local runtime stream, and a Project Zero-owned Codex app-server work surface.

**Architecture:** `zerod` exposes a bounded cockpit snapshot plus an owner-local SSE change stream. Swift owns a regular macOS app window, a custom themed cockpit shell, a compact menu companion, and two clients: a Unix-socket runtime stream and a manually connected Codex JSON-RPC app-server bridge. Every meaningful view is driven by committed runtime state or a live app-server event; no HTML export is embedded.

**Tech Stack:** Go 1.25 `net/http`, SQLite runtime, Swift 5.9 / SwiftUI / AppKit / Foundation, local Codex app-server stdio JSON-RPC, `sips` and `iconutil` for the supplied icon.

**Spec:** `docs/superpowers/specs/2026-09-10-stitch-cockpit-design.md`

## Global Constraints

- Use the six files and icon listed in `assets/stitch/project-zero-cockpit-interface/manifest.json` as the visual/provenance source; do not make a build download from hosted URLs.
- Keep `zerod` the sole durable-state authority and use only the owner Unix socket for its UI API.
- Use custom themed controls built on semantic SwiftUI controls; do not use stock macOS button, picker, segmented-control, or tab styling as visible UI.
- Do not observe desktop-owned Codex tasks, inspect private Codex data, or start a Codex turn automatically.
- Preserve the current dirty protocol/display work and do not deploy, flash hardware, change production data, or start a second daemon.
- Never claim rendered desk-display state without a matching protocol receipt.

## Parallel orchestration and integration gates

The user has explicitly authorized parallel subagent development. Agents may work concurrently only when their owned file sets do not overlap; every completed lane receives an independent review before its output becomes an integration dependency. Shared dirty protocol files, `snapshot.md`, and `handoff.md` remain root-owned.

```text
Task 1 (bundle/icon) ─────────────────────────────┐
Task 2 (daemon snapshot + SSE) ──> Task 3 (Swift stream client) ─┐
Task 4 (Codex bridge) ───────────────────────────────────────────┤
Task 5 (Stitch shell + controls) ─────────────────────────────────┤
                                                               Task 6 (shared model/menu)
                                                                    │
                         ┌─ 7A Desk + Runtime ─────────────────────┤
                         ├─ 7B Network + Flight Recorder ──────────┤
                         ├─ 7C Airlock + Inspector ────────────────┤
                         └─ 7D Zero Bot ───────────────────────────┤
                                                                    v
                                                   7E route integration + visual review
                                                                    v
                                                    Task 8 final verification + handoff
```

Execution rules:

- Review Task 2, Task 3, Task 4, Task 5, Task 6, and each page lane independently. Fixes stay with the originating lane, followed by a scoped re-review.
- Task 7A–7D begin only after Task 6 is reviewed clean. They own disjoint page files and treat `CockpitModel` as a read-only contract.
- Task 7E alone modifies `CockpitApp.swift` to assemble the routes after all four page lanes are clean. It does not rewrite page files.
- A separate visual reviewer compares every route at wide and compact sizes against all six local Stitch screenshots; the final reviewer checks the assembled branch, not merely individual commits.
- No lane installs, starts, or deploys the regular app, daemon, Codex app-server, or hardware. Offline/unit tests and build artifacts are evidence only.

---

### Task 1: Regular app bundle, supplied icon, and Swift target layout

**Files:**
- Modify: `apps/macos/Package.swift`
- Modify: `tools/build-macos.py`
- Modify: `apps/macos/Sources/ZeroMenu/ZeroMenuApp.swift`
- Create: `apps/macos/Sources/ZeroKit/CockpitFormat.swift`
- Create: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift`
- Create: `apps/macos/Sources/ZeroCockpit/Theme.swift`
- Create: `apps/macos/Tests/ZeroKitTests/CockpitFormattingTests.swift`

**Interfaces:**
- Produces `ZeroKit.CockpitFormat`, `ZeroCockpit.CockpitAppRoot`, and `ZeroTheme` for every cockpit view.
- Produces a `ProjectZero.icns` file in `Zero.app/Contents/Resources` and `CFBundleIconFile=ProjectZero`.

- [ ] **Step 1: Write formatting tests before UI code.**

```swift
func testElapsedUsesHours() {
    XCTAssertEqual(CockpitFormat.elapsed(milliseconds: 3_661_000), "1:01:01")
}

func testElapsedPadsMinutesAndSeconds() {
    XCTAssertEqual(CockpitFormat.elapsed(milliseconds: 59_000), "0:00:59")
}
```

- [ ] **Step 2: Run the focused test and confirm the symbol is missing.**

Run: `swift test --package-path apps/macos --filter CockpitFormattingTests`

Expected: compilation failure because `CockpitFormat` is not yet defined.

- [ ] **Step 3: Add the focused `ZeroCockpit` target and `CockpitFormat`.**

```swift
public enum CockpitFormat {
    public static func elapsed(milliseconds: Int64) -> String {
        let seconds = max(0, milliseconds / 1_000)
        return String(format: "%d:%02d:%02d", seconds / 3_600, (seconds / 60) % 60, seconds % 60)
    }
}
```

Expose an ordinary `WindowGroup`, custom menu-bar companion, settings scene, and command group from `CockpitAppRoot`; retain `ZeroMenu` as the executable entry point.

- [ ] **Step 4: Generate the bundle icon from the supplied source during the existing build.**

Use `sips` to create the standard 16, 32, 128, 256, and 512 point iconset representations and `iconutil -c icns`. Copy only the generated `.icns` into bundle resources. Set `LSUIElement` only on helper apps, not on `Zero.app`.

- [ ] **Step 5: Run focused and build verification.**

Run: `swift test --package-path apps/macos --filter CockpitFormattingTests && python3 tools/build-macos.py && plutil -p .runtime/v02-build/Zero.app/Contents/Info.plist`

Expected: test passes; app bundle has `CFBundleIconFile` and lacks a true `LSUIElement` value.

### Task 2: Committed runtime cockpit snapshot and update stream

**Files:**
- Modify: `core/runtime/runtime.go`
- Modify: `core/runtime/display_profile.go`
- Modify: `core/runtime/dispatch.go`
- Modify: `core/runtime/automations.go`
- Create: `core/runtime/updates.go`
- Create: `core/runtime/updates_test.go`
- Modify: `core/api/unix.go`
- Create: `core/api/unix_stream_test.go`

**Interfaces:**
- Produces `runtime.Updates` with `Publish(domains ...string)`, `Subscribe()`, and `Revision()`.
- Produces `GET /v0.1/cockpit` and `GET /v0.1/cockpit/stream`.
- Consumes committed `Runtime.Execute` and node/integration mutations.

- [ ] **Step 1: Write failing broker tests.**

```go
func TestUpdatesCoalescesDomainsAfterPublish(t *testing.T) {
    updates := runtime.NewUpdates()
    _, events, cancel := updates.Subscribe()
    defer cancel()
    updates.Publish("session", "nodes")
    event := <-events
    require.ElementsMatch(t, []string{"nodes", "session"}, event.Domains)
    require.Greater(t, event.Revision, uint64(0))
}
```

Also prove `Execute` produces no event for rejected or dry-run requests and one event after a committed session change.

- [ ] **Step 2: Run the focused tests and confirm they fail before implementation.**

Run: `go test ./core/runtime -run 'TestUpdates|TestExecute.*Update' -count=1`

Expected: missing `NewUpdates` or missing change-event assertions.

- [ ] **Step 3: Add a bounded, post-commit updates broker.**

Give each subscriber a capacity-one channel, merge domains before send, never hold the runtime database mutex while sending, and publish only after `tx.Commit()` succeeds. Call it after session, integration, project/context, node, invocation, result, display-profile, and automation mutations.

- [ ] **Step 4: Add a bounded cockpit snapshot and SSE handler.**

`/cockpit` composes only current API-readable entities and bounded recent records. `/cockpit/stream` sends an initial `ready`, flushes `runtime.changed` records with revision/domains/timestamp, sends a keepalive, unregisters on cancellation, and clears its route write deadline without weakening other HTTP responses.

- [ ] **Step 5: Write and run a real Unix-socket stream test.**

```go
func TestCockpitStreamSendsCommittedSessionChange(t *testing.T) {
    // Dial the test Unix listener, parse the HTTP/SSE header, commit session.start,
    // and assert one runtime.changed event includes the session domain.
}
```

Run: `go test ./core/runtime ./core/api -run 'TestUpdates|TestCockpit' -count=1`

Expected: all tests pass and no rejected/dry-run change is observed.

### Task 3: Typed Unix snapshot client and live event parser

**Files:**
- Modify: `apps/macos/Sources/ZeroKit/UnixHTTP.swift`
- Create: `apps/macos/Sources/ZeroKit/CockpitSnapshot.swift`
- Create: `apps/macos/Sources/ZeroKit/UnixEventStream.swift`
- Create: `apps/macos/Tests/ZeroKitTests/UnixEventStreamTests.swift`

**Interfaces:**
- Produces `CockpitSnapshot`, `RuntimeChange`, `UnixEventStream`, and `CockpitClient`.
- Consumes `GET /v0.1/cockpit` and the SSE route from Task 2.
- Produces an `AsyncStream<RuntimeChange>` and explicit `.connecting`, `.live`, `.reconnecting`, `.offline` transport state.

- [ ] **Step 1: Write failing parser tests for split SSE input.**

```swift
func testParsesEventAcrossChunks() throws {
    var parser = SSEParser()
    XCTAssertTrue(parser.append("event: runtime.changed\\ndata: {\\\"revision\\\":2," ).isEmpty)
    let events = parser.append("\\\"domains\\\":[\\\"session\\\"]}\\n\\n")
    XCTAssertEqual(events.single?.name, "runtime.changed")
}
```

- [ ] **Step 2: Run focused tests and confirm failure.**

Run: `swift test --package-path apps/macos --filter UnixEventStreamTests`

Expected: `SSEParser` is unresolved.

- [ ] **Step 3: Implement raw Unix stream parsing without changing owner authentication.**

Refactor socket setup shared by `UnixHTTP` and `UnixEventStream`; validate status/header size, cap an event at 64 KiB, and reconnect only after the previous stream has closed. A changed event triggers one authoritative snapshot refresh; no client-side domain state is invented.

- [ ] **Step 4: Run tests and the existing HTTP suite.**

Run: `swift test --package-path apps/macos --filter 'UnixEventStreamTests|HTTPTests'`

Expected: parser, status/error handling, and existing Unix HTTP tests pass.

### Task 4: Codex app-server JSON-RPC bridge and event reducer

**Files:**
- Create: `apps/macos/Sources/ZeroKit/CodexJSON.swift`
- Create: `apps/macos/Sources/ZeroKit/CodexAppServer.swift`
- Create: `apps/macos/Sources/ZeroKit/CodexEventStore.swift`
- Create: `apps/macos/Tests/ZeroKitTests/CodexAppServerTests.swift`

**Interfaces:**
- Produces `CodexAppServer`, `CodexConnectionState`, `CodexEvent`, `CodexThread`, and `CodexEventStore`.
- Consumes local `codex app-server --stdio` JSON-RPC.
- Exposes `connect()`, `disconnect()`, `startThread(project:model:mode:)`, `startTurn(threadID:text:)`, `interrupt(turnID:threadID:)`, and `reply(to:response:)`.

- [ ] **Step 1: Write JSON-RPC codec and reducer tests.**

```swift
func testConnectionDoesNotStartATurn() async throws {
    let transport = RecordingTransport()
    let client = CodexAppServer(transport: transport)
    try await client.connect()
    XCTAssertEqual(transport.requests, ["initialize", "model/list", "thread/list"])
    XCTAssertEqual(transport.notifications, ["initialized"])
}

func testAgentDeltaAppendsToMatchingItem() {
    var store = CodexEventStore()
    store.reduce(.notification(method: "item/agentMessage/delta", params: .object([
        "threadId": .string("t"), "turnId": .string("u"), "itemId": .string("i"), "delta": .string("hello")
    ])))
    XCTAssertEqual(store.thread(id: "t")?.item(id: "i")?.text, "hello")
}
```

- [ ] **Step 2: Run the focused test and confirm the missing bridge.**

Run: `swift test --package-path apps/macos --filter CodexAppServerTests`

Expected: compile failure before bridge types are added.

- [ ] **Step 3: Implement a local-process-only JSON-RPC transport.**

Start only the configured local `codex` executable, use `--stdio`, write one bounded JSON object per line, correlate responses by ID, enforce a finite pending-request map, and make process exit/error a visible state. After the `initialize` response, send the id-less `initialized` notification, then send `model/list` and `thread/list` only. Do not create a thread or turn during connection. Drain final stdout before publishing child exit.

- [ ] **Step 4: Implement typed reduction plus generic retention.**

Reduce thread/turn/item/diff/plan/output/approval/token notifications into visible state. Bound both known and unknown retained history/text with clear truncation metadata, keeping active approvals and newest actionable evidence. Retain unknown valid events as bounded raw metadata with no automatic action. Encode default Assist as Luna/medium/read-only and Work as Sol/medium/workspace-write/on-request, presenting those values to the owner before `thread/start` or `turn/start`.

- [ ] **Step 5: Run the bridge suite.**

Run: `swift test --package-path apps/macos --filter CodexAppServerTests`

Expected: no-turn-on-connect, response correlation, process error, delta reduction, and unknown-event retention all pass.

### Task 5: Themed shell, rails, and custom presentation primitives

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/CockpitShell.swift`
- Create: `apps/macos/Sources/ZeroCockpit/ZeroControls.swift`
- Create: `apps/macos/Tests/ZeroCockpitTests/ThemeStateTests.swift`

**Interfaces:**
- Produces `CockpitRoute`, `CockpitSelection`, `ZeroButtonStyle`, `ZeroRailItem`, `ZeroTabStrip`, and a shell that accepts route/selection/content bindings.
- Consumes only `ZeroTheme` from Task 1 and is independent of the runtime/Codex clients.

- [ ] **Step 1: Write theme state tests.**

```swift
func testDeliveryStateMapsToExplicitCopy() {
    XCTAssertEqual(DeliveryState.offline.presentation.label, "Offline")
    XCTAssertEqual(DeliveryState.awaitingDelivery.presentation.label, "Awaiting delivery")
}
```

- [ ] **Step 2: Run focused tests, then implement custom controls.**

Run: `swift test --package-path apps/macos --filter ThemeStateTests`

Build the green dot environment, cream frame, rails, custom route strip, custom buttons/chips, keyboard focus ring, selected traits, and reduced-motion variants. Use native window toolbar only for system titlebar ownership; do not use stock visible button/picker/tab styling.

- [ ] **Step 3: Build the package.**

Run: `swift test --package-path apps/macos && swift build --package-path apps/macos -c release`

Expected: custom shell compiles and uses no stock visible button/picker/tab styling.

### Task 6: Cockpit model and compact real-state menu companion

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/CockpitModel.swift`
- Create: `apps/macos/Sources/ZeroCockpit/MenuCompanion.swift`
- Create: `apps/macos/Tests/ZeroCockpitTests/CockpitModelTests.swift`
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift`

**Interfaces:**
- Consumes `CockpitSnapshot`/`UnixEventStream` from Task 3, `CodexAppServer`/`CodexEventStore` from Task 4, and routing/controls from Task 5.
- Produces a shared `CockpitModel` used by pages and the menu companion.

- [ ] **Step 1: Write model state tests.**

```swift
func testMenuCannotOfferFocusActionWhileRuntimeIsOffline() {
    let model = CockpitModel.preview(connection: .offline)
    XCTAssertFalse(model.canPauseOrResume)
}
```

- [ ] **Step 2: Run the focused test and confirm failure.**

Run: `swift test --package-path apps/macos --filter CockpitModelTests`

Expected: `CockpitModel` is unresolved before implementation.

- [ ] **Step 3: Implement the shared model.**

Refresh the snapshot once at activation, consume one stream while active, refetch after change notifications, expose explicit transport and optimistic command state, and own the manual Codex bridge. It must not auto-connect Codex or start a Codex thread/turn.

- [ ] **Step 4: Wire the compact menu companion.**

Show only runtime connection, project/focus H:MM:SS, delivery status, attention count, Open Zero, and Quit. Remove project picker, intent entry, integration controls, and detailed approvals from the menu surface. Custom-themed menu content is permitted, but menu labels and actions remain keyboard-accessible.

- [ ] **Step 5: Run focused and package tests.**

Run: `swift test --package-path apps/macos --filter CockpitModelTests && swift build --package-path apps/macos -c release`

Expected: no action is available while offline and no Codex work starts during app/model initialization.

### Task 7A: Desk and Runtime pages (parallel page lane)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/DeskView.swift`
- Create: `apps/macos/Sources/ZeroCockpit/RuntimeView.swift`

**Interfaces:**
- Each page consumes the reviewed `CockpitModel`; it never owns a mutable runtime fact.

- [ ] **Step 1: Build Desk and Runtime using committed snapshot data.**

Show real session state/timer, project, integration health, and current delivery truth. Focus actions call the existing idempotent `commands` API and show `Committed locally` until backend data proves more. Keep a truthful offline/empty state rather than invented metrics.

- [ ] **Step 2: Add focused page behavior tests where the model contract permits, then build.**

Run: `swift test --package-path apps/macos --filter 'DeskViewTests|RuntimeViewTests' && swift build --package-path apps/macos -c release`

Expected: routes can render only model-backed values and custom-themed action surfaces.

### Task 7B: Network and Flight Recorder pages (parallel page lane)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/NetworkView.swift`
- Create: `apps/macos/Sources/ZeroCockpit/FlightRecorderView.swift`

**Interfaces:**
- Pages consume bounded runtime/Codex evidence from `CockpitModel` and set selection through its public binding contract.

- [ ] **Step 1: Build Network and Flight Recorder from bounded runtime evidence.**

Show real node lifecycle/freshness/profile/capabilities/pending work plus bounded recent events, audit, invocations, and Codex bridge events. Use custom filters and selection-driven inspector cards rather than simulated metrics. Treat a keepalive freshness refresh as low priority/coalesced work.

- [ ] **Step 2: Build and self-review for projection limits.**

Run: `swift build --package-path apps/macos -c release`

Expected: no page assumes snapshot projections are action-authoritative when they are explicitly truncated.

### Task 7C: Airlock and Inspector pages (parallel page lane)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/AirlockView.swift`
- Create: `apps/macos/Sources/ZeroCockpit/InspectorView.swift`

**Interfaces:**
- `InspectorView` renders a `CockpitSelection` owned by `CockpitModel`; approval actions are explicit and scoped to their displayed ID.

- [ ] **Step 1: Build Airlock with exact approval actions.**

Project Zero approvals call `approvals.approve`/`approvals.deny` with their original IDs. Codex approval cards send only the matching JSON-RPC response. Each card shows action, target, source, deadline, and decision; no broad “allow all” control exists.

- [ ] **Step 2: Build the evidence inspector and build.**

Run: `swift build --package-path apps/macos -c release`

Expected: actions cannot be inferred from display-only or omitted approval fields.

### Task 7D: Zero Bot work surface (parallel page lane)

**Files:**
- Create: `apps/macos/Sources/ZeroCockpit/ZeroBotView.swift`

**Interfaces:**
- Consumes only the reviewed `CockpitModel` and its explicitly owned Codex bridge state/actions.

- [ ] **Step 1: Build Zero Bot as a real live work surface.**

Use custom project/thread rail, custom Assist/Work selector, manual Connect Codex button, thread list, bounded streamed messages, plan/diff/tool/output cards, raw event inspector, interrupt, and approver cards. The Send button is disabled without an explicit connected session and input. Do not put fake task data in an empty state.

- [ ] **Step 2: Build and validate no implicit work starts.**

Run: `swift test --package-path apps/macos --filter 'CockpitModelTests|CodexAppServerTests' && swift build --package-path apps/macos -c release`

Expected: rendering Zero Bot neither connects Codex nor starts a thread, turn, or approval response.

### Task 7E: Route integration and Stitch visual review

**Files:**
- Modify: `apps/macos/Sources/ZeroCockpit/CockpitApp.swift`
- Create if needed: `apps/macos/Tests/ZeroCockpitTests/CockpitRouteTests.swift`

**Interfaces:**
- Assembles the four reviewed page lanes into the shell routes without moving page implementation back into the root.

- [ ] **Step 1: Integrate the six routes only after Task 7A–7D reviews are clean.**

Wire the themed shell to Desk, Runtime, Network, Flight Recorder, Airlock, and Zero Bot. Keep `CockpitApp.swift` as composition code, not a second presentation model.

- [ ] **Step 2: Conduct independent screenshot-led visual review.**

At wide and compact window sizes, compare against each local Stitch PNG and its paired HTML: dotted green environment, cream workstation, route strip, orange authority controls, rails, density, focus treatment, and truthful offline/empty state. Fix demonstrable mismatches in the owning page or shell lane, then re-review the exact fix.

- [ ] **Step 3: Build the integrated app.**

Run: `swift test --package-path apps/macos && swift build --package-path apps/macos -c release`

Expected: all six routes resolve to themed views and route/page state comes from models rather than screenshot imagery.

### Task 8: Full verification, visual review, and durable handoff

**Files:**
- Modify: `snapshot.md`
- Modify: `handoff.md`
- Modify if needed: `docs/design/PROJECT_ZERO_UI_UX_DESIGN_SPEC_v0.2.md`

- [ ] **Step 1: Run code and generator verification.**

Run: `go test ./core/runtime ./core/api && swift test --package-path apps/macos && python3 tools/release-gen.py --check && python3 tools/schema-gen.py --check && git diff --check`

Expected: all relevant suites and generated metadata checks pass.

- [ ] **Step 2: Build and inspect the bundle without installing it.**

Run: `python3 tools/build-macos.py && plutil -p .runtime/v02-build/Zero.app/Contents/Info.plist && test -f .runtime/v02-build/Zero.app/Contents/Resources/ProjectZero.icns`

Expected: ordinary app bundle has the supplied icon and helper apps retain agent-only behavior.

- [ ] **Step 3: Visually inspect each wide and compact route against the six supplied screenshots.**

Verify green dotted environment, cream workstation, orange custom controls, rails, route strip, no stock visible selector/button chrome, H:MM:SS, real empty/offline states, focus rings, and reduced-motion state. Record anything that remains unavailable because the backing runtime primitive does not exist.

- [ ] **Step 4: Update durable context.**

Record exact branch/dirty state, tests, bundle inspection, running-process impact, app-server probe results, current delivery limitation, and any unimplemented app-server method surface in `snapshot.md` and `handoff.md`. Do not describe a build or simulator as physical desk-display acceptance.

### Task 9: Owner-requested visual evidence, installation update, main integration, and GitHub publication

**Files / external targets:**
- Create reviewable image evidence during Task 7E/Task 8 using the built native app.
- Modify only the installed Project Zero app through its documented installation/update workflow after all code, visual, and safety gates are green.
- Update the local `main` branch only after the finished work has passed final review and verification.
- Create and publish the requested repository through the user's GitHub connection only after the local `main` state is verified.

- [ ] **Step 1: Capture intermediate and final visual evidence.**

After the integrated native app is able to render a route, capture a reviewable image of the actual app at a wide size. Capture additional images after route integration and after final visual fixes, including a compact-width state when it is meaningful. Label each capture as an intermediate or final local build and show it to the owner; never substitute a Stitch PNG for a Project Zero capture.

- [ ] **Step 2: Complete final implementation and review gates before any installation or publication.**

Require all page lanes, scoped fix reviews, integrated visual review, normal Swift tests/build, available backend verification, artifact inspection, and a full-branch review. Preserve the documented limitation from the intentionally deleted protocol source until it is independently resolved; do not represent an overlay test as a clean checkout verification.

- [ ] **Step 3: Update the app using the repository's documented installation/recovery workflow.**

Read the applicable installation/recovery runbook first. Verify the target bundle, signing identity, installed component/version state, and no second production daemon before making an update. Do not bypass prompts, replace signing identity, erase data, or silently switch databases. Confirm the app update with a post-install version/bundle inspection and record whether runtime/hardware acceptance remains separate.

- [ ] **Step 4: Integrate to `main` only from the verified final commit.**

Inspect the current branch, `main`, worktree cleanliness, and any existing history. Preserve unrelated dirty work and create a recoverable integration commit or fast-forward only when it is safe. Verify `main` points at the exact approved implementation commit before publication.

- [ ] **Step 5: Create the requested GitHub repository and publish the verified `main` branch.**

Use the user's GitHub connection, not an inferred credential or raw remote URL. Confirm the repository owner/name/visibility from the connected account and report the resulting repository link. Do not publish secrets, private flash backups, production databases, or unrelated untracked artifacts. If the connection is unavailable or repository choices are needed, stop at that explicit delivery gate and ask the owner rather than guessing.
