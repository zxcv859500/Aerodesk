import AeroDeskCore
import Foundation
import SwiftUI
import XCTest
import ViewInspector
@testable import AeroDesk

extension SessionApprovalActions: Inspectable {}

@MainActor
final class SessionApprovalContractTests: XCTestCase {
    func testApprovalAndDenialExposeAccessibleNamesHintsAndIdentifiers() throws {
        let challenge = fixtureChallenge()
        let model = PairingManager(initialSessionApprovals: [challenge])
        let actions = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: false,
            keyboardShortcutNumber: 2,
            onSessionApproved: nil
        )
        let view = try actions.inspect()
        let approve = try view.find(button: "승인 ⌘⌥2")
        let deny = try view.find(button: "거절 ⌘⌃2")
        let clientLabel = String(challenge.clientID.prefix(12))

        XCTAssertEqual(try approve.accessibilityLabel().string(), "기기 \(clientLabel) 세션 요청 승인")
        XCTAssertEqual(try approve.accessibilityHint().string(), "키보드 단축키 ⌘⌥2")
        XCTAssertEqual(try approve.accessibilityIdentifier(), "approve-session-\(challenge.sessionID)")

        XCTAssertEqual(try deny.accessibilityLabel().string(), "기기 \(clientLabel) 세션 요청 거절")
        XCTAssertEqual(try deny.accessibilityHint().string(), "키보드 단축키 ⌘⌃2")
        XCTAssertEqual(try deny.accessibilityIdentifier(), "deny-session-\(challenge.sessionID)")
        XCTAssertEqual(try deny.role(), .destructive)
    }

    func testApprovalControlRemainsAccessibleAndOperableAtAccessibility5() async throws {
        let challenge = fixtureChallenge()
        let decisionRequested = expectation(description: "large-type approval reaches the injected decision handler")
        let hostStarted = expectation(description: "large-type approval forwards the grant to the host")
        let model = PairingManager(initialSessionApprovals: [challenge]) { received, approve in
            XCTAssertEqual(received.sessionID, challenge.sessionID)
            XCTAssertTrue(approve)
            decisionRequested.fulfill()
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "approved",
                expiresAt: challenge.expiresAt + 3600,
                authorization: "accessibility5-test-grant"
            )
        }
        let actions = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: false,
            keyboardShortcutNumber: 2,
            onSessionApproved: { received, authorization in
                XCTAssertEqual(received.sessionID, challenge.sessionID)
                XCTAssertEqual(authorization, "accessibility5-test-grant")
                hostStarted.fulfill()
            }
        )
        let view = try actions.dynamicTypeSize(.accessibility5).inspect()
        let approve = try view.find(button: "승인 ⌘⌥2")
        let deny = try view.find(button: "거절 ⌘⌃2")

        XCTAssertEqual(try approve.accessibilityLabel().string(), "기기 \(challenge.clientID.prefix(12)) 세션 요청 승인")
        XCTAssertEqual(try approve.accessibilityHint().string(), "키보드 단축키 ⌘⌥2")
        XCTAssertEqual(try deny.accessibilityLabel().string(), "기기 \(challenge.clientID.prefix(12)) 세션 요청 거절")
        XCTAssertEqual(try deny.accessibilityHint().string(), "키보드 단축키 ⌘⌃2")

        try approve.tap()
        await fulfillment(of: [decisionRequested, hostStarted], timeout: 2)
        XCTAssertEqual(model.sessionApprovalStatus, "세션 연결 요청을 승인했습니다.")
    }

    func testBusyHostExplainsWhyApprovalCannotRunAndKeepsControlAccessible() async throws {
        let challenge = fixtureChallenge()
        let decisionRequested = expectation(description: "busy approval never reaches the directory")
        decisionRequested.isInverted = true
        let model = PairingManager(initialSessionApprovals: [challenge]) { _, _ in
            decisionRequested.fulfill()
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "approved",
                expiresAt: challenge.expiresAt + 3600,
                authorization: "test-only-grant"
            )
        }
        let actions = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: true,
            keyboardShortcutNumber: 1,
            onSessionApproved: nil
        )
        let view = try actions.inspect()
        let approve = try view.find(button: "승인 ⌘⌥1")

        XCTAssertEqual(
            try view.find(text: "현재 다른 화면 공유를 종료한 뒤 세션을 승인할 수 있습니다.").string(),
            "현재 다른 화면 공유를 종료한 뒤 세션을 승인할 수 있습니다."
        )
        XCTAssertEqual(
            try approve.accessibilityHint().string(),
            "현재 다른 화면 공유를 종료한 뒤 사용할 수 있습니다."
        )

        try approve.tap()
        await fulfillment(of: [decisionRequested], timeout: 1)

        XCTAssertEqual(model.pendingSessionApprovals.count, 1)
    }

    func testAccessibleApprovalDispatchesSelectedChallengeAndForwardsGrant() async throws {
        let challenge = fixtureChallenge()
        let decisionRequested = expectation(description: "selected session request is approved")
        let hostStarted = expectation(description: "approval grant is handed to the host")
        let model = PairingManager(initialSessionApprovals: [challenge]) { received, approve in
            XCTAssertEqual(received.sessionID, challenge.sessionID)
            XCTAssertTrue(approve)
            decisionRequested.fulfill()
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "approved",
                expiresAt: challenge.expiresAt + 3600,
                authorization: "test-only-grant"
            )
        }
        let actions = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: false,
            keyboardShortcutNumber: 1,
            onSessionApproved: { received, authorization in
                XCTAssertEqual(received.sessionID, challenge.sessionID)
                XCTAssertEqual(authorization, "test-only-grant")
                hostStarted.fulfill()
            }
        )

        try actions.inspect().find(button: "승인 ⌘⌥1").tap()

        await fulfillment(of: [decisionRequested, hostStarted], timeout: 2)
        XCTAssertEqual(model.sessionApprovalStatus, "세션 연결 요청을 승인했습니다.")
        XCTAssertTrue(model.pendingSessionApprovals.isEmpty)
    }

    func testAccessibleDenialDispatchesSelectedChallengeWithoutStartingHost() async throws {
        let challenge = fixtureChallenge()
        let decisionRequested = expectation(description: "selected session request is denied")
        let hostStarted = expectation(description: "a denied session never starts the host")
        hostStarted.isInverted = true
        let model = PairingManager(initialSessionApprovals: [challenge]) { received, approve in
            XCTAssertEqual(received.sessionID, challenge.sessionID)
            XCTAssertFalse(approve)
            decisionRequested.fulfill()
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "denied",
                expiresAt: nil,
                authorization: nil
            )
        }
        let actions = SessionApprovalActions(
            model: model,
            challenge: challenge,
            relayAddress: "https://relay.example",
            isHostBusy: false,
            keyboardShortcutNumber: 1,
            onSessionApproved: { _, _ in hostStarted.fulfill() }
        )

        try actions.inspect().find(button: "거절 ⌘⌃1").tap()

        await fulfillment(of: [decisionRequested], timeout: 2)
        let denialCompleted = await waitForApprovalStatus(model, "세션 연결 요청을 거절했습니다.")
        XCTAssertTrue(denialCompleted)
        XCTAssertTrue(model.pendingSessionApprovals.isEmpty)
        await fulfillment(of: [hostStarted], timeout: 0.1)
    }
}

@MainActor
private func waitForApprovalStatus(_ model: PairingManager, _ expected: String) async -> Bool {
    for _ in 0..<200 {
        if model.sessionApprovalStatus == expected { return true }
        try? await Task.sleep(nanoseconds: 10_000_000)
    }
    return model.sessionApprovalStatus == expected
}

private func fixtureChallenge() -> DirectorySessionApprovalChallenge {
    DirectorySessionApprovalChallenge(
        sessionID: String(repeating: "11", count: 16),
        clientID: String(repeating: "22", count: 32),
        hostID: String(repeating: "33", count: 32),
        pairID: String(repeating: "44", count: 16),
        clientNonce: String(repeating: "55", count: 32),
        serverNonce: String(repeating: "66", count: 32),
        hostNonce: String(repeating: "77", count: 32),
        state: "pending",
        expiresAt: Int64(Date().timeIntervalSince1970) + 600,
        signature: "test-signature"
    )
}
