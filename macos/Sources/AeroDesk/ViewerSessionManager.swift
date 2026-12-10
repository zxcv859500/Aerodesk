import AeroDeskCore
import Combine
import Foundation

struct ViewerScreenDescriptor: Identifiable, Hashable {
    let index: Int
    let name: String
    let width: Int
    let height: Int
    var id: Int { index }
}

@MainActor
final class ViewerSessionManager: ObservableObject {
    @Published private(set) var hosts: [PairedHost]
    @Published var selectedPairID = ""
    @Published private(set) var session: DirectoryViewerSession?
    @Published private(set) var status = "연결할 기기를 선택하세요."
    @Published private(set) var errorMessage: String?
    @Published private(set) var latestFrame: Data?
    @Published private(set) var frameDurationUS: UInt32 = 16_667
    @Published private(set) var screens: [ViewerScreenDescriptor] = []
    @Published private(set) var didReceiveScreenMetadata = false
    @Published private(set) var screenFrames: [Int: Data] = [:]
    @Published private(set) var screenFrameDurations: [Int: UInt32] = [:]
    @Published private(set) var remoteClipboardText: String?
    @Published private(set) var isConnected = false
    @Published private(set) var isHostAudioAvailable = false
    @Published private(set) var isHostAudioEnabled = false
    @Published private(set) var isAudioMuted = true
    @Published private(set) var isBusy = false

    private let identityStore = KeychainClientDeviceIdentityStore()
    private let remoteAudioPlayback = RemoteAudioPlayback()
    private let deviceStore: PairedDeviceStore?
    private let usesInitialHosts: Bool
    private var currentHost: PairedHost?
    private var engine: ViewerEngineBridge?
    private var requestOutcomeUnknown = false
    private let requestOperation: ((PairedHost) async throws -> DirectoryViewerSession)?
    private let statusOperation: ((PairedHost, DirectoryViewerSession) async throws -> DirectoryViewerSession)?
    private let endOperation: ((PairedHost, DirectoryViewerSession) async throws -> Void)?
    private let startOperation: ((PairedHost, DirectoryViewerSession) throws -> Void)?

    init(
        initialHosts: [PairedHost]? = nil,
        requestOperation: ((PairedHost) async throws -> DirectoryViewerSession)? = nil,
        statusOperation: ((PairedHost, DirectoryViewerSession) async throws -> DirectoryViewerSession)? = nil,
        endOperation: ((PairedHost, DirectoryViewerSession) async throws -> Void)? = nil,
        startOperation: ((PairedHost, DirectoryViewerSession) throws -> Void)? = nil
    ) {
        deviceStore = try? PairedDeviceStore()
        hosts = initialHosts ?? []
        usesInitialHosts = initialHosts != nil
        self.requestOperation = requestOperation
        self.statusOperation = statusOperation
        self.endOperation = endOperation
        self.startOperation = startOperation
        selectedPairID = initialHosts?.first?.pairID ?? ""
    }

    var selectedHost: PairedHost? { hosts.first { $0.pairID == selectedPairID } }
    var canPlayRemoteAudio: Bool { isConnected && isHostAudioAvailable && isHostAudioEnabled }

    func toggleRemoteAudio() {
        guard canPlayRemoteAudio else { return }
        isAudioMuted.toggle()
        remoteAudioPlayback.setMuted(isAudioMuted)
    }

    var visibleScreens: [ViewerScreenDescriptor] {
        guard didReceiveScreenMetadata else {
            return screens.isEmpty
                ? [ViewerScreenDescriptor(index: 0, name: "화면 1", width: 1, height: 1)]
                : screens
        }
        return screens
    }

    func loadSavedHosts() {
        guard !usesInitialHosts else { return }
        guard let deviceStore else { return }
        do {
            hosts = try deviceStore.load()
            if !hosts.contains(where: { $0.pairID == selectedPairID }) {
                selectedPairID = hosts.first?.pairID ?? ""
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func requestSession() async {
        guard !isBusy, session?.state != "pending", session?.state != "approved",
              let host = selectedHost else { return }
        isBusy = true
        defer { isBusy = false }
        errorMessage = nil
        clearVideoFrames()
        remoteClipboardText = nil
        isConnected = false
        requestOutcomeUnknown = false
        do {
            let requested: DirectoryViewerSession
            if let requestOperation {
                requested = try await requestOperation(host)
            } else {
                let client = try makeClient(for: host)
                requested = try await client.requestSession(
                    pairID: host.pairID,
                    expectedHostID: host.hostID,
                    expectedHostPublicKey: host.hostPublicKey
                )
            }
            guard requested.pairID == host.pairID, requested.hostID == host.hostID,
                  requested.state == "pending" else {
                throw DirectoryClientError.invalidResponse
            }
            currentHost = host
            session = requested
            status = "호스트 승인을 기다리고 있습니다."
        } catch let DirectoryClientError.sessionRequestOutcomeUnknown(uncertain) {
            guard uncertain.pairID == host.pairID, uncertain.hostID == host.hostID,
                  uncertain.state == "pending" else {
                errorMessage = DirectoryClientError.invalidResponse.localizedDescription
                status = "세션 요청을 시작하지 못했습니다."
                return
            }
            currentHost = host
            session = uncertain
            requestOutcomeUnknown = true
            status = "세션 요청 결과를 확인하고 있습니다."
        } catch {
            errorMessage = error.localizedDescription
            status = "세션 요청을 시작하지 못했습니다."
        }
    }

    func refreshStatus() async {
        guard !isBusy, let host = currentHost ?? selectedHost,
              let session, session.state == "pending" else { return }
        isBusy = true
        defer { isBusy = false }
        do {
            let updated: DirectoryViewerSession
            if let statusOperation {
                updated = try await statusOperation(host, session)
            } else {
                let client = try makeClient(for: host)
                updated = try await client.viewerSessionStatus(
                    sessionID: session.sessionID,
                    pairID: session.pairID,
                    expectedHostID: host.hostID
                )
            }
            guard updated.sessionID == session.sessionID, updated.pairID == host.pairID,
                  updated.hostID == host.hostID else {
                throw DirectoryClientError.invalidResponse
            }
            self.session = updated
            requestOutcomeUnknown = false
            switch updated.state {
            case "pending":
                status = "호스트 승인을 기다리고 있습니다."
            case "approved":
                guard updated.authorization?.isEmpty == false else { throw DirectoryClientError.invalidResponse }
                currentHost = host
                status = "승인됨 · 호스트 연결 중"
                try startViewer(host: host, session: updated)
            case "denied": status = "호스트가 연결 요청을 거절했습니다."
            case "revoked": status = "페어링이 취소되었습니다."
            case "expired": status = "세션 요청이 만료되었습니다."
            default: status = "세션이 종료되었습니다."
            }
            errorMessage = nil
        } catch {
            if requestOutcomeUnknown, Self.isUnknownSession(error) {
                self.session = nil
                currentHost = nil
                requestOutcomeUnknown = false
                clearVideoFrames()
                isConnected = false
                status = "세션 요청을 확인할 수 없습니다. 다시 요청하세요."
                errorMessage = nil
                return
            }
            errorMessage = error.localizedDescription
            status = "세션 상태를 확인하지 못했습니다."
        }
    }

    func cancelOrEndSession() async {
        guard !isBusy, let session, let host = currentHost ?? selectedHost else { return }
        isBusy = true
        defer { isBusy = false }
        errorMessage = nil
        engine?.sendControl(["type": "release"])
        engine?.stop()
        engine = nil
        isConnected = false
        clearVideoFrames()
        remoteClipboardText = nil
        do {
            if let endOperation {
                try await endOperation(host, session)
            } else {
                try await makeClient(for: host).endSession(
                    sessionID: session.sessionID, pairID: session.pairID, actorRole: "viewer"
                )
            }
            self.session = DirectoryViewerSession(
                sessionID: session.sessionID,
                pairID: session.pairID,
                clientID: session.clientID,
                hostID: session.hostID,
                state: "ended",
                expiresAt: session.expiresAt,
                authorization: nil
            )
            requestOutcomeUnknown = false
            status = session.state == "pending" ? "세션 요청을 취소했습니다." : "세션을 종료했습니다."
        } catch {
            if requestOutcomeUnknown, Self.isUnknownSession(error) {
                self.session = nil
                currentHost = nil
                requestOutcomeUnknown = false
                status = "서버에서 요청을 찾지 못해 취소했습니다."
                errorMessage = nil
                return
            }
            errorMessage = error.localizedDescription
            status = "세션 종료 요청을 완료하지 못했습니다."
        }
    }

    func stopImmediately() {
        engine?.sendControl(["type": "release"])
        engine?.stop()
        engine = nil
        isConnected = false
        clearVideoFrames()
        guard let session, let host = currentHost ?? selectedHost,
              session.state == "pending" || session.state == "approved" else { return }
        let identityStore = self.identityStore
        Task {
            guard let directoryURL = URL(string: host.directoryURL),
                  let identity = try? identityStore.loadOrCreateIdentity(),
                  let client = try? DirectoryClient(baseURL: directoryURL, identity: identity) else { return }
            try? await client.endSession(sessionID: session.sessionID, pairID: session.pairID, actorRole: "viewer")
        }
    }

    func sendControl(_ command: [String: Any]) {
        guard isConnected || command["type"] as? String == "release" else { return }
        engine?.sendControl(command)
    }

    func sendClipboardText(_ text: String) {
        guard isConnected else {
            errorMessage = "호스트 화면 연결이 준비된 뒤 텍스트를 보낼 수 있습니다."
            return
        }
        guard ViewerClipboardPolicy.permits(text) else {
            errorMessage = "텍스트는 UTF-8 8,192바이트 이하로 입력하세요."
            return
        }
        engine?.sendControl(["type": "clipboard-set", "text": text])
        errorMessage = nil
        status = "호스트로 텍스트 전송을 요청했습니다."
    }

    func requestHostClipboardText() {
        guard isConnected else {
            errorMessage = "호스트 화면 연결이 준비된 뒤 클립보드를 요청할 수 있습니다."
            return
        }
        engine?.sendControl(["type": "clipboard-get"])
        errorMessage = nil
        status = "호스트 클립보드를 요청했습니다."
    }

    private func startViewer(host: PairedHost, session: DirectoryViewerSession) throws {
        guard engine == nil, let authorization = session.authorization else { return }
        if let startOperation {
            try startOperation(host, session)
            return
        }
        let bridge = ViewerEngineBridge()
        bridge.onFrame = { [weak self] screen, frame, duration in
            self?.receiveFrame(screen: screen, frame: frame, duration: duration)
        }
        bridge.onAudio = { [weak self] frame in
            guard let self, self.canPlayRemoteAudio, !self.isAudioMuted else { return }
            self.remoteAudioPlayback.play(frame)
        }
        bridge.onEvent = { [weak self] event in
            Task { @MainActor in
                guard let self else { return }
                if event["type"] as? String == "status" {
                    if let state = event["state"] as? String {
                        self.isConnected = state == "connected"
                    }
                    if let message = event["message"] as? String { self.status = message }
                } else if event["type"] as? String == "screens" {
                    self.receiveScreens(event)
                } else if event["type"] as? String == "audio-state",
                          let available = event["available"] as? Bool,
                          let enabled = event["enabled"] as? Bool,
                          !enabled || available {
                    self.isHostAudioAvailable = available
                    self.isHostAudioEnabled = enabled
                    if !available || !enabled {
                        self.isAudioMuted = true
                        self.remoteAudioPlayback.setMuted(true)
                        self.remoteAudioPlayback.stop()
                    }
                } else if event["type"] as? String == "clipboard-text",
                          let text = event["text"] as? String,
                          ViewerClipboardPolicy.permits(text) {
                    self.remoteClipboardText = text
                    self.status = "호스트에서 텍스트를 받았습니다."
                }
            }
        }
        bridge.onFailure = { [weak self] message in
            Task { @MainActor in
                self?.isConnected = false
                self?.remoteAudioPlayback.stop()
                self?.errorMessage = message
                self?.status = "세션 전송이 중단되었습니다."
            }
        }
        try bridge.start(
            relayURL: Self.webSocketURL(for: host.directoryURL),
            sessionID: session.sessionID,
            authorization: authorization
        )
        engine = bridge
    }

    func receiveFrame(screen: Int, frame: Data, duration: UInt32) {
        guard (0..<4).contains(screen), !frame.isEmpty, duration > 0 else { return }
        if didReceiveScreenMetadata && !screens.contains(where: { $0.index == screen }) { return }
        screenFrames[screen] = frame
        screenFrameDurations[screen] = duration
        if screen == 0 {
            latestFrame = frame
            frameDurationUS = duration
        }
        if !didReceiveScreenMetadata && !screens.contains(where: { $0.index == screen }) {
            screens.append(ViewerScreenDescriptor(
                index: screen, name: "화면 \(screen + 1)", width: 1, height: 1
            ))
            screens.sort { $0.index < $1.index }
        }
    }

    func receiveScreens(_ event: [String: Any]) {
        guard let values = event["screens"] as? [[String: Any]], values.count <= 4 else { return }
        var next: [ViewerScreenDescriptor] = []
        var previous = -1
        for value in values {
            guard let index = value["index"] as? Int, (0..<4).contains(index), index > previous,
                  let name = value["name"] as? String, !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  name.count <= 128,
                  let width = value["width"] as? Int, (1...32_768).contains(width),
                  let height = value["height"] as? Int, (1...32_768).contains(height) else { return }
            next.append(ViewerScreenDescriptor(index: index, name: name, width: width, height: height))
            previous = index
        }
        didReceiveScreenMetadata = true
        screens = next
        let activeSlots = Set(next.map(\.index))
        screenFrames = screenFrames.filter { activeSlots.contains($0.key) }
        screenFrameDurations = screenFrameDurations.filter { activeSlots.contains($0.key) }
        latestFrame = screenFrames[0]
        frameDurationUS = screenFrameDurations[0] ?? 16_667
    }

    private func clearVideoFrames() {
        isHostAudioAvailable = false
        isHostAudioEnabled = false
        isAudioMuted = true
        remoteAudioPlayback.setMuted(true)
        remoteAudioPlayback.stop()
        latestFrame = nil
        screenFrames.removeAll()
        screenFrameDurations.removeAll()
        screens.removeAll()
        didReceiveScreenMetadata = false
        frameDurationUS = 16_667
    }

    private func sendRelease() {
        engine?.sendControl(["type": "release"])
    }

    private func makeClient(for host: PairedHost) throws -> DirectoryClient {
        guard let url = URL(string: host.directoryURL) else { throw DirectoryClientError.invalidEndpoint }
        let identity = try identityStore.loadOrCreateIdentity()
        return try DirectoryClient(baseURL: url, identity: identity)
    }

    private static func isUnknownSession(_ error: Error) -> Bool {
        guard let directoryError = error as? DirectoryClientError else { return false }
        switch directoryError {
        case .httpStatus(404), .httpStatus(410): return true
        default: return false
        }
    }

    private static func webSocketURL(for directoryURL: String) -> String {
        guard var components = URLComponents(string: directoryURL) else { return "" }
        components.scheme = components.scheme == "http" ? "ws" : "wss"
        components.path = "/ws"
        components.query = nil
        components.fragment = nil
        return components.string ?? ""
    }
}
