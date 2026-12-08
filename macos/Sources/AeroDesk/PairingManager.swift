import AeroDeskCore
import Combine
import Foundation

@MainActor
final class PairingManager: ObservableObject {
    @Published private(set) var invitation: DirectoryInvitation?
    @Published private(set) var hostDevices: [DirectoryDevice] = []
    @Published private(set) var savedHosts: [PairedHost] = []
    @Published private(set) var savedStatuses: [String: DirectoryPairingStatus] = [:]
    @Published private(set) var savedStatusErrors: [String: String] = [:]
    @Published private(set) var hostPresence: String?
    @Published private(set) var hostPresenceError: String?
    @Published private(set) var isBusy = false
    @Published var errorMessage: String?

    private let identityStore = KeychainClientDeviceIdentityStore()
    private let deviceStore: PairedDeviceStore?

    init() {
        deviceStore = try? PairedDeviceStore()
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
                } catch {
                    if Task.isCancelled { return }
                    hostPresence = "offline"
                    hostPresenceError = error.localizedDescription
                }
                do {
                    try await Task.sleep(for: .seconds(30))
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
            if approve { try await client.approvePairing(pairID: pairID) }
            else { try await client.revokePairing(pairID: pairID) }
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
