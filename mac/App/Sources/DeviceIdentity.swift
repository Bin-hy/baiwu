import CryptoKit
import Foundation

enum DeviceIdentityError: LocalizedError {
    case keyUnavailable
    case signingFailed

    var errorDescription: String? {
        switch self {
        case .keyUnavailable: return "无法创建或读取设备密钥"
        case .signingFailed: return "设备请求签名失败"
        }
    }
}

final class DeviceIdentity {
    let publicKeyBase64: String
    let deviceID: String

    private let privateKey: P256.Signing.PrivateKey
    private static let keyAccount = "device-private-key"

    private init(privateKey: P256.Signing.PrivateKey) {
        self.privateKey = privateKey
        self.publicKeyBase64 = privateKey.publicKey.x963Representation.base64EncodedString()
        let digest = SHA256.hash(data: privateKey.publicKey.x963Representation)
        self.deviceID = "mac-" + digest.prefix(16).map { String(format: "%02x", $0) }.joined()
    }

    static func loadOrCreate() throws -> DeviceIdentity {
        if let data = Keychain.load(account: keyAccount),
           let key = try? P256.Signing.PrivateKey(rawRepresentation: data) {
            return DeviceIdentity(privateKey: key)
        }
        let key = P256.Signing.PrivateKey()
        do {
            try Keychain.save(key.rawRepresentation, account: keyAccount)
        } catch {
            throw DeviceIdentityError.keyUnavailable
        }
        return DeviceIdentity(privateKey: key)
    }

    func sign(message: String) throws -> String {
        let digest = SHA256.hash(data: Data(message.utf8))
        guard let signature = try? privateKey.signature(for: digest) else {
            throw DeviceIdentityError.signingFailed
        }
        return signature.derRepresentation.base64EncodedString()
    }
}
