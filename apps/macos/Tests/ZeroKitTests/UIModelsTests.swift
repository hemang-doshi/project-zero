import XCTest
@testable import ZeroKit

final class UIModelsTests: XCTestCase {
    func testDormantCodexTaskIsPresentedAsIdleInsteadOfNotLoaded() throws {
        let status = try JSONDecoder().decode(CodexThreadStatus.self, from: Data(#"{"type":"notLoaded"}"#.utf8))
        XCTAssertEqual(status.displayName, "Idle")
    }

    func testSnapshotAndChangesIgnoreUnknownJSONFields() throws {
        let snapshotJSON = Data(#"{"cursor":7,"release":{"version":"0.3.0","build":"0.3.0-1","protocols":["0.1"],"render_schemas":["0.2"],"database_version":2},"focus":{"id":"s","project_id":"p","project":"Zero","state":"RUNNING","elapsed_ms":360000000,"since_ms":1,"revision":4},"projects":[],"nodes":[],"deliveries":[],"pending_approvals":[],"codex":{"authentication":"chatgpt","api_key":false,"models":[],"threads":[],"future":true},"skill_suggestions":[],"future_root":"ignored"}"#.utf8)
        let snapshot = try ZeroAPIClient.decode(UISnapshot.self, from: snapshotJSON)
        XCTAssertEqual(snapshot.cursor, 7)
        XCTAssertEqual(snapshot.focus.elapsedMS, 360_000_000)
        XCTAssertEqual(snapshot.codex.authentication, "chatgpt")

        let changesJSON = Data(#"{"cursor":8,"resync":false,"changes":[{"cursor":8,"type":"session.changed","data":{"future":true},"new_field":42}],"future":"ignored"}"#.utf8)
        let batch = try ZeroAPIClient.decode(UIChangeBatch.self, from: changesJSON)
        XCTAssertEqual(batch.changes.first?.type, .sessionChanged)
        XCTAssertEqual(batch.cursor, 8)
    }

    func testSnapshotDecodesDurableCodexApproval() throws {
        let data = Data(#"{"cursor":1,"release":{"version":"0.3.0","build":"0.3.0-1","protocols":["0.1"],"render_schemas":["0.2"],"database_version":2},"focus":{"project":"","state":"IDLE","elapsed_ms":0,"since_ms":0,"revision":0},"projects":[],"nodes":[],"deliveries":[],"pending_approvals":[{"source":"codex","id":"a","method":"item/fileChange/requestApproval","thread_id":"t","turn_id":"u","item_id":"i","summary":"write file","status":"PENDING","created_at":"2026-09-09T14:00:00Z"}],"codex":{"authentication":"chatgpt","api_key":false,"models":[],"threads":[]},"skill_suggestions":[]}"#.utf8)
        let approval = try JSONDecoder().decode(UISnapshot.self, from: data).pendingApprovals.first
        XCTAssertEqual(approval?.source, "codex")
        XCTAssertEqual(approval?.method, "item/fileChange/requestApproval")
        XCTAssertEqual(approval?.summary, "write file")
    }

    func testLongPollPathIsBounded() {
        XCTAssertEqual(ZeroAPIClient.changesPath(after: 9, waitMilliseconds: 25_000), "ui/changes?after=9&wait_ms=25000")
        XCTAssertEqual(ZeroAPIClient.changesPath(after: 9, waitMilliseconds: 99_000), "ui/changes?after=9&wait_ms=25000")
    }

    func testThreadDetailDecodesNormalizedNarrativeActivity() throws {
        let data = Data(#"{"thread":{"id":"t","name":"Task","preview":"","cwd":"/repo","status":{"type":"active"},"createdAt":1,"updatedAt":2,"project_id":"zero","inbox":false,"read_only":false},"read_only":false,"turns":[{"id":"u","status":"inProgress"}],"turns_next_cursor":"next","items":[],"activities":[{"id":"cmd","kind":"commandExecution","title":"Command completed","detail":"go test ./...","status":"completed","duration_ms":1250,"raw":{"future":true}},{"kind":"unknown","title":"Unsupported Codex item","raw":{"type":"futureItem"}}],"items_next_cursor":""}"#.utf8)
        let detail = try ZeroAPIClient.decode(CodexThreadDetail.self, from: data)
        XCTAssertEqual(detail.activeTurnID, "u")
        XCTAssertEqual(detail.activities.first?.title, "Command completed")
        XCTAssertEqual(detail.activities.first?.durationMS, 1250)
        XCTAssertNil(detail.activities.last?.id)
        XCTAssertFalse(detail.readOnly)
    }
}
