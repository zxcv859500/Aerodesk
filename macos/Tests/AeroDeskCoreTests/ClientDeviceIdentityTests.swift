import CryptoKit
import Foundation
import XCTest
@testable import AeroDeskCore

final class ClientDeviceIdentityTests: XCTestCase {
    private var store: KeychainClientDeviceIdentityStore!

    override func setUp() {
        super.setUp()
        store = KeychainClientDeviceIdentityStore(
            service: "io.aerodesk.tests.client-device-identity.\(UUID().uuidString)"
        )
    }

    override func tearDown() {
        try? store.deleteIdentity()
        store = nil
        super.tearDown()
    }

    func testLoadOrCreatePersistsStableEd25519Identity() throws {
        let identity = try store.loadOrCreateIdentity()
        let reloaded = try XCTUnwrap(store.loadIdentity())
        let loadedOrCreatedAgain = try store.loadOrCreateIdentity()

        XCTAssertEqual(identity.publicKey.count, 32)
        XCTAssertEqual(identity.deviceID.count, 64)
        XCTAssertEqual(reloaded.publicKey, identity.publicKey)
        XCTAssertEqual(reloaded.deviceID, identity.deviceID)
        XCTAssertEqual(loadedOrCreatedAgain.publicKey, identity.publicKey)
        XCTAssertEqual(loadedOrCreatedAgain.deviceID, identity.deviceID)

        let message = Data("aerodesk-directory-v1\npairing-status\nrequest".utf8)
        let signature = try reloaded.sign(message)
        let publicKey = try Curve25519.Signing.PublicKey(rawRepresentation: identity.publicKey)
        XCTAssertTrue(publicKey.isValidSignature(signature, for: message))
        XCTAssertFalse(publicKey.isValidSignature(signature, for: Data("different".utf8)))

        let digest = SHA256.hash(data: identity.publicKey)
            .map { String(format: "%02x", $0) }
            .joined()
        XCTAssertEqual(identity.deviceID, digest)
    }

    func testDeleteRemovesKeyAndNextCreationUsesANewIdentity() throws {
        let first = try store.loadOrCreateIdentity()
        try store.deleteIdentity()

        XCTAssertNil(try store.loadIdentity())
        try store.deleteIdentity() // Idempotent cleanup is useful for recovery and logout.

        let second = try store.loadOrCreateIdentity()
        XCTAssertNotEqual(second.deviceID, first.deviceID)
        XCTAssertNotEqual(second.publicKey, first.publicKey)
    }

    func testMissingIdentityDoesNotCreateUntilRequested() throws {
        XCTAssertNil(try store.loadIdentity())
    }
}
