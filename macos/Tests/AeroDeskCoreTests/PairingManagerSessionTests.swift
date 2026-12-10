import AeroDeskCore
import Foundation
import XCTest
@testable import AeroDesk

@MainActor
final class PairingManagerSessionTests: XCTestCase {
    func testExplicitEmptyScreenListDoesNotRestoreLegacyPlaceholder() {
        let model = ViewerSessionManager(initialHosts: [])
        XCTAssertEqual(model.visibleScreens.map(\.index), [0])

        model.receiveScreens(["screens": []])

        XCTAssertTrue(model.didReceiveScreenMetadata)
        XCTAssertTrue(model.visibleScreens.isEmpty)
        model.receiveFrame(screen: 0, frame: Data([1]), duration: 16_667)
        XCTAssertTrue(model.visibleScreens.isEmpty)
        XCTAssertTrue(model.screenFrames.isEmpty)
    }

    func testLostApprovalResponseCanBeRetriedWithTheSameDecision() async {
        let challenge = DirectorySessionApprovalChallenge(
            sessionID: String(repeating: "11", count: 16),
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
        var attempts = 0
        let model = PairingManager(initialSessionApprovals: [challenge]) { _, approve in
            XCTAssertTrue(approve)
            attempts += 1
            if attempts == 1 { throw URLError(.networkConnectionLost) }
            return DirectorySessionDecision(
                sessionID: challenge.sessionID,
                state: "approved",
                expiresAt: challenge.expiresAt + 3600,
                authorization: "recovered-host-grant"
            )
        }

        let first = await model.decideSession(sessionID: challenge.sessionID, relayAddress: "", approve: true)
        XCTAssertNil(first)
        XCTAssertEqual(model.sessionDecisionToRetry(sessionID: challenge.sessionID), true)

        let retry = await model.decideSession(sessionID: challenge.sessionID, relayAddress: "", approve: true)
        XCTAssertEqual(retry?.authorization, "recovered-host-grant")
        XCTAssertNil(model.sessionDecisionToRetry(sessionID: challenge.sessionID))
        XCTAssertEqual(model.takeHostSessionAuthorization(sessionID: challenge.sessionID), "recovered-host-grant")
        XCTAssertEqual(attempts, 2)
    }
}
