import AppKit
import Combine
import Foundation
import ZeroKit
import ZeroVoice

@MainActor
final class ZeroAppModel: ObservableObject {
    @Published private(set) var snapshot: UISnapshot?
    @Published private(set) var connected = false
    @Published private(set) var deliveryState: String?
    @Published private(set) var deliveryObservedAt = Date()
    @Published private(set) var busy = false
    @Published var error = ""
    @Published var selectedSidebarID = "inbox"
    @Published var composer = ""
    @Published var inspectorVisible = true
    @Published private(set) var pendingProposal: String?
    @Published private(set) var voiceModelsReady = false
    @Published private(set) var voiceDownloadProgress: Double?
    @Published private(set) var voiceCapturing = false

    let socketPath: String
    private let client: ZeroAPIClient
    private var cursor: UInt64 = 0
    private var pending: PendingCommand?
    private let voiceTranscriber: LocalVoiceTranscriber
    private let voiceCapture: PushToTalkCapture
    private let voiceHUD: VoiceHUDController
    private var hotKey: GlobalPushToTalkHotKey?
    private var voiceDownloadTask: Task<Void, Never>?

    struct PendingCommand: Codable {
        let id: UUID
        let operation: String
        let body: [String: JSONValue]
    }

    init() {
        let transcriber = LocalVoiceTranscriber()
        voiceTranscriber = transcriber
        voiceCapture = PushToTalkCapture(transcriber: transcriber)
        voiceHUD = VoiceHUDController()
        let args = CommandLine.arguments
        if let index = args.firstIndex(of: "--socket"), index + 1 < args.count {
            socketPath = args[index + 1]
        } else {
            socketPath = NSHomeDirectory() + "/Library/Application Support/ProjectZero/zero.sock"
        }
        client = ZeroAPIClient(socketPath: socketPath)
        if let data = UserDefaults.standard.data(forKey: "pending:" + socketPath) {
            pending = try? JSONDecoder().decode(PendingCommand.self, from: data)
        }
        Task { [weak self] in await self?.runUpdates() }
        Task { [weak self] in
            guard let self else { return }
            do {
                try await voiceTranscriber.loadInstalled()
                voiceModelsReady = true
            } catch VoiceError.modelUnavailable {
                voiceModelsReady = false
            } catch {
                self.error = error.localizedDescription
            }
        }
        do {
            hotKey = try GlobalPushToTalkHotKey { [weak self] pressed in
                Task { @MainActor in await self?.setVoicePressed(pressed) }
            }
        } catch {
            self.error = error.localizedDescription
        }
    }

    var focus: FocusSession? { snapshot?.focus }
    var projects: [ProjectSummary] { snapshot?.projects ?? [] }
    var approvals: [ApprovalSummary] { snapshot?.pendingApprovals ?? [] }
    var threads: [CodexThreadSummary] { snapshot?.codex.threads ?? [] }
    var selectedThread: CodexThreadSummary? {
        guard selectedSidebarID.hasPrefix("thread:") else { return nil }
        return threads.first { "thread:\($0.id)" == selectedSidebarID }
    }
    var selectedProjectID: String? {
        if projects.contains(where: { $0.id == selectedSidebarID }) { return selectedSidebarID }
        if let project = selectedThread?.projectID { return project }
        return focus?.projectID
    }
    var deskState: String { snapshot?.nodes.first?.status ?? "OFFLINE" }
    var isDevelopmentProfile: Bool { !socketPath.hasSuffix("/Library/Application Support/ProjectZero/zero.sock") }

    func elapsed(at date: Date) -> Int64 {
        guard let focus else { return 0 }
        var elapsed = focus.elapsedMS
        if focus.state == "RUNNING", focus.sinceMS > 0 {
            elapsed += max(0, Int64(date.timeIntervalSince1970 * 1_000) - focus.sinceMS)
        }
        return elapsed
    }

    func toggleFocus() async {
        guard let focus, focus.state != "IDLE" else { return }
        await command(focus.state == "RUNNING" ? "session.pause" : "session.resume")
    }

    func start(projectID: String) async {
        await command("session.start", body: ["project_id": .string(projectID)])
    }

    func respond(to approval: ApprovalSummary, approve: Bool) async {
        await command(approve ? "approvals.approve" : "approvals.deny", body: ["id": .string(approval.id)])
    }

    func retryPending() async {
        guard let pending else { return }
        await deliver(pending)
    }

    func sendComposer() async {
        let text = composer.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        error = ""
        if pendingProposal == text {
            pendingProposal = nil
            await startSolTask(prompt: text)
            return
        }
        do {
            let decision = try await client.route(text: text, origin: "typed", projectID: selectedProjectID)
            switch decision.route {
            case "local_command":
                var body: [String: JSONValue] = [:]
                if let projectID = decision.projectID { body["project_id"] = .string(projectID) }
                if let operation = decision.operation, await command(operation, body: body) { composer = "" }
            case "coding_task":
                await startSolTask(prompt: decision.taskPrompt ?? text)
            case "coding_proposal":
                composer = decision.taskPrompt ?? text
                pendingProposal = composer
                error = "Review the editable proposal, then press Send again to confirm Sol."
            case "conversation":
                error = "Luna is visibly unavailable until the pinned App Server passes the isolation gate."
            default:
                error = "Choose a registered project or clarify the requested action."
            }
        } catch {
            self.error = error.localizedDescription
        }
    }

    func prepareVoiceModels() {
        guard voiceDownloadTask == nil else { return }
        voiceDownloadProgress = 0
        voiceDownloadTask = Task { [weak self] in
            guard let self else { return }
            do {
                try await voiceTranscriber.downloadAndLoad { [weak self] fraction in
                    Task { @MainActor in self?.voiceDownloadProgress = fraction }
                }
                voiceModelsReady = true
                voiceDownloadProgress = nil
            } catch is CancellationError {
                voiceDownloadProgress = nil
            } catch {
                self.error = error.localizedDescription
                voiceDownloadProgress = nil
            }
            voiceDownloadTask = nil
        }
    }

    func cancelVoiceModelDownload() {
        voiceDownloadTask?.cancel()
        voiceDownloadTask = nil
        voiceDownloadProgress = nil
    }

    func toggleVoiceButton() async { await setVoicePressed(!voiceCapturing) }

    private func setVoicePressed(_ pressed: Bool) async {
        if pressed {
            guard voiceModelsReady else {
                error = "Download the local voice model from Settings first. Typing remains available."
                return
            }
            guard !voiceCapturing else { return }
            do {
                try await voiceCapture.start()
                voiceCapturing = true
                voiceHUD.show()
            } catch {
                self.error = error.localizedDescription
            }
            return
        }
        guard voiceCapturing else { return }
        voiceHUD.hide()
        voiceCapturing = false
        do {
            let transcript = try await voiceCapture.stop()
            guard !transcript.isEmpty else { return }
            if let operation = SafeVoiceCommand.autoSendOperation(for: transcript) {
                _ = await command(operation)
            } else {
                composer = transcript
                pendingProposal = nil
            }
        } catch {
            self.error = error.localizedDescription
        }
    }

    @discardableResult private func command(_ operation: String, body: [String: JSONValue] = [:], id: UUID = UUID()) async -> Bool {
        guard !busy else { return false }
        guard pending == nil else {
            error = "Resolve the pending action before another change."
            return false
        }
        let command = PendingCommand(id: id, operation: operation, body: body)
        pending = command
        if let data = try? JSONEncoder().encode(command) {
            UserDefaults.standard.set(data, forKey: "pending:" + socketPath)
        }
        return await deliver(command)
    }

    @discardableResult private func deliver(_ command: PendingCommand) async -> Bool {
        busy = true
        error = ""
        defer { busy = false }
        do {
            _ = try await client.command(id: command.id, operation: command.operation, body: command.body)
            pending = nil
            UserDefaults.standard.removeObject(forKey: "pending:" + socketPath)
            try await hydrate()
            return true
        } catch let runtimeError as ZeroError where runtimeError.rejected {
            pending = nil
            UserDefaults.standard.removeObject(forKey: "pending:" + socketPath)
            error = runtimeError.localizedDescription
            return false
        } catch {
            self.error = "Action not confirmed: \(error.localizedDescription). Retry keeps the same command identity."
            return false
        }
    }

    private func startSolTask(prompt: String) async {
        guard let projectID = selectedProjectID, projects.contains(where: { $0.id == projectID }) else {
            error = "Select a registered project before starting Sol."
            return
        }
        let threadCommand = UUID()
        guard await command("codex.thread.start", body: ["project_id": .string(projectID), "workload": .string("sol_coding")], id: threadCommand) else { return }
        guard let thread = await completedOperation(threadCommand), case .object(let result)? = thread.result, case .string(let threadID)? = result["thread_id"] else { return }
        let turnCommand = UUID()
        guard await command("codex.turn.start", body: [
            "thread_id": .string(threadID), "prompt": .string(prompt), "workload": .string("sol_coding"),
            "project_id": .string(projectID), "confirmed": .bool(true), "origin": .string("typed")
        ], id: turnCommand) else { return }
        if await completedOperation(turnCommand) != nil {
            composer = ""
            pendingProposal = nil
        }
    }

    private func completedOperation(_ id: UUID) async -> CodexOperationDTO? {
        for _ in 0..<150 {
            do {
                let operation = try await client.codexOperation(id: id)
                switch operation.status {
                case "SUCCEEDED": return operation
                case "FAILED", "UNCERTAIN":
                    error = operation.error ?? "Codex operation \(operation.status.lowercased())."
                    return nil
                default: try await Task.sleep(for: .milliseconds(100))
                }
            } catch {
                self.error = error.localizedDescription
                return nil
            }
        }
        error = "Codex operation is still pending; its command identity has been retained."
        return nil
    }

    private func runUpdates() async {
        while !Task.isCancelled {
            do {
                try await hydrate()
                while !Task.isCancelled {
                    let batch = try await client.changes(after: cursor)
                    if batch.resync {
                        try await hydrate()
                        continue
                    }
                    var reducer = UIStateReducer.State()
                    var needsSnapshot = false
                    for change in batch.changes {
                        needsSnapshot = UIStateReducer.reduce(change, into: &reducer) || needsSnapshot
                    }
                    cursor = batch.cursor
                    if let state = reducer.deliveryState {
                        deliveryState = state
                        deliveryObservedAt = Date()
                    }
                    if needsSnapshot { try await hydrate() }
                }
            } catch {
                connected = false
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    private func hydrate() async throws {
        let value = try await client.snapshot()
        snapshot = value
        cursor = value.cursor
        deliveryState = value.deliveries.first?.value.state
        deliveryObservedAt = Date()
        connected = true
    }
}
