import CryptoKit
import Foundation
import XCTest
@testable import AeroDeskCore

final class ClientDeviceIdentityTests: XCTestCase {
    private var store: KeychainClientDeviceIdentityStore!
    private var service: String!

    override func setUp() {
        super.setUp()
        service = "io.aerodesk.tests.client-device-identity.\(UUID().uuidString)"
        store = KeychainClientDeviceIdentityStore(service: service)
    }

    override func tearDown() {
        do {
            try store.deleteIdentity()
        } catch {
            XCTFail("Could not clean up the test Keychain identity: \(error)")
        }
        store = nil
        service = nil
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

    func testIdentitySurvivesSeparateProcessRestart() throws {
        let temporaryDirectory = FileManager.default.temporaryDirectory
            .appendingPathComponent("aerodesk-keychain-process-test-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: temporaryDirectory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: temporaryDirectory) }

        let helperSource = temporaryDirectory.appendingPathComponent("main.swift")
        let helperExecutable = temporaryDirectory.appendingPathComponent("IdentityProbe")
        try Self.keychainIdentityProbe.write(to: helperSource, atomically: true, encoding: .utf8)

        let coreSource = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("Sources/AeroDeskCore/ClientDeviceIdentity.swift")
        let compiler = Process()
        compiler.executableURL = URL(fileURLWithPath: "/usr/bin/swiftc")
        compiler.arguments = [
            "-framework", "Security",
            "-o", helperExecutable.path,
            coreSource.path,
            helperSource.path
        ]
        let compilation = try run(compiler)
        XCTAssertEqual(compilation.status, 0, "Could not build Keychain probe: \(compilation.error)")
        guard compilation.status == 0 else { return }

        defer {
            do {
                let deletion = try runKeychainProbe(executable: helperExecutable, action: "delete")
                XCTAssertEqual(deletion.status, 0, "Could not delete the test Keychain identity: \(deletion.error)")

                let afterDeletion = try runKeychainProbe(executable: helperExecutable, action: "load")
                XCTAssertEqual(afterDeletion.status, 1, "The deleted Keychain identity remained readable.")
                XCTAssertEqual(
                    afterDeletion.error.trimmingCharacters(in: .whitespacesAndNewlines),
                    "identity was not present after process restart",
                    "The post-delete lookup failed for a reason other than a missing item."
                )
            } catch {
                XCTFail("Could not verify test Keychain cleanup: \(error)")
            }
        }

        let first = try runKeychainProbe(executable: helperExecutable, action: "load-or-create")
        XCTAssertEqual(first.status, 0, "First process failed: \(first.error)")
        let second = try runKeychainProbe(executable: helperExecutable, action: "load")
        XCTAssertEqual(second.status, 0, "Restarted process failed: \(second.error)")
        let identityParts = first.output.split(separator: ":")
        XCTAssertEqual(identityParts.count, 2)
        XCTAssertEqual(identityParts.first?.count, 64)
        XCTAssertEqual(identityParts.last?.count, 64)
        XCTAssertEqual(
            second.output,
            first.output,
            "A fresh process must read the same persistent Keychain identity."
        )
    }

    private func runKeychainProbe(
        executable: URL,
        action: String
    ) throws -> (status: Int32, output: String, error: String) {
        let process = Process()
        process.executableURL = executable
        var environment = ProcessInfo.processInfo.environment
        environment["AERODESK_TEST_IDENTITY_SERVICE"] = service
        environment["AERODESK_TEST_IDENTITY_ACCOUNT"] = "ed25519.v1"
        environment["AERODESK_TEST_IDENTITY_ACTION"] = action
        process.environment = environment
        return try run(process)
    }

    private func run(_ process: Process) throws -> (status: Int32, output: String, error: String) {
        let output = Pipe()
        let errors = Pipe()

        process.standardOutput = output
        process.standardError = errors
        try process.run()

        let outputText = String(decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let errorText = String(decoding: errors.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        process.waitUntilExit()
        return (process.terminationStatus, outputText, errorText)
    }

    private static let keychainIdentityProbe = #"""
import Darwin
import Foundation

func fail(_ message: String, status: Int32) -> Never {
    fputs("\(message)\n", stderr)
    exit(status)
}

guard
    let service = ProcessInfo.processInfo.environment["AERODESK_TEST_IDENTITY_SERVICE"],
    let account = ProcessInfo.processInfo.environment["AERODESK_TEST_IDENTITY_ACCOUNT"],
    let action = ProcessInfo.processInfo.environment["AERODESK_TEST_IDENTITY_ACTION"]
else {
    fail("missing Keychain probe configuration", status: 2)
}

do {
    let store = KeychainClientDeviceIdentityStore(service: service, account: account)
    let identity: ClientDeviceIdentity
    switch action {
    case "load-or-create":
        identity = try store.loadOrCreateIdentity()
    case "load":
        guard let existing = try store.loadIdentity() else {
            fail("identity was not present after process restart", status: 1)
        }
        identity = existing
    case "delete":
        try store.deleteIdentity()
        exit(0)
    default:
        fail("unknown Keychain probe action", status: 3)
    }
    let publicKey = identity.publicKey.map { String(format: "%02x", $0) }.joined()
    print("\(publicKey):\(identity.deviceID)")
} catch {
    fail("Keychain identity probe failed: \(error.localizedDescription)", status: 4)
}
"""#
}
