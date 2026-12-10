import AVFoundation
import Foundation

@MainActor
final class RemoteAudioPlayback {
    private let engine = AVAudioEngine()
    private let player = AVAudioPlayerNode()
    private let format = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 48_000,
                                       channels: 2, interleaved: false)!
    private let pendingLock = NSLock()
    private var pendingBuffers = 0
    private var isStarted = false
    private var isAttached = false
    private var isConnected = false
    private(set) var isMuted = true

    func setMuted(_ muted: Bool) {
        isMuted = muted
        player.volume = muted ? 0 : 1
        if muted {
            player.stop()
            pendingLock.lock()
            pendingBuffers = 0
            pendingLock.unlock()
        }
    }

    func play(_ pcmS16LE: Data) {
        guard !isMuted, pcmS16LE.count == 3_840, startIfNeeded(),
              let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: 960),
              let channels = buffer.int16ChannelData else { return }
        buffer.frameLength = 960
        pcmS16LE.withUnsafeBytes { bytes in
            guard let source = bytes.bindMemory(to: UInt8.self).baseAddress else { return }
            for frame in 0..<960 {
                for channel in 0..<2 {
                    let offset = (frame * 2 + channel) * 2
                    let bits = UInt16(source[offset]) | (UInt16(source[offset + 1]) << 8)
                    channels[channel][frame] = Int16(bitPattern: bits)
                }
            }
        }

        pendingLock.lock()
        guard pendingBuffers < 10 else { pendingLock.unlock(); return }
        pendingBuffers += 1
        pendingLock.unlock()
        player.scheduleBuffer(buffer) { [weak self] in
            guard let self else { return }
            self.pendingLock.lock()
            self.pendingBuffers = max(0, self.pendingBuffers - 1)
            self.pendingLock.unlock()
        }
        if !player.isPlaying { player.play() }
    }

    func stop() {
        player.stop()
        engine.stop()
        pendingLock.lock()
        pendingBuffers = 0
        pendingLock.unlock()
        isStarted = false
    }

    private func startIfNeeded() -> Bool {
        guard !isStarted else { return true }
        if !isAttached {
            engine.attach(player)
            isAttached = true
        }
        if !isConnected {
            engine.connect(player, to: engine.mainMixerNode, format: format)
            isConnected = true
        }
        do {
            try engine.start()
            isStarted = true
            return true
        } catch {
            engine.detach(player)
            isAttached = false
            isConnected = false
            return false
        }
    }
}
