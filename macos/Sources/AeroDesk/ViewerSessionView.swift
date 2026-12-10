import AVFoundation
import AppKit
import AeroDeskCore
import CoreMedia
import SwiftUI

@MainActor
struct ViewerSessionView: View {
    @ObservedObject var model: ViewerSessionManager
    @State private var clipboardText = ""

    private var isSessionActive: Bool { model.session?.state == "approved" }
    private var pollKey: String? { model.session?.state == "pending" ? model.session?.sessionID : nil }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                HStack(alignment: .center) {
                    VStack(alignment: .leading, spacing: 5) {
                        Text("원격 연결").font(.title2.weight(.semibold))
                        Text("페어링된 기기에 연결 요청을 보냅니다.")
                            .font(.body).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button("기기 새로 고침", systemImage: "arrow.clockwise") { model.loadSavedHosts() }
                        .accessibilityIdentifier("viewer-refresh-hosts")
                }

                GroupBox {
                    VStack(alignment: .leading, spacing: 14) {
                        Picker("연결할 기기", selection: $model.selectedPairID) {
                            if model.hosts.isEmpty {
                                Text("저장된 기기 없음").tag("")
                            }
                            ForEach(model.hosts) { host in
                                Text(host.displayName).tag(host.pairID)
                            }
                        }
                        .disabled(model.session?.state == "pending" || isSessionActive)

                        HStack(spacing: 8) {
                            Image(systemName: model.session?.state == "approved" ? "checkmark.circle.fill" : "circle.dashed")
                                .accessibilityHidden(true)
                            Text(model.status)
                                .font(.body)
                                .fixedSize(horizontal: false, vertical: true)
                                .accessibilityIdentifier("viewer-session-status")
                                .accessibilityAddTraits(.updatesFrequently)
                            Spacer(minLength: 0)
                            if model.isBusy { ProgressView().controlSize(.small).accessibilityLabel("처리 중") }
                        }

                        if model.session?.state == "pending" {
                            Button("요청 취소", role: .destructive) { Task { await model.cancelOrEndSession() } }
                                .keyboardShortcut(.cancelAction)
                                .accessibilityIdentifier("viewer-cancel-session")
                        } else if isSessionActive {
                            Button("세션 종료", role: .destructive) { Task { await model.cancelOrEndSession() } }
                                .keyboardShortcut(.cancelAction)
                                .accessibilityIdentifier("viewer-end-session")
                        } else {
                            Button("세션 요청") { Task { await model.requestSession() } }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.large)
                                .keyboardShortcut(.defaultAction)
                                .disabled(model.selectedHost == nil || model.isBusy)
                                .accessibilityIdentifier("viewer-request-session")
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }

                if isSessionActive {
                    let visibleScreens = model.visibleScreens
                    VStack(alignment: .leading, spacing: 12) {
                        HStack {
                            Text("공유 화면").font(.headline)
                            Spacer()
                            Button(model.isAudioMuted ? "소리 켜기" : "소리 끄기") {
                                model.toggleRemoteAudio()
                            }
                            .disabled(!model.canPlayRemoteAudio)
                            .accessibilityIdentifier("viewer-audio-toggle")
                        }
                        if !model.isHostAudioAvailable {
                            Text("호스트가 시스템 오디오 공유를 켜지 않았습니다.")
                                .font(.caption).foregroundStyle(.secondary)
                        } else if !model.isHostAudioEnabled {
                            Text("호스트가 시스템 오디오를 음소거했습니다.")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                        if visibleScreens.isEmpty {
                            Text("호스트에서 공유 중인 화면이 없습니다.")
                                .font(.body).foregroundStyle(.secondary)
                                .accessibilityIdentifier("viewer-no-shared-screens")
                        } else {
                            LazyVGrid(columns: [GridItem(.adaptive(minimum: 320), spacing: 12)], alignment: .leading, spacing: 12) {
                                ForEach(visibleScreens) { screen in
                                    VStack(alignment: .leading, spacing: 6) {
                                        Text(screen.name).font(.subheadline).foregroundStyle(.secondary)
                                        ZStack {
                                            H264VideoSurface(
                                                frame: model.screenFrames[screen.index],
                                                durationUS: model.screenFrameDurations[screen.index] ?? 16_667
                                            )
                                            ViewerInputSurface(
                                                screenIndex: screen.index,
                                                sourceWidth: screen.width,
                                                sourceHeight: screen.height
                                            ) { model.sendControl($0) }
                                                .allowsHitTesting(model.isConnected)
                                                .accessibilityLabel("원격 \(screen.name) 입력 영역")
                                                .accessibilityIdentifier(screen.index == 0 ? "viewer-input-surface" : "viewer-input-surface-\(screen.index)")
                                        }
                                        .frame(minHeight: 260, idealHeight: 420)
                                        .background(Color.black)
                                        .clipShape(RoundedRectangle(cornerRadius: 8))
                                        .overlay {
                                            if model.screenFrames[screen.index] == nil {
                                                Text("호스트 영상 연결을 기다리고 있습니다.")
                                                    .font(.body).foregroundStyle(Color.white.opacity(0.8))
                                                    .allowsHitTesting(false)
                                            }
                                        }
                                    }
                                    .accessibilityElement(children: .contain)
                                }
                            }
                        }

                        GroupBox("텍스트 보내기") {
                            VStack(alignment: .leading, spacing: 8) {
                                TextField("호스트로 보낼 텍스트", text: $clipboardText, axis: .vertical)
                                    .lineLimit(2...5)
                                    .font(.body)
                                    .accessibilityIdentifier("viewer-clipboard-text")
                                Text("전송 버튼을 누를 때만 텍스트를 보냅니다. UTF-8 8,192바이트까지 허용됩니다.")
                                    .font(.caption).foregroundStyle(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                                VStack(alignment: .leading, spacing: 8) {
                                    Button("호스트에 보내기") { model.sendClipboardText(clipboardText) }
                                        .disabled(clipboardText.isEmpty || !model.isConnected)
                                        .accessibilityIdentifier("viewer-send-clipboard")
                                    Button("호스트 클립보드 가져오기") { model.requestHostClipboardText() }
                                        .disabled(!model.isConnected)
                                        .accessibilityIdentifier("viewer-get-clipboard")
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }

                        if let received = model.remoteClipboardText {
                            GroupBox("호스트에서 받은 텍스트") {
                                VStack(alignment: .leading, spacing: 8) {
                                    Text(received).textSelection(.enabled).font(.body)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                    Button("클립보드에 복사") {
                                        NSPasteboard.general.clearContents()
                                        NSPasteboard.general.setString(received, forType: .string)
                                    }
                                }
                            }
                        }
                    }
                }

                if let error = model.errorMessage {
                    Label(error, systemImage: "exclamationmark.triangle")
                        .font(.callout).foregroundStyle(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("viewer-session-error")
                }
            }
            .padding(24)
        }
        .background(Color(nsColor: .windowBackgroundColor))
        .onAppear { model.loadSavedHosts() }
        .task(id: pollKey) {
            while !Task.isCancelled, model.session?.state == "pending" {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                if !Task.isCancelled { await model.refreshStatus() }
            }
        }
    }
}

private struct H264VideoSurface: NSViewRepresentable {
    let frame: Data?
    let durationUS: UInt32

    func makeNSView(context: Context) -> H264SampleBufferView { H264SampleBufferView() }

    func updateNSView(_ view: H264SampleBufferView, context: Context) {
        guard let frame else { return }
        view.renderIfNew(frame, durationUS: durationUS)
    }
}

private final class H264SampleBufferView: NSView {
    private let displayLayer = AVSampleBufferDisplayLayer()
    private var lastFrame: Data?
    private var sps: Data?
    private var pps: Data?
    private var formatDescription: CMVideoFormatDescription?

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.backgroundColor = NSColor.black.cgColor
        displayLayer.videoGravity = .resizeAspect
        layer?.addSublayer(displayLayer)
    }

    required init?(coder: NSCoder) { nil }

    override func layout() {
        super.layout()
        displayLayer.frame = bounds
    }

    func renderIfNew(_ frame: Data, durationUS: UInt32) {
        guard frame != lastFrame else { return }
        lastFrame = frame
        guard let accessUnit = try? H264AccessUnit(annexB: frame) else { return }
        if let newSPS = accessUnit.sequenceParameterSet { sps = newSPS }
        if let newPPS = accessUnit.pictureParameterSet { pps = newPPS }
        if formatDescription == nil || accessUnit.sequenceParameterSet != nil || accessUnit.pictureParameterSet != nil {
            formatDescription = makeFormatDescription()
        }
        guard let formatDescription, let sample = makeSampleBuffer(
            accessUnit: accessUnit,
            formatDescription: formatDescription,
            durationUS: durationUS
        ) else { return }
        if displayLayer.status == .failed { displayLayer.flush() }
        guard displayLayer.isReadyForMoreMediaData else { return }
        displayLayer.enqueue(sample)
    }

    private func makeFormatDescription() -> CMVideoFormatDescription? {
        guard let sps, let pps else { return nil }
        var result: CMFormatDescription?
        let status: OSStatus = sps.withUnsafeBytes { spsBytes in
            pps.withUnsafeBytes { ppsBytes in
                guard let spsBase = spsBytes.bindMemory(to: UInt8.self).baseAddress,
                      let ppsBase = ppsBytes.bindMemory(to: UInt8.self).baseAddress else {
                    return kCMFormatDescriptionError_InvalidParameter
                }
                let pointers: [UnsafePointer<UInt8>] = [spsBase, ppsBase]
                let sizes = [sps.count, pps.count]
                return pointers.withUnsafeBufferPointer { pointerBuffer in
                    sizes.withUnsafeBufferPointer { sizeBuffer in
                        CMVideoFormatDescriptionCreateFromH264ParameterSets(
                            allocator: kCFAllocatorDefault,
                            parameterSetCount: pointers.count,
                            parameterSetPointers: pointerBuffer.baseAddress!,
                            parameterSetSizes: sizeBuffer.baseAddress!,
                            nalUnitHeaderLength: 4,
                            formatDescriptionOut: &result
                        )
                    }
                }
            }
        }
        guard status == noErr else { return nil }
        return result
    }

    private func makeSampleBuffer(
        accessUnit: H264AccessUnit,
        formatDescription: CMVideoFormatDescription,
        durationUS: UInt32
    ) -> CMSampleBuffer? {
        var avcc = Data()
        for nalu in accessUnit.nalUnits {
            guard nalu.count <= Int(UInt32.max) else { return nil }
            avcc.appendBigEndian(UInt32(nalu.count))
            avcc.append(nalu)
        }
        var blockBuffer: CMBlockBuffer?
        guard CMBlockBufferCreateWithMemoryBlock(
            allocator: kCFAllocatorDefault,
            memoryBlock: nil,
            blockLength: avcc.count,
            blockAllocator: kCFAllocatorDefault,
            customBlockSource: nil,
            offsetToData: 0,
            dataLength: avcc.count,
            flags: 0,
            blockBufferOut: &blockBuffer
        ) == kCMBlockBufferNoErr, let blockBuffer else { return nil }
        let copyStatus = avcc.withUnsafeBytes { bytes in
            guard let base = bytes.bindMemory(to: UInt8.self).baseAddress else { return kCMBlockBufferBadPointerParameterErr }
            return CMBlockBufferReplaceDataBytes(
                with: base, blockBuffer: blockBuffer, offsetIntoDestination: 0, dataLength: avcc.count
            )
        }
        guard copyStatus == kCMBlockBufferNoErr else { return nil }
        var timing = CMSampleTimingInfo(
            duration: CMTime(value: Int64(max(1, durationUS)), timescale: 1_000_000),
            presentationTimeStamp: CMClockGetTime(CMClockGetHostTimeClock()),
            decodeTimeStamp: .invalid
        )
        var sampleSize = avcc.count
        var sample: CMSampleBuffer?
        let status = CMSampleBufferCreateReady(
            allocator: kCFAllocatorDefault,
            dataBuffer: blockBuffer,
            formatDescription: formatDescription,
            sampleCount: 1,
            sampleTimingEntryCount: 1,
            sampleTimingArray: &timing,
            sampleSizeEntryCount: 1,
            sampleSizeArray: &sampleSize,
            sampleBufferOut: &sample
        )
        guard status == noErr, let sample else { return nil }
        return sample
    }
}

private struct ViewerInputSurface: NSViewRepresentable {
    let screenIndex: Int
    let sourceWidth: Int
    let sourceHeight: Int
    let send: ([String: Any]) -> Void

    func makeNSView(context: Context) -> ViewerInputNSView {
        let view = ViewerInputNSView()
        view.screenIndex = screenIndex
        view.sourceWidth = sourceWidth
        view.sourceHeight = sourceHeight
        view.send = send
        return view
    }

    func updateNSView(_ view: ViewerInputNSView, context: Context) {
        view.screenIndex = screenIndex
        view.sourceWidth = sourceWidth
        view.sourceHeight = sourceHeight
        view.send = send
    }
}

private final class ViewerInputNSView: NSView {
    var send: (([String: Any]) -> Void)?
    var screenIndex = 0
    var sourceWidth = 1
    var sourceHeight = 1
    private var pressedKeys: Set<String> = []
    private var pressedButtons: Set<Int> = []
    private var tracking: NSTrackingArea?

    override var acceptsFirstResponder: Bool { true }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracking { removeTrackingArea(tracking) }
        let next = NSTrackingArea(rect: bounds, options: [.activeInKeyWindow, .mouseMoved, .inVisibleRect], owner: self)
        addTrackingArea(next)
        tracking = next
        window?.acceptsMouseMovedEvents = true
    }

    override func mouseDown(with event: NSEvent) {
        _ = window?.makeFirstResponder(self)
        _ = pointer(event, action: "down", button: 0)
    }
    override func mouseUp(with event: NSEvent) { pointer(event, action: "up", button: 0) }
    override func rightMouseDown(with event: NSEvent) {
        _ = window?.makeFirstResponder(self)
        _ = pointer(event, action: "down", button: 2)
    }
    override func rightMouseUp(with event: NSEvent) { pointer(event, action: "up", button: 2) }
    override func otherMouseDown(with event: NSEvent) {
        _ = window?.makeFirstResponder(self)
        _ = pointer(event, action: "down", button: 1)
    }
    override func otherMouseUp(with event: NSEvent) { pointer(event, action: "up", button: 1) }
    override func mouseMoved(with event: NSEvent) { pointer(event, action: "move", button: 0) }
    override func mouseDragged(with event: NSEvent) { pointer(event, action: "move", button: 0) }
    override func rightMouseDragged(with event: NSEvent) { pointer(event, action: "move", button: 2) }
    override func otherMouseDragged(with event: NSEvent) { pointer(event, action: "move", button: 1) }

    override func scrollWheel(with event: NSEvent) {
        let dx = min(2_000, max(-2_000, event.scrollingDeltaX))
        let dy = min(2_000, max(-2_000, -event.scrollingDeltaY))
        send?(["type": "wheel", "screen": screenIndex, "dx": dx, "dy": dy])
    }

    override func keyDown(with event: NSEvent) {
        guard let code = Self.keyCodes[event.keyCode] else { return }
        pressedKeys.insert(code)
        send?(["type": "key", "action": "down", "code": code])
    }

    override func keyUp(with event: NSEvent) {
        guard let code = Self.keyCodes[event.keyCode] else { return }
        pressedKeys.remove(code)
        send?(["type": "key", "action": "up", "code": code])
    }

    override func flagsChanged(with event: NSEvent) {
        guard let code = Self.modifierCodes[event.keyCode] else { return }
        let isDown = !pressedKeys.contains(code)
        if isDown {
            pressedKeys.insert(code)
        } else {
            pressedKeys.remove(code)
        }
        send?(["type": "key", "action": isDown ? "down" : "up", "code": code])
    }

    override func resignFirstResponder() -> Bool {
        releaseAll()
        return super.resignFirstResponder()
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        if window == nil { releaseAll() }
    }

    @discardableResult
    private func pointer(_ event: NSEvent, action: String, button: Int) -> Bool {
        if action == "up", !pressedButtons.contains(button) { return false }
        let location = convert(event.locationInWindow, from: nil)
        let width = CGFloat(max(1, sourceWidth))
        let height = CGFloat(max(1, sourceHeight))
        let scale = min(bounds.width / width, bounds.height / height)
        guard scale.isFinite, scale > 0 else { return false }
        let contentWidth = width * scale
        let contentHeight = height * scale
        let xInContent = location.x - (bounds.width - contentWidth) / 2
        let yInContent = location.y - (bounds.height - contentHeight) / 2
        let clampToImage = action == "up" || (action == "move" && !pressedButtons.isEmpty)
        if !clampToImage && (xInContent < 0 || xInContent > contentWidth ||
                             yInContent < 0 || yInContent > contentHeight) { return false }
        let x = Double(min(contentWidth, max(0, xInContent)) / contentWidth)
        let y = 1 - Double(min(contentHeight, max(0, yInContent)) / contentHeight)
        send?(["type": "pointer", "screen": screenIndex, "action": action,
               "x": x, "y": y, "button": button])
        if action == "down" { pressedButtons.insert(button) }
        if action == "up" { pressedButtons.remove(button) }
        return true
    }

    private func releaseAll() {
        for code in pressedKeys { send?(["type": "key", "action": "up", "code": code]) }
        pressedKeys.removeAll()
        pressedButtons.removeAll()
        send?( ["type": "release"] )
    }

    private static let modifierCodes: [UInt16: String] = [
        54: "MetaRight", 55: "MetaLeft", 56: "ShiftLeft", 58: "AltLeft",
        59: "ControlLeft", 60: "ShiftRight", 61: "AltRight", 62: "ControlRight"
    ]

    private static let keyCodes: [UInt16: String] = [
        0: "KeyA", 1: "KeyS", 2: "KeyD", 3: "KeyF", 4: "KeyH", 5: "KeyG", 6: "KeyZ", 7: "KeyX",
        8: "KeyC", 9: "KeyV", 11: "KeyB", 12: "KeyQ", 13: "KeyW", 14: "KeyE", 15: "KeyR", 16: "KeyY",
        17: "KeyT", 18: "Digit1", 19: "Digit2", 20: "Digit3", 21: "Digit4", 22: "Digit6", 23: "Digit5",
        24: "Equal", 25: "Digit9", 26: "Digit7", 27: "Minus", 28: "Digit8", 29: "Digit0", 30: "BracketRight",
        31: "KeyO", 32: "KeyU", 33: "BracketLeft", 34: "KeyI", 35: "KeyP", 36: "Enter", 37: "KeyL",
        38: "KeyJ", 39: "Quote", 40: "KeyK", 41: "Semicolon", 42: "Backslash", 43: "Comma", 44: "Slash",
        45: "KeyN", 46: "KeyM", 47: "Period", 48: "Tab", 49: "Space", 51: "Backspace", 53: "Escape",
        115: "Home", 116: "PageUp", 117: "Delete", 119: "End", 121: "PageDown", 123: "ArrowLeft",
        124: "ArrowRight", 125: "ArrowDown", 126: "ArrowUp", 122: "F1", 120: "F2", 99: "F3", 118: "F4",
        96: "F5", 97: "F6", 98: "F7", 100: "F8", 101: "F9", 109: "F10", 103: "F11", 111: "F12"
    ]
}

private extension Data {
    mutating func appendBigEndian(_ value: UInt32) {
        append(UInt8(truncatingIfNeeded: value >> 24))
        append(UInt8(truncatingIfNeeded: value >> 16))
        append(UInt8(truncatingIfNeeded: value >> 8))
        append(UInt8(truncatingIfNeeded: value))
    }
}
