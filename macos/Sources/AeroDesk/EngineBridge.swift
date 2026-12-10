import Foundation

private let maxControlMessageBytes = 64 * 1024

/// The pipe has at most two queued access units. Never block ScreenCaptureKit's
/// callback on a network process; after overflow resume only at a new IDR.
final class EngineBridge {
    var onEvent: (([String: Any]) -> Void)?
    var onFailure: ((String) -> Void)?
    var onKeyframeNeeded: ((Int) -> Void)?

    private let process = Process()
    private let input = Pipe()
    private let output = Pipe()
    private let writer = DispatchQueue(label: "io.aerodesk.engine.writer", qos: .userInteractive)
    private let reader = DispatchQueue(label: "io.aerodesk.engine.reader", qos: .userInteractive)
    private let lock = NSLock()
    private var stopped = false
    private var pendingFrames = [Int](repeating: 0, count: 4)
    private var pendingAudioFrames = 0
    private var waitingForKeyframe = [Bool](repeating: true, count: 4)
    private var didReportFailure = false

    func start(
        relayURL: String,
        room: String,
        token: String,
        hostKey: String,
        sessionID: String? = nil,
        authorization: String? = nil
    ) throws {
        let executable = Bundle.main.bundleURL
            .appendingPathComponent("Contents/Helpers/aerodesk-engine")
        guard FileManager.default.isExecutableFile(atPath: executable.path) else {
            throw HostError.message("전송 엔진을 찾을 수 없습니다. scripts/build-macos.sh로 만든 AeroDesk.app을 실행하세요.")
        }
        process.executableURL = executable
        process.arguments = ["host"]
        var environment = ProcessInfo.processInfo.environment
        environment["AERODESK_RELAY_URL"] = relayURL
        environment["AERODESK_ROOM"] = room
        environment["AERODESK_TOKEN"] = token
        environment["AERODESK_HOST_KEY"] = hostKey
        environment["AERODESK_SESSION_ID"] = sessionID ?? ""
        environment["AERODESK_SESSION_AUTHORIZATION"] = authorization ?? ""
        process.environment = environment
        process.standardInput = input
        process.standardOutput = output
        process.standardError = FileHandle.standardError
        process.terminationHandler = { [weak self] process in
            guard let self else { return }
            self.lock.lock()
            let intentional = self.stopped
            self.lock.unlock()
            if !intentional { self.fail("전송 엔진이 종료되었습니다 (\(process.terminationStatus)). 다시 공유를 시작하세요.") }
        }
        try process.run()
        // Parent must close its copies of the child pipe ends so EOF is visible.
        try? input.fileHandleForReading.close()
        try? output.fileHandleForWriting.close()
        reader.async { [weak self] in self?.readEvents() }
    }

    func sendFrame(screenIndex: Int, _ annexB: Data, durationUS: UInt32, frameID: UInt64, isKeyframe: Bool,
                   timing: EncodedFrameTiming) {
        guard (0..<4).contains(screenIndex), !annexB.isEmpty, annexB.count <= 8 * 1024 * 1024 - 30 else { return }
        lock.lock()
        if stopped || (waitingForKeyframe[screenIndex] && !isKeyframe) {
            lock.unlock()
            return
        }
        if pendingFrames[screenIndex] >= 2 {
            let request = !waitingForKeyframe[screenIndex]
            waitingForKeyframe[screenIndex] = true
            lock.unlock()
            if request { onKeyframeNeeded?(screenIndex) }
            return
        }
        if isKeyframe { waitingForKeyframe[screenIndex] = false }
        pendingFrames[screenIndex] += 1
        lock.unlock()

        var payload = Data([1])
        payload.append(UInt8(screenIndex))
        payload.appendBigEndian(durationUS)
        payload.appendBigEndian(frameID)
        payload.appendBigEndian(timing.captureToEncodeCallbackNs ?? UInt64.max)
        payload.appendBigEndian(timing.encodeCallbackLatencyNs)
        payload.append(annexB)
        let packet = framed(payload)
        writer.async { [weak self] in
            guard let self else { return }
            defer {
                self.lock.lock()
                self.pendingFrames[screenIndex] -= 1
                let request = !self.stopped && self.waitingForKeyframe[screenIndex] && self.pendingFrames[screenIndex] < 2
                self.lock.unlock()
                // An IDR requested at overflow may itself arrive while the pipe
                // is full. Request again once it drains, including on idle Macs.
                if request { self.onKeyframeNeeded?(screenIndex) }
            }
            self.write(packet)
        }
    }

    func disconnectViewer() {
        sendCommand(type: "disconnect")
    }

    func sendClipboard(text: String) {
        guard text.utf8.count <= 8 * 1024 else { return }
        sendCommand(type: "clipboard-text", text: text)
    }

    func sendScreens(_ screens: [[String: Any]]) {
        sendCommand(type: "screens", screens: screens)
    }

    func sendAudioState(available: Bool, enabled: Bool) {
        sendCommand(type: "audio-state", audioAvailable: available, audioEnabled: enabled && available)
    }

    func sendAudioFrame(_ pcmS16LE: Data) {
        guard pcmS16LE.count == 3_840 else { return }
        lock.lock()
        guard !stopped, pendingAudioFrames < 3 else { lock.unlock(); return }
        pendingAudioFrames += 1
        lock.unlock()

        let packet = framed(Data([3]) + pcmS16LE)
        writer.async { [weak self] in
            guard let self else { return }
            defer {
                self.lock.lock()
                self.pendingAudioFrames -= 1
                self.lock.unlock()
            }
            self.write(packet)
        }
    }

    func stop() {
        lock.lock()
        guard !stopped else { lock.unlock(); return }
        stopped = true
        lock.unlock()
        // Termination also unblocks a writer if the helper stopped reading.
        if process.isRunning { process.terminate() }
        writer.async { [input] in try? input.fileHandleForWriting.close() }
    }

    private func write(_ data: Data) {
        lock.lock()
        let active = !stopped
        lock.unlock()
        guard active else { return }
        do { try input.fileHandleForWriting.write(contentsOf: data) }
        catch { fail("전송 엔진에 프레임을 전달하지 못했습니다. 다시 공유를 시작하세요.") }
    }

    private func sendCommand(type: String, text: String? = nil, screens: [[String: Any]]? = nil,
                             audioAvailable: Bool? = nil, audioEnabled: Bool? = nil) {
        var command: [String: Any] = ["type": type]
        if let text { command["text"] = text }
        if let screens { command["screens"] = screens }
        if let audioAvailable { command["available"] = audioAvailable }
        if let audioEnabled { command["enabled"] = audioEnabled }
        guard let data = try? JSONSerialization.data(withJSONObject: command),
              data.count <= maxControlMessageBytes else { return }
        let packet = framed(Data([2]) + data)
        writer.async { [weak self] in self?.write(packet) }
    }

    private func readEvents() {
        var buffered = Data()
        do {
            while let chunk = try output.fileHandleForReading.read(upToCount: 4096), !chunk.isEmpty {
                buffered.append(chunk)
                guard buffered.count <= 256 * 1024 else {
                    fail("전송 엔진이 잘못된 메시지를 반환했습니다.")
                    stop()
                    break
                }
                while let end = buffered.firstIndex(of: 10) {
                    let line = Data(buffered[..<end])
                    buffered.removeSubrange(...end)
                    guard let value = try? JSONSerialization.jsonObject(with: line),
                          let event = value as? [String: Any] else { continue }
                    onEvent?(event)
                }
            }
        } catch {
            lock.lock()
            let intentional = stopped
            lock.unlock()
            if !intentional { fail("전송 엔진의 응답을 읽지 못했습니다.") }
        }
        try? output.fileHandleForReading.close()
    }

    private func fail(_ message: String) {
        lock.lock()
        let report = !stopped && !didReportFailure
        didReportFailure = true
        lock.unlock()
        if report { onFailure?(message) }
    }

    private func framed(_ payload: Data) -> Data {
        var packet = Data()
        packet.appendBigEndian(UInt32(payload.count))
        packet.append(payload)
        return packet
    }

    deinit { stop() }
}

private extension Data {
    mutating func appendBigEndian(_ value: UInt32) {
        append(UInt8(truncatingIfNeeded: value >> 24))
        append(UInt8(truncatingIfNeeded: value >> 16))
        append(UInt8(truncatingIfNeeded: value >> 8))
        append(UInt8(truncatingIfNeeded: value))
    }

    mutating func appendBigEndian(_ value: UInt64) {
        append(UInt8(truncatingIfNeeded: value >> 56))
        append(UInt8(truncatingIfNeeded: value >> 48))
        append(UInt8(truncatingIfNeeded: value >> 40))
        append(UInt8(truncatingIfNeeded: value >> 32))
        append(UInt8(truncatingIfNeeded: value >> 24))
        append(UInt8(truncatingIfNeeded: value >> 16))
        append(UInt8(truncatingIfNeeded: value >> 8))
        append(UInt8(truncatingIfNeeded: value))
    }
}
