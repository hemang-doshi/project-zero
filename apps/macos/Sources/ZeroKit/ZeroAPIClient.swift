import Foundation

public actor ZeroAPIClient {
    public let socketPath: String

    public init(socketPath: String) {
        self.socketPath = socketPath
    }

    public nonisolated static func decode<T: Decodable>(_ type: T.Type, from data: Data) throws -> T {
        try JSONDecoder().decode(type, from: data)
    }

    public nonisolated static func changesPath(after: UInt64, waitMilliseconds: Int) -> String {
        let bounded = max(0, min(waitMilliseconds, 25_000))
        return "ui/changes?after=\(after)&wait_ms=\(bounded)"
    }

    public func snapshot() async throws -> UISnapshot {
        try await request(UISnapshot.self, path: "ui/snapshot", timeout: 3)
    }

    public func changes(after: UInt64, waitMilliseconds: Int = 25_000) async throws -> UIChangeBatch {
        try await request(UIChangeBatch.self, path: Self.changesPath(after: after, waitMilliseconds: waitMilliseconds), timeout: 30)
    }

    public func command(id: UUID, operation: String, body: [String: JSONValue] = [:]) async throws -> JSONValue {
        let payload = CommandPayload(id: id.uuidString, op: operation, body: body)
        let encoded = try JSONEncoder().encode(payload)
        let data = try await UnixHTTP.callData(socketPath: socketPath, path: "commands", body: encoded)
        return try Self.decode(JSONValue.self, from: data)
    }

    public func route(text: String, origin: String, projectID: String?) async throws -> RouteDecisionDTO {
        let payload = RoutingPayload(text: text, origin: origin, projectID: projectID)
        let encoded = try JSONEncoder().encode(payload)
        let data = try await UnixHTTP.callData(socketPath: socketPath, path: "routing/decision", body: encoded)
        return try Self.decode(RouteDecisionDTO.self, from: data)
    }

    public func codexOperation(id: UUID) async throws -> CodexOperationDTO {
        try await request(CodexOperationDTO.self, path: "codex/operations/\(id.uuidString)", timeout: 3)
    }

    public func codexThreads() async throws -> [CodexThreadSummary] {
		var path = "codex/threads"
		var threads: [CodexThreadSummary] = []
		var seen: Set<String> = []
		repeat {
			let page = try await request(CodexThreadPageDTO.self, path: path, timeout: 15)
			for thread in page.data where seen.insert(thread.id).inserted {
				threads.append(thread)
			}
			guard let cursor = page.nextCursor, !cursor.isEmpty else { break }
			var components = URLComponents()
			components.queryItems = [URLQueryItem(name: "cursor", value: cursor)]
			path = "codex/threads?" + (components.percentEncodedQuery ?? "")
		} while threads.count < 2_000
		return threads
    }

    public func codexThread(id: String, turnID: String? = nil, turnCursor: String? = nil, itemCursor: String? = nil) async throws -> CodexThreadDetail {
        let encoded = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        var components = URLComponents()
        components.queryItems = [
            turnID.map { URLQueryItem(name: "turn_id", value: $0) },
            turnCursor.map { URLQueryItem(name: "turn_cursor", value: $0) },
            itemCursor.map { URLQueryItem(name: "item_cursor", value: $0) }
        ].compactMap { $0 }
        return try await request(CodexThreadDetail.self, path: "codex/threads/\(encoded)\(components.percentEncodedQuery.map { "?" + $0 } ?? "")", timeout: 5)
    }

    public func skills() async throws -> [SkillCandidateDTO] {
        try await request(SkillCandidatePageDTO.self, path: "skills", timeout: 3).data
    }

    public func skill(candidateID: String) async throws -> SkillCandidateDTO {
        let encoded = candidateID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? candidateID
        return try await request(SkillCandidateDTO.self, path: "skills/\(encoded)", timeout: 3)
    }

    private func request<T: Decodable>(_ type: T.Type, path: String, timeout: Int) async throws -> T {
        let data = try await UnixHTTP.callData(socketPath: socketPath, path: path, receiveTimeoutSeconds: timeout)
        return try Self.decode(type, from: data)
    }

    private struct CommandPayload: Encodable {
        let id: String
        let op: String
        let body: [String: JSONValue]
    }

    private struct RoutingPayload: Encodable {
        let text: String
        let origin: String
        let projectID: String?
        enum CodingKeys: String, CodingKey { case text, origin, projectID = "project_id" }
    }
}
