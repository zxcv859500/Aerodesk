import CryptoKit
import Foundation
import XCTest
@testable import AeroDeskCore

final class DirectoryClientTests: XCTestCase {
    override func tearDown() {
        DirectoryStubProtocol.handler = nil
        super.tearDown()
    }

    func testBootstrapAndPairingVerifyTheSharedSigningContract() async throws {
        let service = "io.aerodesk.tests.directory-client.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()

        let hostPrivateKey = Curve25519.Signing.PrivateKey()
        let hostPublicKey = hostPrivateKey.publicKey.rawRepresentation
        let hostID = identityID(hostPublicKey)
        let hostInvitationRequestID = String(repeating: "d4", count: 16)
        var invitationCode = ""
        var invitationExpiry: Int64 = 0
        var redemptionRequestIDs: [String] = []
        var paths: [String] = []
        DirectoryStubProtocol.handler = { request in
            guard let path = request.url?.path else { return (500, Data()) }
            paths.append(path)
            switch path {
            case "/api/directory/v1/hosts/bootstrap":
                XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer \(String(repeating: "k", count: 40))")
                guard let body = self.jsonBody(request),
                      let publicKey = body["publicKey"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let key = self.decodeRawBase64(publicKey),
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                let message = self.signingMessage("bootstrap-host", requestID, identity.deviceID)
                XCTAssertEqual(key, identity.publicKey)
                XCTAssertTrue(self.verify(signatureData, message: message, publicKey: key))
                return (201, self.jsonData(["hostId": identity.deviceID]))

            case "/api/directory/v1/pairings":
                guard let body = self.jsonBody(request),
                      let hostId = body["hostId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let code = body["code"] as? String,
                      let expiry = (body["expiresAt"] as? NSNumber)?.int64Value,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                invitationCode = code
                invitationExpiry = expiry
                XCTAssertEqual(hostId, identity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("create-invitation", hostId, requestID, code, String(expiry)),
                    publicKey: identity.publicKey
                ))
                return (201, self.jsonData([
                    "expiresAt": self.iso8601(Date(timeIntervalSince1970: Double(expiry))),
                    "state": "waiting"
                ]))

            case "/api/directory/v1/pairings/redeem":
                guard let body = self.jsonBody(request),
                      let code = body["code"] as? String,
                      let clientKeyText = body["clientPublicKey"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let clientKey = self.decodeRawBase64(clientKeyText),
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                redemptionRequestIDs.append(requestID)
                XCTAssertEqual(code, invitationCode)
                XCTAssertEqual(self.identityID(clientKey), identity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("redeem-invitation", requestID, code, identity.deviceID),
                    publicKey: clientKey
                ))
                let hostSignature = try? hostPrivateKey.signature(for: self.signingMessage(
                    "create-invitation", hostID, hostInvitationRequestID, code, String(invitationExpiry)
                ))
                guard let hostSignature else { return (500, Data()) }
                return (201, self.jsonData([
                    "pairId": String(repeating: "c3", count: 16),
                    "hostId": hostID,
                    "hostPublicKey": self.rawBase64(hostPublicKey),
                    "hostInvitationRequestId": hostInvitationRequestID,
                    "hostInvitationExpiresAt": self.iso8601(Date(timeIntervalSince1970: Double(invitationExpiry))),
                    "hostInvitationSignature": self.rawBase64(hostSignature),
                    "clientId": identity.deviceID,
                    "state": "pending"
                ]))

            default:
                return (404, self.jsonData(["error": "not found"]))
            }
        }

        let client = try makeClient(identity: identity)
        let bootstrapKey = String(repeating: "k", count: 40)
        let bootstrappedID = try await client.bootstrapHost(hostKey: bootstrapKey)
        XCTAssertEqual(bootstrappedID, identity.deviceID)
        let invitation = try await client.createInvitation(expiresAt: Date().addingTimeInterval(4 * 60))
        XCTAssertEqual(invitation.code, invitationCode)
        let pairing = try await client.redeemInvitation(code: invitation.code)
        XCTAssertEqual(pairing.state, "pending")
        XCTAssertEqual(pairing.hostID, hostID)
        XCTAssertEqual(pairing.hostPublicKey, hostPublicKey)
        let recoveredPairing = try await client.redeemInvitation(code: invitation.code)
        XCTAssertEqual(recoveredPairing.id, pairing.id)
        XCTAssertEqual(redemptionRequestIDs.count, 2)
        XCTAssertEqual(redemptionRequestIDs[0], redemptionRequestIDs[1])
        XCTAssertEqual(paths, [
            "/api/directory/v1/hosts/bootstrap",
            "/api/directory/v1/pairings",
            "/api/directory/v1/pairings/redeem",
            "/api/directory/v1/pairings/redeem"
        ])
    }

    func testNonLoopbackHTTPEndpointIsRejected() throws {
        let service = "io.aerodesk.tests.directory-client-url.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        XCTAssertThrowsError(try DirectoryClient(
            baseURL: URL(string: "http://directory.example/api/directory")!,
            identity: identity
        ))
    }

    func testHeartbeatSignsTheSharedPresenceContract() async throws {
        let service = "io.aerodesk.tests.directory-client-presence.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        DirectoryStubProtocol.handler = { request in
            guard request.url?.path == "/api/directory/v1/presence",
                  let body = self.jsonBody(request),
                  let hostID = body["hostId"] as? String,
                  let requestID = body["requestId"] as? String,
                  let issuedAt = (body["issuedAt"] as? NSNumber)?.int64Value,
                  let signature = body["signature"] as? String,
                  let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
            XCTAssertEqual(hostID, identity.deviceID)
            XCTAssertTrue(self.verify(
                signatureData,
                message: self.signingMessage("presence", hostID, requestID, String(issuedAt)),
                publicKey: identity.publicKey
            ))
            return (200, self.jsonData([
                "hostId": hostID,
                "presence": "online",
                "lastSeen": self.iso8601(Date(timeIntervalSince1970: Double(issuedAt)))
            ]))
        }

        let client = try makeClient(identity: identity)
        let presence = try await client.heartbeat()
        XCTAssertLessThan(abs(presence.timeIntervalSince1970 - Date().timeIntervalSince1970), 1.5)
    }

    func testHostSessionApprovalVerifiesServerChallengeAndSignsDecision() async throws {
        let service = "io.aerodesk.tests.session-approval.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        let serverKey = Curve25519.Signing.PrivateKey()
        let sessionID = String(repeating: "11", count: 16)
        let clientID = String(repeating: "22", count: 32)
        let pairID = String(repeating: "33", count: 16)
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let expiresAt = issuedAt + 40
        let challengeFields = [
            "aerodesk-session-host-challenge-v1", sessionID, clientID, identity.deviceID, pairID,
            String(repeating: "44", count: 32), String(repeating: "55", count: 32),
            String(repeating: "66", count: 32), "pending", String(expiresAt)
        ]
        let challengeSignature = try serverKey.signature(for: Data(challengeFields.joined(separator: "\n").utf8))
        let challengeJSON: [String: Any] = [
            "sessionId": sessionID,
            "clientId": clientID,
            "hostId": identity.deviceID,
            "pairId": pairID,
            "clientNonce": challengeFields[5],
            "serverNonce": challengeFields[6],
            "hostNonce": challengeFields[7],
            "state": "pending",
            "expiresAt": expiresAt,
            "signature": rawBase64(challengeSignature)
        ]
        var decisionRequests = 0
        var decisionRequestIDs: [String] = []
        DirectoryStubProtocol.handler = { request in
            switch request.url?.path {
            case "/api/directory/v1/session-key":
                XCTAssertEqual(request.httpMethod, "GET")
                return (200, self.jsonData(["publicKey": self.rawBase64(serverKey.publicKey.rawRepresentation)]))
            case "/api/directory/v1/sessions/pending":
                guard request.httpMethod == "POST", let body = self.jsonBody(request),
                      let hostID = body["hostId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let timestamp = (body["issuedAt"] as? NSNumber)?.int64Value,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(hostID, identity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("session-pending", hostID, requestID, String(timestamp)),
                    publicKey: identity.publicKey
                ))
                return (200, self.jsonData(["hostId": hostID, "sessions": [challengeJSON]]))
            case "/api/directory/v1/sessions/decision":
                decisionRequests += 1
                guard request.httpMethod == "POST", let body = self.jsonBody(request),
                      let decision = body["decision"] as? String,
                      let requestID = body["requestId"] as? String,
                      let hostSignature = body["hostSignature"] as? String,
                      let signatureData = self.decodeRawBase64(hostSignature) else { return (400, Data()) }
                decisionRequestIDs.append(requestID)
                XCTAssertEqual(decision, "approve")
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: Data(([
                        "aerodesk-session-host-decision-v1"
                    ] + Array(challengeFields.dropFirst()) + [decision]).joined(separator: "\n").utf8),
                    publicKey: identity.publicKey
                ))
                return (200, self.jsonData([
                    "sessionId": sessionID,
                    "state": "approved",
                    "expiresAt": issuedAt + 3600,
                    "authorization": "short-lived-session-grant"
                ]))
            default:
                return (404, Data())
            }
        }

        let client = try makeClient(identity: identity)
        let pending = try await client.pendingSessionApprovals()
        XCTAssertEqual(pending.count, 1)
        XCTAssertEqual(pending[0].sessionID, sessionID)
        let result = try await client.decideSession(pending[0], approve: true)
        XCTAssertEqual(result.state, "approved")
        XCTAssertEqual(result.authorization, "short-lived-session-grant")

        let retry = try await client.decideSession(pending[0], approve: true)
        XCTAssertEqual(retry.authorization, result.authorization)
        XCTAssertEqual(decisionRequests, 2)
        XCTAssertEqual(decisionRequestIDs.count, 2)
        XCTAssertEqual(decisionRequestIDs[0], decisionRequestIDs[1])

        let forged = DirectorySessionApprovalChallenge(
            sessionID: pending[0].sessionID,
            clientID: pending[0].clientID,
            hostID: pending[0].hostID,
            pairID: pending[0].pairID,
            clientNonce: String(repeating: "77", count: 32),
            serverNonce: pending[0].serverNonce,
            hostNonce: pending[0].hostNonce,
            state: pending[0].state,
            expiresAt: pending[0].expiresAt,
            signature: pending[0].signature
        )
        do {
            _ = try await client.decideSession(forged, approve: true)
            XCTFail("tampered host challenge should not be signed")
        } catch {
            guard case DirectoryClientError.invalidResponse = error else {
                return XCTFail("unexpected challenge error: \(error)")
            }
        }
        XCTAssertEqual(decisionRequests, 2)
    }

    func testEndSessionSignsTheSharedAuthorizationContract() async throws {
        let service = "io.aerodesk.tests.session-end.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        let sessionID = String(repeating: "11", count: 16)
        let pairID = String(repeating: "22", count: 16)
        var requestCount = 0

        DirectoryStubProtocol.handler = { request in
            requestCount += 1
            guard request.url?.path == "/api/directory/v1/sessions/end",
                  request.httpMethod == "POST",
                  let body = self.jsonBody(request),
                  let requestedSessionID = body["sessionId"] as? String,
                  let requestedPairID = body["pairId"] as? String,
                  let actorID = body["actorId"] as? String,
                  let actorRole = body["actorRole"] as? String,
                  let requestID = body["requestId"] as? String,
                  let issuedAt = (body["issuedAt"] as? NSNumber)?.int64Value,
                  let signature = body["signature"] as? String,
                  let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
            XCTAssertEqual(requestedSessionID, sessionID)
            XCTAssertEqual(requestedPairID, pairID)
            XCTAssertEqual(actorID, identity.deviceID)
            XCTAssertEqual(actorRole, "host")
            XCTAssertTrue(self.verify(
                signatureData,
                message: self.signingMessage(
                    "session-end", sessionID, pairID, "host", identity.deviceID, requestID, String(issuedAt)
                ),
                publicKey: identity.publicKey
            ))
            return (200, self.jsonData(["sessionId": sessionID, "state": "ended"]))
        }

        let client = try makeClient(identity: identity)
        try await client.endSession(sessionID: sessionID, pairID: pairID, actorRole: "host")
        XCTAssertEqual(requestCount, 1)

        do {
            try await client.endSession(sessionID: sessionID, pairID: pairID, actorRole: "administrator")
            XCTFail("unsupported session actor should be rejected")
        } catch {
            guard case DirectoryClientError.invalidArgument = error else {
                return XCTFail("unexpected actor validation error: \(error)")
            }
        }
        XCTAssertEqual(requestCount, 1)
    }

    func testActiveHostSessionsSignsRecoveryRequestAndValidatesGrant() async throws {
        let service = "io.aerodesk.tests.session-recovery.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        let sessionID = String(repeating: "11", count: 16)
        let pairID = String(repeating: "22", count: 16)
        let clientID = String(repeating: "33", count: 32)
        let expiresAt = Int64(Date().timeIntervalSince1970) + 600

        DirectoryStubProtocol.handler = { request in
            guard request.url?.path == "/api/directory/v1/sessions/active",
                  request.httpMethod == "POST",
                  let body = self.jsonBody(request),
                  let hostID = body["hostId"] as? String,
                  let requestID = body["requestId"] as? String,
                  let issuedAt = (body["issuedAt"] as? NSNumber)?.int64Value,
                  let signature = body["signature"] as? String,
                  let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
            XCTAssertEqual(hostID, identity.deviceID)
            XCTAssertTrue(self.verify(
                signatureData,
                message: self.signingMessage("session-active", hostID, requestID, String(issuedAt)),
                publicKey: identity.publicKey
            ))
            return (200, self.jsonData([
                "hostId": hostID,
                "sessions": [[
                    "sessionId": sessionID,
                    "pairId": pairID,
                    "clientId": clientID,
                    "expiresAt": expiresAt,
                    "authorization": "short-lived-host-grant"
                ]]
            ]))
        }

        let client = try makeClient(identity: identity)
        let sessions = try await client.activeHostSessions()
        XCTAssertEqual(sessions, [DirectoryActiveHostSession(
            sessionID: sessionID,
            pairID: pairID,
            clientID: clientID,
            expiresAt: expiresAt,
            authorization: "short-lived-host-grant"
        )])
    }

    func testResponseBodyLimitIsAppliedWhileReading() async throws {
        let service = "io.aerodesk.tests.directory-client-response-limit.\(UUID().uuidString)"
        let store = KeychainClientDeviceIdentityStore(service: service, account: "test")
        defer { try? store.deleteIdentity() }
        let identity = try store.loadOrCreateIdentity()
        DirectoryStubProtocol.handler = { _ in (200, Data(repeating: 0, count: (1 << 20) + 1)) }

        let client = try makeClient(identity: identity)
        do {
            _ = try await client.heartbeat()
            XCTFail("oversized response should be rejected")
        } catch {
            guard let directoryError = error as? DirectoryClientError,
                  case .invalidResponse = directoryError else {
                return XCTFail("unexpected error: \(error)")
            }
        }
    }

    func testHostTransitionsAndClientQueriesShareTheDirectoryContract() async throws {
        let hostStore = KeychainClientDeviceIdentityStore(
            service: "io.aerodesk.tests.directory-client-host.\(UUID().uuidString)", account: "test"
        )
        let clientStore = KeychainClientDeviceIdentityStore(
            service: "io.aerodesk.tests.directory-client-client.\(UUID().uuidString)", account: "test"
        )
        defer {
            try? hostStore.deleteIdentity()
            try? clientStore.deleteIdentity()
        }
        let hostIdentity = try hostStore.loadOrCreateIdentity()
        let clientIdentity = try clientStore.loadOrCreateIdentity()
        let pairID = String(repeating: "ab", count: 16)
        var pairState = "pending"
        let issuedAt = Int64(Date().timeIntervalSince1970)
        let timestamp = iso8601(Date(timeIntervalSince1970: Double(issuedAt)))
        var paths: [String] = []

        DirectoryStubProtocol.handler = { request in
            guard let path = request.url?.path,
                  let body = self.jsonBody(request) else { return (400, Data()) }
            paths.append(path)
            switch path {
            case "/api/directory/v1/hosts/bootstrap":
                guard let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer bootstrap-secret-long-value-for-test")
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("bootstrap-host", requestID, hostIdentity.deviceID),
                    publicKey: hostIdentity.publicKey
                ))
                return (201, self.jsonData(["hostId": hostIdentity.deviceID]))

            case "/api/directory/v1/pairings/approve", "/api/directory/v1/pairings/revoke":
                guard let hostID = body["hostId"] as? String,
                      let requestedPairID = body["pairId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(hostID, hostIdentity.deviceID)
                XCTAssertEqual(requestedPairID, pairID)
                let action = path.hasSuffix("/approve") ? "pairing-approve" : "pairing-revoke"
                pairState = path.hasSuffix("/approve") ? "approved" : "revoked"
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage(action, hostID, requestedPairID, requestID),
                    publicKey: hostIdentity.publicKey
                ))
                return (200, self.jsonData(["pairId": pairID, "state": pairState]))

            case "/api/directory/v1/pairings/status":
                guard let requestedPairID = body["pairId"] as? String,
                      let clientID = body["clientId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(requestedPairID, pairID)
                XCTAssertEqual(clientID, clientIdentity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("pairing-status", pairID, clientID, requestID),
                    publicKey: clientIdentity.publicKey
                ))
                return (200, self.jsonData([
                    "pairId": pairID,
                    "hostId": hostIdentity.deviceID,
                    "hostPublicKey": self.rawBase64(hostIdentity.publicKey),
                    "state": pairState,
                    "presence": "online",
                    "lastSeen": timestamp
                ]))

            case "/api/directory/v1/devices":
                guard let hostID = body["hostId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(hostID, hostIdentity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("list-devices", hostID, requestID),
                    publicKey: hostIdentity.publicKey
                ))
                return (200, self.jsonData([
                    "hostId": hostID,
                    "presence": "online",
                    "lastSeen": timestamp,
                    "devices": [[
                        "pairId": pairID,
                        "clientId": clientIdentity.deviceID,
                        "clientPublicKey": self.rawBase64(clientIdentity.publicKey),
                        "state": pairState,
                        "createdAt": timestamp,
                        "updatedAt": timestamp
                    ]]
                ]))

            case "/api/directory/v1/presence":
                guard let hostID = body["hostId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let heartbeatTime = (body["issuedAt"] as? NSNumber)?.int64Value,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("presence", hostID, requestID, String(heartbeatTime)),
                    publicKey: hostIdentity.publicKey
                ))
                return (200, self.jsonData([
                    "hostId": hostID,
                    "presence": "online",
                    "lastSeen": self.iso8601(Date(timeIntervalSince1970: Double(heartbeatTime)))
                ]))

            default:
                return (404, Data())
            }
        }

        let host = try makeClient(identity: hostIdentity)
        let client = try makeClient(identity: clientIdentity)
        let bootstrappedID = try await host.bootstrapHost(hostKey: "bootstrap-secret-long-value-for-test")
        XCTAssertEqual(bootstrappedID, hostIdentity.deviceID)
        try await host.approvePairing(pairID: pairID)
        let approved = try await client.pairingStatus(pairID: pairID)
        XCTAssertEqual(approved.state, "approved")
        let devices = try await host.listDevices()
        XCTAssertEqual(devices.presence, "online")
        XCTAssertEqual(devices.devices.first?.clientID, clientIdentity.deviceID)
        XCTAssertEqual(devices.devices.first?.state, "approved")
        let presence = try await host.heartbeat()
        XCTAssertLessThan(abs(presence.timeIntervalSince1970 - Date().timeIntervalSince1970), 1.5)
        try await host.revokePairing(pairID: pairID)
        let revoked = try await client.pairingStatus(pairID: pairID)
        XCTAssertEqual(revoked.state, "revoked")
        XCTAssertEqual(paths, [
            "/api/directory/v1/hosts/bootstrap",
            "/api/directory/v1/pairings/approve",
            "/api/directory/v1/pairings/status",
            "/api/directory/v1/devices",
            "/api/directory/v1/presence",
            "/api/directory/v1/pairings/revoke",
            "/api/directory/v1/pairings/status"
        ])
    }

    func testPairedClientRequestsSessionAndVerifiesViewerGrant() async throws {
        let identityStore = KeychainClientDeviceIdentityStore(
            service: "io.aerodesk.tests.viewer-session.\(UUID().uuidString)", account: "test"
        )
        defer { try? identityStore.deleteIdentity() }
        let identity = try identityStore.loadOrCreateIdentity()
        let hostPrivateKey = Curve25519.Signing.PrivateKey()
        let hostPublicKey = hostPrivateKey.publicKey.rawRepresentation
        let hostID = identityID(hostPublicKey)
        let serverPrivateKey = Curve25519.Signing.PrivateKey()
        let pairID = String(repeating: "a4", count: 16)
        let sessionID = String(repeating: "b5", count: 16)
        let serverNonce = String(repeating: "d7", count: 32)
        var sessionExpiry: Int64 = 0
        var observedClientNonce = ""
        var checkedChallenge = false
        var checkedRequest = false
        var checkedStatus = false
        var sessionRequestAccepted = false
        var loseFirstRequestResponse = true

        DirectoryStubProtocol.handler = { request in
            guard let path = request.url?.path else { return (400, Data()) }
            let body = self.jsonBody(request) ?? [:]
            switch path {
            case "/api/directory/v1/pairings/status":
                guard let requestedPairID = body["pairId"] as? String,
                      let clientID = body["clientId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                XCTAssertEqual(requestedPairID, pairID)
                XCTAssertEqual(clientID, identity.deviceID)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage("pairing-status", pairID, identity.deviceID, requestID),
                    publicKey: identity.publicKey
                ))
                return (200, self.jsonData([
                    "pairId": pairID, "hostId": hostID,
                    "hostPublicKey": self.rawBase64(hostPublicKey), "state": "approved",
                    "presence": "online", "lastSeen": self.iso8601(Date())
                ]))

            case "/api/directory/v1/sessions/challenge":
                guard let requestPairID = body["pairId"] as? String,
                      let clientID = body["clientId"] as? String,
                      let nonce = body["clientNonce"] as? String,
                      let requestID = body["requestId"] as? String,
                      let issuedAt = (body["issuedAt"] as? NSNumber)?.int64Value,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                checkedChallenge = true
                XCTAssertEqual(requestPairID, pairID)
                XCTAssertEqual(clientID, identity.deviceID)
                XCTAssertEqual(nonce.count, 64)
                observedClientNonce = nonce
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage(
                        "session-challenge", pairID, identity.deviceID, nonce, requestID, String(issuedAt)
                    ),
                    publicKey: identity.publicKey
                ))
                sessionExpiry = Int64(Date().timeIntervalSince1970) + 70
                return (201, self.jsonData([
                    "sessionId": sessionID, "pairId": pairID, "clientId": identity.deviceID,
                    "hostId": hostID, "clientNonce": nonce, "serverNonce": serverNonce,
                    "expiresAt": sessionExpiry, "state": "challenge"
                ]))

            case "/api/directory/v1/sessions/request":
                guard let requestSessionID = body["sessionId"] as? String,
                      let requestPairID = body["pairId"] as? String,
                      let clientID = body["clientId"] as? String,
                      let requestHostID = body["hostId"] as? String,
                      let nonce = body["clientNonce"] as? String,
                      let serverNonce = body["serverNonce"] as? String,
                      let expiresAt = (body["expiresAt"] as? NSNumber)?.int64Value,
                      let requestID = body["requestId"] as? String,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                checkedRequest = true
                XCTAssertEqual(requestSessionID, sessionID)
                XCTAssertEqual(requestPairID, pairID)
                XCTAssertEqual(clientID, identity.deviceID)
                XCTAssertEqual(requestHostID, hostID)
                XCTAssertEqual(nonce, observedClientNonce)
                XCTAssertEqual(serverNonce, String(repeating: "d7", count: 32))
                XCTAssertEqual(expiresAt, sessionExpiry)
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage(
                        "session-request", sessionID, identity.deviceID, hostID, pairID,
                        nonce, serverNonce, String(expiresAt), requestID
                    ),
                    publicKey: identity.publicKey
                ))
                sessionRequestAccepted = true
                if loseFirstRequestResponse {
                    loseFirstRequestResponse = false
                    return (201, Data())
                }
                return (201, self.jsonData([
                    "sessionId": sessionID, "pairId": pairID, "state": "pending", "expiresAt": expiresAt
                ]))

            case "/api/directory/v1/sessions/status":
                guard let requestSessionID = body["sessionId"] as? String,
                      let requestPairID = body["pairId"] as? String,
                      let clientID = body["clientId"] as? String,
                      let requestID = body["requestId"] as? String,
                      let issuedAt = (body["issuedAt"] as? NSNumber)?.int64Value,
                      let signature = body["signature"] as? String,
                      let signatureData = self.decodeRawBase64(signature) else { return (400, Data()) }
                checkedStatus = true
                guard sessionRequestAccepted else { return (404, self.jsonData(["error": "not found"])) }
                XCTAssertTrue(self.verify(
                    signatureData,
                    message: self.signingMessage(
                        "session-status", requestSessionID, requestPairID, clientID, requestID, String(issuedAt)
                    ),
                    publicKey: identity.publicKey
                ))
                let tokenIssuedAt = Int64(Date().timeIntervalSince1970)
                let tokenExpiresAt = tokenIssuedAt + 3_500
                let tokenPayload = Data("{\"version\":1,\"audience\":\"viewer\",\"sessionId\":\"\(sessionID)\",\"clientId\":\"\(identity.deviceID)\",\"hostId\":\"\(hostID)\",\"pairId\":\"\(pairID)\",\"clientNonce\":\"\(observedClientNonce)\",\"serverNonce\":\"\(serverNonce)\",\"hostNonce\":\"\(String(repeating: "e8", count: 32))\",\"approval\":\"approved\",\"issuedAt\":\(tokenIssuedAt),\"expiresAt\":\(tokenExpiresAt)}".utf8)
                let tokenSignature = try? serverPrivateKey.signature(
                    for: Data("aerodesk-session-authorization-v1\n".utf8) + tokenPayload
                )
                guard let tokenSignature else { return (500, Data()) }
                let token = self.base64URL(tokenPayload) + "." + self.base64URL(tokenSignature)
                return (200, self.jsonData([
                    "sessionId": sessionID, "pairId": pairID, "state": "approved",
                    "expiresAt": tokenExpiresAt, "authorization": token
                ]))

            case "/api/directory/v1/session-key":
                return (200, self.jsonData(["publicKey": self.rawBase64(serverPrivateKey.publicKey.rawRepresentation)]))
            default:
                return (404, Data())
            }
        }

        let client = try makeClient(identity: identity)
        let mismatchedHostID = (hostID.first == "0" ? "1" : "0") + String(hostID.dropFirst())
        do {
            _ = try await client.requestSession(
                pairID: pairID,
                expectedHostID: mismatchedHostID,
                expectedHostPublicKey: hostPublicKey
            )
            XCTFail("A pairing redirected to a different host ID must be rejected before requesting a session")
        } catch DirectoryClientError.invalidArgument {
        }
        var mismatchedHostKeyBytes = Array(hostPublicKey)
        mismatchedHostKeyBytes[0] ^= 1
        do {
            _ = try await client.requestSession(
                pairID: pairID,
                expectedHostID: hostID,
                expectedHostPublicKey: Data(mismatchedHostKeyBytes)
            )
            XCTFail("A pairing redirected to a different host key must be rejected before requesting a session")
        } catch DirectoryClientError.invalidArgument {
        }
        XCTAssertFalse(checkedChallenge, "The client must verify the saved host before creating a session request")

        let pending: DirectoryViewerSession
        do {
            pending = try await client.requestSession(
                pairID: pairID,
                expectedHostID: hostID,
                expectedHostPublicKey: hostPublicKey
            )
            XCTFail("A lost accepted-session response must preserve an uncertain session handle")
        } catch let DirectoryClientError.sessionRequestOutcomeUnknown(uncertain) {
            pending = uncertain
        }
        XCTAssertTrue(checkedChallenge)
        XCTAssertTrue(checkedRequest)
        XCTAssertEqual(pending.state, "pending")
        XCTAssertEqual(pending.sessionID, sessionID)
        XCTAssertNil(pending.authorization)

        let approved = try await client.viewerSessionStatus(
            sessionID: pending.sessionID, pairID: pairID, expectedHostID: hostID
        )
        XCTAssertTrue(checkedStatus)
        XCTAssertEqual(approved.state, "approved")
        XCTAssertEqual(approved.hostID, hostID)
        XCTAssertNotNil(approved.authorization)
    }

    private func makeClient(identity: ClientDeviceIdentity) throws -> DirectoryClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [DirectoryStubProtocol.self]
        return try DirectoryClient(
            baseURL: URL(string: "https://directory.example/api/directory")!,
            identity: identity,
            sessionConfiguration: configuration
        )
    }

    private func jsonBody(_ request: URLRequest) -> [String: Any]? {
        let data: Data
        if let body = request.httpBody {
            data = body
        } else if let stream = request.httpBodyStream {
            stream.open()
            defer { stream.close() }
            var body = Data()
            var buffer = [UInt8](repeating: 0, count: 4096)
            while true {
                let count = stream.read(&buffer, maxLength: buffer.count)
                if count < 0 { return nil }
                if count == 0 { break }
                body.append(contentsOf: buffer.prefix(count))
            }
            data = body
        } else {
            return nil
        }
        return (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
    }

    private func jsonData(_ object: [String: Any]) -> Data {
        (try? JSONSerialization.data(withJSONObject: object)) ?? Data()
    }

    private func signingMessage(_ action: String, _ fields: String...) -> Data {
        Data(((["aerodesk-directory-v1", action] + fields).joined(separator: "\n")).utf8)
    }

    private func verify(_ signature: Data, message: Data, publicKey: Data) -> Bool {
        guard let key = try? Curve25519.Signing.PublicKey(rawRepresentation: publicKey) else { return false }
        return key.isValidSignature(signature, for: message)
    }

    private func identityID(_ publicKey: Data) -> String {
        SHA256.hash(data: publicKey).map { String(format: "%02x", $0) }.joined()
    }

    private func rawBase64(_ data: Data) -> String {
        data.base64EncodedString().replacingOccurrences(of: "=", with: "")
    }

    private func base64URL(_ data: Data) -> String {
        rawBase64(data).replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
    }

    private func decodeRawBase64(_ value: String) -> Data? {
        let padding = String(repeating: "=", count: (4 - value.count % 4) % 4)
        return Data(base64Encoded: value + padding)
    }

    private func iso8601(_ date: Date) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        return formatter.string(from: date)
    }
}

private final class DirectoryStubProtocol: URLProtocol {
    nonisolated(unsafe) static var handler: ((URLRequest) -> (Int, Data))?

    override class func canInit(with request: URLRequest) -> Bool {
        request.url?.host == "directory.example"
    }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.handler, let url = request.url else {
            client?.urlProtocol(self, didFailWithError: DirectoryClientError.invalidResponse)
            return
        }
        let (status, data) = handler(request)
        guard let response = HTTPURLResponse(
            url: url,
            statusCode: status,
            httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": "application/json"]
        ) else {
            client?.urlProtocol(self, didFailWithError: DirectoryClientError.invalidResponse)
            return
        }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
