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
