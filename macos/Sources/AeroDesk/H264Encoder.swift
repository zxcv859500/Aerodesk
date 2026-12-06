import CoreMedia
import CoreVideo
import Foundation
import VideoToolbox

struct EncodedFrameTiming {
    let captureToEncodeCallbackNs: UInt64?
    let encodeCallbackLatencyNs: UInt64
}

private final class FrameTimingContext {
    let frameID: UInt64
    let captureCallbackUptimeNs: UInt64?
    let encodeSubmissionUptimeNs: UInt64

    init(frameID: UInt64, captureCallbackUptimeNs: UInt64?, encodeSubmissionUptimeNs: UInt64) {
        self.frameID = frameID
        self.captureCallbackUptimeNs = captureCallbackUptimeNs
        self.encodeSubmissionUptimeNs = encodeSubmissionUptimeNs
    }
}

/// Access encode/configuration/close only on ScreenCapture's serial queue.
/// VideoToolbox can deliver output on its own thread; callbacks must not block.
final class H264Encoder {
    var onEncoded: ((Data, UInt32, UInt64, Bool, EncodedFrameTiming) -> Void)?
    var onFailure: ((String) -> Void)?
    private var session: VTCompressionSession?
    private var forceNextFrame = true
    private var previousTime: CMTime?

    init(width: Int, height: Int, bitrate: Int) throws {
        // Low-latency rate control selects High-profile encoders; this stream uses
        // Constrained Baseline for WebRTC compatibility.
        let specification: [CFString: Any] = [
            kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder: true
        ]
        let callback: VTCompressionOutputCallback = { refcon, sourceFrameRefcon, status, flags, sample in
            guard let refcon else { return }
            let encoder = Unmanaged<H264Encoder>.fromOpaque(refcon).takeUnretainedValue()
            guard let sourceFrameRefcon else {
                encoder.onFailure?("인코딩 프레임의 계측 정보를 찾을 수 없습니다.")
                return
            }
            let timingContext = Unmanaged<FrameTimingContext>.fromOpaque(sourceFrameRefcon).takeRetainedValue()
            guard status == noErr else {
                encoder.onFailure?("하드웨어 인코딩 중 오류가 발생했습니다 (\(status)).")
                return
            }
            // Real-time encoders may deliberately skip a frame under pressure.
            // A successful callback without an output sample is not a failure.
            guard !flags.contains(.frameDropped), let sample else { return }
            let callbackAt = DispatchTime.now().uptimeNanoseconds
            encoder.receive(sample, timingContext: timingContext, callbackAtUptimeNs: callbackAt)
        }
        let result = VTCompressionSessionCreate(
            allocator: kCFAllocatorDefault, width: Int32(width), height: Int32(height),
            codecType: kCMVideoCodecType_H264, encoderSpecification: specification as CFDictionary,
            imageBufferAttributes: nil, compressedDataAllocator: nil,
            outputCallback: callback, refcon: Unmanaged.passUnretained(self).toOpaque(),
            compressionSessionOut: &session
        )
        guard result == noErr, let session else { throw HostError.encoder("세션 생성", result) }
        do {
            try set(kVTCompressionPropertyKey_RealTime, kCFBooleanTrue)
            try set(kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse)
            try set(kVTCompressionPropertyKey_ProfileLevel, kVTProfileLevel_H264_ConstrainedBaseline_AutoLevel)
            try set(kVTCompressionPropertyKey_ExpectedFrameRate, NSNumber(value: 60))
            try set(kVTCompressionPropertyKey_MaxKeyFrameInterval, NSNumber(value: 120))
            try set(kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration, NSNumber(value: 2.0))
            try set(kVTCompressionPropertyKey_AverageBitRate, NSNumber(value: bitrate))
            // Some encoders do not expose a configurable frame delay. RealTime
            // plus disabled reordering are required above; this is opportunistic.
            VTSessionSetProperty(session, key: kVTCompressionPropertyKey_MaxFrameDelayCount,
                                 value: NSNumber(value: 0))
            let ready = VTCompressionSessionPrepareToEncodeFrames(session)
            guard ready == noErr else { throw HostError.encoder("인코딩 준비", ready) }
            var hardware: CFTypeRef?
            let propertyStatus = VTSessionCopyProperty(session,
                key: kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder,
                allocator: kCFAllocatorDefault, valueOut: &hardware)
            guard propertyStatus == noErr else {
                throw HostError.encoder("하드웨어 사용 확인", propertyStatus)
            }
            guard (hardware as? Bool) == true else {
                throw HostError.message("하드웨어 H.264 인코더를 사용할 수 없습니다.")
            }
        } catch {
            VTCompressionSessionInvalidate(session)
            self.session = nil
            throw error
        }
    }

    func requestKeyframe() { forceNextFrame = true }

    func updateBitrate(_ value: Int) {
        guard let session else { return }
        let bounded = min(20_000_000, max(500_000, value))
        let result = VTSessionSetProperty(session, key: kVTCompressionPropertyKey_AverageBitRate,
                                         value: NSNumber(value: bounded))
        if result != noErr { onFailure?("인코딩 비트레이트를 변경하지 못했습니다 (\(result)).") }
    }

    func encode(_ buffer: CVPixelBuffer, frameID: UInt64, captureCallbackUptimeNs: UInt64?, at time: CMTime) {
        guard let session else { return }
        var duration = CMTime(value: 1, timescale: 60)
        if let previousTime {
            let delta = CMTimeGetSeconds(CMTimeSubtract(time, previousTime))
            if delta.isFinite, delta > 0 {
                duration = CMTime(seconds: min(delta, 1.0), preferredTimescale: 1_000_000)
            }
        }
        previousTime = time
        var properties: CFDictionary?
        if forceNextFrame {
            properties = [kVTEncodeFrameOptionKey_ForceKeyFrame: true] as CFDictionary
            forceNextFrame = false
        }
        let submissionAt = DispatchTime.now().uptimeNanoseconds
        let timingContext = Unmanaged.passRetained(FrameTimingContext(
            frameID: frameID,
            captureCallbackUptimeNs: captureCallbackUptimeNs,
            encodeSubmissionUptimeNs: submissionAt
        ))
        let status = VTCompressionSessionEncodeFrame(session, imageBuffer: buffer,
            presentationTimeStamp: time, duration: duration, frameProperties: properties,
            sourceFrameRefcon: timingContext.toOpaque(), infoFlagsOut: nil)
        if status != noErr {
            timingContext.release()
            forceNextFrame = true
            onFailure?("프레임 인코딩을 시작하지 못했습니다 (\(status)).")
        }
    }

    func close() {
        guard let session else { return }
        VTCompressionSessionCompleteFrames(session, untilPresentationTimeStamp: .invalid)
        VTCompressionSessionInvalidate(session)
        self.session = nil
    }

    private func set(_ key: CFString, _ value: CFTypeRef) throws {
        guard let session else { return }
        let result = VTSessionSetProperty(session, key: key, value: value)
        guard result == noErr else { throw HostError.encoder(key as String, result) }
    }

    private func receive(_ sample: CMSampleBuffer, timingContext: FrameTimingContext,
                         callbackAtUptimeNs: UInt64) {
        guard CMSampleBufferDataIsReady(sample),
              let format = CMSampleBufferGetFormatDescription(sample),
              let block = CMSampleBufferGetDataBuffer(sample) else { return }
        let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false)
            as? [[CFString: Any]]
        let isKeyframe = (attachments?.first?[kCMSampleAttachmentKey_NotSync] as? Bool) != true
        var annexB = Data()
        let startCode = Data([0, 0, 0, 1])
        var nalLength: Int32 = 4
        var parameterCount = 0
        let parameterStatus = CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format,
            parameterSetIndex: 0, parameterSetPointerOut: nil, parameterSetSizeOut: nil,
            parameterSetCountOut: &parameterCount, nalUnitHeaderLengthOut: &nalLength)
        guard parameterStatus == noErr, [1, 2, 4].contains(Int(nalLength)) else { return }
        if isKeyframe {
            for index in 0..<parameterCount {
                var pointer: UnsafePointer<UInt8>?
                var size = 0
                let status = CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format,
                    parameterSetIndex: index, parameterSetPointerOut: &pointer,
                    parameterSetSizeOut: &size, parameterSetCountOut: nil,
                    nalUnitHeaderLengthOut: nil)
                guard status == noErr, let pointer, size > 0 else { return }
                annexB.append(startCode)
                annexB.append(pointer, count: size)
            }
        }
        let count = CMBlockBufferGetDataLength(block)
        guard count > 0, count <= 8 * 1024 * 1024 - 1024 else { return }
        var avcc = Data(count: count)
        let copyStatus = avcc.withUnsafeMutableBytes { bytes in
            CMBlockBufferCopyDataBytes(block, atOffset: 0, dataLength: count,
                                       destination: bytes.baseAddress!)
        }
        guard copyStatus == kCMBlockBufferNoErr else { return }
        var offset = 0
        let headerLength = Int(nalLength)
        while offset < avcc.count {
            guard offset + headerLength <= avcc.count else { return }
            var size = 0
            for byte in avcc[offset..<(offset + headerLength)] { size = (size << 8) | Int(byte) }
            offset += headerLength
            guard size > 0, size <= avcc.count - offset else { return }
            annexB.append(startCode)
            annexB.append(avcc[offset..<(offset + size)])
            offset += size
        }
        let seconds = CMTimeGetSeconds(CMSampleBufferGetDuration(sample))
        let durationUS = seconds.isFinite && seconds > 0
            ? UInt32(min(1_000_000, max(1, seconds * 1_000_000))) : 16_667
        let captureToCallback = timingContext.captureCallbackUptimeNs.map { capturedAt in
            callbackAtUptimeNs >= capturedAt ? callbackAtUptimeNs - capturedAt : 0
        }
        let submissionToCallback = callbackAtUptimeNs >= timingContext.encodeSubmissionUptimeNs
            ? callbackAtUptimeNs - timingContext.encodeSubmissionUptimeNs : 0
        let timing = EncodedFrameTiming(
            captureToEncodeCallbackNs: captureToCallback,
            encodeCallbackLatencyNs: submissionToCallback
        )
        onEncoded?(annexB, durationUS, timingContext.frameID, isKeyframe, timing)
    }

    deinit { close() }
}
