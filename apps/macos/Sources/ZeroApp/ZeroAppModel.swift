import AppKit
import Combine
import Foundation
import ZeroKit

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

    let socketPath: String
    private let client: ZeroAPIClient
    private var cursor: UInt64 = 0
    private var pending: PendingCommand?

    struct PendingCommand: Codable {
        let id: UUID
        let operation: String
        let body: [String: JSONValue]
    }

    init() {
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
    }

    var focus: FocusSession? { snapshot?.focus }
    var projects: [ProjectSummary] { snapshot?.projects ?? [] }
    var approvals: [ApprovalSummary] { snapshot?.pendingApprovals ?? [] }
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

    private func command(_ operation: String, body: [String: JSONValue] = [:]) async {
        guard !busy else { return }
        guard pending == nil else {
            error = "Resolve the pending action before another change."
            return
        }
        let command = PendingCommand(id: UUID(), operation: operation, body: body)
        pending = command
        if let data = try? JSONEncoder().encode(command) {
            UserDefaults.standard.set(data, forKey: "pending:" + socketPath)
        }
        await deliver(command)
    }

    private func deliver(_ command: PendingCommand) async {
        busy = true
        error = ""
        defer { busy = false }
        do {
            _ = try await client.command(id: command.id, operation: command.operation, body: command.body)
            pending = nil
            UserDefaults.standard.removeObject(forKey: "pending:" + socketPath)
            try await hydrate()
        } catch let runtimeError as ZeroError where runtimeError.rejected {
            pending = nil
            UserDefaults.standard.removeObject(forKey: "pending:" + socketPath)
            error = runtimeError.localizedDescription
        } catch {
            self.error = "Action not confirmed: \(error.localizedDescription). Retry keeps the same command identity."
        }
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
