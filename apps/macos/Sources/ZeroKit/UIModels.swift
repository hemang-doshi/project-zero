import Foundation

public enum JSONValue: Codable, Equatable, Sendable {
    case string(String), number(Double), bool(Bool), object([String: JSONValue]), array([JSONValue]), null

    public init(from decoder: Decoder) throws {
        let value = try decoder.singleValueContainer()
        if value.decodeNil() { self = .null }
        else if let v = try? value.decode(Bool.self) { self = .bool(v) }
        else if let v = try? value.decode(Double.self) { self = .number(v) }
        else if let v = try? value.decode(String.self) { self = .string(v) }
        else if let v = try? value.decode([String: JSONValue].self) { self = .object(v) }
        else { self = .array(try value.decode([JSONValue].self)) }
    }

    public func encode(to encoder: Encoder) throws {
        var value = encoder.singleValueContainer()
        switch self {
        case .string(let v): try value.encode(v)
        case .number(let v): try value.encode(v)
        case .bool(let v): try value.encode(v)
        case .object(let v): try value.encode(v)
        case .array(let v): try value.encode(v)
        case .null: try value.encodeNil()
        }
    }
}

public struct ReleaseInfo: Codable, Equatable, Sendable {
    public let version: String
    public let build: String
    public let protocols: [String]
    public let renderSchemas: [String]
    public let databaseVersion: Int
    enum CodingKeys: String, CodingKey { case version, build, protocols, renderSchemas = "render_schemas", databaseVersion = "database_version" }
}

public struct FocusSession: Codable, Equatable, Sendable {
    public let id: String?
    public let projectID: String?
    public let project: String
    public let state: String
    public let elapsedMS: Int64
    public let sinceMS: Int64
    public let revision: Int64
    enum CodingKeys: String, CodingKey { case id, projectID = "project_id", project, state, elapsedMS = "elapsed_ms", sinceMS = "since_ms", revision }
}

public struct ProjectSummary: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    public let path: String
    public let aliases: [String]
    public let removed: Bool
}

public struct NodeSummary: Codable, Identifiable, Sendable {
    public let id: String
    public let revoked: Int?
    public let capabilities: JSONValue?
    public let lastSeen: String?
    public let status: String
    enum CodingKeys: String, CodingKey { case id, revoked, capabilities, lastSeen = "last_seen", status }
}

public struct DeliveryTraceDTO: Codable, Sendable {
    public let id: String
    public let node: String
    public let state: String
    public let commandCommittedAt: String
    public let transportSentAt: String?
    public let deviceRenderCompletedAt: String?
    public let resultReceivedAt: String?
    public let renderDurationMS: Int64?
    public let revision: Int64?
    public let attempt: Int
    enum CodingKeys: String, CodingKey {
        case id, node, state, attempt, revision
        case commandCommittedAt = "command_committed_at"
        case transportSentAt = "transport_sent_at"
        case deviceRenderCompletedAt = "device_render_completed_at"
        case resultReceivedAt = "result_received_at"
        case renderDurationMS = "render_duration_ms"
    }
}

public struct DeliveryRecord: Codable, Identifiable, Sendable {
    public let id: String
    public let value: DeliveryTraceDTO
}

public struct ApprovalSummary: Codable, Identifiable, Sendable {
    public let id: String
    public let source: String?
    public let node: String?
    public let capability: String?
    public let input: JSONValue?
    public let hash: String?
    public let status: String
    public let deadline: String?
    public let method: String?
    public let threadID: String?
    public let turnID: String?
    public let itemID: String?
    public let summary: String?
    public let createdAt: String?
    enum CodingKeys: String, CodingKey {
        case id, source, node, capability, input, hash, status, deadline, method, summary
        case threadID = "thread_id"
        case turnID = "turn_id"
        case itemID = "item_id"
        case createdAt = "created_at"
    }
}

public struct CodexUIState: Codable, Sendable {
    public let authentication: String
    public let apiKey: Bool
    public let models: [CodexModelSummary]
    public let threads: [CodexThreadSummary]
    public let error: String?
    public let usage: JSONValue?
    enum CodingKeys: String, CodingKey { case authentication, apiKey = "api_key", models, threads, error, usage }
}

public struct CodexReasoningOption: Codable, Sendable {
    public let reasoningEffort: String
}

public struct CodexModelSummary: Codable, Identifiable, Sendable {
    public let id: String
    public let model: String
    public let displayName: String
    public let hidden: Bool
    public let defaultReasoningEffort: String
    public let supportedReasoningEfforts: [CodexReasoningOption]
}

public struct CodexThreadStatus: Codable, Sendable {
    public let type: String
    public let activeFlags: [String]?

    public var displayName: String {
        switch type {
        case "notLoaded", "idle": "Idle"
        case "active", "inProgress", "running": "Running"
        case "systemError": "Error"
        default: type
        }
    }
}

public struct CodexThreadSummary: Codable, Identifiable, Sendable {
    public let id: String
    public let name: String?
    public let preview: String
    public let cwd: String
    public let model: String?
    public let reasoningEffort: String?
    public let status: CodexThreadStatus
    public let createdAt: Int64
    public let updatedAt: Int64
    public let projectID: String?
    public let inbox: Bool
    public let readOnly: Bool
    enum CodingKeys: String, CodingKey {
        case id, name, preview, cwd, model, reasoningEffort, status, createdAt, updatedAt, inbox
        case projectID = "project_id"
        case readOnly = "read_only"
    }
}

public struct CodexTurnSummary: Codable, Identifiable, Sendable {
    public let id: String
    public let status: String
}

public struct CodexActivity: Codable, Identifiable, Sendable {
    public let id: String?
    public let kind: String
    public let title: String
    public let detail: String?
    public let status: String?
    public let durationMS: Int64?
    public let raw: JSONValue
    enum CodingKeys: String, CodingKey { case id, kind, title, detail, status, raw; case durationMS = "duration_ms" }
}

public struct CodexThreadDetail: Codable, Sendable {
    public let thread: CodexThreadSummary
    public let readOnly: Bool
    public let turns: [CodexTurnSummary]
    public let turnsNextCursor: String?
    public let items: [JSONValue]
    public let activities: [CodexActivity]
    public let itemsNextCursor: String?
    enum CodingKeys: String, CodingKey {
        case thread, turns, items, activities
        case readOnly = "read_only"
        case turnsNextCursor = "turns_next_cursor"
        case itemsNextCursor = "items_next_cursor"
    }

    public var activeTurnID: String? {
        turns.first { $0.status == "inProgress" || $0.status == "active" || $0.status == "running" }?.id
    }
}

public struct RouteDecisionDTO: Codable, Sendable {
    public let route: String
    public let model: String
    public let reasoning: String
    public let projectID: String?
    public let operation: String?
    public let taskPrompt: String?
    public let requiresConfirmation: Bool
    enum CodingKeys: String, CodingKey {
        case route, model, reasoning, operation
        case projectID = "project_id"
        case taskPrompt = "task_prompt"
        case requiresConfirmation = "requires_confirmation"
    }
}

public struct CodexOperationDTO: Codable, Sendable {
    public let id: String
    public let operation: String
    public let status: String
    public let result: JSONValue?
    public let error: String?
}

public struct SkillEvaluationDTO: Codable, Sendable {
    public let constraintsPassed: Bool
    public let criticalRegressions: Int
    public let baselineHoldout: Double
    public let candidateHoldout: Double
    enum CodingKeys: String, CodingKey {
        case constraintsPassed = "constraints_passed"
        case criticalRegressions = "critical_regressions"
        case baselineHoldout = "baseline_holdout"
        case candidateHoldout = "candidate_holdout"
    }
}

public struct SkillCandidateDTO: Codable, Identifiable, Sendable {
    public let id: String
    public let projectID: String
    public let skill: String
    public let status: String
    public let evidenceIDs: [String]
    public let baselineDigest: String
    public let candidateDigest: String?
    public let budget: Int?
    public let turnsUsed: Int?
    public let threadID: String?
    public let turnID: String?
    public let evaluation: SkillEvaluationDTO?
    public let error: String?
    public let globallyPromoted: Bool?
    public let createdAt: String
    public let updatedAt: String
    enum CodingKeys: String, CodingKey {
        case id, skill, status, budget, evaluation, error
        case projectID = "project_id"
        case evidenceIDs = "evidence_ids"
        case baselineDigest = "baseline_digest"
        case candidateDigest = "candidate_digest"
        case turnsUsed = "turns_used"
        case threadID = "thread_id"
        case turnID = "turn_id"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case globallyPromoted = "globally_promoted"
    }
}

public struct SkillCandidatePageDTO: Codable, Sendable {
    public let data: [SkillCandidateDTO]
}

public struct UISnapshot: Codable, Sendable {
    public let cursor: UInt64
    public let release: ReleaseInfo
    public let focus: FocusSession
    public let projects: [ProjectSummary]
    public let nodes: [NodeSummary]
    public let deliveries: [DeliveryRecord]
    public let pendingApprovals: [ApprovalSummary]
    public let codex: CodexUIState
    public let skillSuggestions: [SkillCandidateDTO]
    enum CodingKeys: String, CodingKey { case cursor, release, focus, projects, nodes, deliveries, codex, pendingApprovals = "pending_approvals", skillSuggestions = "skill_suggestions" }
}

public struct CodexThreadPageDTO: Codable, Sendable {
    public let data: [CodexThreadSummary]
    public let nextCursor: String?
    enum CodingKeys: String, CodingKey { case data, nextCursor = "next_cursor" }
}

public enum UIChangeKind: String, Codable, Sendable {
    case sessionChanged = "session.changed"
    case nodeChanged = "node.changed"
    case deliveryChanged = "delivery.changed"
    case approvalChanged = "approval.changed"
    case codexThreadChanged = "codex.thread.changed"
    case codexTurnChanged = "codex.turn.changed"
    case skillCandidateChanged = "skill.candidate.changed"
}

public struct UIChange: Codable, Sendable {
    public let cursor: UInt64
    public let type: UIChangeKind
    public let data: JSONValue
}

public struct UIChangeBatch: Codable, Sendable {
    public let cursor: UInt64
    public let resync: Bool
    public let changes: [UIChange]
}
