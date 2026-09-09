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
        let payload: [String: Any] = ["id": id.uuidString, "op": operation, "body": try Self.foundationObject(body)]
        let value = try await UnixHTTP.call(socketPath: socketPath, path: "commands", body: payload)
        let data = try JSONSerialization.data(withJSONObject: value)
        return try Self.decode(JSONValue.self, from: data)
    }

    private func request<T: Decodable>(_ type: T.Type, path: String, timeout: Int) async throws -> T {
        let value = try await UnixHTTP.call(socketPath: socketPath, path: path, receiveTimeoutSeconds: timeout)
        let data = try JSONSerialization.data(withJSONObject: value)
        return try Self.decode(type, from: data)
    }

    private nonisolated static func foundationObject(_ object: [String: JSONValue]) throws -> Any {
        let data = try JSONEncoder().encode(object)
        return try JSONSerialization.jsonObject(with: data)
    }
}
