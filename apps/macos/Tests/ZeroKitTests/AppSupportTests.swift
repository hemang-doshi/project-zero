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

    func testChangeReducerRequestsSnapshotOnlyForNonSelfContainedChanges() {
        var state = UIStateReducer.State()
        let delivery = UIChange(cursor: 4, type: .deliveryChanged, data: .object(["id": .string("d"), "state": .string("acknowledged")]))
        XCTAssertFalse(UIStateReducer.reduce(delivery, into: &state))
        XCTAssertEqual(state.cursor, 4)
        XCTAssertEqual(state.deliveryState, "acknowledged")
        let session = UIChange(cursor: 5, type: .sessionChanged, data: .object(["command_id": .string("s")]))
        XCTAssertTrue(UIStateReducer.reduce(session, into: &state))
    }

    func testMenuAndWindowLifecycleRemainCompactAndIndependent() {
        XCTAssertEqual(MenuAction.allCases, [.toggleFocus, .openApp, .settings, .quitInterface])
        XCTAssertFalse(AppLifecyclePolicy.terminatesWhenLastWindowClosed)
        XCTAssertFalse(AppLifecyclePolicy.quitTerminatesDaemon)
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: true, hasApprovals: false), "Zero")
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: true, hasApprovals: true), "Zero •")
        XCTAssertEqual(MenuBarLabelPresentation.title(connected: false, hasApprovals: true), "Zero offline •")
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
}
