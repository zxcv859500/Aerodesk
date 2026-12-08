import CryptoKit
import Foundation
import Security

/// A client Ed25519 identity whose private key remains in the user's Keychain.
public struct ClientDeviceIdentity {
    private let signingKey: Curve25519.Signing.PrivateKey

    public let publicKey: Data
    /// SHA-256(publicKey) encoded as lowercase hexadecimal, matching the directory API.
    public let deviceID: String

    fileprivate var privateKeyData: Data { signingKey.rawRepresentation }

    fileprivate init(privateKeyData: Data) throws {
        let signingKey = try Curve25519.Signing.PrivateKey(rawRepresentation: privateKeyData)
        let publicKey = signingKey.publicKey.rawRepresentation
        self.signingKey = signingKey
        self.publicKey = publicKey
        self.deviceID = SHA256.hash(data: publicKey)
            .map { String(format: "%02x", $0) }
            .joined()
    }

    /// Signs the directory API's canonical message bytes with this device identity.
    public func sign(_ message: Data) throws -> Data {
        try signingKey.signature(for: message)
    }
}

public enum ClientDeviceIdentityStoreError: LocalizedError {
    case keychain(operation: String, status: OSStatus)
    case invalidKeychainResult

    public var errorDescription: String? {
        switch self {
        case let .keychain(operation, status):
            let details = SecCopyErrorMessageString(status, nil) as String? ?? "unknown Keychain error"
            return "Could not \(operation) the AeroDesk client identity in Keychain: \(details) (\(status))."
        case .invalidKeychainResult:
            return "Keychain returned an invalid AeroDesk client identity."
        }
    }
}

/// Stores one non-synchronizable client signing key in the current macOS user's Keychain.
public struct KeychainClientDeviceIdentityStore {
    private let service: String
    private let account: String

    public init(
        service: String = "io.aerodesk.client-device-identity",
        account: String = "ed25519.v1"
    ) {
        self.service = service
        self.account = account
    }

    /// Returns the existing identity or creates and stores one if this client has none.
    public func loadOrCreateIdentity() throws -> ClientDeviceIdentity {
        if let identity = try loadIdentity() {
            return identity
        }

        let generated = try ClientDeviceIdentity(
            privateKeyData: Curve25519.Signing.PrivateKey().rawRepresentation
        )
        var attributes = baseQuery
        attributes[kSecValueData as String] = generated.privateKeyData
        attributes[kSecAttrLabel as String] = "AeroDesk client Ed25519 identity"

        let status = SecItemAdd(attributes as CFDictionary, nil)
        if status == errSecSuccess {
            return generated
        }
        if status == errSecDuplicateItem, let identity = try loadIdentity() {
            // Another launch created the same identity after our initial read.
            return identity
        }
        throw ClientDeviceIdentityStoreError.keychain(operation: "save", status: status)
    }

    /// Returns nil when this client has not created an identity yet.
    public func loadIdentity() throws -> ClientDeviceIdentity? {
        var query = baseQuery
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        query[kSecUseAuthenticationUI as String] = kSecUseAuthenticationUIFail

        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound {
            return nil
        }
        guard status == errSecSuccess else {
            throw ClientDeviceIdentityStoreError.keychain(operation: "read", status: status)
        }
        guard let privateKeyData = result as? Data else {
            throw ClientDeviceIdentityStoreError.invalidKeychainResult
        }
        return try ClientDeviceIdentity(privateKeyData: privateKeyData)
    }

    /// Removes this client's signing identity. Deleting a missing identity is safe.
    public func deleteIdentity() throws {
        let status = SecItemDelete(baseQuery as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw ClientDeviceIdentityStoreError.keychain(operation: "delete", status: status)
        }
    }

    private var baseQuery: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecAttrSynchronizable as String: false
        ]
    }
}
