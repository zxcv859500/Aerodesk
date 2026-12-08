import CoreGraphics
import CoreImage
import CoreMedia
import CoreVideo
import Foundation
import ScreenCaptureKit

final class ScreenCapture: NSObject, SCStreamOutput, SCStreamDelegate {
    private struct OutputSize: Equatable, Sendable {
        let width: Int
        let height: Int
    }

    var onFrame: ((Data, UInt32, UInt64, Bool, EncodedFrameTiming) -> Void)?
    var onFailure: ((String) -> Void)?
    var onResolutionFailure: ((String) -> Void)?
    var onStreamFailure: ((String) -> Void)?
    private let queue = DispatchQueue(label: "io.aerodesk.capture", qos: .userInteractive)
    private let imageContext = CIContext(options: [.cacheIntermediates: false])
    @MainActor private var stream: SCStream?
    @MainActor private var isCapturing = false
    @MainActor private var captureGeneration = UUID()
    @MainActor private var sourceWidth = 0
    @MainActor private var sourceHeight = 0
    @MainActor private var outputWidth = 0
    @MainActor private var outputHeight = 0
    @MainActor private var pendingOutputSize: OutputSize?
    @MainActor private var applyingOutputSize: OutputSize?
    @MainActor private var resizeTask: Task<Void, Never>?
    @MainActor private var resizeTaskID = UUID()
    @MainActor private var isApplyingResize = false
    private var encoder: H264Encoder?
    private var latestBuffer: CVPixelBuffer?
    private var nextFrameID: UInt64 = 0
    private var encoderWidth = 0
    private var encoderHeight = 0
    private var isReconfiguring = false
    private var targetBitrate = 6_000_000

    @MainActor
    var isRunning: Bool { isCapturing }

    @MainActor
    func start(display: SCDisplay, bitrate: Int = 6_000_000) async throws {
        let attempt = UUID()
        captureGeneration = attempt
        resizeTask?.cancel()
        resizeTask = nil
        pendingOutputSize = nil
        applyingOutputSize = nil
        isApplyingResize = false
        sourceWidth = max(2, CGDisplayPixelsWide(display.displayID))
        sourceHeight = max(2, CGDisplayPixelsHigh(display.displayID))
        let initialSize = outputSize(requestedWidth: 1920, requestedHeight: 1080)
        outputWidth = initialSize.width
        outputHeight = initialSize.height
        try queue.sync {
            self.isReconfiguring = true
            self.latestBuffer = nil
            self.targetBitrate = bitrate
            let previousEncoder = self.encoder
            self.encoder = nil
            previousEncoder?.close()
            let encoder = try self.makeEncoder(width: initialSize.width, height: initialSize.height,
                                               bitrate: self.targetBitrate)
            self.encoder = encoder
            self.encoderWidth = initialSize.width
            self.encoderHeight = initialSize.height
        }
        let configuration = makeConfiguration(width: initialSize.width, height: initialSize.height)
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
            queue.sync { self.isReconfiguring = false }
            isCapturing = true
        } catch {
            if self.stream === stream { self.stream = nil }
            isCapturing = false
            queue.sync {
                let failedEncoder = encoder
                encoder = nil
                failedEncoder?.close()
                latestBuffer = nil
                encoderWidth = 0
                encoderHeight = 0
                isReconfiguring = false
            }
            throw error
        }
    }

    @MainActor
    func stop() async {
        captureGeneration = UUID()
        resizeTaskID = UUID()
        resizeTask?.cancel()
        resizeTask = nil
        pendingOutputSize = nil
        applyingOutputSize = nil
        isApplyingResize = false
        isCapturing = false
        let current = stream
        stream = nil
        try? await current?.stopCapture()
        queue.sync {
            let stoppedEncoder = encoder
            encoder = nil
            stoppedEncoder?.close()
            latestBuffer = nil
            encoderWidth = 0
            encoderHeight = 0
            isReconfiguring = false
        }
        sourceWidth = 0
        sourceHeight = 0
        outputWidth = 0
        outputHeight = 0
    }

    @MainActor
    func requestResolution(width: Int, height: Int) {
        guard isCapturing, stream != nil,
              (320...3840).contains(width), (180...2160).contains(height) else { return }
        let requested = outputSize(requestedWidth: width, requestedHeight: height)
        let currentOrApplying = applyingOutputSize ?? OutputSize(width: outputWidth, height: outputHeight)
        guard requested != currentOrApplying else {
            pendingOutputSize = nil
            if !isApplyingResize {
                resizeTaskID = UUID()
                resizeTask?.cancel()
                resizeTask = nil
            }
            return
        }
        pendingOutputSize = requested
        guard !isApplyingResize else { return }

        resizeTask?.cancel()
        let taskID = UUID()
        resizeTaskID = taskID
        let generation = captureGeneration
        resizeTask = Task { [weak self] in
            do {
                try await Task.sleep(nanoseconds: 300_000_000)
            } catch {
                return
            }
            guard let self, !Task.isCancelled, self.resizeTaskID == taskID,
                  self.captureGeneration == generation,
                  let next = self.pendingOutputSize else { return }
            self.pendingOutputSize = nil
            guard next != OutputSize(width: self.outputWidth, height: self.outputHeight) else {
                self.finishResizeTask(taskID: taskID)
                return
            }
            self.isApplyingResize = true
            self.applyingOutputSize = next
            do {
                try await self.applyResolution(next, generation: generation)
            } catch {
                if self.captureGeneration == generation {
                    self.onResolutionFailure?("원격 화면 크기를 변경하지 못했습니다: \(error.localizedDescription)")
                }
            }
            self.finishResizeTask(taskID: taskID)
        }
    }

    @MainActor
    func cancelPendingResolution() {
        pendingOutputSize = nil
        guard !isApplyingResize else { return }
        resizeTaskID = UUID()
        resizeTask?.cancel()
        resizeTask = nil
    }

    @MainActor
    private func finishResizeTask(taskID: UUID) {
        guard resizeTaskID == taskID else { return }
        isApplyingResize = false
        applyingOutputSize = nil
        resizeTask = nil
        if pendingOutputSize != nil { requestPendingResize() }
    }

    @MainActor
    private func requestPendingResize() {
        guard !isApplyingResize, let pendingOutputSize else { return }
        requestResolution(width: pendingOutputSize.width, height: pendingOutputSize.height)
    }

    @MainActor
    private func applyResolution(_ next: OutputSize, generation expected: UUID) async throws {
        guard let stream, captureGeneration == expected else { return }
        let oldSize = OutputSize(width: outputWidth, height: outputHeight)
        guard next != oldSize else { return }

        queue.sync {
            isReconfiguring = true
        }
        do {
            try await stream.updateConfiguration(makeConfiguration(width: next.width, height: next.height))
        } catch {
            queue.sync { isReconfiguring = false }
            throw error
        }
        guard captureGeneration == expected, self.stream === stream else { return }

        do {
            try queue.sync {
                let previousBuffer = latestBuffer
                let previousEncoder = encoder
                encoder = nil
                previousEncoder?.close()
                let replacement = try makeEncoder(width: next.width, height: next.height, bitrate: targetBitrate)
                let resizedBuffer: CVPixelBuffer?
                do {
                    resizedBuffer = try previousBuffer.map {
                        try resizedPixelBuffer($0, width: next.width, height: next.height)
                    }
                } catch {
                    replacement.close()
                    throw error
                }
                encoder = replacement
                encoderWidth = next.width
                encoderHeight = next.height
                latestBuffer = resizedBuffer
                if let resizedBuffer { encodeCachedFrame(resizedBuffer, with: replacement) }
                else { replacement.requestKeyframe() }
                isReconfiguring = false
            }
            outputWidth = next.width
            outputHeight = next.height
        } catch {
            let resizeError = error
            do {
                try await stream.updateConfiguration(makeConfiguration(width: oldSize.width, height: oldSize.height))
                guard captureGeneration == expected, self.stream === stream else { return }
                try queue.sync {
                    let restored = try makeEncoder(width: oldSize.width, height: oldSize.height, bitrate: targetBitrate)
                    encoder = restored
                    encoderWidth = oldSize.width
                    encoderHeight = oldSize.height
                    isReconfiguring = false
                    if let latestBuffer { encodeCachedFrame(latestBuffer, with: restored) }
                    else { restored.requestKeyframe() }
                }
            } catch {
                onFailure?("화면 해상도 변경에 실패했고 이전 캡처 설정도 복구하지 못했습니다.")
                throw error
            }
            throw resizeError
        }
    }

    @MainActor
    private func outputSize(requestedWidth: Int, requestedHeight: Int) -> OutputSize {
        let width = Double(max(2, sourceWidth))
        let height = Double(max(2, sourceHeight))
        let scale = min(
            1,
            Double(requestedWidth) / width,
            Double(requestedHeight) / height,
            1920 / width,
            1080 / height
        )
        return OutputSize(
            width: max(2, Int(width * scale) / 2 * 2),
            height: max(2, Int(height * scale) / 2 * 2)
        )
    }

    private func makeConfiguration(width: Int, height: Int) -> SCStreamConfiguration {
        let configuration = SCStreamConfiguration()
        configuration.width = width
        configuration.height = height
        configuration.minimumFrameInterval = CMTime(value: 1, timescale: 60)
        configuration.queueDepth = 3
        configuration.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
        configuration.showsCursor = true
        configuration.capturesAudio = false
        configuration.scalesToFit = true
        return configuration
    }

    private func makeEncoder(width: Int, height: Int, bitrate: Int) throws -> H264Encoder {
        let encoder = try H264Encoder(width: width, height: height, bitrate: bitrate)
        encoder.onEncoded = { [weak self, weak encoder] bytes, duration, frameID, keyframe, timing in
            guard let self, let encoder else { return }
            self.queue.async { [weak self, weak encoder] in
                guard let self, let encoder, self.encoder === encoder else { return }
                self.onFrame?(bytes, duration, frameID, keyframe, timing)
            }
        }
        encoder.onFailure = { [weak self] message in self?.onFailure?(message) }
        return encoder
    }

    /// Preserve the current desktop image as a new-size IDR when capture is idle.
    /// CIImage scaling is used only once per resize; subsequent frames come from ScreenCaptureKit.
    private func resizedPixelBuffer(_ source: CVPixelBuffer, width: Int, height: Int) throws -> CVPixelBuffer {
        var destination: CVPixelBuffer?
        let attributes: [String: Any] = [
            kCVPixelBufferIOSurfacePropertiesKey as String: [String: Any](),
        ]
        let status = CVPixelBufferCreate(
            kCFAllocatorDefault,
            width,
            height,
            kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange,
            attributes as CFDictionary,
            &destination
        )
        guard status == kCVReturnSuccess, let destination else {
            throw HostError.message("해상도 전환 프레임을 만들지 못했습니다 (\(status)).")
        }
        let scaleX = CGFloat(width) / CGFloat(CVPixelBufferGetWidth(source))
        let scaleY = CGFloat(height) / CGFloat(CVPixelBufferGetHeight(source))
        let image = CIImage(cvPixelBuffer: source)
            .transformed(by: CGAffineTransform(scaleX: scaleX, y: scaleY))
        imageContext.render(
            image,
            to: destination,
            bounds: CGRect(x: 0, y: 0, width: CGFloat(width), height: CGFloat(height)),
            colorSpace: nil
        )
        return destination
    }

    /// Called on the capture queue. Cached pixels have no current capture timestamp.
    private func encodeCachedFrame(_ buffer: CVPixelBuffer, with encoder: H264Encoder) {
        encoder.requestKeyframe()
        nextFrameID &+= 1
        encoder.encode(buffer, frameID: nextFrameID, captureCallbackUptimeNs: nil,
                       at: CMClockGetTime(CMClockGetHostTimeClock()))
    }

    func requestKeyframe() {
        queue.async { [weak self] in
            guard let self, let encoder = self.encoder else { return }
            encoder.requestKeyframe()
            // ScreenCaptureKit may send only idle notifications on a stationary
            // desktop. A joining/recovering viewer still needs a fresh IDR.
            if let buffer = self.latestBuffer { self.encodeCachedFrame(buffer, with: encoder) }
        }
    }

    func updateBitrate(_ bps: Int) {
        queue.async { [weak self] in
            guard let self else { return }
            self.targetBitrate = bps
            self.encoder?.updateBitrate(bps)
        }
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
                of outputType: SCStreamOutputType) {
        guard outputType == .screen, sampleBuffer.isValid,
              let attachments = CMSampleBufferGetSampleAttachmentsArray(sampleBuffer, createIfNecessary: false)
                as? [[SCStreamFrameInfo: Any]],
              let rawStatus = attachments.first?[.status] as? Int,
              SCFrameStatus(rawValue: rawStatus) == .complete,
              let buffer = CMSampleBufferGetImageBuffer(sampleBuffer),
              !isReconfiguring,
              CVPixelBufferGetWidth(buffer) == encoderWidth,
              CVPixelBufferGetHeight(buffer) == encoderHeight,
              let encoder else { return }
        let capturedAt = DispatchTime.now().uptimeNanoseconds
        latestBuffer = buffer
        nextFrameID &+= 1
        encoder.encode(buffer, frameID: nextFrameID, captureCallbackUptimeNs: capturedAt,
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
