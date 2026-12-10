import AppKit
import CryptoKit
import AeroDeskCore
import SwiftUI
import XCTest
@testable import AeroDesk

@MainActor
final class ViewerSessionAccessibilityTests: XCTestCase {
    func testRequestAndApprovalStatusHaveAccessibleNamesAndActions() async throws {
        let host = try fixtureHost()
        let pending = fixtureSession(host: host, state: "pending", authorization: nil)
        let approved = fixtureSession(host: host, state: "approved", authorization: "test-only-viewer-grant")
        let requested = expectation(description: "request action invokes the session API")
        let started = expectation(description: "approved grant starts native viewer")
        let model = ViewerSessionManager(
            initialHosts: [host],
            requestOperation: { _ in requested.fulfill(); return pending },
            statusOperation: { _, _ in approved },
            startOperation: { _, session in
                XCTAssertEqual(session.authorization, "test-only-viewer-grant")
                started.fulfill()
            }
        )
        let root = ViewerSessionView(model: model)
        let hostingView = NSHostingView(rootView: root)
        let window = makeWindow(hostingView: hostingView, size: NSSize(width: 820, height: 640))
        defer { window.close() }
        prepare(window: window, hostingView: hostingView, expectedIdentifiers: ["viewer-request-session"])

        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let request = try XCTUnwrap(elements.first {
            $0.accessibilityIdentifier() == "viewer-request-session"
        })
        XCTAssertEqual(request.accessibilityRole(), .button)
        XCTAssertEqual(request.accessibilityLabel(), "세션 요청")
        XCTAssertTrue(elements.contains { $0.accessibilityIdentifier() == "viewer-session-status" })
        XCTAssertTrue(request.accessibilityPerformPress())
        await fulfillment(of: [requested], timeout: 2)
        XCTAssertEqual(model.session?.state, "pending")
        XCTAssertEqual(model.status, "호스트 승인을 기다리고 있습니다.")

        await model.refreshStatus()
        await fulfillment(of: [started], timeout: 2)
        XCTAssertEqual(model.session?.state, "approved")
        XCTAssertEqual(model.status, "승인됨 · 호스트 연결 중")
        hostingView.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        let updated = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let end = try XCTUnwrap(updated.first { $0.accessibilityIdentifier() == "viewer-end-session" })
        XCTAssertEqual(end.accessibilityRole(), .button)
        XCTAssertEqual(end.accessibilityLabel(), "세션 종료")
        XCTAssertTrue(updated.contains { $0.accessibilityIdentifier() == "viewer-send-clipboard" })
        XCTAssertTrue(updated.contains { $0.accessibilityIdentifier() == "viewer-get-clipboard" })
    }

    func testReturnKeyStartsSessionRequestWithoutPointerInput() async throws {
        let host = try fixtureHost()
        let pending = fixtureSession(host: host, state: "pending", authorization: nil)
        let requested = expectation(description: "Return invokes the default session action")
        let model = ViewerSessionManager(
            initialHosts: [host],
            requestOperation: { _ in requested.fulfill(); return pending }
        )
        let hostingView = NSHostingView(rootView: ViewerSessionView(model: model))
        let window = makeWindow(hostingView: hostingView, size: NSSize(width: 820, height: 640))
        defer { window.close() }
        prepare(window: window, hostingView: hostingView, expectedIdentifiers: ["viewer-request-session"])

        postKey(keyCode: 36, modifiers: [])
        dispatchPostedEvents()
        await fulfillment(of: [requested], timeout: 3)
        XCTAssertEqual(model.session?.state, "pending")
    }

    func testRequestRemainsAccessibleAtLargeTextSize() throws {
        let host = try fixtureHost()
        let model = ViewerSessionManager(initialHosts: [host])
        let root = ViewerSessionView(model: model).dynamicTypeSize(.accessibility3)
        let hostingView = NSHostingView(rootView: root)
        let window = makeWindow(hostingView: hostingView, size: NSSize(width: 620, height: 500))
        defer { window.close() }
        prepare(window: window, hostingView: hostingView, expectedIdentifiers: ["viewer-request-session"])
        let elements = accessibilityTree(from: window) + accessibilityTree(from: hostingView)
        let request = try XCTUnwrap(elements.first { $0.accessibilityIdentifier() == "viewer-request-session" })
        XCTAssertEqual(request.accessibilityRole(), .button)
        XCTAssertEqual(request.accessibilityLabel(), "세션 요청")
    }

    func testUnknownRequestCanBeRecoveredOrClearedAfterStatusCheck() async throws {
        let host = try fixtureHost()
        let uncertain = fixtureSession(host: host, state: "pending", authorization: nil)
        let model = ViewerSessionManager(
            initialHosts: [host],
            requestOperation: { _ in
                throw DirectoryClientError.sessionRequestOutcomeUnknown(uncertain)
            },
            statusOperation: { _, _ in
                throw DirectoryClientError.httpStatus(404)
            }
        )

        await model.requestSession()
        XCTAssertEqual(model.session?.sessionID, uncertain.sessionID)
        XCTAssertEqual(model.status, "세션 요청 결과를 확인하고 있습니다.")

        await model.refreshStatus()
        XCTAssertNil(model.session)
        XCTAssertEqual(model.status, "세션 요청을 확인할 수 없습니다. 다시 요청하세요.")
        XCTAssertNil(model.errorMessage)
    }

    private func fixtureHost() throws -> PairedHost {
        let publicKey = Curve25519.Signing.PrivateKey().publicKey.rawRepresentation
        let hostID = SHA256.hash(data: publicKey).map { String(format: "%02x", $0) }.joined()
        return try PairedHost(
            pairID: String(repeating: "a1", count: 16),
            hostID: hostID,
            hostPublicKey: publicKey,
            directoryURL: "https://relay.example/api/directory",
            displayName: "Office Mac"
        )
    }

    private func fixtureSession(host: PairedHost, state: String, authorization: String?) -> DirectoryViewerSession {
        DirectoryViewerSession(
            sessionID: String(repeating: "b2", count: 16),
            pairID: host.pairID,
            clientID: String(repeating: "c3", count: 32),
            hostID: host.hostID,
            state: state,
            expiresAt: Int64(Date().timeIntervalSince1970) + 600,
            authorization: authorization
        )
    }

    private func makeWindow<Content: View>(hostingView: NSHostingView<Content>, size: NSSize) -> NSWindow {
        let window = NSWindow(
            contentRect: NSRect(origin: .zero, size: size),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        hostingView.frame = NSRect(origin: .zero, size: size)
        hostingView.autoresizingMask = [.width, .height]
        window.contentView = hostingView
        XCTAssertTrue(hostingView.window === window)
        return window
    }

    private func prepare<Content: View>(
        window: NSWindow,
        hostingView: NSHostingView<Content>,
        expectedIdentifiers: Set<String>
    ) {
        _ = NSApp.setActivationPolicy(.regular)
        NSApp.finishLaunching()
        window.orderFrontRegardless()
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
        window.makeMain()
        let deadline = Date(timeIntervalSinceNow: 5)
        while Date() < deadline {
            hostingView.layoutSubtreeIfNeeded()
            window.displayIfNeeded()
            let identifiers = Set((accessibilityTree(from: window) + accessibilityTree(from: hostingView))
                .compactMap { $0.accessibilityIdentifier() })
            if expectedIdentifiers.isSubset(of: identifiers) { return }
            _ = RunLoop.main.run(mode: .default, before: Date(timeIntervalSinceNow: 0.05))
        }
    }

    private func accessibilityTree(from root: Any) -> [any NSAccessibilityProtocol] {
        guard let element = root as? any NSAccessibilityProtocol else { return [] }
        let children = NSAccessibility.unignoredChildren(from: element.accessibilityChildren() ?? [])
        return [element] + children.flatMap { accessibilityTree(from: $0) }
    }

    private func postKey(keyCode: UInt16, modifiers: CGEventFlags) {
        guard let source = CGEventSource(stateID: .combinedSessionState),
              let down = CGEvent(keyboardEventSource: source, virtualKey: keyCode, keyDown: true),
              let up = CGEvent(keyboardEventSource: source, virtualKey: keyCode, keyDown: false) else {
            XCTFail("Could not create keyboard events")
            return
        }
        down.flags = modifiers
        up.flags = modifiers
        down.postToPid(ProcessInfo.processInfo.processIdentifier)
        up.postToPid(ProcessInfo.processInfo.processIdentifier)
    }

    private func dispatchPostedEvents() {
        let deadline = Date(timeIntervalSinceNow: 0.5)
        while Date() < deadline,
              let event = NSApp.nextEvent(
                matching: .any, until: Date(timeIntervalSinceNow: 0.05), inMode: .default, dequeue: true
              ) {
            NSApp.sendEvent(event)
        }
    }
}
