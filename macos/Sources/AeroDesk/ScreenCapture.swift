import CoreGraphics
import CoreMedia
import CoreVideo
import Foundation
import ScreenCaptureKit

final class ScreenCapture: NSObject, SCStreamOutput, SCStreamDelegate {
    var onFrame: ((Data, UInt32, UInt64, Bool, EncodedFrameTiming) -> Void)?
    var onFailure: ((String) -> Void)?
    var onStreamFailure: ((String) -> Void)?
    private let queue = DispatchQueue(label: "io.aerodesk.capture", qos: .userInteractive)
    @MainActor private var stream: SCStream?
    @MainActor private var captureGeneration = UUID()
    private var encoder: H264Encoder?
    private var latestBuffer: CVPixelBuffer?
    private var nextFrameID: UInt64 = 0

    @MainActor
    func start(display: SCDisplay, bitrate: Int = 6_000_000) async throws {
        let attempt = UUID()
        captureGeneration = attempt
        let sourceWidth = max(2, CGDisplayPixelsWide(display.displayID))
        let sourceHeight = max(2, CGDisplayPixelsHigh(display.displayID))
        let scale = min(1.0, min(1920.0 / Double(sourceWidth), 1080.0 / Double(sourceHeight)))
        let width = max(2, Int(Double(sourceWidth) * scale) / 2 * 2)
        let height = max(2, Int(Double(sourceHeight) * scale) / 2 * 2)
        try queue.sync {
            let encoder = try H264Encoder(width: width, height: height, bitrate: bitrate)
            encoder.onEncoded = { [weak self] bytes, duration, frameID, keyframe, timing in
                guard let self else { return }
                self.onFrame?(bytes, duration, frameID, keyframe, timing)
            }
            encoder.onFailure = { [weak self] message in self?.onFailure?(message) }
            self.encoder = encoder
        }
        let configuration = SCStreamConfiguration()
        configuration.width = width
        configuration.height = height
        configuration.minimumFrameInterval = CMTime(value: 1, timescale: 60)
        configuration.queueDepth = 3
        configuration.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
        configuration.showsCursor = true
        configuration.capturesAudio = false
        configuration.scalesToFit = true
        let filter = SCContentFilter(display: display, excludingApplications: [], exceptingWindows: [])
        let stream = SCStream(filter: filter, configuration: configuration, delegate: self)
        self.stream = stream
        do {
            try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: queue)
            try await stream.startCapture()
            // stopCapture can run while startCapture is suspended. Stop this
            // exact stream again if start completed after cancellation.
            guard captureGeneration == attempt, self.stream === stream else {
                try? await stream.stopCapture()
                throw CancellationError()
            }
        } catch {
            if self.stream === stream { self.stream = nil }
            queue.sync { encoder?.close(); encoder = nil; latestBuffer = nil }
            throw error
        }
    }

    @MainActor
    func stop() async {
        captureGeneration = UUID()
        let current = stream
        stream = nil
        try? await current?.stopCapture()
        queue.sync {
            encoder?.close()
            encoder = nil
            latestBuffer = nil
        }
    }

    func requestKeyframe() {
        queue.async { [weak self] in
            guard let self, let encoder = self.encoder else { return }
            encoder.requestKeyframe()
            // ScreenCaptureKit may send only idle notifications on a stationary
            // desktop. A joining/recovering viewer still needs a fresh IDR.
            if let buffer = self.latestBuffer {
                self.nextFrameID &+= 1
                // This re-encodes an old buffer; do not report its age as capture latency.
                encoder.encode(buffer, frameID: self.nextFrameID, captureCallbackUptimeNs: nil,
                               at: CMClockGetTime(CMClockGetHostTimeClock()))
            }
        }
    }

    func updateBitrate(_ bps: Int) {
        queue.async { [weak self] in self?.encoder?.updateBitrate(bps) }
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
                of outputType: SCStreamOutputType) {
        guard outputType == .screen, sampleBuffer.isValid,
              let attachments = CMSampleBufferGetSampleAttachmentsArray(sampleBuffer, createIfNecessary: false)
                as? [[SCStreamFrameInfo: Any]],
              let rawStatus = attachments.first?[.status] as? Int,
              SCFrameStatus(rawValue: rawStatus) == .complete,
              let buffer = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
        let capturedAt = DispatchTime.now().uptimeNanoseconds
        latestBuffer = buffer
        nextFrameID &+= 1
        encoder?.encode(buffer, frameID: nextFrameID, captureCallbackUptimeNs: capturedAt,
                        at: CMClockGetTime(CMClockGetHostTimeClock()))
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        if let streamError = error as? SCStreamError, streamError.code == .userStopped {
            onFailure?("화면 캡처가 사용자 요청으로 중단되었습니다.")
            return
        }
        onStreamFailure?("화면 캡처가 중단되었습니다: \(error.localizedDescription)")
    }
}
