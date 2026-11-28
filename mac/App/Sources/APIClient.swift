import CryptoKit
import Foundation
import Security

struct AuthStart {
    let authorizeURL: URL
    let state: String
}

struct AuthSession {
    let token: String
    let username: String
    let email: String
}

struct ProfileEnvelope: Decodable {
    let cmd: String
    let profile: String
    let signature: String
}

struct ProfileSummary: Decodable {
    let version: Int
    let deviceID: String
    let networkName: String
    let peerURLs: [String]
    let ipv4: String
    let mtu: Int
    let readyAddr: String
    let expiresAt: Int64

    enum CodingKeys: String, CodingKey {
        case version, ipv4, mtu
        case deviceID = "device_id"
        case networkName = "network_name"
        case peerURLs = "peer_urls"
        case readyAddr = "ready_addr"
        case expiresAt = "expires_at"
    }
}

struct DeviceStatusPayload: Decodable {
    let deviceID: String
    let userID: String
    let status: String
    let networkID: String?
    let ipv4: String?
    let credentialID: String?
    let credentialExpiresAt: Int64?
    let lastSeenAt: Int64?

    enum CodingKeys: String, CodingKey {
        case status, ipv4
        case deviceID = "device_id"
        case userID = "user_id"
        case networkID = "network_id"
        case credentialID = "credential_id"
        case credentialExpiresAt = "credential_expires_at"
        case lastSeenAt = "last_seen_at"
    }
}

struct APIError: LocalizedError {
    let code: String
    let message: String
    let status: Int

    var errorDescription: String? {
        switch code {
        case "unauthorized": return "登录已过期，请重新登录"
        case "invalid_credentials": return "登录失败"
        case "device_disabled": return "设备已被管理员禁用"
        case "device_revoked": return "设备已被管理员撤销"
        case "user_disabled": return "账号已被禁用"
        case "network_required": return "设备尚未分配网络"
        case "network_unavailable": return "所属网络已被禁用"
        case "device_forbidden": return "设备不属于当前账号"
        case "signature_invalid", "replay_detected": return "设备签名校验失败，请重试"
        case "credential_issue_failed": return "服务端签发凭据失败"
        case "not_ready": return "服务端凭据或签名服务未就绪"
        case "network_error": return "无法连接控制面，请检查网络和服务地址"
        default: return message.isEmpty ? "请求失败（HTTP \(status)）" : message
        }
    }
}

final class APIClient {
    let baseURL: String

    private static let timestampFormatter: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        formatter.timeZone = TimeZone(secondsFromGMT: 0)
        return formatter
    }()

    init(baseURL: String) {
        self.baseURL = baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    }

    func startAuth() async throws -> AuthStart {
        struct Payload: Decodable {
            let authorizeURL: String
            let state: String

            enum CodingKeys: String, CodingKey {
                case state
                case authorizeURL = "authorize_url"
            }
        }
        let payload: Payload = try await send(try makeRequest(path: "/api/auth/start", method: "GET"))
        guard let url = URL(string: payload.authorizeURL) else {
            throw APIError(code: "invalid_response", message: "服务端返回的授权地址无效", status: 0)
        }
        return AuthStart(authorizeURL: url, state: payload.state)
    }

    func exchange(code: String, state: String) async throws -> AuthSession {
        struct Request: Encodable { let code: String; let state: String }
        struct User: Decodable { let username: String; let email: String }
        struct Payload: Decodable { let token: String; let user: User }
        var request = try makeRequest(path: "/api/auth/callback", method: "POST")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(Request(code: code, state: state))
        let payload: Payload = try await send(request)
        return AuthSession(token: payload.token, username: payload.user.username, email: payload.user.email)
    }

    func register(token: String, identity: DeviceIdentity, deviceName: String) async throws {
        struct Request: Encodable {
            let deviceID: String
            let publicKey: String
            let platform: String
            let name: String
        }
        var request = try makeRequest(path: "/api/devices/register", method: "POST")
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        request.httpBody = try encoder.encode(Request(
            deviceID: identity.deviceID,
            publicKey: identity.publicKeyBase64,
            platform: "macos",
            name: deviceName
        ))
        let (data, response) = try await perform(request)
        guard (200..<300).contains(response.statusCode) else {
            throw decodeError(data: data, response: response)
        }
    }


    func fetchProfilePublicKey() async throws -> String {
        struct Payload: Decodable {
            let publicKey: String

            enum CodingKeys: String, CodingKey {
                case publicKey = "public_key"
            }
        }
        let payload: Payload = try await send(try makeRequest(path: "/api/profile/public-key", method: "GET"))
        guard !payload.publicKey.isEmpty else {
            throw APIError(code: "profile_key_unavailable", message: "服务端未配置 profile 公钥", status: 0)
        }
        return payload.publicKey
    }

    func fetchProfile(token: String, identity: DeviceIdentity) async throws -> ProfileEnvelope {
        let request = try signedRequest(path: "/api/profile", token: token, identity: identity)
        return try await send(request)
    }

    func fetchStatus(token: String, identity: DeviceIdentity) async throws -> DeviceStatusPayload {
        let request = try signedRequest(path: "/api/device/status", token: token, identity: identity)
        return try await send(request)
    }

    func logout(token: String) async {
        var request = try? makeRequest(path: "/api/logout", method: "POST")
        request?.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        guard let request else { return }
        _ = try? await URLSession.shared.data(for: request)
    }

    func decodeProfile(_ envelope: ProfileEnvelope) -> ProfileSummary? {
        guard let raw = Data(base64Encoded: envelope.profile) else { return nil }
        return try? JSONDecoder().decode(ProfileSummary.self, from: raw)
    }

    private func signedRequest(path: String, token: String, identity: DeviceIdentity) throws -> URLRequest {
        var request = try makeRequest(path: path, method: "GET")
        let timestamp = Self.timestampFormatter.string(from: Date())
        let nonce = try randomNonce()
        let bodyHash = SHA256.hash(data: Data())
        let bodyHashText = Data(bodyHash).base64EncodedString()
        let message = "GET\n\(path)\n\(bodyHashText)\n\(timestamp)\n\(nonce)"
        let signature = try identity.sign(message: message)
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue(identity.deviceID, forHTTPHeaderField: "X-Device-ID")
        request.setValue(timestamp, forHTTPHeaderField: "X-Device-Timestamp")
        request.setValue(nonce, forHTTPHeaderField: "X-Device-Nonce")
        request.setValue(signature, forHTTPHeaderField: "X-Device-Signature")
        return request
    }

    private func makeRequest(path: String, method: String) throws -> URLRequest {
        guard let url = URL(string: baseURL + path) else {
            throw APIError(code: "invalid_url", message: "服务地址无效", status: 0)
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.timeoutInterval = 30
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        return request
    }

    private func randomNonce() throws -> String {
        var bytes = [UInt8](repeating: 0, count: 18)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        guard status == errSecSuccess else {
            throw APIError(code: "nonce_failed", message: "无法生成请求随机数", status: 0)
        }
        return Data(bytes).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    private func perform(_ request: URLRequest) async throws -> (Data, HTTPURLResponse) {
        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse else {
                throw APIError(code: "invalid_response", message: "服务端响应无效", status: 0)
            }
            return (data, http)
        } catch let error as APIError {
            throw error
        } catch {
            throw APIError(code: "network_error", message: error.localizedDescription, status: 0)
        }
    }

    private func send<T: Decodable>(_ request: URLRequest) async throws -> T {
        let (data, response) = try await perform(request)
        guard (200..<300).contains(response.statusCode) else {
            throw decodeError(data: data, response: response)
        }
        do {
            return try JSONDecoder().decode(T.self, from: data)
        } catch {
            throw APIError(code: "decode_failed", message: "无法解析服务端响应", status: response.statusCode)
        }
    }

    private func decodeError(data: Data?, response: HTTPURLResponse) -> APIError {
        struct Envelope: Decodable {
            struct Detail: Decodable {
                let code: String
                let message: String
            }
            let error: Detail
        }
        if let data,
           let envelope = try? JSONDecoder().decode(Envelope.self, from: data) {
            return APIError(code: envelope.error.code, message: envelope.error.message, status: response.statusCode)
        }
        return APIError(code: "http_error", message: "HTTP \(response.statusCode)", status: response.statusCode)
    }
}
