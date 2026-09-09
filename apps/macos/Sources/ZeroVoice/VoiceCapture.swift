import AVFoundation
import FluidAudio
import Foundation

public enum VoiceError: LocalizedError {
    case microphoneDenied
    case modelUnavailable
    case alreadyCapturing
    case conversionFailed

    public var errorDescription: String? {
        switch self {
        case .microphoneDenied: "Microphone permission was denied. Typing remains available."
        case .modelUnavailable: "Local Parakeet Unified models are not installed."
        case .alreadyCapturing: "Push-to-talk is already active."
        case .conversionFailed: "Microphone audio could not be converted in memory."
        }
    }
}

public enum VoicePaths {
    public static func modelDirectory(applicationSupport: URL? = nil) -> URL {
        let root = applicationSupport ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        return root.appendingPathComponent("ProjectZero/models", isDirectory: true)
    }

    public static func modelCacheDirectory(applicationSupport: URL? = nil) -> URL {
        modelDirectory(applicationSupport: applicationSupport)
            .appendingPathComponent("parakeet-unified-en-0.6b", isDirectory: true)
    }
}

public enum VoiceModelInstallation {
    public static let requiredAssets = [
        "parakeet_unified_encoder_streaming_70_13_13_int8.mlmodelc",
        "parakeet_unified_decoder.mlmodelc",
        "parakeet_unified_joint_decision_single_step.mlmodelc",
        "config.json",
        "vocab.json",
    ]

    public static func isComplete(at cache: URL) -> Bool {
        requiredAssets.allSatisfy {
            FileManager.default.fileExists(atPath: cache.appendingPathComponent($0).path)
        }
    }
}

public enum SafeVoiceCommand {
    public static func autoSendOperation(for transcript: String) -> String? {
        switch transcript.lowercased().trimmingCharacters(in: .whitespacesAndNewlines) {
        case "pause", "pause focus": "session.pause"
        case "resume", "resume focus": "session.resume"
        default: nil
        }
    }
}

public actor LocalVoiceTranscriber {
    private let manager: StreamingUnifiedAsrManager
    private let modelsDirectory: URL
    public private(set) var loaded = false

    public init(modelsDirectory: URL = VoicePaths.modelDirectory()) {
        self.modelsDirectory = modelsDirectory
        self.manager = StreamingUnifiedAsrManager()
    }

    /// This is called only from the explicit first-use model action.
    public func downloadAndLoad(progress: @escaping @Sendable (Double) -> Void) async throws {
        try Task.checkCancellation()
        try FileManager.default.createDirectory(at: modelsDirectory, withIntermediateDirectories: true)
        try await manager.loadModels(to: modelsDirectory) { update in progress(update.fractionCompleted) }
        try Task.checkCancellation()
        loaded = true
    }

    public func loadInstalled() async throws {
        let cache = modelsDirectory.appendingPathComponent("parakeet-unified-en-0.6b", isDirectory: true)
        guard VoiceModelInstallation.isComplete(at: cache) else { throw VoiceError.modelUnavailable }
        try await manager.loadModels(from: cache)
        loaded = true
    }

    public nonisolated func modelsInstalled() -> Bool {
        VoiceModelInstallation.isComplete(at: modelsDirectory.appendingPathComponent("parakeet-unified-en-0.6b", isDirectory: true))
    }

    public func reset() async throws {
        guard loaded else { throw VoiceError.modelUnavailable }
        try await manager.reset()
    }

    public func append(_ buffer: SendablePCMBuffer) async throws {
        guard loaded else { throw VoiceError.modelUnavailable }
        try await manager.appendAudio(buffer.value)
        try await manager.processBufferedAudio()
    }

    public func finish() async throws -> String {
        guard loaded else { throw VoiceError.modelUnavailable }
        return try await manager.finish().trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

public final class SendablePCMBuffer: @unchecked Sendable {
    public let value: AVAudioPCMBuffer
    public init(_ value: AVAudioPCMBuffer) { self.value = value }
}

/// Owns all state touched by AVAudioEngine's realtime callback. Keeping this
/// outside PushToTalkCapture's MainActor isolation prevents Swift 6 from
/// trapping when Core Audio invokes the tap on its private queue.
final class VoiceAudioTapPipeline: @unchecked Sendable {
    private let converter: AVAudioConverter
    private let targetFormat: AVAudioFormat
    private let queue = DispatchQueue(label: "dev.projectzero.voice.audio")
    private let sink: @Sendable (SendablePCMBuffer) async -> Void

    init(sourceFormat: AVAudioFormat, targetFormat: AVAudioFormat, sink: @escaping @Sendable (SendablePCMBuffer) async -> Void) {
        converter = AVAudioConverter(from: sourceFormat, to: targetFormat)!
        self.targetFormat = targetFormat
        self.sink = sink
    }

    func receive(_ input: AVAudioPCMBuffer) {
        guard let converted = Self.convert(input, with: converter, target: targetFormat) else { return }
        let boxed = SendablePCMBuffer(converted)
        queue.async { [sink] in
            let done = DispatchSemaphore(value: 0)
            Task.detached { await sink(boxed); done.signal() }
            done.wait()
        }
    }

    func drain() async {
        await withCheckedContinuation { continuation in
            queue.async { continuation.resume() }
        }
    }

    private static func convert(_ input: AVAudioPCMBuffer, with converter: AVAudioConverter, target: AVAudioFormat) -> AVAudioPCMBuffer? {
        let ratio = target.sampleRate / input.format.sampleRate
        let capacity = AVAudioFrameCount(Double(input.frameLength) * ratio) + 1
        guard let output = AVAudioPCMBuffer(pcmFormat: target, frameCapacity: capacity) else { return nil }
        var supplied = false
        var error: NSError?
        let status = converter.convert(to: output, error: &error) { _, state in
            if supplied {
                state.pointee = .noDataNow
                return nil
            }
            supplied = true
            state.pointee = .haveData
            return input
        }
        return (status == .haveData || status == .inputRanDry) && error == nil ? output : nil
    }
}

nonisolated func makeVoiceAudioTapBlock(pipeline: VoiceAudioTapPipeline) -> AVAudioNodeTapBlock {
    { buffer, _ in pipeline.receive(buffer) }
}

@MainActor
public final class PushToTalkCapture {
    private let engine = AVAudioEngine()
    private let transcriber: LocalVoiceTranscriber
    private var audioPipeline: VoiceAudioTapPipeline?
    private var capturing = false

    public init(transcriber: LocalVoiceTranscriber) { self.transcriber = transcriber }

    public func requestMicrophonePermission() async -> Bool {
        switch AVCaptureDevice.authorizationStatus(for: .audio) {
        case .authorized: true
        case .notDetermined: await AVCaptureDevice.requestAccess(for: .audio)
        default: false
        }
    }

    public func start() async throws {
        guard !capturing else { throw VoiceError.alreadyCapturing }
        guard await requestMicrophonePermission() else { throw VoiceError.microphoneDenied }
        try await transcriber.reset()
        let input = engine.inputNode
        let sourceFormat = input.outputFormat(forBus: 0)
        let targetFormat = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 16_000, channels: 1, interleaved: false)!
        guard AVAudioConverter(from: sourceFormat, to: targetFormat) != nil else { throw VoiceError.conversionFailed }
        let pipeline = VoiceAudioTapPipeline(sourceFormat: sourceFormat, targetFormat: targetFormat) { [transcriber] buffer in
            try? await transcriber.append(buffer)
        }
        audioPipeline = pipeline
        input.installTap(onBus: 0, bufferSize: 2_048, format: sourceFormat, block: makeVoiceAudioTapBlock(pipeline: pipeline))
        engine.prepare()
        try engine.start()
        capturing = true
    }

    public func stop() async throws -> String {
        guard capturing else { return "" }
        engine.stop()
        engine.inputNode.removeTap(onBus: 0)
        capturing = false
        await audioPipeline?.drain()
        audioPipeline = nil
        return try await transcriber.finish()
    }

    public func cancel() {
        if capturing {
            engine.stop()
            engine.inputNode.removeTap(onBus: 0)
            capturing = false
            audioPipeline = nil
        }
    }
}
