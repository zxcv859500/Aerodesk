import AeroDeskCore
import Combine
import Foundation

@MainActor
final class PairingManager: ObservableObject {
    @Published private(set) var invitation: DirectoryInvitation?
    @Published private(set) var hostDevices: [DirectoryDevice] = []
    @Published private(set) var pendingSessionApprovals: [DirectorySessionApprovalChallenge] = []
    @Published private(set) var activeHostSessions: [DirectoryActiveHostSession] = []
    @Published private(set) var sessionTerminationRetries: Set<String> = []
    @Published private(set) var sessionApprovalError: String?
    @Published private(set) var sessionApprovalStatus: String?
    @Published private(set) var savedHosts: [PairedHost] = []
    @Published private(set) var savedStatuses: [String: DirectoryPairingStatus] = [:]
    @Published private(set) var savedStatusErrors: [String: String] = [:]
    @Published private(set) var hostPresence: String?
    @Published private(set) var hostPresenceError: String?
    @Published private(set) var isBusy = false
    @Published var errorMessage: String?

    private let identityStore = KeychainClientDeviceIdentityStore()
    private let deviceStore: PairedDeviceStore?
    private let sessionDecisionHandler: ((DirectorySessionApprovalChallenge, Bool) async throws -> DirectorySessionDecision)?
    private var hostSessionAuthorizations: [String: (value: String, expiresAt: Int64, pairID: String)] = [:]
    private var sessionDecisionRetries: [String: (challenge: DirectorySessionApprovalChallenge, approve: Bool)] = [:]

    init(
        initialSessionApprovals: [DirectorySessionApprovalChallenge] = [],
        initialActiveHostSessions: [DirectoryActiveHostSession] = [],
        sessionDecisionHandler: ((DirectorySessionApprovalChallenge, Bool) async throws -> DirectorySessionDecision)? = nil
    ) {
        deviceStore = try? PairedDeviceStore()
        pendingSessionApprovals = initialSessionApprovals
        activeHostSessions = initialActiveHostSessions
        self.sessionDecisionHandler = sessionDecisionHandler
    }

    func loadSavedHosts() {
        do {
            savedHosts = try deviceStore?.load() ?? []
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func createInvitation(relayAddress: String, hostKey: String) async {
        guard beginOperation() else { return }
        defer { isBusy = false }
        do {
            let client = try makeClient(relayAddress: relayAddress)
            _ = try await client.bootstrapHost(hostKey: hostKey)
            invitation = try await client.createInvitation(expiresAt: Date().addingTimeInterval(4 * 60))
            await refreshHostSnapshot(using: client)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func refreshHostDevices(relayAddress: String) async {
        guard beginOperation() else { return }
        defer { isBusy = false }
        do {
            let client = try makeClient(relayAddress: relayAddress)
            await refreshHostSnapshot(using: client)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func approve(pairID: String, relayAddress: String) async {
        await transition(pairID: pairID, relayAddress: relayAddress, approve: true)
    }

    func revoke(pairID: String, relayAddress: String) async {
        await transition(pairID: pairID, relayAddress: relayAddress, approve: false)
    }

    func pair(code: String, displayName: String, relayAddress: String) async {
        guard beginOperation() else { return }
        defer { isBusy = false }
        do {
            guard let deviceStore else { throw PairedDeviceStoreError.invalidPath }
            let name = displayName.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !name.isEmpty, name.utf8.count <= 128 else {
                throw PairedDeviceStoreError.invalidRecord
            }
            let url = try Self.directoryURL(relayAddress)
            let client = try makeClient(directoryURL: url)
            let pairing = try await client.redeemInvitation(code: code.trimmingCharacters(in: .whitespacesAndNewlines))
            let host = try PairedHost(
                pairID: pairing.id,
                hostID: pairing.hostID,
                hostPublicKey: pairing.hostPublicKey,
                directoryURL: url.absoluteString,
                displayName: name
            )
            try deviceStore.upsert(host)
            savedHosts = try deviceStore.load()
            savedStatuses.removeValue(forKey: pairing.id)
            do {
                let status = try await client.pairingStatus(pairID: pairing.id)
                guard status.hostID == host.hostID, status.hostPublicKey == host.hostPublicKey else {
                    throw DirectoryClientError.invalidResponse
                }
                savedStatuses[pairing.id] = status
                savedStatusErrors.removeValue(forKey: pairing.id)
            } catch {
                savedStatusErrors[pairing.id] = error.localizedDescription
            }
            invitation = nil
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func refreshSavedHosts() async {
        guard beginOperation() else { return }
        defer { isBusy = false }
        do {
            guard let deviceStore else { throw PairedDeviceStoreError.invalidPath }
            savedHosts = try deviceStore.load()
            let identity = try identityStore.loadOrCreateIdentity()
            var statuses: [String: DirectoryPairingStatus] = [:]
            var statusErrors: [String: String] = [:]
            for host in savedHosts {
                do {
                    let url = try Self.directoryURL(host.directoryURL)
                    let client = try DirectoryClient(baseURL: url, identity: identity)
                    let status = try await client.pairingStatus(pairID: host.pairID)
                    guard status.hostID == host.hostID, status.hostPublicKey == host.hostPublicKey else {
                        throw DirectoryClientError.invalidResponse
                    }
                    statuses[host.pairID] = status
                } catch {
                    statusErrors[host.pairID] = error.localizedDescription
                }
            }
            savedStatuses = statuses
            savedStatusErrors = statusErrors
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func maintainHostPresence(relayAddress: String, hostKey: String) async {
        guard !relayAddress.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              hostKey.utf8.count >= 32 else {
            hostPresence = nil
            hostPresenceError = nil
            return
        }
        do {
            let client = try makeClient(relayAddress: relayAddress)
            var isBootstrapped = false
            while !Task.isCancelled {
                do {
                    if !isBootstrapped {
                        _ = try await client.bootstrapHost(hostKey: hostKey)
                        isBootstrapped = true
                    }
                    _ = try await client.heartbeat()
                    hostPresence = "online"
                    hostPresenceError = nil
                    do {
                        hostDevices = try await client.listDevices().devices
                    } catch {
                        hostPresenceError = error.localizedDescription
                    }
                    await refreshPendingSessionApprovals(using: client)
                } catch {
                    if Task.isCancelled { return }
                    hostPresence = "offline"
                    hostPresenceError = error.localizedDescription
                }
                do {
                    try await Task.sleep(for: .seconds(10))
                } catch {
                    return
                }
            }
        } catch {
            if Task.isCancelled { return }
            hostPresence = "offline"
            hostPresenceError = error.localizedDescription
        }
    }

    private func refreshHostSnapshot(using client: DirectoryClient) async {
        do {
            _ = try await client.heartbeat()
            hostPresence = "online"
            hostPresenceError = nil
        } catch {
            hostPresence = "offline"
            hostPresenceError = error.localizedDescription
        }
        do {
            hostDevices = try await client.listDevices().devices
        } catch {
            hostPresenceError = error.localizedDescription
        }
        await refreshPendingSessionApprovals(using: client)
    }

    private func refreshPendingSessionApprovals(using client: DirectoryClient) async {
        do {
            let serverPending = try await client.pendingSessionApprovals()
            var challenges = Dictionary(uniqueKeysWithValues: serverPending.map { ($0.sessionID, $0) })
            for retry in sessionDecisionRetries.values {
                challenges[retry.challenge.sessionID] = retry.challenge
            }
            pendingSessionApprovals = challenges.values.sorted { $0.sessionID < $1.sessionID }
            if sessionDecisionRetries.isEmpty { sessionApprovalError = nil }
            if pendingSessionApprovals.isEmpty {
                sessionApprovalStatus = "대기 중인 세션 요청이 없습니다."
            } else {
                sessionApprovalStatus = nil
            }
        } catch {
            sessionApprovalError = error.localizedDescription
        }

        do {
            activeHostSessions = try await client.activeHostSessions()
            sessionTerminationRetries.formIntersection(Set(activeHostSessions.map(\.sessionID)))
        } catch {
            if sessionApprovalError == nil { sessionApprovalError = error.localizedDescription }
        }
    }

    func sessionDecisionToRetry(sessionID: String) -> Bool? {
        sessionDecisionRetries[sessionID]?.approve
    }

    func decideSession(sessionID: String, relayAddress: String, approve: Bool) async -> DirectorySessionDecision? {
        guard let challenge = sessionDecisionRetries[sessionID]?.challenge ??
                pendingSessionApprovals.first(where: { $0.sessionID == sessionID }),
              sessionDecisionRetries[sessionID].map({ $0.approve == approve }) ?? true,
              beginOperation() else { return nil }
        defer { isBusy = false }
        do {
            let decision: DirectorySessionDecision
            if let sessionDecisionHandler {
                decision = try await sessionDecisionHandler(challenge, approve)
            } else {
                let client = try makeClient(relayAddress: relayAddress)
                decision = try await client.decideSession(challenge, approve: approve)
            }
            if let authorization = decision.authorization, let expiresAt = decision.expiresAt {
                hostSessionAuthorizations[sessionID] = (authorization, expiresAt, challenge.pairID)
            }
            sessionDecisionRetries.removeValue(forKey: sessionID)
            pendingSessionApprovals.removeAll { $0.sessionID == sessionID }
            sessionApprovalStatus = approve ? "세션 연결 요청을 승인했습니다." : "세션 연결 요청을 거절했습니다."
            sessionApprovalError = nil
            return decision
        } catch let error as DirectoryClientError {
            switch error {
            case .httpStatus(401), .httpStatus(404), .httpStatus(409):
                sessionDecisionRetries.removeValue(forKey: sessionID)
                pendingSessionApprovals.removeAll { $0.sessionID == sessionID }
            default:
                sessionDecisionRetries[sessionID] = (challenge, approve)
            }
            sessionApprovalError = error.localizedDescription
            return nil
        } catch {
            sessionDecisionRetries[sessionID] = (challenge, approve)
            sessionApprovalError = error.localizedDescription
            return nil
        }
    }

    /// Transfers a host grant once to the native transport. It is memory-only and expires with the server grant.
    func takeHostSessionAuthorization(sessionID: String) -> String? {
        guard let stored = hostSessionAuthorizations.removeValue(forKey: sessionID),
              stored.expiresAt > Int64(Date().timeIntervalSince1970) else { return nil }
        return stored.value
    }

    func endApprovedSession(sessionID: String, pairID: String, relayAddress: String) async {
        do {
            let client = try makeClient(relayAddress: relayAddress)
            try await client.endSession(sessionID: sessionID, pairID: pairID, actorRole: "host")
            hostSessionAuthorizations.removeValue(forKey: sessionID)
            activeHostSessions.removeAll { $0.sessionID == sessionID }
            sessionTerminationRetries.remove(sessionID)
            sessionApprovalStatus = "세션을 종료했습니다."
            sessionApprovalError = nil
        } catch let error as DirectoryClientError {
            switch error {
            case .httpStatus(401), .httpStatus(404):
                hostSessionAuthorizations.removeValue(forKey: sessionID)
                activeHostSessions.removeAll { $0.sessionID == sessionID }
                sessionTerminationRetries.remove(sessionID)
            default:
                sessionTerminationRetries.insert(sessionID)
                sessionApprovalError = error.localizedDescription
            }
        } catch {
            sessionTerminationRetries.insert(sessionID)
            sessionApprovalError = error.localizedDescription
        }
    }

    func forget(pairID: String) {
        do {
            guard let deviceStore else { throw PairedDeviceStoreError.invalidPath }
            try deviceStore.remove(pairID: pairID)
            savedHosts = try deviceStore.load()
            savedStatuses.removeValue(forKey: pairID)
            savedStatusErrors.removeValue(forKey: pairID)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func transition(pairID: String, relayAddress: String, approve: Bool) async {
        guard beginOperation() else { return }
        defer { isBusy = false }
        do {
            let client = try makeClient(relayAddress: relayAddress)
            if approve {
                try await client.approvePairing(pairID: pairID)
            } else {
                try await client.revokePairing(pairID: pairID)
                hostSessionAuthorizations = hostSessionAuthorizations.filter { $0.value.pairID != pairID }
            }
            await refreshHostSnapshot(using: client)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func beginOperation() -> Bool {
        guard !isBusy else { return false }
        isBusy = true
        errorMessage = nil
        return true
    }

    private func makeClient(relayAddress: String) throws -> DirectoryClient {
        try makeClient(directoryURL: Self.directoryURL(relayAddress))
    }

    private func makeClient(directoryURL: URL) throws -> DirectoryClient {
        let identity = try identityStore.loadOrCreateIdentity()
        return try DirectoryClient(baseURL: directoryURL, identity: identity)
    }

    private static func directoryURL(_ rawAddress: String) throws -> URL {
        guard var components = URLComponents(string: rawAddress.trimmingCharacters(in: .whitespacesAndNewlines)),
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              components.path.isEmpty || components.path == "/" else {
            throw DirectoryClientError.invalidEndpoint
        }
        components.path = "/api/directory"
        guard let url = components.url else { throw DirectoryClientError.invalidEndpoint }
        return url
    }
}
