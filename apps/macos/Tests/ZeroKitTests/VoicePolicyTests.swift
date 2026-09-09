import Foundation
import XCTest
@testable import ZeroVoice

final class VoicePolicyTests: XCTestCase {
    func testOnlyExactReversibleCommandsAutoSend() {
        XCTAssertEqual(SafeVoiceCommand.autoSendOperation(for: " Pause focus "), "session.pause")
        XCTAssertEqual(SafeVoiceCommand.autoSendOperation(for: "resume"), "session.resume")
        XCTAssertNil(SafeVoiceCommand.autoSendOperation(for: "end focus"))
        XCTAssertNil(SafeVoiceCommand.autoSendOperation(for: "Codex fix the tests"))
        XCTAssertNil(SafeVoiceCommand.autoSendOperation(for: "pause focus and delete it"))
    }

    func testModelsLiveOnlyUnderProjectZeroApplicationSupport() {
        let root = URL(fileURLWithPath: "/private/test-support", isDirectory: true)
        XCTAssertEqual(VoicePaths.modelDirectory(applicationSupport: root).path, "/private/test-support/ProjectZero/models")
    }
}
