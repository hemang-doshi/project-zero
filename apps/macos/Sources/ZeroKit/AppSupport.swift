import Foundation

public enum FocusDurationFormatter {
    public static func string(milliseconds: Int64) -> String {
        let seconds = max(0, milliseconds / 1_000)
        return String(format: "%d:%02d:%02d", seconds / 3_600, (seconds / 60) % 60, seconds % 60)
    }
}

public struct SidebarItem: Equatable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let subtitle: String?
    public let badge: Int?
}

public struct SidebarGroup: Equatable, Identifiable, Sendable {
    public var id: String { title }
    public let title: String
    public let items: [SidebarItem]
}

public struct CodexWorkspaceGroup: Identifiable, Sendable {
    public var id: String { path }
    public let name: String
    public let path: String
    public let threads: [CodexThreadSummary]
}

public enum CodexWorkspaceGrouper {
    public static func groups(threads: [CodexThreadSummary]) -> [CodexWorkspaceGroup] {
        Dictionary(grouping: threads.filter { $0.projectID == nil && !$0.cwd.isEmpty }, by: \.cwd)
            .map { path, tasks in
                CodexWorkspaceGroup(
                    name: URL(fileURLWithPath: path).lastPathComponent,
                    path: path,
                    threads: tasks.sorted { $0.updatedAt > $1.updatedAt }
                )
            }
            .sorted {
                let order = $0.name.localizedCaseInsensitiveCompare($1.name)
                return order == .orderedSame ? $0.path < $1.path : order == .orderedAscending
            }
    }

    public static func ungrouped(threads: [CodexThreadSummary]) -> [CodexThreadSummary] {
        threads.filter { $0.projectID == nil && $0.cwd.isEmpty }
            .sorted { $0.updatedAt > $1.updatedAt }
    }
}

public enum SelectedProjectResolver {
    public static func resolve(
        selection: String,
        threads: [CodexThreadSummary],
        projectIDs: Set<String>,
        focusedProjectID: String?
    ) -> String? {
        if projectIDs.contains(selection) { return selection }
        if selection.hasPrefix("thread:") {
            return threads.first { "thread:\($0.id)" == selection }?.projectID
        }
        return focusedProjectID
    }
}

public enum SidebarGrouper {
    public static func groups(projects: [ProjectSummary], threads: [CodexThreadSummary] = [], attentionCount: Int) -> [SidebarGroup] {
        var personalItems = [
            SidebarItem(id: "inbox", title: "Inbox", subtitle: "General conversation", badge: nil),
            SidebarItem(id: "attention", title: "Needs attention", subtitle: nil, badge: attentionCount > 0 ? attentionCount : nil)
        ]
        personalItems.append(contentsOf: threads.filter(\.inbox).map { SidebarItem(id: "thread:\($0.id)", title: "↳ " + ($0.name ?? $0.preview), subtitle: $0.status.displayName, badge: nil) })
        let personal = SidebarGroup(title: "PERSONAL", items: personalItems)
        var projectItems: [SidebarItem] = []
        for project in projects.filter({ !$0.removed }).sorted(by: { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }) {
            projectItems.append(SidebarItem(id: project.id, title: project.name, subtitle: project.path, badge: nil))
            projectItems.append(contentsOf: threads.filter { $0.projectID == project.id }.map {
                SidebarItem(id: "thread:\($0.id)", title: "↳ " + ($0.name ?? $0.preview), subtitle: $0.readOnly ? "Read-only · \($0.status.displayName)" : $0.status.displayName, badge: nil)
            })
        }
        let library = SidebarGroup(title: "LIBRARY", items: [
            SidebarItem(id: "skills", title: "Skills", subtitle: "Evidence-led improvements", badge: nil),
            SidebarItem(id: "activity", title: "Activity", subtitle: nil, badge: nil)
        ])
        return [personal, SidebarGroup(title: "PROJECTS", items: projectItems), library]
    }
}

public enum UIStateReducer {
    public struct State: Equatable, Sendable {
        public var cursor: UInt64 = 0
        public var deliveryState: String?
        public init() {}
    }

    @discardableResult public static func reduce(_ change: UIChange, into state: inout State) -> Bool {
        state.cursor = change.cursor
        if change.type == .deliveryChanged, case .object(let object) = change.data, case .string(let deliveryState)? = object["state"] {
            if case .string("desk-simulator")? = object["node"] { return false }
            state.deliveryState = deliveryState
            return false
        }
        return true
    }
}

public enum MenuAction: CaseIterable, Equatable, Sendable {
    case toggleFocus, openApp, settings, quitInterface
}

public enum AppLifecyclePolicy {
    public static let terminatesWhenLastWindowClosed = false
    public static let quitTerminatesDaemon = false

    public static func requestsMainWindowWhenReopened(hasVisibleWindows: Bool) -> Bool {
        !hasVisibleWindows
    }
}

public struct CodexModelChoice: Equatable, Sendable {
    public let model: String
    public let reasoning: String

    public init(model: String, reasoning: String) {
        self.model = model
        self.reasoning = reasoning
    }
}

public enum ModelPreferenceNormalizer {
    public static func normalize(
        _ choice: CodexModelChoice,
        models: [CodexModelSummary],
        fallback: CodexModelChoice
    ) -> CodexModelChoice {
        let visible = models.filter { !$0.hidden }
        if let selected = visible.first(where: { $0.model == choice.model }) {
            return normalized(choice, for: selected)
        }
        if let fallbackModel = visible.first(where: { $0.model == fallback.model }) {
            return normalized(fallback, for: fallbackModel)
        }
        guard let first = visible.first else { return fallback }
        return normalized(
            CodexModelChoice(model: first.model, reasoning: first.defaultReasoningEffort),
            for: first
        )
    }

    private static func normalized(_ choice: CodexModelChoice, for model: CodexModelSummary) -> CodexModelChoice {
        let supported = model.supportedReasoningEfforts.map(\.reasoningEffort)
        if supported.contains(choice.reasoning) { return choice }
        let reasoning = supported.contains(model.defaultReasoningEffort)
            ? model.defaultReasoningEffort
            : supported.first ?? model.defaultReasoningEffort
        return CodexModelChoice(model: model.model, reasoning: reasoning)
    }
}

public enum InspectorContext: Equatable, Sendable {
    case task, project, inbox, attention, skills, activity
}

public enum InspectorContextResolver {
    public static func resolve(selection: String, projectIDs: Set<String>) -> InspectorContext {
        if selection.hasPrefix("thread:") { return .task }
        if projectIDs.contains(selection) { return .project }
        switch selection {
        case "attention": return .attention
        case "skills": return .skills
        case "activity": return .activity
        default: return .inbox
        }
    }
}

public enum MenuBarLabelPresentation {
    public static func title(connected: Bool, hasApprovals: Bool) -> String {
        (connected ? "Zero" : "Zero offline") + (hasApprovals ? " •" : "")
    }
}

public enum DeskStateResolver {
    public static func resolve(nodes: [NodeSummary]) -> String {
        let physical = nodes.filter { $0.id != "desk-simulator" }
        if physical.contains(where: { $0.status == "ONLINE" }) { return "ONLINE" }
        if let status = physical.first?.status { return status }
        if nodes.contains(where: { $0.status == "ONLINE" }) { return "ONLINE" }
        return nodes.first?.status ?? "OFFLINE"
    }
}

public enum DeliveryStateResolver {
    public static func latestPhysical(in deliveries: [DeliveryRecord]) -> DeliveryRecord? {
        deliveries
            .filter { $0.value.node != "desk-simulator" }
            .max { lhs, rhs in
                if lhs.value.commandCommittedAt == rhs.value.commandCommittedAt {
                    return lhs.id < rhs.id
                }
                return lhs.value.commandCommittedAt < rhs.value.commandCommittedAt
            }
    }
}

public enum ThreadContinuationAction: Equatable, Sendable {
    case newThread
    case resume(threadID: String)
    case steer(threadID: String, turnID: String)
    case blocked
}

public enum ThreadContinuationPlanner {
    public static func action(thread: CodexThreadSummary?, activeTurnID: String?) -> ThreadContinuationAction {
        guard let thread else { return .newThread }
        guard !thread.readOnly else { return .blocked }
        if thread.status.type == "active" || thread.status.type == "inProgress" || thread.status.type == "running" {
            guard let activeTurnID else { return .blocked }
            return .steer(threadID: thread.id, turnID: activeTurnID)
        }
        return .resume(threadID: thread.id)
    }
}

public enum DeliveryPresentation {
    public static func message(state: String, ageMilliseconds: Int64) -> String {
        if state == "acknowledged" { return "Desk acknowledged" }
        if state == "failed" { return "Desk delivery failed" }
        if (state == "queued" || state == "connected" || state == "retrying") && ageMilliseconds >= 1_000 {
            return "Saved · waiting for desk"
        }
        return "Saved"
    }
}
