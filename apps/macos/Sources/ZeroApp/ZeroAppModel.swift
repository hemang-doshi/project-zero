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
    @Published private(set) var threadDetail: CodexThreadDetail?
    @Published private(set) var threadSummaries: [CodexThreadSummary] = []
    @Published private(set) var conversationModel: String
    @Published private(set) var conversationReasoning: String
    @Published private(set) var executionModel: String
    @Published private(set) var executionReasoning: String

    let socketPath: String
    private let client: ZeroAPIClient
    private var cursor: UInt64 = 0
    private var pending: PendingCommand?
    private let voiceTranscriber: LocalVoiceTranscriber
    private let voiceCapture: PushToTalkCapture
    private let voiceHUD: VoiceHUDController
    private var hotKey: GlobalPushToTalkHotKey?
    private var voiceDownloadTask: Task<Void, Never>?
    private var updateTask: Task<Void, Never>?
    private var started = false

    struct PendingCommand: Codable {
        let id: UUID
        let operation: String
        let body: [String: JSONValue]
    }

    init() {
        let defaults = UserDefaults.standard
        conversationModel = defaults.string(forKey: "codex.conversation.model") ?? "gpt-5.6-luna"
        conversationReasoning = defaults.string(forKey: "codex.conversation.reasoning") ?? "medium"
        executionModel = defaults.string(forKey: "codex.execution.model") ?? "gpt-5.6-sol"
        executionReasoning = defaults.string(forKey: "codex.execution.reasoning") ?? "medium"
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
    }

    func start() {
        guard !started else { return }
        started = true
        updateTask = Task { [weak self] in await self?.runUpdates() }
        voiceModelsReady = voiceTranscriber.modelsInstalled()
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
    var skillSuggestions: [SkillCandidateDTO] { snapshot?.skillSuggestions ?? [] }
    var actionableSkills: [SkillCandidateDTO] { skillSuggestions.filter { $0.status == "SUGGESTED" || $0.status == "READY" } }
    var threads: [CodexThreadSummary] { threadSummaries }
    var latestDelivery: DeliveryTraceDTO? {
        guard let snapshot else { return nil }
        return DeliveryStateResolver.latestPhysical(in: snapshot.deliveries)?.value
    }
    var availableModels: [CodexModelSummary] {
        (snapshot?.codex.models ?? []).filter { !$0.hidden }
    }
    var inspectorContext: InspectorContext {
        InspectorContextResolver.resolve(selection: selectedSidebarID, projectIDs: Set(projects.map(\.id)))
    }
    var selectedProject: ProjectSummary? {
        guard let selectedProjectID else { return nil }
        return projects.first { $0.id == selectedProjectID }
    }
    var selectedThread: CodexThreadSummary? {
        guard selectedSidebarID.hasPrefix("thread:") else { return nil }
        return threads.first { "thread:\($0.id)" == selectedSidebarID }
    }
    var selectedProjectID: String? {
        if projects.contains(where: { $0.id == selectedSidebarID }) { return selectedSidebarID }
        if let project = selectedThread?.projectID { return project }
        return focus?.projectID
    }
    var deskState: String { DeskStateResolver.resolve(nodes: snapshot?.nodes ?? []) }
    var isDevelopmentProfile: Bool { !socketPath.hasSuffix("/Library/Application Support/ProjectZero/zero.sock") }

    func reasoningOptions(for model: String) -> [String] {
        availableModels.first(where: { $0.model == model })?.supportedReasoningEfforts.map(\.reasoningEffort) ?? []
    }

    func displayName(for model: String) -> String {
        availableModels.first(where: { $0.model == model })?.displayName ?? model
    }

    func selectConversationModel(_ value: String) {
        let choice = normalizedChoice(model: value, reasoning: conversationReasoning, fallbackModel: "gpt-5.6-luna")
        conversationModel = choice.model
        conversationReasoning = choice.reasoning
        persistModelPreferences()
    }

    func selectConversationReasoning(_ value: String) {
        let choice = normalizedChoice(model: conversationModel, reasoning: value, fallbackModel: "gpt-5.6-luna")
        conversationModel = choice.model
        conversationReasoning = choice.reasoning
        persistModelPreferences()
    }

    func selectExecutionModel(_ value: String) {
        let choice = normalizedChoice(model: value, reasoning: executionReasoning, fallbackModel: "gpt-5.6-sol")
        executionModel = choice.model
        executionReasoning = choice.reasoning
        persistModelPreferences()
    }

    func selectExecutionReasoning(_ value: String) {
        let choice = normalizedChoice(model: executionModel, reasoning: value, fallbackModel: "gpt-5.6-sol")
        executionModel = choice.model
        executionReasoning = choice.reasoning
        persistModelPreferences()
    }

    func loadSelectedThread() async {
        guard let thread = selectedThread else {
            threadDetail = nil
            return
        }
        do {
            threadDetail = try await client.codexThread(id: thread.id)
        } catch {
            threadDetail = nil
            self.error = error.localizedDescription
        }
    }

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
        if approval.source == "codex" {
            await command("codex.approval.respond", body: ["approval_id": .string(approval.id), "decision": .string(approve ? "approve" : "deny")])
        } else {
            await command(approve ? "approvals.approve" : "approvals.deny", body: ["id": .string(approval.id)])
        }
    }

    func startEvolution(_ candidate: SkillCandidateDTO) async {
        await command("skill.evolution.start", body: ["candidate_id": .string(candidate.id), "approved": .bool(true), "budget": .number(12)])
    }

    func activate(_ candidate: SkillCandidateDTO) async {
        await command("skill.candidate.activate", body: ["candidate_id": .string(candidate.id), "confirmed": .bool(true)])
    }

    func reject(_ candidate: SkillCandidateDTO) async {
        await command("skill.candidate.reject", body: ["candidate_id": .string(candidate.id)])
    }

    func rollback(_ candidate: SkillCandidateDTO) async {
        await command("skill.candidate.rollback", body: ["candidate_id": .string(candidate.id), "confirmed": .bool(true)])
    }

    func promoteGlobal(_ candidate: SkillCandidateDTO) async {
        await command("skill.candidate.promote_global", body: ["candidate_id": .string(candidate.id), "confirmed": .bool(true)])
    }

    func cancelEvolution(_ candidate: SkillCandidateDTO) async {
        guard let threadID = candidate.threadID, let turnID = candidate.turnID else { return }
        await command("codex.turn.interrupt", body: ["thread_id": .string(threadID), "turn_id": .string(turnID)])
    }

    func retryPending() async {
        guard let pending else { return }
        await deliver(pending)
    }

    func confirmProposal() async { await sendComposer() }

    func dismissProposal() {
        pendingProposal = nil
        error = ""
    }

    func interruptSelectedTask() async {
        guard let thread = selectedThread, !thread.readOnly, let turnID = threadDetail?.activeTurnID else { return }
        if await command("codex.turn.interrupt", body: ["thread_id": .string(thread.id), "turn_id": .string(turnID)]) {
            await loadSelectedThread()
        }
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
                if await !voiceTranscriber.loaded {
                    try await voiceTranscriber.loadInstalled()
                }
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
        let action = ThreadContinuationPlanner.action(thread: selectedThread, activeTurnID: threadDetail?.activeTurnID)
        if case .blocked = action {
            error = selectedThread?.readOnly == true ? "This externally active Codex task is read-only in Project Zero." : "The active turn is not yet available; refresh before steering it."
            return
        }
        if case .steer(let threadID, let turnID) = action {
            let steerCommand = UUID()
            guard await command("codex.turn.steer", body: ["thread_id": .string(threadID), "turn_id": .string(turnID), "prompt": .string(prompt)], id: steerCommand) else { return }
            if await completedOperation(steerCommand) != nil {
                composer = ""
                pendingProposal = nil
                await loadSelectedThread()
            }
            return
        }
        let threadCommand = UUID()
        var threadBody: [String: JSONValue] = [
            "project_id": .string(projectID), "workload": .string("sol_coding"),
            "model": .string(executionModel), "reasoning": .string(executionReasoning)
        ]
        if case .resume(let existingID) = action { threadBody["thread_id"] = .string(existingID) }
        guard await command("codex.thread.start", body: threadBody, id: threadCommand) else { return }
        guard let thread = await completedOperation(threadCommand), case .object(let result)? = thread.result, case .string(let threadID)? = result["thread_id"] else { return }
        let turnCommand = UUID()
        guard await command("codex.turn.start", body: [
            "thread_id": .string(threadID), "prompt": .string(prompt), "workload": .string("sol_coding"),
            "project_id": .string(projectID), "confirmed": .bool(true), "origin": .string("typed"),
            "model": .string(executionModel), "reasoning": .string(executionReasoning)
        ], id: turnCommand) else { return }
        if await completedOperation(turnCommand) != nil {
            composer = ""
            pendingProposal = nil
            selectedSidebarID = "thread:\(threadID)"
            await loadSelectedThread()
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
                await refreshThreads()
                while !Task.isCancelled {
                    let batch = try await client.changes(after: cursor)
                    if batch.resync {
                        try await hydrate()
                        await refreshThreads()
                        continue
                    }
                    var reducer = UIStateReducer.State()
                    var needsSnapshot = false
                    var needsThreadRefresh = false
                    for change in batch.changes {
                        needsSnapshot = UIStateReducer.reduce(change, into: &reducer) || needsSnapshot
                        needsThreadRefresh = change.type == .codexThreadChanged || change.type == .codexTurnChanged || needsThreadRefresh
                    }
                    cursor = batch.cursor
                    if let state = reducer.deliveryState {
                        deliveryState = state
                        deliveryObservedAt = Date()
                    }
                    if needsSnapshot {
                        try await hydrate()
                        await loadSelectedThread()
                    }
                    if needsThreadRefresh {
                        await refreshThreads()
                    }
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
        if !value.codex.threads.isEmpty {
            threadSummaries = value.codex.threads
        }
        normalizeModelPreferences()
        cursor = value.cursor
        deliveryState = DeliveryStateResolver.latestPhysical(in: value.deliveries)?.value.state
        deliveryObservedAt = Date()
        connected = true
    }

    private func refreshThreads() async {
        do {
            threadSummaries = try await client.codexThreads()
        } catch {
            self.error = "Codex tasks unavailable: \(error.localizedDescription)"
        }
    }

    private func normalizedChoice(model: String, reasoning: String, fallbackModel: String) -> CodexModelChoice {
        ModelPreferenceNormalizer.normalize(
            CodexModelChoice(model: model, reasoning: reasoning),
            models: availableModels,
            fallback: CodexModelChoice(model: fallbackModel, reasoning: "medium")
        )
    }

    private func normalizeModelPreferences() {
        let conversation = normalizedChoice(model: conversationModel, reasoning: conversationReasoning, fallbackModel: "gpt-5.6-luna")
        let execution = normalizedChoice(model: executionModel, reasoning: executionReasoning, fallbackModel: "gpt-5.6-sol")
        conversationModel = conversation.model
        conversationReasoning = conversation.reasoning
        executionModel = execution.model
        executionReasoning = execution.reasoning
        persistModelPreferences()
    }

    private func persistModelPreferences() {
        let defaults = UserDefaults.standard
        defaults.set(conversationModel, forKey: "codex.conversation.model")
        defaults.set(conversationReasoning, forKey: "codex.conversation.reasoning")
        defaults.set(executionModel, forKey: "codex.execution.model")
        defaults.set(executionReasoning, forKey: "codex.execution.reasoning")
    }
}
