import CryptoKit
import Foundation

private let maximumPairedDeviceFileBytes = 1 << 20

public struct PairedHost: Codable, Equatable, Identifiable {
    public var id: String { pairID }

    public let pairID: String
    public let hostID: String
    public let hostPublicKey: Data
    public let directoryURL: String
    public var displayName: String
    public let addedAt: Date

    public init(
        pairID: String,
        hostID: String,
        hostPublicKey: Data,
        directoryURL: String,
        displayName: String,
        addedAt: Date = Date()
    ) throws {
        guard Self.validHex(pairID, byteCount: 16),
              Self.validHex(hostID, byteCount: 32),
              hostPublicKey.count == 32,
              Self.identityID(hostPublicKey) == hostID,
              Self.validDirectoryURL(directoryURL),
              !displayName.isEmpty,
              displayName.utf8.count <= 128,
              displayName.trimmingCharacters(in: .whitespacesAndNewlines) == displayName else {
            throw PairedDeviceStoreError.invalidRecord
        }
        self.pairID = pairID
        self.hostID = hostID
        self.hostPublicKey = hostPublicKey
        self.directoryURL = directoryURL
        self.displayName = displayName
        self.addedAt = addedAt
    }

    private static func identityID(_ publicKey: Data) -> String {
        SHA256.hash(data: publicKey).map { String(format: "%02x", $0) }.joined()
    }

    private static func validHex(_ value: String, byteCount: Int) -> Bool {
        value.utf8.count == byteCount * 2 && value == value.lowercased() && value.allSatisfy { $0.isHexDigit }
    }

    private static func validDirectoryURL(_ raw: String) -> Bool {
        guard let components = URLComponents(string: raw),
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              let host = components.host?.lowercased() else { return false }
        if components.scheme == "https" { return true }
        return components.scheme == "http" && ["localhost", "127.0.0.1", "::1"].contains(host)
    }
}

public enum PairedDeviceStoreError: LocalizedError {
    case invalidPath
    case invalidRecord
    case invalidFile

    public var errorDescription: String? {
        switch self {
        case .invalidPath: return "The paired device list path is invalid."
        case .invalidRecord: return "The paired device record is invalid."
        case .invalidFile: return "The paired device list cannot be read."
        }
    }
}

/// Stores public host metadata in the current user's Application Support
/// directory. Device private keys remain in Keychain.
public struct PairedDeviceStore {
    private let fileURL: URL

    public init(fileURL: URL? = nil) throws {
        if let fileURL {
            self.fileURL = fileURL
            return
        }
        guard let support = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            throw PairedDeviceStoreError.invalidPath
        }
        self.fileURL = support.appendingPathComponent("AeroDesk", isDirectory: true)
            .appendingPathComponent("paired-devices-v1.json", isDirectory: false)
    }

    public func load() throws -> [PairedHost] {
        guard FileManager.default.fileExists(atPath: fileURL.path) else { return [] }
        do {
            let attributes = try FileManager.default.attributesOfItem(atPath: fileURL.path)
            guard let fileSize = attributes[.size] as? NSNumber,
                  fileSize.intValue <= maximumPairedDeviceFileBytes else {
                throw PairedDeviceStoreError.invalidFile
            }
            let data = try Data(contentsOf: fileURL, options: [.mappedIfSafe])
            guard data.count <= maximumPairedDeviceFileBytes else { throw PairedDeviceStoreError.invalidFile }
            let envelope = try JSONDecoder().decode(Envelope.self, from: data)
            guard envelope.version == 1 else { throw PairedDeviceStoreError.invalidFile }
            var seen = Set<String>()
            for device in envelope.devices {
                _ = try PairedHost(
                    pairID: device.pairID,
                    hostID: device.hostID,
                    hostPublicKey: device.hostPublicKey,
                    directoryURL: device.directoryURL,
                    displayName: device.displayName,
                    addedAt: device.addedAt
                )
                guard seen.insert(device.pairID).inserted else { throw PairedDeviceStoreError.invalidFile }
            }
            return envelope.devices
        } catch let error as PairedDeviceStoreError {
            throw error
        } catch {
            throw PairedDeviceStoreError.invalidFile
        }
    }

    public func upsert(_ device: PairedHost) throws {
        var devices = try load()
        if let index = devices.firstIndex(where: { $0.pairID == device.pairID }) {
            devices[index] = device
        } else {
            devices.append(device)
        }
        try save(devices)
    }

    public func remove(pairID: String) throws {
        guard pairID.utf8.count == 32, pairID == pairID.lowercased(), pairID.allSatisfy({ $0.isHexDigit }) else {
            throw PairedDeviceStoreError.invalidRecord
        }
        try save(load().filter { $0.pairID != pairID })
    }

    private func save(_ devices: [PairedHost]) throws {
        let parent = fileURL.deletingLastPathComponent()
        do {
            try FileManager.default.createDirectory(
                at: parent,
                withIntermediateDirectories: true,
                attributes: [.posixPermissions: 0o700]
            )
            let data = try JSONEncoder().encode(Envelope(version: 1, devices: devices))
            guard data.count <= maximumPairedDeviceFileBytes else { throw PairedDeviceStoreError.invalidFile }
            try data.write(to: fileURL, options: .atomic)
            try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: fileURL.path)
        } catch let error as PairedDeviceStoreError {
            throw error
        } catch {
            throw error
        }
    }

    private struct Envelope: Codable {
        let version: Int
        let devices: [PairedHost]
    }
}
