import XCTest
@testable import ZeroKit

final class AppSupportTests: XCTestCase {
    func testFocusTimerIncludesHoursBeyondNinetyNine() {
        XCTAssertEqual(FocusDurationFormatter.string(milliseconds: 0), "0:00:00")
        XCTAssertEqual(FocusDurationFormatter.string(milliseconds: 3_661_000), "1:01:01")
        XCTAssertEqual(FocusDurationFormatter.string(milliseconds: 360_000_000), "100:00:00")
    }

    func testSidebarKeepsInboxAttentionAndProjectFirstGrouping() {
        let projects = [
            ProjectSummary(id: "b", name: "Beta", path: "/b", aliases: [], removed: false),
            ProjectSummary(id: "a", name: "Alpha", path: "/a", aliases: [], removed: false)
        ]
        let groups = SidebarGrouper.groups(projects: projects, attentionCount: 2)
        XCTAssertEqual(groups.map(\.title), ["PERSONAL", "PROJECTS", "LIBRARY"])
        XCTAssertEqual(groups[0].items.map(\.title), ["Inbox", "Needs attention"])
        XCTAssertEqual(groups[1].items.map(\.title), ["Alpha", "Beta"])
        XCTAssertEqual(groups[0].items[1].badge, 2)
    }

    func testCodexWorkspaceGroupsExposeUnregisteredProjectsAndTheirTasks() {
        let threads = [
            CodexThreadSummary(id: "zero", name: "Zero task", preview: "", cwd: "/repo/zero", model: nil, reasoningEffort: nil, status: .init(type: "idle", activeFlags: nil), createdAt: 1, updatedAt: 3, projectID: "zero", inbox: false, readOnly: true),
            CodexThreadSummary(id: "m1", name: "Morphism one", preview: "", cwd: "/repo/morphism", model: nil, reasoningEffort: nil, status: .init(type: "idle", activeFlags: nil), createdAt: 1, updatedAt: 4, projectID: nil, inbox: true, readOnly: true),
            CodexThreadSummary(id: "m2", name: "Morphism two", preview: "", cwd: "/repo/morphism", model: nil, reasoningEffort: nil, status: .init(type: "idle", activeFlags: nil), createdAt: 1, updatedAt: 2, projectID: nil, inbox: true, readOnly: true),
            CodexThreadSummary(id: "p", name: "Portfolio", preview: "", cwd: "/repo/portfolio", model: nil, reasoningEffort: nil, status: .init(type: "idle", activeFlags: nil), createdAt: 1, updatedAt: 1, projectID: nil, inbox: true, readOnly: true),
        ]

        let groups = CodexWorkspaceGrouper.groups(threads: threads)
        XCTAssertEqual(groups.map(\.name), ["morphism", "portfolio"])
        XCTAssertEqual(groups[0].threads.map(\.id), ["m1", "m2"])
        XCTAssertEqual(groups[1].threads.map(\.id), ["p"])
        XCTAssertEqual(CodexWorkspaceGrouper.ungrouped(threads: threads).map(\.id), [])
    }

    func testChangeReducerRequestsSnapshotOnlyForNonSelfContainedChanges() {
        var state = UIStateReducer.State()
        let delivery = UIChange(cursor: 4, type: .deliveryChanged, data: .object(["id": .string("d"), "state": .string("acknowledged")]))
        XCTAssertFalse(UIStateReducer.reduce(delivery, into: &state))
        XCTAssertEqual(state.cursor, 4)
        XCTAssertEqual(state.deliveryState, "acknowledged")
        let simulator = UIChange(cursor: 5, type: .deliveryChanged, data: .object(["node": .string("desk-simulator"), "state": .string("failed")]))
        XCTAssertFalse(UIStateReducer.reduce(simulator, into: &state))
        XCTAssertEqual(state.deliveryState, "acknowledged")
        let session = UIChange(cursor: 6, type: .sessionChanged, data: .object(["command_id": .string("s")]))
        XCTAssertTrue(UIStateReducer.reduce(session, into: &state))
    }

    func testMenuAndWindowLifecycleRemainCompactAndIndependent() {
        XCTAssertEqual(MenuAction.allCases, [.toggleFocus, .openApp, .settings, .quitInterface])
        XCTAssertFalse(AppLifecyclePolicy.terminatesWhenLastWindowClosed)
        XCTAssertFalse(AppLifecyclePolicy.quitTerminatesDaemon)
        XCTAssertTrue(AppLifecyclePolicy.requestsMainWindowWhenReopened(hasVisibleWindows: false))
        XCTAssertFalse(AppLifecyclePolicy.requestsMainWindowWhenReopened(hasVisibleWindows: true))
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: true, hasApprovals: false), "Zero")
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: true, hasApprovals: true), "Zero •")
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: false, hasApprovals: true), "Zero offline •")
    }

    func testDeskStateIgnoresTheOfflineSimulatorWhenPhysicalDeskIsOnline() {
        let nodes = [
            NodeSummary(id: "desk-simulator", revoked: 0, capabilities: nil, lastSeen: nil, status: "OFFLINE"),
            NodeSummary(id: "desk-display-01", revoked: 0, capabilities: nil, lastSeen: nil, status: "ONLINE"),
        ]
        XCTAssertEqual(DeskStateResolver.resolve(nodes: nodes), "ONLINE")
        XCTAssertEqual(DeskStateResolver.resolve(nodes: Array(nodes.reversed())), "ONLINE")
        XCTAssertEqual(DeskStateResolver.resolve(nodes: [nodes[0]]), "OFFLINE")
    }

    func testDeliveryStateUsesNewestPhysicalDeskTraceInsteadOfSimulator() {
        let records = [
            delivery(id: "sim", node: "desk-simulator", state: "failed", committedAt: "2026-09-09T20:00:03Z"),
            delivery(id: "old", node: "desk-display-01", state: "retrying", committedAt: "2026-09-09T20:00:01Z"),
            delivery(id: "new", node: "desk-display-01", state: "acknowledged", committedAt: "2026-09-09T20:00:02Z"),
        ]
        XCTAssertEqual(DeliveryStateResolver.latestPhysical(in: records)?.id, "new")
        XCTAssertEqual(DeliveryStateResolver.latestPhysical(in: records)?.value.state, "acknowledged")
    }

    func testModelPreferencesUseOnlyAdvertisedModelEffortPairs() {
        let models = [
            CodexModelSummary(id: "luna", model: "gpt-5.6-luna", displayName: "Luna", hidden: false, defaultReasoningEffort: "medium", supportedReasoningEfforts: [.init(reasoningEffort: "low"), .init(reasoningEffort: "medium")]),
            CodexModelSummary(id: "astra", model: "gpt-6-astra", displayName: "Astra", hidden: false, defaultReasoningEffort: "low", supportedReasoningEfforts: [.init(reasoningEffort: "high")])
        ]
        XCTAssertEqual(ModelPreferenceNormalizer.normalize(.init(model: "gpt-6-astra", reasoning: "high"), models: models, fallback: .init(model: "gpt-5.6-luna", reasoning: "medium")), .init(model: "gpt-6-astra", reasoning: "high"))
        XCTAssertEqual(ModelPreferenceNormalizer.normalize(.init(model: "missing", reasoning: "ultra"), models: models, fallback: .init(model: "gpt-5.6-luna", reasoning: "medium")), .init(model: "gpt-5.6-luna", reasoning: "medium"))
        XCTAssertEqual(ModelPreferenceNormalizer.normalize(.init(model: "gpt-6-astra", reasoning: "ultra"), models: models, fallback: .init(model: "gpt-5.6-luna", reasoning: "medium")), .init(model: "gpt-6-astra", reasoning: "high"))
    }

    func testInspectorContextTracksTheSelectedPage() {
        let projectIDs: Set<String> = ["zero"]
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "thread:t", projectIDs: projectIDs), .task)
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "zero", projectIDs: projectIDs), .project)
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "skills", projectIDs: projectIDs), .skills)
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "attention", projectIDs: projectIDs), .attention)
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "activity", projectIDs: projectIDs), .activity)
        XCTAssertEqual(InspectorContextResolver.resolve(selection: "inbox", projectIDs: projectIDs), .inbox)
    }

    func testExternalTaskNeverFallsBackToFocusedRegisteredProject() {
        let external = CodexThreadSummary(id: "external", name: "External", preview: "", cwd: "/repo/other", model: nil, reasoningEffort: nil, status: .init(type: "idle", activeFlags: nil), createdAt: 1, updatedAt: 2, projectID: nil, inbox: true, readOnly: true)
        XCTAssertNil(SelectedProjectResolver.resolve(selection: "thread:external", threads: [external], projectIDs: ["zero"], focusedProjectID: "zero"))
        XCTAssertEqual(SelectedProjectResolver.resolve(selection: "zero", threads: [external], projectIDs: ["zero"], focusedProjectID: "zero"), "zero")
        XCTAssertEqual(SelectedProjectResolver.resolve(selection: "inbox", threads: [external], projectIDs: ["zero"], focusedProjectID: "zero"), "zero")
    }

    func testQueuedDeliveryShowsSavedWaitingAfterOneSecond() {
        XCTAssertEqual(DeliveryPresentation.message(state: "queued", ageMilliseconds: 999), "Saved")
        XCTAssertEqual(DeliveryPresentation.message(state: "queued", ageMilliseconds: 1_000), "Saved · waiting for desk")
        XCTAssertEqual(DeliveryPresentation.message(state: "acknowledged", ageMilliseconds: 5_000), "Desk acknowledged")
    }

    func testSelectedTaskContinuationNeverMutatesAnExternalActiveTask() {
        XCTAssertEqual(ThreadContinuationPlanner.action(thread: nil, activeTurnID: nil), .newThread)
        XCTAssertEqual(ThreadContinuationPlanner.action(thread: thread(status: "idle", readOnly: false), activeTurnID: nil), .resume(threadID: "t"))
        XCTAssertEqual(ThreadContinuationPlanner.action(thread: thread(status: "active", readOnly: false), activeTurnID: "u"), .steer(threadID: "t", turnID: "u"))
        XCTAssertEqual(ThreadContinuationPlanner.action(thread: thread(status: "active", readOnly: true), activeTurnID: "u"), .blocked)
        XCTAssertEqual(ThreadContinuationPlanner.action(thread: thread(status: "active", readOnly: false), activeTurnID: nil), .blocked)
    }

    private func thread(status: String, readOnly: Bool) -> CodexThreadSummary {
        CodexThreadSummary(id: "t", name: "Task", preview: "", cwd: "/repo", model: "gpt-5.6-sol", reasoningEffort: "medium", status: CodexThreadStatus(type: status, activeFlags: nil), createdAt: 1, updatedAt: 2, projectID: "zero", inbox: false, readOnly: readOnly)
    }

    private func delivery(id: String, node: String, state: String, committedAt: String) -> DeliveryRecord {
        DeliveryRecord(
            id: id,
            value: DeliveryTraceDTO(
                id: id,
                node: node,
                state: state,
                commandCommittedAt: committedAt,
                transportSentAt: nil,
                deviceRenderCompletedAt: nil,
                resultReceivedAt: nil,
                renderDurationMS: nil,
                revision: nil,
                attempt: 1
            )
        )
    }
}
