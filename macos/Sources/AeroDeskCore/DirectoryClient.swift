import CryptoKit
import Foundation
import Security

private let maximumDirectoryResponseBytes = 1 << 20

public enum DirectoryClientError: LocalizedError {
    case invalidEndpoint
    case invalidArgument
    case invalidResponse
    case httpStatus(Int)
    case randomFailure(OSStatus)

    public var errorDescription: String? {
        switch self {
        case .invalidEndpoint:
            return "The directory address must use HTTPS or loopback HTTP."
        case .invalidArgument:
            return "The pairing information is invalid or expired."
        case .invalidResponse:
            return "The directory returned an invalid response."
        case let .httpStatus(status):
            return "The directory request failed with HTTP \(status)."
        case let .randomFailure(status):
            return "Could not generate secure pairing data (\(status))."
        }
    }
}

public struct DirectoryPairing: Equatable, Identifiable {
    public let id: String
    public let hostID: String
    public let hostPublicKey: Data
    public let clientID: String
    public let state: String
}

public struct DirectoryPairingStatus: Equatable {
    public let pairID: String
    public let hostID: String
    public let hostPublicKey: Data
    public let state: String
    public let presence: String
    public let lastSeen: Date
}

public struct DirectoryDevice: Equatable, Identifiable {
    public let id: String
    public let clientID: String
    public let clientPublicKey: Data
    public let state: String
    public let createdAt: Date
    public let updatedAt: Date
}

public struct DirectoryDeviceList: Equatable {
    public let hostID: String
    public let presence: String
    public let lastSeen: Date
    public let devices: [DirectoryDevice]
}

public struct DirectoryInvitation: Equatable {
    public let code: String
    public let expiresAt: Date
    public let state: String
}

public struct DirectoryClient {
    private let baseURL: URL
    private let identity: ClientDeviceIdentity
    private let session: URLSession

    public init(
        baseURL: URL,
        identity: ClientDeviceIdentity,
        sessionConfiguration: URLSessionConfiguration? = nil
    ) throws {
        guard Self.isAllowedEndpoint(baseURL) else {
            throw DirectoryClientError.invalidEndpoint
        }
        self.baseURL = baseURL
        self.identity = identity
        let configuration = (sessionConfiguration ?? .ephemeral).copy() as! URLSessionConfiguration
        configuration.timeoutIntervalForRequest = 15
        configuration.timeoutIntervalForResource = 15
        self.session = URLSession(configuration: configuration, delegate: RedirectDisabler(), delegateQueue: nil)
    }

    public var deviceID: String { identity.deviceID }

    public func bootstrapHost(hostKey: String) async throws -> String {
        guard hostKey.utf8.count >= 32, hostKey.trimmingCharacters(in: .whitespacesAndNewlines) == hostKey else {
            throw DirectoryClientError.invalidArgument
        }
        let requestID = try randomHex(byteCount: 16)
        let request = BootstrapRequest(
            publicKey: Self.rawBase64(identity.publicKey),
            requestId: requestID,
            signature: try sign("bootstrap-host", requestID, identity.deviceID)
        )
        let response: BootstrapResponse = try await post("/v1/hosts/bootstrap", body: request, bearer: hostKey)
        guard response.hostId == identity.deviceID else { throw DirectoryClientError.invalidResponse }
        return response.hostId
    }

    public func createInvitation(expiresAt: Date) async throws -> DirectoryInvitation {
        let now = Date()
        let expiry = Int64(expiresAt.timeIntervalSince1970)
        let nowSeconds = Int64(now.timeIntervalSince1970)
        guard expiry > nowSeconds, expiry <= nowSeconds + 5 * 60 else {
            throw DirectoryClientError.invalidArgument
        }
        let code = try randomBase64URL(byteCount: 24)
        let requestID = try randomHex(byteCount: 16)
        let request = CreateInvitationRequest(
            hostId: identity.deviceID,
            requestId: requestID,
            code: code,
            expiresAt: expiry,
            signature: try sign("create-invitation", identity.deviceID, requestID, code, String(expiry))
        )
        let response: InvitationResponse = try await post("/v1/pairings", body: request)
        guard response.state == "waiting", Int64(response.expiresAt.timeIntervalSince1970) == expiry else {
            throw DirectoryClientError.invalidResponse
        }
        return DirectoryInvitation(code: code, expiresAt: response.expiresAt, state: response.state)
    }

    public func redeemInvitation(code: String) async throws -> DirectoryPairing {
        guard let codeBytes = Self.decodeBase64URL(code), codeBytes.count == 24,
              Self.base64URL(codeBytes) == code else {
            throw DirectoryClientError.invalidArgument
        }
        let requestID = Self.redemptionRequestID(code: code, clientID: identity.deviceID)
        let request = RedeemRequest(
            code: code,
            clientPublicKey: Self.rawBase64(identity.publicKey),
            requestId: requestID,
            signature: try sign("redeem-invitation", requestID, code, identity.deviceID)
        )
        let response: RedeemResponse = try await post("/v1/pairings/redeem", body: request)
        guard let hostKey = Self.decodeRawBase64(response.hostPublicKey), hostKey.count == 32,
              Self.identityID(hostKey) == response.hostId,
              Self.validHex(response.hostId, byteCount: 32),
              Self.validHex(response.pairId, byteCount: 16),
              response.clientId == identity.deviceID,
              Self.validHex(response.hostInvitationRequestId, byteCount: 16),
              response.state == "pending", response.hostInvitationExpiresAt.timeIntervalSince1970 > 0,
              let hostSignature = Self.decodeRawBase64(response.hostInvitationSignature), hostSignature.count == 64,
              let publicKey = try? Curve25519.Signing.PublicKey(rawRepresentation: hostKey),
              publicKey.isValidSignature(
                hostSignature,
                for: Self.signingMessage(
                    "create-invitation", response.hostId, response.hostInvitationRequestId,
                    code, String(Int64(response.hostInvitationExpiresAt.timeIntervalSince1970))
                )
              ) else {
            throw DirectoryClientError.invalidResponse
        }
        return DirectoryPairing(
            id: response.pairId,
            hostID: response.hostId,
            hostPublicKey: hostKey,
            clientID: response.clientId,
            state: response.state
        )
    }

    public func approvePairing(pairID: String) async throws {
        try await transition(pairID: pairID, endpoint: "/v1/pairings/approve", action: "pairing-approve", state: "approved")
    }

    public func revokePairing(pairID: String) async throws {
        try await transition(pairID: pairID, endpoint: "/v1/pairings/revoke", action: "pairing-revoke", state: "revoked")
    }

    public func pairingStatus(pairID: String) async throws -> DirectoryPairingStatus {
        guard Self.validHex(pairID, byteCount: 16) else { throw DirectoryClientError.invalidArgument }
        let requestID = try randomHex(byteCount: 16)
        let request = StatusRequest(
            pairId: pairID,
            clientId: identity.deviceID,
            requestId: requestID,
            signature: try sign("pairing-status", pairID, identity.deviceID, requestID)
        )
        let response: StatusResponse = try await post("/v1/pairings/status", body: request)
        guard let hostKey = Self.decodeRawBase64(response.hostPublicKey), hostKey.count == 32,
              response.pairId == pairID, Self.identityID(hostKey) == response.hostId,
              Self.validHex(response.hostId, byteCount: 32), Self.validPairState(response.state),
              Self.validPresence(response.presence) else {
            throw DirectoryClientError.invalidResponse
        }
        return DirectoryPairingStatus(
            pairID: pairID,
            hostID: response.hostId,
            hostPublicKey: hostKey,
            state: response.state,
            presence: response.presence,
            lastSeen: response.lastSeen
        )
    }

    public func listDevices() async throws -> DirectoryDeviceList {
        let requestID = try randomHex(byteCount: 16)
        let request = ListDevicesRequest(
            hostId: identity.deviceID,
            requestId: requestID,
            signature: try sign("list-devices", identity.deviceID, requestID)
        )
        let response: DeviceListResponse = try await post("/v1/devices", body: request)
        guard response.hostId == identity.deviceID, Self.validPresence(response.presence) else {
            throw DirectoryClientError.invalidResponse
        }
        let devices = try response.devices.map { device -> DirectoryDevice in
            guard let key = Self.decodeRawBase64(device.clientPublicKey), key.count == 32,
                  Self.identityID(key) == device.clientId,
                  Self.validHex(device.pairId, byteCount: 16), Self.validPairState(device.state) else {
                throw DirectoryClientError.invalidResponse
            }
            return DirectoryDevice(
                id: device.pairId,
                clientID: device.clientId,
                clientPublicKey: key,
                state: device.state,
                createdAt: device.createdAt,
                updatedAt: device.updatedAt
            )
        }
        return DirectoryDeviceList(
            hostID: response.hostId,
            presence: response.presence,
            lastSeen: response.lastSeen,
            devices: devices
        )
    }

    public func heartbeat() async throws -> Date {
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let requestID = try randomHex(byteCount: 16)
        let request = HeartbeatRequest(
            hostId: identity.deviceID,
            requestId: requestID,
            issuedAt: issuedAt,
            signature: try sign("presence", identity.deviceID, requestID, String(issuedAt))
        )
        let response: HeartbeatResponse = try await post("/v1/presence", body: request)
        guard response.hostId == identity.deviceID, response.presence == "online",
              Int64(response.lastSeen.timeIntervalSince1970) == issuedAt else {
            throw DirectoryClientError.invalidResponse
        }
        return response.lastSeen
    }

    private func transition(pairID: String, endpoint: String, action: String, state: String) async throws {
        guard Self.validHex(pairID, byteCount: 16) else { throw DirectoryClientError.invalidArgument }
        let requestID = try randomHex(byteCount: 16)
        let request = TransitionRequest(
            hostId: identity.deviceID,
            pairId: pairID,
            requestId: requestID,
            signature: try sign(action, identity.deviceID, pairID, requestID)
        )
        let response: TransitionResponse = try await post(endpoint, body: request)
        guard response.pairId == pairID, response.state == state else {
            throw DirectoryClientError.invalidResponse
        }
    }

    private func sign(_ action: String, _ fields: String...) throws -> String {
        Self.rawBase64(try identity.sign(Self.signingMessage(action, fields)))
    }

    private func post<Request: Encodable, Response: Decodable>(
        _ endpoint: String,
        body: Request,
        bearer: String? = nil
    ) async throws -> Response {
        guard endpoint.hasPrefix("/v1/"),
              var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false) else {
            throw DirectoryClientError.invalidEndpoint
        }
        let mount = baseURL.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        components.path = "/" + (mount.isEmpty ? "" : mount + "/") + String(endpoint.dropFirst())
        guard let url = components.url else { throw DirectoryClientError.invalidEndpoint }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.timeoutInterval = 15
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if let bearer { request.setValue("Bearer \(bearer)", forHTTPHeaderField: "Authorization") }
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        request.httpBody = try encoder.encode(body)

        let (bytes, response) = try await session.bytes(for: request)
        guard let http = response as? HTTPURLResponse else { throw DirectoryClientError.invalidResponse }
        guard (200..<300).contains(http.statusCode) else { throw DirectoryClientError.httpStatus(http.statusCode) }
        var data = Data()
        for try await byte in bytes {
            guard data.count < maximumDirectoryResponseBytes else {
                throw DirectoryClientError.invalidResponse
            }
            data.append(byte)
        }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let value = try container.decode(String.self)
            if value == "0001-01-01T00:00:00Z" {
                return Date(timeIntervalSince1970: -62_135_596_800)
            }
            for options: ISO8601DateFormatter.Options in [
                [.withInternetDateTime, .withFractionalSeconds],
                [.withInternetDateTime]
            ] {
                let formatter = ISO8601DateFormatter()
                formatter.formatOptions = options
                if let date = formatter.date(from: value) { return date }
            }
            throw DirectoryClientError.invalidResponse
        }
        do {
            return try decoder.decode(Response.self, from: data)
        } catch {
            throw DirectoryClientError.invalidResponse
        }
    }

    private static func isAllowedEndpoint(_ url: URL) -> Bool {
        guard let components = URLComponents(url: url, resolvingAgainstBaseURL: false),
              components.user == nil, components.password == nil, components.query == nil,
              components.fragment == nil, let host = components.host?.lowercased() else { return false }
        if components.scheme == "https" { return true }
        return components.scheme == "http" && ["localhost", "127.0.0.1", "::1"].contains(host)
    }

    private static func signingMessage(_ action: String, _ fields: String...) -> Data {
        Data(((["aerodesk-directory-v1", action] + fields).joined(separator: "\n")).utf8)
    }

    private static func redemptionRequestID(code: String, clientID: String) -> String {
        let input = Data(("aerodesk-directory-redeem-request-v1\n\(code)\n\(clientID)").utf8)
        return SHA256.hash(data: input).prefix(16).map { String(format: "%02x", $0) }.joined()
    }

    private static func signingMessage(_ action: String, _ fields: [String]) -> Data {
        Data(((["aerodesk-directory-v1", action] + fields).joined(separator: "\n")).utf8)
    }

    private static func randomData(byteCount: Int) throws -> Data {
        var data = Data(count: byteCount)
        let status = data.withUnsafeMutableBytes { bytes in
            SecRandomCopyBytes(kSecRandomDefault, byteCount, bytes.baseAddress!)
        }
        guard status == errSecSuccess else { throw DirectoryClientError.randomFailure(status) }
        return data
    }

    private func randomHex(byteCount: Int) throws -> String {
        try Self.randomData(byteCount: byteCount).map { String(format: "%02x", $0) }.joined()
    }

    private func randomBase64URL(byteCount: Int) throws -> String {
        Self.base64URL(try Self.randomData(byteCount: byteCount))
    }

    private static func rawBase64(_ data: Data) -> String {
        data.base64EncodedString().replacingOccurrences(of: "=", with: "")
    }

    private static func decodeRawBase64(_ value: String) -> Data? {
        guard !value.contains("=") else { return nil }
        let padding = String(repeating: "=", count: (4 - value.count % 4) % 4)
        guard let data = Data(base64Encoded: value + padding), rawBase64(data) == value else { return nil }
        return data
    }

    private static func base64URL(_ data: Data) -> String {
        rawBase64(data).replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
    }

    private static func decodeBase64URL(_ value: String) -> Data? {
        guard !value.contains("=") else { return nil }
        let standard = value.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        let padding = String(repeating: "=", count: (4 - standard.count % 4) % 4)
        guard let data = Data(base64Encoded: standard + padding), base64URL(data) == value else { return nil }
        return data
    }

    private static func identityID(_ key: Data) -> String {
        SHA256.hash(data: key).map { String(format: "%02x", $0) }.joined()
    }

    private static func validHex(_ value: String, byteCount: Int) -> Bool {
        value.utf8.count == byteCount * 2 && value == value.lowercased() && value.allSatisfy { $0.isHexDigit }
    }

    private static func validPairState(_ state: String) -> Bool {
        ["pending", "approved", "revoked"].contains(state)
    }

    private static func validPresence(_ value: String) -> Bool { ["online", "offline"].contains(value) }
}

private final class RedirectDisabler: NSObject, URLSessionTaskDelegate {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}

private struct BootstrapRequest: Encodable { let publicKey: String; let requestId: String; let signature: String }
private struct BootstrapResponse: Decodable { let hostId: String }
private struct CreateInvitationRequest: Encodable { let hostId: String; let requestId: String; let code: String; let expiresAt: Int64; let signature: String }
private struct InvitationResponse: Decodable { let expiresAt: Date; let state: String }
private struct RedeemRequest: Encodable { let code: String; let clientPublicKey: String; let requestId: String; let signature: String }
private struct RedeemResponse: Decodable {
    let pairId: String
    let hostId: String
    let hostPublicKey: String
    let hostInvitationRequestId: String
    let hostInvitationExpiresAt: Date
    let hostInvitationSignature: String
    let clientId: String
    let state: String
}
private struct TransitionRequest: Encodable { let hostId: String; let pairId: String; let requestId: String; let signature: String }
private struct TransitionResponse: Decodable { let pairId: String; let state: String }
private struct StatusRequest: Encodable { let pairId: String; let clientId: String; let requestId: String; let signature: String }
private struct StatusResponse: Decodable { let pairId: String; let hostId: String; let hostPublicKey: String; let state: String; let presence: String; let lastSeen: Date }
private struct ListDevicesRequest: Encodable { let hostId: String; let requestId: String; let signature: String }
private struct DeviceListResponse: Decodable {
    let hostId: String
    let presence: String
    let lastSeen: Date
    let devices: [DeviceResponse]
}
private struct DeviceResponse: Decodable { let pairId: String; let clientId: String; let clientPublicKey: String; let state: String; let createdAt: Date; let updatedAt: Date }
private struct HeartbeatRequest: Encodable { let hostId: String; let requestId: String; let issuedAt: Int64; let signature: String }
private struct HeartbeatResponse: Decodable { let hostId: String; let presence: String; let lastSeen: Date }
