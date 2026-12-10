import AppKit
import ApplicationServices
import Combine
import Foundation
import IOKit.pwr_mgt
import OSLog
import ScreenCaptureKit
import Security

@MainActor
final class HostModel: ObservableObject {
    @Published var relayAddress = ""
    @Published var hostKey = ""
    @Published var displays: [SCDisplay] = []
    @Published var selectedDisplayIDs: Set<CGDirectDisplayID> = [] {
        didSet {
            if oldValue != selectedDisplayIDs && isSharing && !isBusy {
                Task { await reconcileCaptures() }
            }
        }
    }
    @Published var isSharing = false
    @Published var isBusy = false
    @Published var isConnected = false
    @Published var status = "공유 준비"
    @Published var errorMessage: String?
    @Published var viewerLink = ""
    @Published var screenPermission = false
    @Published var inputPermission = false
    @Published var targetBitrate = 6_000_000
    @Published var linkCopied = false
    @Published var shareSystemAudio = false {
        didSet {
            guard oldValue != shareSystemAudio, isSharing, isSystemAudioCaptureRunning else { return }
            engine?.sendAudioState(available: true, enabled: shareSystemAudio)
        }
    }
    @Published private(set) var isSystemAudioCaptureRunning = false
    @Published var allowControl = false {
        didSet { if !allowControl { input.releaseAll() } }
    }

    private let input = InputController()
    private let frameTimingLogger = Logger(subsystem: "io.aerodesk.host", category: "host-frame-timing")
    private var frameTimingSamples: [FrameTimingSample] = []
    private var nextFrameTimingSample = 0
    private var displayAckRoundTripSamples: [Int64] = []
    private var nextDisplayAckRoundTripSample = 0
    private var lastFrameTimingSummaryNs = DispatchTime.now().uptimeNanoseconds
    private var engine: EngineBridge?
    private var systemAudioCapture: SystemAudioCapture?
    private var captures: [CGDirectDisplayID: ScreenCapture] = [:]
    private var displaySlots: [CGDirectDisplayID: Int] = [:]
    private var pendingViewerResolutions: [Int: (width: Int, height: Int)] = [:]
    private var captureRecoveryTasks: [CGDirectDisplayID: Task<Void, Never>] = [:]
    private var captureRecoveryIDs: [CGDirectDisplayID: UUID] = [:]
    private var screenCapacity = 4
    private var sleepAssertion: IOPMAssertionID?
    private var generation = UUID()
    private var isStopping = false
    private var pairedSessionEndHandler: (() async -> Void)?

    private struct FrameTimingSample {
        let queueWaitNs: Int64
        let trackWriteCallNs: Int64
        let captureToEncodeCallbackNs: Int64?
        let encodeCallbackLatencyNs: Int64
    }

    func refreshPermissions() {
        screenPermission = CGPreflightScreenCaptureAccess()
        inputPermission = AXIsProcessTrusted()
        if !inputPermission { allowControl = false; input.releaseAll() }
    }

    func requestScreenPermission() {
        _ = CGRequestScreenCaptureAccess()
        refreshPermissions()
        if !screenPermission { openPrivacy("Privacy_ScreenCapture") }
    }

    func requestInputPermission() {
        let key = kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String
        _ = AXIsProcessTrustedWithOptions([key: true] as CFDictionary)
        refreshPermissions()
    }

    func loadDisplays() async {
        guard !isBusy else { return }
        isBusy = true
        errorMessage = nil
        do {
            try await refreshDisplays()
            isBusy = false
            if isSharing { await reconcileCaptures() }
        } catch {
            errorMessage = error.localizedDescription
            isBusy = false
            if isSharing { await reconcileCaptures() }
        }
    }

    func start() async {
        await start(session: nil)
    }

    func startPairedSession(
        sessionID: String,
        pairID: String,
        authorization: String,
        endSession: @escaping () async -> Void
    ) async {
        guard !isSharing, !isBusy else {
            await endSession()
            return
        }
        pairedSessionEndHandler = endSession
        await start(session: (sessionID, pairID, authorization))
    }

    private func start(session: (sessionID: String, pairID: String, authorization: String)?) async {
        guard !isSharing, !isBusy else { return }
        screenCapacity = 4
        isBusy = true
        errorMessage = nil
        status = session == nil ? "화면 캡처 준비 중" : "승인된 세션 화면 캡처 준비 중"
        let currentGeneration = UUID()
        generation = currentGeneration
        defer { if generation == currentGeneration { isBusy = false } }
        do {
            let addresses = try validatedAddresses()
            guard session != nil || hostKey.count >= 32 else {
                throw HostError.message("중계 서버에 설정한 32자 이상의 호스트 등록 키를 입력하세요.")
            }
            try await refreshDisplays()
            guard generation == currentGeneration else { return }
            let selected = selectedDisplays()
            guard !selected.isEmpty else { throw HostError.message("공유할 화면을 선택하세요.") }
            guard selected.count <= screenCapacity else {
                throw HostError.message("한 번에 최대 \(screenCapacity)개 화면을 공유할 수 있습니다.")
            }
            let room: String
            let token: String
            let hostRegistrationKey: String
            let sessionID: String?
            let authorization: String?
            let link: String
            if let session {
                guard session.sessionID.count == 32, session.sessionID.allSatisfy(\.isHexDigit),
                      !session.authorization.isEmpty else {
                    throw HostError.message("승인된 세션 정보를 확인할 수 없습니다.")
                }
                // Paired sessions derive their relay room from AERODESK_SESSION_ID.
                // Passing it as a legacy room makes the engine reject mixed credentials.
                room = ""
                token = ""
                hostRegistrationKey = ""
                sessionID = session.sessionID
                authorization = session.authorization
                link = ""
            } else {
                room = try randomHex(bytes: 16)
                token = try randomHex(bytes: 32)
                hostRegistrationKey = hostKey
                sessionID = nil
                authorization = nil
                var viewerURL = addresses.viewer
                viewerURL.fragment = "room=\(room)&token=\(token)"
                guard let viewerLink = viewerURL.url?.absoluteString else {
                    throw HostError.message("접속 링크를 만들지 못했습니다.")
                }
                link = viewerLink
            }
            let engine = EngineBridge()
            engine.onEvent = { [weak self] event in
                Task { @MainActor in
                    guard let self, self.generation == currentGeneration else { return }
                    self.handle(event)
                }
            }
            engine.onFailure = { [weak self] message in
                Task { @MainActor in
                    guard let self, self.generation == currentGeneration else { return }
                    self.errorMessage = message
                    await self.stop()
                }
            }
            self.engine = engine
            captures.removeAll()
            displaySlots = Dictionary(uniqueKeysWithValues: selected.enumerated().map { ($0.element.displayID, $0.offset) })
            for display in selected {
                if let slot = displaySlots[display.displayID] {
                    input.setDisplayBounds(CGDisplayBounds(display.displayID), screen: slot)
                }
            }
            targetBitrate = 6_000_000
            pendingViewerResolutions.removeAll()
            try beginPreventingIdleSleep()
            try engine.start(
                relayURL: addresses.websocket,
                room: room,
                token: token,
                hostKey: hostRegistrationKey,
                sessionID: sessionID,
                authorization: authorization
            )
            engine.sendAudioState(available: shareSystemAudio, enabled: shareSystemAudio)
            if shareSystemAudio, let primaryDisplay = selected.first {
                let audioCapture = SystemAudioCapture()
                audioCapture.onFrame = { [weak engine] frame in engine?.sendAudioFrame(frame) }
                audioCapture.onFailure = { [weak self, weak audioCapture] message in
                    Task { @MainActor in
                        guard let self, let audioCapture, self.systemAudioCapture === audioCapture else { return }
                        self.systemAudioCapture = nil
                        self.isSystemAudioCaptureRunning = false
                        self.shareSystemAudio = false
                        self.engine?.sendAudioState(available: false, enabled: false)
                        self.errorMessage = message
                        await audioCapture.stop()
                    }
                }
                do {
                    try await audioCapture.start(display: primaryDisplay)
                    systemAudioCapture = audioCapture
                    isSystemAudioCaptureRunning = true
                } catch {
                    shareSystemAudio = false
                    engine.sendAudioState(available: false, enabled: false)
                    errorMessage = "시스템 오디오를 캡처할 수 없어 화면만 공유합니다: \(error.localizedDescription)"
                }
            }
            engine.onKeyframeNeeded = { [weak self] screen in
                guard let self,
                      let displayID = self.displaySlots.first(where: { $0.value == screen })?.key else { return }
                self.captures[displayID]?.requestKeyframe()
            }
            engine.sendScreens(screenDescriptors(for: selected))
            let perScreenBitrate = max(500_000, targetBitrate / selected.count)
            for display in selected {
                guard let slot = displaySlots[display.displayID] else { continue }
                let capture = makeCapture(engine: engine, displayID: display.displayID,
                                          screenIndex: slot, generation: currentGeneration)
                captures[display.displayID] = capture
                try await capture.start(display: display, bitrate: perScreenBitrate)
            }
            guard generation == currentGeneration else {
                engine.stop()
                let staleCaptures = Array(captures.values)
                captures.removeAll()
                for capture in staleCaptures { await capture.stop() }
                return
            }
            isSharing = true
            applyPendingViewerResolutions()
            viewerLink = link
            linkCopied = false
            refreshPermissions()
            if status == "화면 캡처 준비 중" || status == "승인된 세션 화면 캡처 준비 중" {
                status = "중계 서버 연결 중"
            }
            // Negotiated viewer capacity may arrive while capture startup is busy.
            // Reconcile once this method returns and clears isBusy.
            Task { @MainActor [weak self] in
                guard let self, self.generation == currentGeneration else { return }
                await self.reconcileCaptures()
            }
        } catch {
            guard generation == currentGeneration else { return }
            errorMessage = error.localizedDescription
            await stop()
        }
    }

    func stop() async {
        guard !isStopping else { return }
        isStopping = true
        let stoppedGeneration = UUID()
        generation = stoppedGeneration
        captureRecoveryTasks.values.forEach { $0.cancel() }
        captureRecoveryTasks.removeAll()
        captureRecoveryIDs.removeAll()
        pendingViewerResolutions.removeAll()
        isBusy = true
        defer {
            isStopping = false
            if generation == stoppedGeneration { isBusy = false }
        }
        let oldCaptures = Array(captures.values)
        let oldAudioCapture = systemAudioCapture
        systemAudioCapture = nil
        isSystemAudioCaptureRunning = false
        captures.removeAll()
        displaySlots.removeAll()
        let endSession = pairedSessionEndHandler
        pairedSessionEndHandler = nil
        engine?.stop()
        engine = nil
        endPreventingIdleSleep()
        input.releaseAll()
        allowControl = false
        isConnected = false
        isSharing = false
        viewerLink = ""
        linkCopied = false
        status = "공유 중지됨"
        await oldAudioCapture?.stop()
        for capture in oldCaptures { await capture.stop() }
        await endSession?()
    }

    /// Synchronous cleanup for app termination; macOS tears down capture next.
    func stopImmediately() {
        generation = UUID()
        captureRecoveryTasks.values.forEach { $0.cancel() }
        captureRecoveryTasks.removeAll()
        captureRecoveryIDs.removeAll()
        let endSession = pairedSessionEndHandler
        pairedSessionEndHandler = nil
        engine?.stop()
        systemAudioCapture?.stopImmediately()
        systemAudioCapture = nil
        isSystemAudioCaptureRunning = false
        endPreventingIdleSleep()
        input.releaseAll()
        captures.removeAll()
        displaySlots.removeAll()
        if let endSession { Task { await endSession() } }
    }

    func disconnectViewer() {
        engine?.disconnectViewer()
        input.releaseAll()
        allowControl = false
        isConnected = false
        status = "접속 종료 요청 중"
    }

    func copyLink() {
        guard !viewerLink.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(viewerLink, forType: .string)
        linkCopied = true
    }

    private func refreshDisplays() async throws {
        refreshPermissions()
        if !screenPermission {
            _ = CGRequestScreenCaptureAccess()
            refreshPermissions()
            guard screenPermission else {
                throw HostError.message("시스템 설정 → 개인정보 보호 및 보안 → 화면 및 시스템 오디오 녹음에서 AeroDesk를 허용하세요. 허용 후 앱을 다시 열어야 할 수 있습니다.")
            }
        }
        let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        displays = content.displays.sorted { $0.displayID < $1.displayID }
        let available = Set(displays.map(\.displayID))
        selectedDisplayIDs.formIntersection(available)
        guard !displays.isEmpty else { throw HostError.message("캡처할 수 있는 화면이 없습니다.") }
        if selectedDisplayIDs.isEmpty, !isSharing, let first = displays.first {
            selectedDisplayIDs.insert(first.displayID)
        }
    }

    func setScreenSelected(_ displayID: CGDirectDisplayID, selected: Bool) {
        var next = selectedDisplayIDs
        if selected {
            guard next.contains(displayID) || next.count < screenCapacity else {
                errorMessage = "한 번에 최대 \(screenCapacity)개 화면을 공유할 수 있습니다."
                return
            }
            next.insert(displayID)
        } else {
            guard next.count > 1 else {
                errorMessage = "공유할 화면을 하나 이상 선택하세요."
                return
            }
            next.remove(displayID)
        }
        selectedDisplayIDs = next
    }

    private func selectedDisplays() -> [SCDisplay] {
        displays.filter { selectedDisplayIDs.contains($0.displayID) }
    }

    private func screenDescriptors(for selected: [SCDisplay]) -> [[String: Any]] {
        selected.compactMap { display in
            guard let slot = displaySlots[display.displayID] else { return nil }
            return [
                "index": slot,
                "name": "화면 \(slot + 1)",
                "width": max(1, CGDisplayPixelsWide(display.displayID)),
                "height": max(1, CGDisplayPixelsHigh(display.displayID)),
            ]
        }
    }

    private func reconcileCaptures() async {
        guard isSharing, !isBusy, let engine else { return }
        isBusy = true
        defer { isBusy = false }
        let selected = selectedDisplays().prefix(screenCapacity)
        let selectedArray = Array(selected)
        let nextSlots = Dictionary(uniqueKeysWithValues: selectedArray.enumerated().map { ($0.element.displayID, $0.offset) })

        for (displayID, capture) in Array(captures) {
            if nextSlots[displayID] == displaySlots[displayID] { continue }
            captureRecoveryTasks[displayID]?.cancel()
            captureRecoveryTasks.removeValue(forKey: displayID)
            captureRecoveryIDs.removeValue(forKey: displayID)
            captures.removeValue(forKey: displayID)
            if let slot = displaySlots[displayID] { input.removeDisplayBounds(screen: slot) }
            await capture.stop()
        }
        displaySlots = nextSlots
        guard !selectedArray.isEmpty else {
            input.releaseAll()
            engine.sendScreens([])
            errorMessage = "공유할 화면을 선택하세요."
            return
        }
        let bitrate = max(500_000, targetBitrate / selectedArray.count)
        for display in selectedArray where captures[display.displayID] == nil {
            guard let slot = displaySlots[display.displayID] else { continue }
            input.setDisplayBounds(CGDisplayBounds(display.displayID), screen: slot)
            let capture = makeCapture(engine: engine, displayID: display.displayID,
                                      screenIndex: slot, generation: generation)
            captures[display.displayID] = capture
            do {
                try await capture.start(display: display, bitrate: bitrate)
            } catch {
                captures.removeValue(forKey: display.displayID)
                await capture.stop()
                errorMessage = "화면 \(slot + 1)을 시작하지 못했습니다: \(error.localizedDescription)"
            }
        }
        let active = selectedArray.filter { captures[$0.displayID]?.isRunning == true }
        engine.sendScreens(screenDescriptors(for: active))
        if active.isEmpty {
            errorMessage = "캡처 중인 화면이 없습니다."
        }
    }

    private func beginPreventingIdleSleep() throws {
        guard sleepAssertion == nil else { return }
        var assertionID = IOPMAssertionID(0)
        guard let assertionType = CFStringCreateWithCString(
            nil,
            "PreventUserIdleSystemSleep",
            CFStringBuiltInEncodings.UTF8.rawValue
        ), let assertionName = CFStringCreateWithCString(
            nil,
            "AeroDesk active remote session",
            CFStringBuiltInEncodings.UTF8.rawValue
        ) else {
            throw HostError.message("macOS 잠자기 방지 설정을 만들지 못했습니다.")
        }
        let result = IOPMAssertionCreateWithName(
            assertionType,
            IOPMAssertionLevel(kIOPMAssertionLevelOn),
            assertionName,
            &assertionID
        )
        guard result == kIOReturnSuccess else {
            throw HostError.message("macOS 자동 잠자기를 방지하지 못했습니다 (IOKit 오류 \(result)).")
        }
        sleepAssertion = assertionID
    }

    private func makeCapture(engine: EngineBridge, displayID: CGDirectDisplayID,
                             screenIndex: Int, generation expectedGeneration: UUID) -> ScreenCapture {
        let capture = ScreenCapture()
        capture.onFrame = { [weak engine] bytes, duration, frameID, keyframe, timing in
            engine?.sendFrame(screenIndex: screenIndex, bytes, durationUS: duration, frameID: frameID,
                              isKeyframe: keyframe, timing: timing)
        }
        capture.onFailure = { [weak self, weak capture] message in
            Task { @MainActor in
                guard let self, let capture, self.captures[displayID] === capture,
                      self.generation == expectedGeneration else { return }
                self.errorMessage = message
                await self.stop()
            }
        }
        capture.onResolutionFailure = { [weak self, weak capture] message in
            Task { @MainActor in
                guard let self, let capture, self.captures[displayID] === capture,
                      self.generation == expectedGeneration else { return }
                self.errorMessage = message
            }
        }
        capture.onStreamFailure = { [weak self, weak capture] message in
            Task { @MainActor in
                guard let self, let capture, self.captures[displayID] === capture,
                      self.generation == expectedGeneration else { return }
                self.recoverCapture(after: message, displayID: displayID, screenIndex: screenIndex,
                                    generation: expectedGeneration)
            }
        }
        return capture
    }

    private func applyPendingViewerResolutions() {
        guard isSharing, isConnected else { return }
        for (screen, requested) in Array(pendingViewerResolutions) {
            guard let displayID = displaySlots.first(where: { $0.value == screen })?.key,
                  let capture = captures[displayID], capture.isRunning else { continue }
            capture.requestResolution(width: requested.width, height: requested.height)
            pendingViewerResolutions.removeValue(forKey: screen)
        }
    }

    private func cancelPendingViewerResolutions() {
        pendingViewerResolutions.removeAll()
        captures.values.forEach { $0.cancelPendingResolution() }
    }

    private func capture(for screen: Int) -> ScreenCapture? {
        guard let displayID = displaySlots.first(where: { $0.value == screen })?.key else { return nil }
        return captures[displayID]
    }

    private func recoverCapture(after message: String, displayID: CGDirectDisplayID,
                                screenIndex: Int, generation expectedGeneration: UUID) {
        guard captureRecoveryTasks[displayID] == nil, isSharing else { return }
        let recoveryID = UUID()
        captureRecoveryIDs[displayID] = recoveryID
        errorMessage = message
        status = "화면 캡처를 다시 연결하는 중"
        allowControl = false
        input.releaseAll()
        captureRecoveryTasks[displayID] = Task { [weak self] in
            guard let self else { return }
            await self.retryCapture(displayID: displayID, screenIndex: screenIndex,
                                    generation: expectedGeneration, recoveryID: recoveryID)
        }
    }

    private func retryCapture(displayID: CGDirectDisplayID, screenIndex: Int,
                              generation expectedGeneration: UUID, recoveryID: UUID) async {
        defer {
            if captureRecoveryIDs[displayID] == recoveryID {
                captureRecoveryIDs.removeValue(forKey: displayID)
                captureRecoveryTasks.removeValue(forKey: displayID)
            }
        }

        let stoppedCapture = captures.removeValue(forKey: displayID)
        await stoppedCapture?.stop()
        while !Task.isCancelled, generation == expectedGeneration,
              captureRecoveryIDs[displayID] == recoveryID {
            do {
                try await Task.sleep(nanoseconds: 1_000_000_000)
                guard !Task.isCancelled, generation == expectedGeneration,
                      captureRecoveryIDs[displayID] == recoveryID,
                      let engine else { return }
                let content = try await SCShareableContent.excludingDesktopWindows(
                    false, onScreenWindowsOnly: true
                )
                guard !Task.isCancelled, generation == expectedGeneration,
                      captureRecoveryIDs[displayID] == recoveryID, isSharing else { return }
                guard selectedDisplayIDs.contains(displayID), displaySlots[displayID] == screenIndex else { return }
                guard let display = content.displays.first(where: { $0.displayID == displayID }) else {
                    status = "화면 \(screenIndex + 1) 캡처를 기다리는 중"
                    continue
                }

                let replacement = makeCapture(engine: engine, displayID: displayID,
                                              screenIndex: screenIndex, generation: expectedGeneration)
                captures[displayID] = replacement
                input.setDisplayBounds(CGDisplayBounds(display.displayID), screen: screenIndex)
                do {
                    let bitrate = max(500_000, targetBitrate / max(1, captures.count))
                    try await replacement.start(display: display, bitrate: bitrate)
                } catch {
                    if captures[displayID] === replacement { captures.removeValue(forKey: displayID) }
                    await replacement.stop()
                    errorMessage = error.localizedDescription
                    continue
                }

                guard !Task.isCancelled, generation == expectedGeneration,
                      captureRecoveryIDs[displayID] == recoveryID else {
                    if captures[displayID] === replacement { captures.removeValue(forKey: displayID) }
                    await replacement.stop()
                    return
                }
                errorMessage = nil
                status = isConnected ? "원격 사용자 연결됨" : "접속 대기 중"
                engine.sendScreens(screenDescriptors(for: selectedDisplays().filter { captures[$0.displayID]?.isRunning == true }))
                applyPendingViewerResolutions()
                return
            } catch {
                if Task.isCancelled { return }
                errorMessage = error.localizedDescription
                status = "화면 \(screenIndex + 1) 캡처를 기다리는 중"
            }
        }
    }

    private func endPreventingIdleSleep() {
        guard let assertionID = sleepAssertion else { return }
        _ = IOPMAssertionRelease(assertionID)
        sleepAssertion = nil
    }

    private func handle(_ event: [String: Any]) {
        guard let type = event["type"] as? String else { return }
        switch type {
        case "status":
            let state = event["state"] as? String ?? ""
            switch state {
            case "connecting": status = "중계 서버 연결 중"
            case "ready":
                status = "접속 대기 중"
                isConnected = false
                cancelPendingViewerResolutions()
                allowControl = false
                input.releaseAll()
            case "connected":
                status = "원격 사용자 연결됨"
                isConnected = true
                captures.values.forEach { $0.requestKeyframe() }
                applyPendingViewerResolutions()
            case "disconnected":
                status = "접속 대기 중 · 연결 종료됨"
                isConnected = false
                cancelPendingViewerResolutions()
                allowControl = false
                input.releaseAll()
            case "error":
                status = "연결 오류"
                isConnected = false
                cancelPendingViewerResolutions()
                allowControl = false
                input.releaseAll()
                errorMessage = event["message"] as? String ?? "중계 서버 연결 상태를 확인하세요."
            default: break
            }
        case "screen-capacity":
            guard let count = event["count"] as? Int, (1...4).contains(count) else { return }
            screenCapacity = count
            let selected = selectedDisplays()
            if selected.count > count {
                selectedDisplayIDs = Set(selected.prefix(count).map(\.displayID))
            }
        case "keyframe": captures.values.forEach { $0.requestKeyframe() }
        case "bitrate":
            if let bps = event["bps"] as? Int, (500_000...20_000_000).contains(bps) {
                targetBitrate = bps
                let perScreen = max(500_000, bps / max(1, captures.count))
                captures.values.forEach { $0.updateBitrate(perScreen) }
            }
        case "resize":
            guard isConnected,
                  let width = event["width"] as? Int,
                  let height = event["height"] as? Int else { return }
            let screen = event["screen"] as? Int ?? 0
            if isSharing, let capture = capture(for: screen), capture.isRunning {
                capture.requestResolution(width: width, height: height)
            } else {
                pendingViewerResolutions[screen] = (width, height)
            }
        case "release": input.releaseAll()
        case "frame-sent": recordFrameTiming(event)
        case "frame-presented": recordFramePresentation(event)
        case "screens": break
        case "pointer", "key", "wheel":
            guard isSharing, isConnected else { return }
            let trusted = AXIsProcessTrusted()
            if !trusted { inputPermission = false; allowControl = false }
            input.handle(event: event, allowed: allowControl && trusted)
        case "clipboard-set":
            guard isSharing, isConnected, allowControl, AXIsProcessTrusted(),
                  let text = event["text"] as? String, text.utf8.count <= 8 * 1024 else { return }
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(text, forType: .string)
        case "clipboard-get":
            guard isSharing, isConnected, allowControl, AXIsProcessTrusted() else { return }
            engine?.sendClipboard(text: NSPasteboard.general.string(forType: .string) ?? "")
        default: break
        }
    }

    private func recordFramePresentation(_ event: [String: Any]) {
        guard (event["matched"] as? Bool) == true,
              let roundTripNs = (event["displayAckRoundTripNs"] as? NSNumber)?.int64Value,
              roundTripNs >= 0 else { return }
        if displayAckRoundTripSamples.count < 256 {
            displayAckRoundTripSamples.append(roundTripNs)
        } else {
            displayAckRoundTripSamples[nextDisplayAckRoundTripSample] = roundTripNs
            nextDisplayAckRoundTripSample = (nextDisplayAckRoundTripSample + 1) % displayAckRoundTripSamples.count
        }
    }

    private func recordFrameTiming(_ event: [String: Any]) {
        guard let queueWaitNs = (event["queueWaitNs"] as? NSNumber)?.int64Value,
              queueWaitNs >= 0,
              let trackWriteCallNs = (event["trackWriteCallNs"] as? NSNumber)?.int64Value,
              trackWriteCallNs >= 0,
              let encodeCallbackLatencyNs = (event["encodeCallbackLatencyNs"] as? NSNumber)?.int64Value,
              encodeCallbackLatencyNs >= 0 else { return }
        let captureToEncodeCallbackNs: Int64?
        if let rawCaptureTiming = event["captureToEncodeCallbackNs"] {
            guard let value = (rawCaptureTiming as? NSNumber)?.int64Value, value >= 0 else { return }
            captureToEncodeCallbackNs = value
        } else {
            captureToEncodeCallbackNs = nil
        }

        let sample = FrameTimingSample(
            queueWaitNs: queueWaitNs,
            trackWriteCallNs: trackWriteCallNs,
            captureToEncodeCallbackNs: captureToEncodeCallbackNs,
            encodeCallbackLatencyNs: encodeCallbackLatencyNs
        )
        if frameTimingSamples.count < 256 {
            frameTimingSamples.append(sample)
        } else {
            frameTimingSamples[nextFrameTimingSample] = sample
            nextFrameTimingSample = (nextFrameTimingSample + 1) % frameTimingSamples.count
        }

        let now = DispatchTime.now().uptimeNanoseconds
        guard now - lastFrameTimingSummaryNs >= 1_000_000_000 else { return }
        lastFrameTimingSummaryNs = now

        let queueWaits = frameTimingSamples.map(\.queueWaitNs).sorted()
        let trackWriteCalls = frameTimingSamples.map(\.trackWriteCallNs).sorted()
        let captureToEncodeCallbacks = frameTimingSamples.compactMap(\.captureToEncodeCallbackNs).sorted()
        let encodeCallbackLatencies = frameTimingSamples.map(\.encodeCallbackLatencyNs).sorted()
        let displayAckRoundTrips = displayAckRoundTripSamples.sorted()
        let count = queueWaits.count
        guard count > 0 else { return }
        let medianIndex = (count - 1) / 2
        let p95Index = (count * 95 + 99) / 100 - 1
        var captureSummary = "capture_to_encode_callback_samples=0"
        if !captureToEncodeCallbacks.isEmpty {
            let captureP95Index = (captureToEncodeCallbacks.count * 95 + 99) / 100 - 1
            captureSummary = "capture_to_encode_callback_ns_p50=\(captureToEncodeCallbacks[(captureToEncodeCallbacks.count - 1) / 2]) capture_to_encode_callback_ns_p95=\(captureToEncodeCallbacks[captureP95Index])"
        }
        var displayAckSummary = "viewer_display_ack_rtt_samples=0"
        if !displayAckRoundTrips.isEmpty {
            let displayP95Index = (displayAckRoundTrips.count * 95 + 99) / 100 - 1
            displayAckSummary = "viewer_display_ack_rtt_ns_p50=\(displayAckRoundTrips[(displayAckRoundTrips.count - 1) / 2]) viewer_display_ack_rtt_ns_p95=\(displayAckRoundTrips[displayP95Index])"
        }
        frameTimingLogger.info(
            "rolling_frames=\(count, privacy: .public) \(captureSummary, privacy: .public) \(displayAckSummary, privacy: .public) encode_callback_latency_ns_p50=\(encodeCallbackLatencies[medianIndex], privacy: .public) encode_callback_latency_ns_p95=\(encodeCallbackLatencies[p95Index], privacy: .public) queue_wait_ns_p50=\(queueWaits[medianIndex], privacy: .public) queue_wait_ns_p95=\(queueWaits[p95Index], privacy: .public) track_write_call_ns_p50=\(trackWriteCalls[medianIndex], privacy: .public) track_write_call_ns_p95=\(trackWriteCalls[p95Index], privacy: .public)"
        )
    }

    private func validatedAddresses() throws -> (websocket: String, viewer: URLComponents) {
        guard var components = URLComponents(string: relayAddress.trimmingCharacters(in: .whitespacesAndNewlines)),
              let host = components.host, !host.isEmpty,
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              components.path.isEmpty || components.path == "/" else {
            throw HostError.message("중계 서버의 기본 HTTPS 주소를 입력하세요. 예: https://remote.example.com")
        }
        let loopback = ["localhost", "127.0.0.1", "::1", "[::1]"].contains(host.lowercased())
        guard components.scheme == "https" || (components.scheme == "http" && loopback) else {
            throw HostError.message("인터넷 연결에는 HTTPS 중계 서버가 필요합니다. HTTP는 로컬 개발 주소에서만 허용됩니다.")
        }
        components.path = "/"
        let viewer = components
        components.scheme = components.scheme == "https" ? "wss" : "ws"
        components.path = "/ws"
        guard let websocket = components.url?.absoluteString else {
            throw HostError.message("중계 서버 주소를 확인하세요.")
        }
        return (websocket, viewer)
    }

    private func randomHex(bytes count: Int) throws -> String {
        var bytes = [UInt8](repeating: 0, count: count)
        guard SecRandomCopyBytes(kSecRandomDefault, count, &bytes) == errSecSuccess else {
            throw HostError.message("보안 접속 토큰을 생성하지 못했습니다.")
        }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    private func openPrivacy(_ anchor: String) {
        if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?\(anchor)") {
            NSWorkspace.shared.open(url)
        }
    }
}
