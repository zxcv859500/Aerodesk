import CryptoKit
import Foundation
import Security

private let maximumDirectoryResponseBytes = 1 << 20

public enum DirectoryClientError: LocalizedError {
    case invalidEndpoint
    case invalidArgument
    case invalidResponse
    case sessionRequestOutcomeUnknown(DirectoryViewerSession)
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
        case .sessionRequestOutcomeUnknown:
            return "The session request may have reached the directory; checking its status before retrying."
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

public struct DirectorySessionApprovalChallenge: Codable, Equatable, Identifiable {
    public let sessionID: String
    public let clientID: String
    public let hostID: String
    public let pairID: String
    public let clientNonce: String
    public let serverNonce: String
    public let hostNonce: String
    public let state: String
    public let expiresAt: Int64
    public let signature: String

    public var id: String { sessionID }

    public init(
        sessionID: String,
        clientID: String,
        hostID: String,
        pairID: String,
        clientNonce: String,
        serverNonce: String,
        hostNonce: String,
        state: String,
        expiresAt: Int64,
        signature: String
    ) {
        self.sessionID = sessionID
        self.clientID = clientID
        self.hostID = hostID
        self.pairID = pairID
        self.clientNonce = clientNonce
        self.serverNonce = serverNonce
        self.hostNonce = hostNonce
        self.state = state
        self.expiresAt = expiresAt
        self.signature = signature
    }

    private enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case clientID = "clientId"
        case hostID = "hostId"
        case pairID = "pairId"
        case clientNonce
        case serverNonce
        case hostNonce
        case state
        case expiresAt
        case signature
    }
}

public struct DirectorySessionDecision: Equatable {
    public let sessionID: String
    public let state: String
    public let expiresAt: Int64?
    /// Short-lived session credential. Keep it in memory and never include it in diagnostics.
    public let authorization: String?

    public init(sessionID: String, state: String, expiresAt: Int64?, authorization: String?) {
        self.sessionID = sessionID
        self.state = state
        self.expiresAt = expiresAt
        self.authorization = authorization
    }
}

public struct DirectoryViewerSession: Equatable, Identifiable {
    public let sessionID: String
    public let pairID: String
    public let clientID: String
    public let hostID: String
    public let state: String
    public let expiresAt: Int64
    /// Audience-bound, short-lived credential. Keep it in memory and never log it.
    public let authorization: String?

    public var id: String { sessionID }

    public init(
        sessionID: String,
        pairID: String,
        clientID: String,
        hostID: String,
        state: String,
        expiresAt: Int64,
        authorization: String?
    ) {
        self.sessionID = sessionID
        self.pairID = pairID
        self.clientID = clientID
        self.hostID = hostID
        self.state = state
        self.expiresAt = expiresAt
        self.authorization = authorization
    }
}

public struct DirectoryActiveHostSession: Decodable, Equatable, Identifiable {
    public let sessionID: String
    public let pairID: String
    public let clientID: String
    public let expiresAt: Int64
    /// Short-lived host credential. Keep it in memory and never include it in diagnostics.
    public let authorization: String

    public var id: String { sessionID }

    public init(sessionID: String, pairID: String, clientID: String, expiresAt: Int64, authorization: String) {
        self.sessionID = sessionID
        self.pairID = pairID
        self.clientID = clientID
        self.expiresAt = expiresAt
        self.authorization = authorization
    }

    private enum CodingKeys: String, CodingKey {
        case sessionID = "sessionId"
        case pairID = "pairId"
        case clientID = "clientId"
        case expiresAt
        case authorization
    }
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

    public func pendingSessionApprovals() async throws -> [DirectorySessionApprovalChallenge] {
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let requestID = try randomHex(byteCount: 16)
        let request = PendingSessionsRequest(
            hostId: identity.deviceID,
            requestId: requestID,
            issuedAt: issuedAt,
            signature: try sign("session-pending", identity.deviceID, requestID, String(issuedAt))
        )
        let response: PendingSessionsResponse = try await post("/v1/sessions/pending", body: request)
        guard response.hostId == identity.deviceID else { throw DirectoryClientError.invalidResponse }
        let keyResponse: SessionKeyResponse = try await get("/v1/session-key")
        guard let serverKey = Self.decodeRawBase64(keyResponse.publicKey), serverKey.count == 32 else {
            throw DirectoryClientError.invalidResponse
        }
        return try response.sessions.map { challenge in
            try Self.verifySessionChallenge(challenge, serverKey: serverKey, expectedHostID: identity.deviceID, now: Date())
            return challenge
        }
    }

    public func activeHostSessions() async throws -> [DirectoryActiveHostSession] {
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let requestID = try randomHex(byteCount: 16)
        let request = PendingSessionsRequest(
            hostId: identity.deviceID,
            requestId: requestID,
            issuedAt: issuedAt,
            signature: try sign("session-active", identity.deviceID, requestID, String(issuedAt))
        )
        let response: ActiveHostSessionsResponse = try await post("/v1/sessions/active", body: request)
        guard response.hostId == identity.deviceID else { throw DirectoryClientError.invalidResponse }
        let now = Int64(Date().timeIntervalSince1970)
        return try response.sessions.map { session in
            guard Self.validHex(session.sessionID, byteCount: 16),
                  Self.validHex(session.pairID, byteCount: 16),
                  Self.validHex(session.clientID, byteCount: 32),
                  session.expiresAt > now, !session.authorization.isEmpty,
                  session.authorization.utf8.count <= 8192 else {
                throw DirectoryClientError.invalidResponse
            }
            return session
        }
    }

    public func decideSession(
        _ challenge: DirectorySessionApprovalChallenge,
        approve: Bool
    ) async throws -> DirectorySessionDecision {
        let keyResponse: SessionKeyResponse = try await get("/v1/session-key")
        guard let serverKey = Self.decodeRawBase64(keyResponse.publicKey), serverKey.count == 32 else {
            throw DirectoryClientError.invalidResponse
        }
        try Self.verifySessionChallengeSignature(challenge, serverKey: serverKey, expectedHostID: identity.deviceID)
        let decision = approve ? "approve" : "deny"
        let requestID = Self.sessionDecisionRequestID(
            sessionID: challenge.sessionID,
            hostID: identity.deviceID,
            decision: decision
        )
        let signature = Self.rawBase64(try identity.sign(Self.sessionDecisionMessage(challenge, decision: decision)))
        let response: SessionDecisionResponse = try await post(
            "/v1/sessions/decision",
            body: SessionDecisionRequest(
                requestId: requestID,
                decision: decision,
                challenge: challenge,
                hostSignature: signature
            )
        )
        let expectedState = approve ? "approved" : "denied"
        guard response.sessionId == challenge.sessionID, response.state == expectedState,
              approve ? (response.authorization?.isEmpty == false && response.expiresAt != nil) : response.authorization == nil else {
            throw DirectoryClientError.invalidResponse
        }
        return DirectorySessionDecision(
            sessionID: response.sessionId,
            state: response.state,
            expiresAt: response.expiresAt,
            authorization: response.authorization
        )
    }

    /// Creates the client challenge and signed request for one approved pairing.
    public func requestSession(
        pairID: String,
        expectedHostID: String,
        expectedHostPublicKey: Data
    ) async throws -> DirectoryViewerSession {
        guard Self.validHex(pairID, byteCount: 16), Self.validHex(expectedHostID, byteCount: 32),
              expectedHostPublicKey.count == 32 else {
            throw DirectoryClientError.invalidArgument
        }
        let pairing = try await pairingStatus(pairID: pairID)
        guard pairing.state == "approved", pairing.hostID == expectedHostID,
              pairing.hostPublicKey == expectedHostPublicKey else {
            throw DirectoryClientError.invalidArgument
        }

        let clientNonce = try randomHex(byteCount: 32)
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let challengeRequestID = try randomHex(byteCount: 16)
        let challenge: ClientSessionChallengeResponse = try await post(
            "/v1/sessions/challenge",
            body: ClientSessionChallengeRequest(
                pairId: pairID,
                clientId: identity.deviceID,
                clientNonce: clientNonce,
                requestId: challengeRequestID,
                issuedAt: issuedAt,
                signature: try sign(
                    "session-challenge", pairID, identity.deviceID, clientNonce,
                    challengeRequestID, String(issuedAt)
                )
            )
        )
        let now = Int64(Date().timeIntervalSince1970)
        guard Self.validHex(challenge.sessionId, byteCount: 16), challenge.pairId == pairID,
              challenge.clientId == identity.deviceID, challenge.hostId == pairing.hostID,
              challenge.clientNonce == clientNonce, Self.validHex(challenge.serverNonce, byteCount: 32),
              challenge.state == "challenge", challenge.expiresAt > now,
              challenge.expiresAt <= now + 2 * 60 else {
            throw DirectoryClientError.invalidResponse
        }

        let requestID = try randomHex(byteCount: 16)
        let pending = DirectoryViewerSession(
            sessionID: challenge.sessionId,
            pairID: pairID,
            clientID: identity.deviceID,
            hostID: pairing.hostID,
            state: "pending",
            expiresAt: challenge.expiresAt,
            authorization: nil
        )
        let response: ClientSessionRequestResponse
        do {
            response = try await post(
                "/v1/sessions/request",
                body: ClientSessionRequest(
                    sessionId: challenge.sessionId,
                    pairId: pairID,
                    clientId: identity.deviceID,
                    hostId: pairing.hostID,
                    clientNonce: clientNonce,
                    serverNonce: challenge.serverNonce,
                    expiresAt: challenge.expiresAt,
                    requestId: requestID,
                    signature: try sign(
                        "session-request", challenge.sessionId, identity.deviceID, pairing.hostID,
                        pairID, clientNonce, challenge.serverNonce, String(challenge.expiresAt), requestID
                    )
                )
            )
        } catch {
            if let directoryError = error as? DirectoryClientError,
               case let .httpStatus(status) = directoryError,
               (400..<500).contains(status) {
                throw directoryError
            }
            throw DirectoryClientError.sessionRequestOutcomeUnknown(pending)
        }
        guard response.sessionId == challenge.sessionId, response.pairId == pairID,
              response.state == "pending", response.expiresAt == challenge.expiresAt else {
            throw DirectoryClientError.sessionRequestOutcomeUnknown(pending)
        }
        return pending
    }

    /// Polls the signed session status and verifies the viewer-only relay grant.
    public func viewerSessionStatus(
        sessionID: String,
        pairID: String,
        expectedHostID: String
    ) async throws -> DirectoryViewerSession {
        guard Self.validHex(sessionID, byteCount: 16), Self.validHex(pairID, byteCount: 16),
              Self.validHex(expectedHostID, byteCount: 32) else {
            throw DirectoryClientError.invalidArgument
        }
        let requestID = try randomHex(byteCount: 16)
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let response: ViewerSessionStatusResponse = try await post(
            "/v1/sessions/status",
            body: ViewerSessionStatusRequest(
                sessionId: sessionID,
                pairId: pairID,
                clientId: identity.deviceID,
                requestId: requestID,
                issuedAt: issuedAt,
                signature: try sign(
                    "session-status", sessionID, pairID, identity.deviceID, requestID, String(issuedAt)
                )
            )
        )
        guard response.sessionId == sessionID, response.pairId == pairID,
              ["pending", "approved", "denied", "ended", "revoked", "expired"].contains(response.state) else {
            throw DirectoryClientError.invalidResponse
        }

        var authorization: String?
        if response.state == "approved" {
            guard let grant = response.authorization, grant.utf8.count <= 8192 else {
                throw DirectoryClientError.invalidResponse
            }
            let keyResponse: SessionKeyResponse = try await get("/v1/session-key")
            guard let serverKey = Self.decodeRawBase64(keyResponse.publicKey), serverKey.count == 32 else {
                throw DirectoryClientError.invalidResponse
            }
            try Self.verifyViewerAuthorization(
                grant,
                serverKey: serverKey,
                sessionID: sessionID,
                pairID: pairID,
                clientID: identity.deviceID,
                hostID: expectedHostID,
                expiresAt: response.expiresAt,
                now: Date()
            )
            authorization = grant
        } else if response.authorization != nil {
            throw DirectoryClientError.invalidResponse
        }
        return DirectoryViewerSession(
            sessionID: sessionID,
            pairID: pairID,
            clientID: identity.deviceID,
            hostID: expectedHostID,
            state: response.state,
            expiresAt: response.expiresAt,
            authorization: authorization
        )
    }

    public func endSession(sessionID: String, pairID: String, actorRole: String) async throws {
        guard Self.validHex(sessionID, byteCount: 16), Self.validHex(pairID, byteCount: 16),
              actorRole == "host" || actorRole == "viewer" else {
            throw DirectoryClientError.invalidArgument
        }
        let requestID = try randomHex(byteCount: 16)
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let request = EndSessionRequest(
            sessionId: sessionID,
            pairId: pairID,
            actorId: identity.deviceID,
            actorRole: actorRole,
            requestId: requestID,
            issuedAt: issuedAt,
            signature: try sign(
                "session-end", sessionID, pairID, actorRole, identity.deviceID, requestID, String(issuedAt)
            )
        )
        let response: EndSessionResponse = try await post("/v1/sessions/end", body: request)
        guard response.sessionId == sessionID, response.state == "ended" else {
            throw DirectoryClientError.invalidResponse
        }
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

    private func get<Response: Decodable>(_ endpoint: String) async throws -> Response {
        guard endpoint.hasPrefix("/v1/"),
              var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false) else {
            throw DirectoryClientError.invalidEndpoint
        }
        let mount = baseURL.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        components.path = "/" + (mount.isEmpty ? "" : mount + "/") + String(endpoint.dropFirst())
        guard let url = components.url else { throw DirectoryClientError.invalidEndpoint }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        let (bytes, response) = try await session.bytes(for: request)
        guard let http = response as? HTTPURLResponse else { throw DirectoryClientError.invalidResponse }
        guard (200..<300).contains(http.statusCode) else { throw DirectoryClientError.httpStatus(http.statusCode) }
        var data = Data()
        for try await byte in bytes {
            guard data.count < maximumDirectoryResponseBytes else { throw DirectoryClientError.invalidResponse }
            data.append(byte)
        }
        do {
            return try JSONDecoder().decode(Response.self, from: data)
        } catch {
            throw DirectoryClientError.invalidResponse
        }
    }

    private static func verifySessionChallenge(
        _ challenge: DirectorySessionApprovalChallenge,
        serverKey: Data,
        expectedHostID: String,
        now: Date
    ) throws {
        let current = Int64(now.timeIntervalSince1970)
        try verifySessionChallengeSignature(challenge, serverKey: serverKey, expectedHostID: expectedHostID)
        guard challenge.expiresAt > current, challenge.expiresAt <= current + 45 else {
            throw DirectoryClientError.invalidResponse
        }
    }

    private static func verifySessionChallengeSignature(
        _ challenge: DirectorySessionApprovalChallenge,
        serverKey: Data,
        expectedHostID: String
    ) throws {
        guard validHex(challenge.sessionID, byteCount: 16),
              validHex(challenge.clientID, byteCount: 32),
              challenge.hostID == expectedHostID, validHex(challenge.hostID, byteCount: 32),
              validHex(challenge.pairID, byteCount: 16),
              validHex(challenge.clientNonce, byteCount: 32),
              validHex(challenge.serverNonce, byteCount: 32),
              validHex(challenge.hostNonce, byteCount: 32),
              challenge.state == "pending", challenge.expiresAt > 0,
              let signature = decodeRawBase64(challenge.signature), signature.count == 64,
              let key = try? Curve25519.Signing.PublicKey(rawRepresentation: serverKey),
              key.isValidSignature(signature, for: sessionChallengeMessage(challenge)) else {
            throw DirectoryClientError.invalidResponse
        }
    }

    private static func verifyViewerAuthorization(
        _ token: String,
        serverKey: Data,
        sessionID: String,
        pairID: String,
        clientID: String,
        hostID: String,
        expiresAt: Int64,
        now: Date
    ) throws {
        let parts = token.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 2,
              let payload = decodeBase64URL(String(parts[0])),
              let signature = decodeBase64URL(String(parts[1])), signature.count == 64,
              let claims = try? JSONDecoder().decode(SessionAuthorizationClaims.self, from: payload),
              claims.version == 1, claims.audience == "viewer",
              claims.sessionID == sessionID, claims.pairID == pairID,
              claims.clientID == clientID, claims.hostID == hostID,
              claims.approval == "approved", claims.issuedAt > 0,
              claims.expiresAt == expiresAt, claims.expiresAt > Int64(now.timeIntervalSince1970),
              claims.issuedAt <= Int64(now.timeIntervalSince1970) + 30,
              claims.expiresAt > claims.issuedAt,
              claims.expiresAt - claims.issuedAt <= 60 * 60,
              validHex(claims.clientNonce, byteCount: 32),
              validHex(claims.serverNonce, byteCount: 32),
              validHex(claims.hostNonce, byteCount: 32),
              payload == claims.canonicalData,
              let key = try? Curve25519.Signing.PublicKey(rawRepresentation: serverKey),
              key.isValidSignature(signature, for: Data("aerodesk-session-authorization-v1\n".utf8) + payload) else {
            throw DirectoryClientError.invalidResponse
        }
    }

    private static func sessionDecisionRequestID(sessionID: String, hostID: String, decision: String) -> String {
        let message = "aerodesk-session-decision-request-v1\n\(sessionID)\n\(hostID)\n\(decision)"
        return SHA256.hash(data: Data(message.utf8)).prefix(16).map { String(format: "%02x", $0) }.joined()
    }

    private static func sessionChallengeMessage(_ challenge: DirectorySessionApprovalChallenge) -> Data {
        Data([
            "aerodesk-session-host-challenge-v1", challenge.sessionID, challenge.clientID,
            challenge.hostID, challenge.pairID, challenge.clientNonce, challenge.serverNonce,
            challenge.hostNonce, challenge.state, String(challenge.expiresAt)
        ].joined(separator: "\n").utf8)
    }

    private static func sessionDecisionMessage(
        _ challenge: DirectorySessionApprovalChallenge,
        decision: String
    ) -> Data {
        Data([
            "aerodesk-session-host-decision-v1", challenge.sessionID, challenge.clientID,
            challenge.hostID, challenge.pairID, challenge.clientNonce, challenge.serverNonce,
            challenge.hostNonce, challenge.state, String(challenge.expiresAt), decision
        ].joined(separator: "\n").utf8)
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
private struct SessionKeyResponse: Decodable { let publicKey: String }
private struct PendingSessionsRequest: Encodable { let hostId: String; let requestId: String; let issuedAt: Int64; let signature: String }
private struct PendingSessionsResponse: Decodable { let hostId: String; let sessions: [DirectorySessionApprovalChallenge] }
private struct ActiveHostSessionsResponse: Decodable { let hostId: String; let sessions: [DirectoryActiveHostSession] }
private struct SessionDecisionRequest: Encodable {
    let requestId: String
    let decision: String
    let challenge: DirectorySessionApprovalChallenge
    let hostSignature: String
}
private struct SessionDecisionResponse: Decodable {
    let sessionId: String
    let state: String
    let expiresAt: Int64?
    let authorization: String?
}
private struct EndSessionRequest: Encodable {
    let sessionId: String
    let pairId: String
    let actorId: String
    let actorRole: String
    let requestId: String
    let issuedAt: Int64
    let signature: String
}
private struct EndSessionResponse: Decodable { let sessionId: String; let state: String }
private struct ClientSessionChallengeRequest: Encodable {
    let pairId: String; let clientId: String; let clientNonce: String
    let requestId: String; let issuedAt: Int64; let signature: String
}
private struct ClientSessionChallengeResponse: Decodable {
    let sessionId: String; let pairId: String; let clientId: String; let hostId: String
    let clientNonce: String; let serverNonce: String; let expiresAt: Int64; let state: String
}
private struct ClientSessionRequest: Encodable {
    let sessionId: String; let pairId: String; let clientId: String; let hostId: String
    let clientNonce: String; let serverNonce: String; let expiresAt: Int64
    let requestId: String; let signature: String
}
private struct ClientSessionRequestResponse: Decodable {
    let sessionId: String; let pairId: String; let state: String; let expiresAt: Int64
}
private struct ViewerSessionStatusRequest: Encodable {
    let sessionId: String; let pairId: String; let clientId: String
    let requestId: String; let issuedAt: Int64; let signature: String
}
private struct ViewerSessionStatusResponse: Decodable {
    let sessionId: String; let pairId: String; let state: String
    let expiresAt: Int64; let authorization: String?
}
private struct SessionAuthorizationClaims: Decodable {
    let version: Int; let audience: String; let sessionID: String; let clientID: String
    let hostID: String; let pairID: String; let clientNonce: String; let serverNonce: String
    let hostNonce: String; let approval: String; let issuedAt: Int64; let expiresAt: Int64

    private enum CodingKeys: String, CodingKey {
        case version, audience, clientNonce, serverNonce, hostNonce, approval, issuedAt, expiresAt
        case sessionID = "sessionId"; case clientID = "clientId"; case hostID = "hostId"; case pairID = "pairId"
    }

    var canonicalData: Data {
        Data("{\"version\":\(version),\"audience\":\"\(audience)\",\"sessionId\":\"\(sessionID)\",\"clientId\":\"\(clientID)\",\"hostId\":\"\(hostID)\",\"pairId\":\"\(pairID)\",\"clientNonce\":\"\(clientNonce)\",\"serverNonce\":\"\(serverNonce)\",\"hostNonce\":\"\(hostNonce)\",\"approval\":\"\(approval)\",\"issuedAt\":\(issuedAt),\"expiresAt\":\(expiresAt)}".utf8)
    }
}
