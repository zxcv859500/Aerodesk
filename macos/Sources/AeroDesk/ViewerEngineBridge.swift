import Foundation

private let maxControlMessageBytes = 64 * 1024

/// Owns the native viewer sidecar. Session grants stay in process memory and
/// are never written to the app's logs or diagnostic events.
final class ViewerEngineBridge {
    var onFrame: (@MainActor (Int, Data, UInt32) -> Void)?
    var onAudio: (@MainActor (Data) -> Void)?
    var onEvent: (([String: Any]) -> Void)?
    var onFailure: ((String) -> Void)?

    private let process = Process()
    private let input = Pipe()
    private let output = Pipe()
    private let writer = DispatchQueue(label: "io.aerodesk.viewer.writer", qos: .userInteractive)
    private let reader = DispatchQueue(label: "io.aerodesk.viewer.reader", qos: .userInteractive)
    private let lock = NSLock()
    private let frameLock = NSLock()
    private var stopped = false
    private var didReportFailure = false
    private var pendingFrames: [Int: (Data, UInt32)] = [:]
    private var frameDeliveryScheduled = false
    private var pendingAudioFrames: [Data] = []
    private var audioDeliveryScheduled = false

    func start(relayURL: String, sessionID: String, authorization: String) throws {
        let executable = Bundle.main.bundleURL
            .appendingPathComponent("Contents/Helpers/aerodesk-engine")
        guard FileManager.default.isExecutableFile(atPath: executable.path) else {
            throw HostError.message("전송 엔진을 찾을 수 없습니다. scripts/build-macos.sh로 만든 AeroDesk.app을 실행하세요.")
        }
        process.executableURL = executable
        process.arguments = ["viewer"]
        var environment = ProcessInfo.processInfo.environment
        environment["AERODESK_RELAY_URL"] = relayURL
        environment["AERODESK_SESSION_ID"] = sessionID
        environment["AERODESK_SESSION_AUTHORIZATION"] = authorization
        process.environment = environment
        process.standardInput = input
        process.standardOutput = output
        process.standardError = FileHandle.standardError
        process.terminationHandler = { [weak self] process in
            guard let self else { return }
            self.lock.lock()
            let intentional = self.stopped
            self.lock.unlock()
            if !intentional {
                self.fail("세션 전송 엔진이 종료되었습니다 (\(process.terminationStatus)). 다시 연결하세요.")
            }
        }
        try process.run()
        try? input.fileHandleForReading.close()
        try? output.fileHandleForWriting.close()
        reader.async { [weak self] in self?.readPackets() }
    }

    func sendControl(_ command: [String: Any]) {
        guard let data = try? JSONSerialization.data(withJSONObject: command), data.count <= maxControlMessageBytes else { return }
        var packet = Data()
        packet.appendBigEndian(UInt32(data.count + 1))
        packet.append(2)
        packet.append(data)
        writer.async { [weak self] in self?.write(packet) }
    }

    func stop() {
        lock.lock()
        guard !stopped else { lock.unlock(); return }
        stopped = true
        lock.unlock()
        frameLock.lock()
        pendingFrames.removeAll()
        pendingAudioFrames.removeAll()
        frameLock.unlock()
        if process.isRunning { process.terminate() }
        writer.async { [input] in try? input.fileHandleForWriting.close() }
    }

    private func write(_ packet: Data) {
        lock.lock()
        let active = !stopped
        lock.unlock()
        guard active else { return }
        do { try input.fileHandleForWriting.write(contentsOf: packet) }
        catch { fail("세션 제어 데이터를 전송하지 못했습니다.") }
    }

    private func readPackets() {
        var buffered = Data()
        do {
            while let chunk = try output.fileHandleForReading.read(upToCount: 64 * 1024), !chunk.isEmpty {
                buffered.append(chunk)
                guard buffered.count <= 8 * 1024 * 1024 + 4 else {
                    fail("전송 엔진이 제한보다 큰 프레임을 반환했습니다.")
                    stop()
                    break
                }
                while buffered.count >= 4 {
                    let length = Int(buffered[0]) << 24 | Int(buffered[1]) << 16 |
                        Int(buffered[2]) << 8 | Int(buffered[3])
                    guard length > 0, length <= 8 * 1024 * 1024 else {
                        fail("전송 엔진의 메시지 길이가 올바르지 않습니다.")
                        stop()
                        return
                    }
                    guard buffered.count >= 4 + length else { break }
                    let kind = buffered[4]
                    let payload = Data(buffered[5..<(4 + length)])
                    buffered.removeSubrange(0..<(4 + length))
                    switch kind {
                    case 3:
                        guard payload.count > 5, payload[0] < 4 else { continue }
                        let duration = UInt32(payload[1]) << 24 | UInt32(payload[2]) << 16 |
                            UInt32(payload[3]) << 8 | UInt32(payload[4])
                        deliverFrame(Data(payload.dropFirst(5)), screen: Int(payload[0]), duration: duration)
                    case 4:
                        guard let event = try? JSONSerialization.jsonObject(with: payload) as? [String: Any] else {
                            continue
                        }
                        onEvent?(event)
                    case 5:
                        guard payload.count == 3_840 else { continue }
                        deliverAudio(payload)
                    default:
                        fail("전송 엔진이 알 수 없는 메시지를 반환했습니다.")
                        stop()
                        return
                    }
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

    private func deliverFrame(_ frame: Data, screen: Int, duration: UInt32) {
        frameLock.lock()
        pendingFrames[screen] = (frame, duration)
        guard !frameDeliveryScheduled else { frameLock.unlock(); return }
        frameDeliveryScheduled = true
        frameLock.unlock()

        Task { @MainActor [weak self] in
            guard let self, let next = self.takePendingFrames() else { return }
            for (screen, frame, duration) in next {
                self.onFrame?(screen, frame, duration)
            }
        }
    }

    private func takePendingFrames() -> [(Int, Data, UInt32)]? {
        frameLock.lock()
        defer { frameLock.unlock() }
        let next = pendingFrames.map { ($0.key, $0.value.0, $0.value.1) }
            .sorted { $0.0 < $1.0 }
        pendingFrames.removeAll()
        frameDeliveryScheduled = false
        return next.isEmpty ? nil : next
    }

    private func deliverAudio(_ frame: Data) {
        frameLock.lock()
        if pendingAudioFrames.count >= 10 { pendingAudioFrames.removeFirst() }
        pendingAudioFrames.append(frame)
        guard !audioDeliveryScheduled else { frameLock.unlock(); return }
        audioDeliveryScheduled = true
        frameLock.unlock()

        Task { @MainActor [weak self] in
            guard let self else { return }
            for frame in self.takePendingAudioFrames() { self.onAudio?(frame) }
        }
    }

    private func takePendingAudioFrames() -> [Data] {
        frameLock.lock()
        defer { frameLock.unlock() }
        let next = pendingAudioFrames
        pendingAudioFrames.removeAll(keepingCapacity: true)
        audioDeliveryScheduled = false
        return next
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
}
