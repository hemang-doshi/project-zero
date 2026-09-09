import Foundation
import AVFoundation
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
        XCTAssertEqual(VoicePaths.modelCacheDirectory(applicationSupport: root).path, "/private/test-support/ProjectZero/models/parakeet-unified-en-0.6b")
    }

    func testInstalledModelRequiresEveryRuntimeAsset() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        let cache = VoicePaths.modelCacheDirectory(applicationSupport: root)
        try FileManager.default.createDirectory(at: cache, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: root) }

        XCTAssertFalse(VoiceModelInstallation.isComplete(at: cache))
        for asset in VoiceModelInstallation.requiredAssets {
            let url = cache.appendingPathComponent(asset)
            if asset.hasSuffix(".mlmodelc") {
                try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
            } else {
                XCTAssertTrue(FileManager.default.createFile(atPath: url.path, contents: Data("fixture".utf8)))
            }
        }
        XCTAssertTrue(VoiceModelInstallation.isComplete(at: cache))
        try FileManager.default.removeItem(at: cache.appendingPathComponent(VoiceModelInstallation.requiredAssets[0]))
        XCTAssertFalse(VoiceModelInstallation.isComplete(at: cache))
    }

    func testAudioTapBlockCanRunOnARealtimeStyleBackgroundQueue() async throws {
        let source = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 48_000, channels: 1, interleaved: false)!
        let target = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 16_000, channels: 1, interleaved: false)!
        let input = AVAudioPCMBuffer(pcmFormat: source, frameCapacity: 480)!
        input.frameLength = 480
        let received = expectation(description: "converted audio delivered")
        let pipeline = VoiceAudioTapPipeline(sourceFormat: source, targetFormat: target) { buffer in
            XCTAssertGreaterThan(buffer.value.frameLength, 0)
            received.fulfill()
        }
        let tap = makeVoiceAudioTapBlock(pipeline: pipeline)

        DispatchQueue.global(qos: .userInteractive).async {
            tap(input, AVAudioTime(sampleTime: 0, atRate: 48_000))
        }

        await fulfillment(of: [received], timeout: 2)
    }
}
