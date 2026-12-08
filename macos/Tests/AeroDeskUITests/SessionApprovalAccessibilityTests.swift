import AppKit
import AeroDeskCore
import CoreGraphics
import SwiftUI
import XCTest
@testable import AeroDesk

@MainActor
final class SessionApprovalAccessibilityTests: XCTestCase {
    func testApprovalControlsExposeAccessibleNamesAndPressActions() async throws {
        let challenge = fixtureChallenge()
        var approved: XCTestExpectation?
        var hostStarted: XCTestExpectation?
        let model = PairingManager(initialSessionApprovals: [challenge]) { received, allow in
            XCTAssertEqual(received, challenge)
            XCTAssertTrue(allow)
            approved?.fulfill()
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "approved",
                expiresAt: challenge.expiresAt + 3600,
                authorization: "test-only-grant"
            )
        }
        let root = PairingManagementView(
            model: model,
            relayAddress: "https://relay.example",
            hostKey: String(repeating: "k", count: 32),
            onSessionApproved: { received, authorization in
                XCTAssertEqual(received, challenge)
                XCTAssertEqual(authorization, "test-only-grant")
                hostStarted?.fulfill()
            }
        )
        let hostingView = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 900, height: 700),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        defer { window.close() }
        prepare(
            window: window,
            hostingView: hostingView,
            scrollSessionAreaToBottom: true,
            expectedIdentifiers: [
                "approve-session-\(challenge.sessionID)",
                "deny-session-\(challenge.sessionID)"
            ]
        )

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let identifiers = elements.compactMap { $0.accessibilityIdentifier() }
        let approval = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "approve-session-\(challenge.sessionID)"
        }, accessibilityDiagnostic(window: window, elements: elements, identifiers: identifiers))
        let denial = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "deny-session-\(challenge.sessionID)"
        }, accessibilityDiagnostic(window: window, elements: elements, identifiers: identifiers))
        XCTAssertEqual(approval.accessibilityRole(), .button)
        XCTAssertEqual(approval.accessibilityLabel(), "기기 \(challenge.clientID.prefix(12)) 세션 요청 승인")
        XCTAssertEqual(denial.accessibilityRole(), .button)
        XCTAssertEqual(denial.accessibilityLabel(), "기기 \(challenge.clientID.prefix(12)) 세션 요청 거절")

        approved = expectation(description: "accessible approval invokes the session decision")
        hostStarted = expectation(description: "approved grant is handed to the native host")
        XCTAssertTrue(approval.accessibilityPerformPress())
        await fulfillment(of: [try XCTUnwrap(approved), try XCTUnwrap(hostStarted)], timeout: 2)
        XCTAssertEqual(model.sessionApprovalStatus, "세션 연결 요청을 승인했습니다.")
        try await Task.sleep(nanoseconds: 100_000_000)
        hostingView.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        let updatedElements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let status = try XCTUnwrap(updatedElements.first {
            $0.accessibilityIdentifier() == "session-approval-status"
        })
        XCTAssertEqual(status.accessibilityLabel(), "세션 연결 요청을 승인했습니다.")
    }

    func testRecoveredSessionExposesAccessibleResumeAndEndActions() async throws {
        let session = DirectoryActiveHostSession(
            sessionID: String(repeating: "11", count: 16),
            pairID: String(repeating: "22", count: 16),
            clientID: String(repeating: "33", count: 32),
            expiresAt: Int64(Date().timeIntervalSince1970) + 600,
            authorization: "test-only-host-grant"
        )
        var resumed: XCTestExpectation?
        let model = PairingManager(initialActiveHostSessions: [session])
        let root = PairingManagementView(
            model: model,
            relayAddress: "https://relay.example",
            hostKey: String(repeating: "k", count: 32),
            onSessionResumed: { received in
                XCTAssertEqual(received, session)
                resumed?.fulfill()
            }
        )
        let hostingView = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 900, height: 700),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        defer { window.close() }
        prepare(
            window: window,
            hostingView: hostingView,
            scrollSessionAreaToBottom: true,
            expectedIdentifiers: [
                "resume-session-\(session.sessionID)",
                "end-session-\(session.sessionID)"
            ]
        )

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let identifiers = elements.compactMap { $0.accessibilityIdentifier() }
        let resume = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "resume-session-\(session.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        let end = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "end-session-\(session.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        XCTAssertEqual(resume.accessibilityRole(), .button)
        XCTAssertEqual(resume.accessibilityLabel(), "세션 재개")
        XCTAssertEqual(end.accessibilityRole(), .button)
        XCTAssertEqual(end.accessibilityLabel(), "세션 종료")
        resumed = expectation(description: "recovered active session can be resumed")
        XCTAssertTrue(resume.accessibilityPerformPress())
        await fulfillment(of: [try XCTUnwrap(resumed)], timeout: 2)
    }

    func testPerRowKeyboardShortcutsAndAccessibleActionsTargetMatchingRequests() async throws {
        let first = fixtureChallenge(sessionID: String(repeating: "11", count: 16))
        let second = fixtureChallenge(sessionID: String(repeating: "22", count: 16))
        var secondDenied: XCTestExpectation?
        var firstApproved: XCTestExpectation?
        var decisions: [(sessionID: String, approve: Bool)] = []
        let model = PairingManager(initialSessionApprovals: [first, second]) { received, approve in
            decisions.append((received.sessionID, approve))
            if received.sessionID == second.sessionID {
                XCTAssertFalse(approve)
                secondDenied?.fulfill()
                return DirectorySessionDecision(
                    sessionID: received.sessionID,
                    state: "denied",
                    expiresAt: nil,
                    authorization: nil
                )
            }
            XCTAssertEqual(received.sessionID, first.sessionID)
            XCTAssertTrue(approve)
            firstApproved?.fulfill()
            return DirectorySessionDecision(
                sessionID: received.sessionID,
                state: "approved",
                expiresAt: received.expiresAt + 3600,
                authorization: "first-session-grant"
            )
        }
        let root = PairingManagementView(
            model: model,
            relayAddress: "https://relay.example",
            hostKey: String(repeating: "k", count: 32)
        )
        let hostingView = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 900, height: 700),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        defer { window.close() }
        prepare(
            window: window,
            hostingView: hostingView,
            scrollSessionAreaToBottom: true,
            expectedIdentifiers: [
                "approve-session-\(first.sessionID)",
                "deny-session-\(first.sessionID)",
                "approve-session-\(second.sessionID)",
                "deny-session-\(second.sessionID)"
            ]
        )

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let identifiers = elements.compactMap { $0.accessibilityIdentifier() }
        let firstApproval = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "approve-session-\(first.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        let firstDenial = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "deny-session-\(first.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        let secondApproval = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "approve-session-\(second.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        let secondDenial = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "deny-session-\(second.sessionID)"
        }, "Visible accessibility identifiers: \(identifiers)")
        XCTAssertTrue(firstApproval.accessibilityHelp()?.contains("⌘⌥1") == true)
        XCTAssertTrue(firstDenial.accessibilityHelp()?.contains("⌘⌃1") == true)
        XCTAssertTrue(secondApproval.accessibilityHelp()?.contains("⌘⌥2") == true)
        XCTAssertTrue(secondDenial.accessibilityHelp()?.contains("⌘⌃2") == true)

        secondDenied = expectation(description: "the second row denial targets the second request")
        firstApproved = expectation(description: "the first row approval targets the first request")
        postShortcut(keyCode: 19, modifiers: [.maskCommand, .maskControl])
        dispatchPostedShortcutEvents()
        await fulfillment(of: [try XCTUnwrap(secondDenied)], timeout: 2)
        try await Task.sleep(nanoseconds: 100_000_000)
        XCTAssertEqual(model.pendingSessionApprovals.map(\.sessionID), [first.sessionID])

        postShortcut(keyCode: 18, modifiers: [.maskCommand, .maskAlternate])
        dispatchPostedShortcutEvents()
        await fulfillment(of: [try XCTUnwrap(firstApproved)], timeout: 2)
        XCTAssertEqual(decisions.map(\.sessionID), [second.sessionID, first.sessionID])
        XCTAssertEqual(decisions.map(\.approve), [false, true])
    }

    func testApprovalRemainsInAccessibilityTreeAtLargeTextSize() async throws {
        let challenge = fixtureChallenge()
        let model = PairingManager(initialSessionApprovals: [challenge])
        let root = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: false,
            onSessionApproved: nil
        )
            .dynamicTypeSize(.accessibility3)
        let hostingView = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 700, height: 640),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        defer { window.close() }
        prepare(
            window: window,
            hostingView: hostingView,
            expectedIdentifiers: [
                "approve-session-\(challenge.sessionID)",
                "deny-session-\(challenge.sessionID)"
            ]
        )

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        XCTAssertTrue(elements.contains {
            $0.accessibilityIdentifier() == "approve-session-\(challenge.sessionID)"
        }, "Visible accessibility identifiers: \(elements.compactMap { $0.accessibilityIdentifier() })")
        XCTAssertTrue(elements.contains {
            $0.accessibilityIdentifier() == "deny-session-\(challenge.sessionID)"
        }, "Visible accessibility identifiers: \(elements.compactMap { $0.accessibilityIdentifier() })")
    }

    func testBusyHostKeepsApprovalActionsAccessibleAndInert() async throws {
        let challenge = fixtureChallenge()
        var decisionAttempts = 0
        let model = PairingManager(initialSessionApprovals: [challenge]) { _, _ in
            decisionAttempts += 1
            return DirectorySessionDecision(sessionID: challenge.sessionID, state: "approved", expiresAt: nil, authorization: nil)
        }
        let root = SessionApprovalBusyHarness(model: model, challenge: challenge)
        let hostingView = NSHostingView(rootView: root)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 600, height: 360),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        defer { window.close() }
        prepare(
            window: window,
            hostingView: hostingView,
            expectedIdentifiers: [
                "approve-session-\(challenge.sessionID)",
                "deny-session-\(challenge.sessionID)",
                "finish-host-session"
            ]
        )

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let approval = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "approve-session-\(challenge.sessionID)"
        }, "approval control should remain in the accessibility tree while the host is busy")
        let denial = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "deny-session-\(challenge.sessionID)"
        }, "denial control should remain in the accessibility tree while the host is busy")
        XCTAssertTrue(elements.contains { $0.accessibilityIdentifier() == "session-approval-host-busy" })
        XCTAssertEqual(approval.accessibilityRole(), .button)
        XCTAssertEqual(denial.accessibilityRole(), .button)
        XCTAssertTrue(approval.accessibilityPerformPress())
        XCTAssertTrue(denial.accessibilityPerformPress())
        try await Task.sleep(nanoseconds: 100_000_000)
        let feedback = try XCTUnwrap((accessibilityTree(from: window) + accessibilityTree(from: hostingView)).first {
            $0.accessibilityIdentifier() == "session-approval-action-feedback"
        })
        XCTAssertEqual(feedback.accessibilityLabel(), "현재 다른 화면 공유를 종료한 뒤 사용할 수 있습니다.")

        let finishHostSession = try XCTUnwrap((accessibilityTree(from: window) + accessibilityTree(from: hostingView)).first {
            $0.accessibilityIdentifier() == "finish-host-session"
        })
        XCTAssertTrue(finishHostSession.accessibilityPerformPress())
        try await Task.sleep(nanoseconds: 100_000_000)
        let idleElements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        XCTAssertFalse(idleElements.contains { $0.accessibilityIdentifier() == "session-approval-host-busy" })
        XCTAssertFalse(idleElements.contains { $0.accessibilityIdentifier() == "session-approval-action-feedback" })
        XCTAssertTrue(idleElements.contains {
            $0.accessibilityIdentifier() == "approve-session-\(challenge.sessionID)"
        })
        XCTAssertEqual(decisionAttempts, 0)
    }

    private func fixtureChallenge(
        sessionID: String = String(repeating: "11", count: 16)
    ) -> DirectorySessionApprovalChallenge {
        DirectorySessionApprovalChallenge(
            sessionID: sessionID,
            clientID: String(repeating: "22", count: 32),
            hostID: String(repeating: "33", count: 32),
            pairID: String(repeating: "44", count: 16),
            clientNonce: String(repeating: "55", count: 32),
            serverNonce: String(repeating: "66", count: 32),
            hostNonce: String(repeating: "77", count: 32),
            state: "pending",
            expiresAt: Int64(Date().timeIntervalSince1970) + 40,
            signature: "test"
        )
    }

    private func accessibilityTree(from root: Any) -> [any NSAccessibilityProtocol] {
        guard let element = root as? any NSAccessibilityProtocol else { return [] }
        let children = NSAccessibility.unignoredChildren(from: element.accessibilityChildren() ?? [])
        return [element] + children.flatMap { accessibilityTree(from: $0) }
    }

    private func accessibilityDiagnostic(
        window: NSWindow,
        elements: [any NSAccessibilityProtocol],
        identifiers: [String]
    ) -> String {
        let rawChildren = window.accessibilityChildren() ?? []
        let nodeDetails = elements.map {
            "role=\(String(describing: $0.accessibilityRole())) label=\(String(describing: $0.accessibilityLabel())) id=\(String(describing: $0.accessibilityIdentifier()))"
        }
        return "Visible accessibility identifiers: \(identifiers); tree nodes: \(elements.count); window children: \(rawChildren.count); window visible/key: \(window.isVisible)/\(window.isKeyWindow); app active/running/policy: \(NSApp.isActive)/\(NSApp.isRunning)/\(NSApp.activationPolicy()); hosting frame: \(window.contentView?.frame ?? .zero); nodes: \(nodeDetails)"
    }

    private func prepare<Content: View>(
        window: NSWindow,
        hostingView: NSHostingView<Content>,
        scrollSessionAreaToBottom: Bool = false,
        expectedIdentifiers: Set<String>
    ) {
        _ = NSApp.setActivationPolicy(.regular)
        NSApp.finishLaunching()
        let desiredContentSize = window.contentRect(forFrameRect: window.frame).size
        window.setContentSize(desiredContentSize)
        hostingView.frame = NSRect(origin: .zero, size: desiredContentSize)
        hostingView.autoresizingMask = [.width, .height]
        window.contentView = hostingView
        XCTAssertTrue(hostingView.window === window, "The inspected SwiftUI view must belong to the test window.")
        let activeHostingView: NSView = hostingView
        window.orderFrontRegardless()
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        window.makeMain()
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        window.makeMain()
        pumpAppKitRunLoop(for: 0.2)
        activeHostingView.layoutSubtreeIfNeeded()
        pumpAppKitRunLoop(for: 0.1)
        activeHostingView.layoutSubtreeIfNeeded()
        if scrollSessionAreaToBottom { scrollToBottom(in: activeHostingView) }
        window.displayIfNeeded()
        var visibleIdentifiers = Set<String>()
        let deadline = Date(timeIntervalSinceNow: 5)
        while Date() < deadline {
            let elements = accessibilityTree(from: window) + accessibilityTree(from: activeHostingView)
            visibleIdentifiers = Set(elements.compactMap { $0.accessibilityIdentifier() })
            if expectedIdentifiers.isSubset(of: visibleIdentifiers) { break }
            activeHostingView.layoutSubtreeIfNeeded()
            window.displayIfNeeded()
            _ = RunLoop.main.run(mode: .default, before: Date(timeIntervalSinceNow: 0.05))
        }
    }

    private func pumpAppKitRunLoop(for duration: TimeInterval) {
        let deadline = Date(timeIntervalSinceNow: duration)
        while Date() < deadline {
            _ = RunLoop.main.run(mode: .default, before: Date(timeIntervalSinceNow: 0.01))
        }
    }

    private func scrollToBottom(in view: NSView) {
        if let scrollView = view as? NSScrollView,
           let documentView = scrollView.documentView {
            let visibleRect = scrollView.contentView.bounds
            let bottom = max(0, documentView.bounds.height - visibleRect.height)
            scrollView.contentView.scroll(to: NSPoint(x: visibleRect.minX, y: bottom))
            scrollView.reflectScrolledClipView(scrollView.contentView)
        }
        view.subviews.forEach { scrollToBottom(in: $0) }
    }

    private func postShortcut(keyCode: UInt16, modifiers: CGEventFlags) {
        guard let source = CGEventSource(stateID: .combinedSessionState),
              let keyDown = CGEvent(keyboardEventSource: source, virtualKey: keyCode, keyDown: true),
              let keyUp = CGEvent(keyboardEventSource: source, virtualKey: keyCode, keyDown: false) else {
            XCTFail("Could not create a keyboard event for shortcut testing.")
            return
        }
        keyDown.flags = modifiers
        keyUp.flags = modifiers
        let processID = ProcessInfo.processInfo.processIdentifier
        keyDown.postToPid(processID)
        keyUp.postToPid(processID)
    }

    private func dispatchPostedShortcutEvents() {
        let deadline = Date(timeIntervalSinceNow: 0.5)
        while Date() < deadline,
              let event = NSApp.nextEvent(
                matching: .any,
                until: Date(timeIntervalSinceNow: 0.05),
                inMode: .default,
                dequeue: true
              ) {
            NSApp.sendEvent(event)
        }
    }
}

@MainActor
private struct SessionApprovalBusyHarness: View {
    let model: PairingManager
    let challenge: DirectorySessionApprovalChallenge
    @State private var isHostBusy = true

    var body: some View {
        VStack {
            SessionApprovalActions(
                model: model,
                challenge: challenge,
                relayAddress: "https://relay.example",
                isHostBusy: isHostBusy,
                onSessionApproved: nil
            )
            Button("화면 공유 종료") { isHostBusy = false }
                .accessibilityIdentifier("finish-host-session")
        }
        .padding()
    }
}
