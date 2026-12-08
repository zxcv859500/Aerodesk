import CryptoKit
import Foundation
import XCTest
@testable import AeroDeskCore

final class PairedDeviceStoreTests: XCTestCase {
    func testUpsertReloadAndRemovePublicDeviceMetadata() throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let fileURL = directory.appendingPathComponent("paired-devices.json")
        let store = try PairedDeviceStore(fileURL: fileURL)
        XCTAssertTrue(try store.load().isEmpty)

        let key = Curve25519.Signing.PrivateKey().publicKey.rawRepresentation
        let hostID = SHA256.hash(data: key).map { String(format: "%02x", $0) }.joined()
        let record = try PairedHost(
            pairID: String(repeating: "a1", count: 16),
            hostID: hostID,
            hostPublicKey: key,
            directoryURL: "https://relay.example/api/directory",
            displayName: "Office Mac",
            addedAt: Date(timeIntervalSince1970: 1_800_000_000)
        )
        try store.upsert(record)
        var renamed = record
        renamed.displayName = "Updated Mac"
        try store.upsert(renamed)

        let loaded = try store.load()
        XCTAssertEqual(loaded, [renamed])
        let attributes = try FileManager.default.attributesOfItem(atPath: fileURL.path)
        XCTAssertEqual((attributes[.posixPermissions] as? NSNumber)?.intValue, 0o600)

        try store.remove(pairID: record.pairID)
        try store.remove(pairID: record.pairID)
        XCTAssertTrue(try store.load().isEmpty)
    }

    func testRejectsInvalidIdentityEndpointAndDisplayName() throws {
        let key = Curve25519.Signing.PrivateKey().publicKey.rawRepresentation
        let hostID = SHA256.hash(data: key).map { String(format: "%02x", $0) }.joined()
        XCTAssertThrowsError(try PairedHost(
            pairID: String(repeating: "b2", count: 16),
            hostID: String(repeating: "0", count: 64),
            hostPublicKey: key,
            directoryURL: "https://relay.example/api/directory",
            displayName: "Mac"
        ))
        XCTAssertThrowsError(try PairedHost(
            pairID: String(repeating: "b3", count: 16),
            hostID: hostID,
            hostPublicKey: key,
            directoryURL: "http://directory.example/api/directory",
            displayName: "Mac"
        ))
        XCTAssertThrowsError(try PairedHost(
            pairID: String(repeating: "b4", count: 16),
            hostID: hostID,
            hostPublicKey: key,
            directoryURL: "https://relay.example/api/directory",
            displayName: " padded "
        ))
        XCTAssertThrowsError(try PairedHost(
            pairID: String(repeating: "b5", count: 16),
            hostID: hostID,
            hostPublicKey: key,
            directoryURL: "https://relay.example/api/directory",
            displayName: String(repeating: "한", count: 43)
        ))
    }

    func testRejectsOversizedStoreFile() throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let fileURL = directory.appendingPathComponent("paired-devices.json")
        try Data(repeating: 0, count: (1 << 20) + 1).write(to: fileURL)

        let store = try PairedDeviceStore(fileURL: fileURL)
        XCTAssertThrowsError(try store.load())
    }
}
