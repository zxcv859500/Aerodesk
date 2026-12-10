import AppKit
import CoreFoundation
import CoreGraphics

/// Applies validated physical input to the selected display. All mutable state is
/// isolated to the main actor so disconnect cleanup cannot race with key-down.
@MainActor
final class InputController {
    private var displayBoundsByScreen: [Int: CGRect] = [:]

    private let source = CGEventSource(stateID: .privateState)
    private var heldKeys = Set<String>()
    private var heldButtons = Set<Int>()
    private var lastPosition = CGPoint.zero
    private var hasPointerPosition = false
    private var pointerScreen: Int?
    private var clickCounts: [Int: Int64] = [:]
    private var lastClick: (button: Int, point: CGPoint, time: TimeInterval, count: Int64)?
    private var wheelRemainderX = 0.0
    private var wheelRemainderY = 0.0

    func setDisplayBounds(_ bounds: CGRect, screen: Int) {
        guard (0..<4).contains(screen) else { return }
        if displayBoundsByScreen[screen] != bounds { releaseAll() }
        displayBoundsByScreen[screen] = bounds
    }

    func removeDisplayBounds(screen: Int) {
        if pointerScreen == screen { releaseAll() }
        displayBoundsByScreen.removeValue(forKey: screen)
    }

    /// `release` is honored even when control is disabled. The owner must also
    /// call releaseAll on transport loss, sharing stop, and permission changes.
    func handle(event: [String: Any], allowed: Bool) {
        guard let type = event["type"] as? String else { return }
        if type == "release" {
            releaseAll()
            return
        }
        guard allowed else { return }
        switch type {
        case "pointer": handlePointer(event)
        case "key": handleKey(event)
        case "wheel": handleWheel(event)
        default: break
        }
    }

    func releaseAll() {
        // Release ordinary keys before modifiers, preserving the modifier state
        // on each key-up. Then clear each modifier through flagsChanged events.
        for code in heldKeys.filter({ Self.modifierFlags[$0] == nil }).sorted() {
            postKey(code: code, down: false)
        }
        for code in heldKeys.sorted() {
            postKey(code: code, down: false)
        }
        for button in heldButtons.sorted() {
            postMouse(button: button, action: "up", point: lastPosition)
        }
        heldKeys.removeAll()
        heldButtons.removeAll()
        clickCounts.removeAll()
        lastClick = nil
        hasPointerPosition = false
        pointerScreen = nil
        wheelRemainderX = 0
        wheelRemainderY = 0
    }

    private var flags: CGEventFlags {
        heldKeys.reduce(into: CGEventFlags()) { result, code in
            if let flag = Self.modifierFlags[code] { result.formUnion(flag) }
        }
    }

    private func handleKey(_ event: [String: Any]) {
        guard let action = event["action"] as? String,
              action == "down" || action == "up",
              let code = event["code"] as? String,
              Self.keyCodes[code] != nil else { return }
        postKey(code: code, down: action == "down")
    }

    private func postKey(code: String, down: Bool) {
        guard let keyCode = Self.keyCodes[code] else { return }
        let wasDown = heldKeys.contains(code)
        if !down && !wasDown { return }
        let isModifier = Self.modifierFlags[code] != nil
        if isModifier && down && wasDown { return }
        if down { heldKeys.insert(code) } else { heldKeys.remove(code) }

        guard let keyEvent = CGEvent(keyboardEventSource: source,
                                    virtualKey: keyCode, keyDown: down) else { return }
        keyEvent.flags = flags
        if isModifier {
            keyEvent.type = .flagsChanged
        } else {
            keyEvent.setIntegerValueField(.keyboardEventAutorepeat, value: down && wasDown ? 1 : 0)
            if code.hasPrefix("Numpad") { keyEvent.flags.insert(.maskNumericPad) }
        }
        keyEvent.post(tap: .cghidEventTap)
    }

    private func handlePointer(_ event: [String: Any]) {
        let screen = event["screen"] as? Int ?? 0
        guard let displayBounds = displayBoundsByScreen[screen],
              (0..<4).contains(screen),
              heldButtons.isEmpty || pointerScreen == screen else { return }
        guard let action = event["action"] as? String,
              action == "move" || action == "down" || action == "up",
              let x = finiteNumber(event["x"]), let y = finiteNumber(event["y"]),
              (0...1).contains(x), (0...1).contains(y),
              let buttonValue = finiteNumber(event["button"]),
              buttonValue.rounded() == buttonValue, (0...2).contains(buttonValue),
              displayBounds.minX.isFinite, displayBounds.minY.isFinite,
              displayBounds.width.isFinite, displayBounds.height.isFinite,
              displayBounds.width >= 1, displayBounds.height >= 1 else { return }

        // Keep x/y == 1 inside the display instead of entering an adjacent screen.
        let point = CGPoint(x: displayBounds.minX + CGFloat(x) * (displayBounds.width - 1),
                            y: displayBounds.minY + CGFloat(y) * (displayBounds.height - 1))
        lastPosition = point
        hasPointerPosition = true
        pointerScreen = screen
        postMouse(button: Int(buttonValue), action: action, point: point)
    }

    private func postMouse(button: Int, action: String, point: CGPoint) {
        let effectiveButton: Int
        let eventType: CGEventType
        if action == "move" {
            // Dragging is based on held state, not PointerEvent.button (which is
            // commonly -1 during browser pointer moves).
            if heldButtons.contains(0) {
                effectiveButton = 0
                eventType = .leftMouseDragged
            } else if heldButtons.contains(2) {
                effectiveButton = 2
                eventType = .rightMouseDragged
            } else if heldButtons.contains(1) {
                effectiveButton = 1
                eventType = .otherMouseDragged
            } else {
                effectiveButton = 0
                eventType = .mouseMoved
            }
        } else {
            effectiveButton = button
            if action == "down" {
                guard !heldButtons.contains(button) else { return }
                heldButtons.insert(button)
                let now = ProcessInfo.processInfo.systemUptime
                var count: Int64 = 1
                if let previous = lastClick,
                   previous.button == button,
                   now - previous.time <= NSEvent.doubleClickInterval,
                   hypot(point.x - previous.point.x, point.y - previous.point.y) <= 5 {
                    count = min(previous.count + 1, 3)
                }
                lastClick = (button, point, now, count)
                clickCounts[button] = count
                eventType = button == 0 ? .leftMouseDown : (button == 2 ? .rightMouseDown : .otherMouseDown)
            } else {
                guard heldButtons.remove(button) != nil else { return }
                eventType = button == 0 ? .leftMouseUp : (button == 2 ? .rightMouseUp : .otherMouseUp)
            }
        }
        let cgButton: CGMouseButton = effectiveButton == 0 ? .left : (effectiveButton == 2 ? .right : .center)
        guard let mouseEvent = CGEvent(mouseEventSource: source, mouseType: eventType,
                                       mouseCursorPosition: point, mouseButton: cgButton) else { return }
        mouseEvent.flags = flags
        if action != "move" {
            mouseEvent.setIntegerValueField(.mouseEventClickState, value: clickCounts[button] ?? 1)
        }
        mouseEvent.post(tap: .cghidEventTap)
    }

    private func handleWheel(_ event: [String: Any]) {
        let screen = event["screen"] as? Int ?? 0
        guard let bounds = displayBoundsByScreen[screen], (0..<4).contains(screen) else { return }
        guard let dx = finiteNumber(event["dx"]), let dy = finiteNumber(event["dy"]) else { return }
        // DOM positive deltas scroll down/right; Quartz positive deltas scroll
        // up/left. Retain subpixel remainders from trackpads between messages.
        wheelRemainderX -= min(1_000, max(-1_000, dx))
        wheelRemainderY -= min(1_000, max(-1_000, dy))
        let horizontal = Int32(wheelRemainderX.rounded(.towardZero))
        let vertical = Int32(wheelRemainderY.rounded(.towardZero))
        wheelRemainderX -= Double(horizontal)
        wheelRemainderY -= Double(vertical)
        guard horizontal != 0 || vertical != 0,
              let wheelEvent = CGEvent(scrollWheelEvent2Source: source, units: .pixel,
                                       wheelCount: 2, wheel1: vertical,
                                       wheel2: horizontal, wheel3: 0) else { return }
        wheelEvent.flags = flags
        if pointerScreen == screen, hasPointerPosition {
            wheelEvent.location = lastPosition
        } else {
            guard heldButtons.isEmpty else { return }
            wheelEvent.location = CGPoint(x: bounds.midX, y: bounds.midY)
            pointerScreen = screen
            lastPosition = wheelEvent.location
            hasPointerPosition = true
        }
        wheelEvent.post(tap: .cghidEventTap)
    }

    private func finiteNumber(_ value: Any?) -> Double? {
        guard let number = value as? NSNumber,
              CFGetTypeID(number) != CFBooleanGetTypeID(),
              number.doubleValue.isFinite else { return nil }
        return number.doubleValue
    }

    private static let modifierFlags: [String: CGEventFlags] = [
        "ShiftLeft": .maskShift, "ShiftRight": .maskShift,
        "ControlLeft": .maskControl, "ControlRight": .maskControl,
        "AltLeft": .maskAlternate, "AltRight": .maskAlternate,
        "MetaLeft": .maskCommand, "MetaRight": .maskCommand
    ]

    // macOS virtual key codes represent physical positions. Text composition is
    // performed by the host keyboard layout/IME. CapsLock is intentionally not
    // synthesized: it toggles persistent host state rather than a held key.
    private static let keyCodes: [String: CGKeyCode] = [
        "KeyA": 0, "KeyS": 1, "KeyD": 2, "KeyF": 3, "KeyH": 4, "KeyG": 5,
        "KeyZ": 6, "KeyX": 7, "KeyC": 8, "KeyV": 9, "IntlBackslash": 10,
        "KeyB": 11, "KeyQ": 12, "KeyW": 13, "KeyE": 14, "KeyR": 15,
        "KeyY": 16, "KeyT": 17, "Digit1": 18, "Digit2": 19, "Digit3": 20,
        "Digit4": 21, "Digit6": 22, "Digit5": 23, "Equal": 24, "Digit9": 25,
        "Digit7": 26, "Minus": 27, "Digit8": 28, "Digit0": 29,
        "BracketRight": 30, "KeyO": 31, "KeyU": 32, "BracketLeft": 33,
        "KeyI": 34, "KeyP": 35, "Enter": 36, "KeyL": 37, "KeyJ": 38,
        "Quote": 39, "KeyK": 40, "Semicolon": 41, "Backslash": 42,
        "Comma": 43, "Slash": 44, "KeyN": 45, "KeyM": 46, "Period": 47,
        "Tab": 48, "Space": 49, "Backquote": 50, "Backspace": 51,
        "Escape": 53, "MetaRight": 54, "MetaLeft": 55, "ShiftLeft": 56,
        "AltLeft": 58, "ControlLeft": 59, "ShiftRight": 60,
        "AltRight": 61, "ControlRight": 62,
        "F17": 64, "NumpadDecimal": 65, "NumpadMultiply": 67,
        "NumpadAdd": 69, "NumLock": 71, "NumpadDivide": 75,
        "NumpadEnter": 76, "NumpadSubtract": 78, "F18": 79, "F19": 80,
        "NumpadEqual": 81, "Numpad0": 82, "Numpad1": 83,
        "Numpad2": 84, "Numpad3": 85, "Numpad4": 86, "Numpad5": 87,
        "Numpad6": 88, "Numpad7": 89, "F20": 90,
        "Numpad8": 91, "Numpad9": 92, "IntlYen": 93, "IntlRo": 94,
        "NumpadComma": 95, "F5": 96, "F6": 97, "F7": 98, "F3": 99,
        "F8": 100, "F9": 101, "F11": 103, "F13": 105, "F16": 106,
        "F14": 107, "F10": 109, "F12": 111, "F15": 113,
        "Insert": 114, "Home": 115, "PageUp": 116, "Delete": 117,
        "F4": 118, "End": 119, "F2": 120, "PageDown": 121, "F1": 122,
        "ArrowLeft": 123, "ArrowRight": 124, "ArrowDown": 125, "ArrowUp": 126
    ]
}
