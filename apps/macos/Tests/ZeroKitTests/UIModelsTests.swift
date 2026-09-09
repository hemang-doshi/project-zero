import XCTest
@testable import ZeroKit

final class UIModelsTests: XCTestCase {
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

    func testLongPollPathIsBounded() {
        XCTAssertEqual(ZeroAPIClient.changesPath(after: 9, waitMilliseconds: 25_000), "ui/changes?after=9&wait_ms=25000")
        XCTAssertEqual(ZeroAPIClient.changesPath(after: 9, waitMilliseconds: 99_000), "ui/changes?after=9&wait_ms=25000")
    }
}
