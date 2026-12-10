import AVFoundation
import CoreMedia
import Foundation
import ScreenCaptureKit

final class SystemAudioCapture: NSObject, SCStreamOutput, SCStreamDelegate {
    var onFrame: ((Data) -> Void)?
    var onFailure: ((String) -> Void)?

    private let queue = DispatchQueue(label: "io.aerodesk.system-audio", qos: .userInteractive)
    @MainActor private var stream: SCStream?
    @MainActor private var generation = UUID()
    @MainActor private var isCapturing = false
    private var converter: AVAudioConverter?
    private var outputFormat: AVAudioFormat?
    private var pendingSamples: [Int16] = []

    @MainActor
    var isRunning: Bool { isCapturing }

    @MainActor
    func start(display: SCDisplay) async throws {
        let attempt = UUID()
        generation = attempt
        queue.sync {
            converter = nil
            outputFormat = nil
            pendingSamples.removeAll(keepingCapacity: true)
        }

        let configuration = SCStreamConfiguration()
        configuration.width = 2
        configuration.height = 2
        configuration.capturesAudio = true
        configuration.excludesCurrentProcessAudio = true
        configuration.sampleRate = 48_000
        configuration.channelCount = 2
        let filter = SCContentFilter(display: display, excludingApplications: [], exceptingWindows: [])
        let stream = SCStream(filter: filter, configuration: configuration, delegate: self)
        self.stream = stream
        do {
            try stream.addStreamOutput(self, type: .audio, sampleHandlerQueue: queue)
            try await stream.startCapture()
            guard generation == attempt, self.stream === stream else {
                try? await stream.stopCapture()
                throw CancellationError()
            }
            isCapturing = true
        } catch {
            if self.stream === stream { self.stream = nil }
            isCapturing = false
            queue.sync {
                converter = nil
                outputFormat = nil
                pendingSamples.removeAll(keepingCapacity: false)
            }
            throw error
        }
    }

    @MainActor
    func stop() async {
        generation = UUID()
        isCapturing = false
        let current = stream
        stream = nil
        try? await current?.stopCapture()
        queue.sync {
            converter = nil
            outputFormat = nil
            pendingSamples.removeAll(keepingCapacity: false)
        }
    }

    func stopImmediately() {
        Task { @MainActor [weak self] in await self?.stop() }
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
                of outputType: SCStreamOutputType) {
        guard outputType == .audio, sampleBuffer.isValid, CMSampleBufferDataIsReady(sampleBuffer),
              CMSampleBufferGetNumSamples(sampleBuffer) > 0,
              let description = CMSampleBufferGetFormatDescription(sampleBuffer) else { return }
        let inputFormat = AVAudioFormat(cmAudioFormatDescription: description)

        let frameCount = AVAudioFrameCount(CMSampleBufferGetNumSamples(sampleBuffer))
        guard frameCount > 0, frameCount <= 96_000,
              let input = AVAudioPCMBuffer(pcmFormat: inputFormat, frameCapacity: frameCount) else { return }
        input.frameLength = frameCount
        guard CMSampleBufferCopyPCMDataIntoAudioBufferList(
            sampleBuffer,
            at: 0,
            frameCount: Int32(frameCount),
            into: input.mutableAudioBufferList
        ) == noErr else { return }

        let targetFormat: AVAudioFormat
        if let outputFormat {
            targetFormat = outputFormat
        } else {
            guard let format = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 48_000,
                                             channels: 2, interleaved: false),
                  let nextConverter = AVAudioConverter(from: inputFormat, to: format) else { return }
            outputFormat = format
            converter = nextConverter
            targetFormat = format
        }
        guard let converter,
              let output = AVAudioPCMBuffer(pcmFormat: targetFormat,
                                            frameCapacity: min(96_000, frameCount + 1_024)) else { return }
        var suppliedInput = false
        var conversionError: NSError?
        let result = converter.convert(to: output, error: &conversionError) { _, status in
            guard !suppliedInput else {
                status.pointee = .noDataNow
                return nil
            }
            suppliedInput = true
            status.pointee = .haveData
            return input
        }
        guard result != .error, conversionError == nil, output.frameLength > 0,
              let channels = output.floatChannelData else { return }

        for frame in 0..<Int(output.frameLength) {
            pendingSamples.append(Self.int16(channels[0][frame]))
            pendingSamples.append(Self.int16(channels[1][frame]))
        }
        while pendingSamples.count >= 1_920 {
            var bytes = Data(count: 3_840)
            bytes.withUnsafeMutableBytes { destination in
                guard let base = destination.bindMemory(to: UInt8.self).baseAddress else { return }
                for sample in 0..<1_920 {
                    let value = UInt16(bitPattern: pendingSamples[sample])
                    base[sample * 2] = UInt8(truncatingIfNeeded: value)
                    base[sample * 2 + 1] = UInt8(truncatingIfNeeded: value >> 8)
                }
            }
            pendingSamples.removeFirst(1_920)
            onFrame?(bytes)
        }
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        guard let streamError = error as? SCStreamError, streamError.code != .userStopped else { return }
        onFailure?("시스템 오디오 캡처가 중단되었습니다: \(error.localizedDescription)")
    }

    private static func int16(_ sample: Float) -> Int16 {
        let bounded = min(1, max(-1, sample))
        return Int16((bounded * 32_767).rounded())
    }
}
