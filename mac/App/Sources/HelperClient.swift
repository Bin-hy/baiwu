import Darwin
import Foundation

struct HelperResponse: Decodable {
    let ok: Bool
    let running: Bool
    let ready: Bool
    let pid: Int?
    let protocolVersion: Int?
    let version: String?
    let code: String?
    let error: String?

    enum CodingKeys: String, CodingKey {
        case ok, running, ready, pid, error, version, code
        case protocolVersion = "protocol"
    }
}

enum HelperError: LocalizedError {
    case socket(String)
    case io(String)
    case decode(String)
    case incompatible

    var errorDescription: String? {
        switch self {
        case .socket(let message): return message
        case .io(let message): return message
        case .decode(let message): return message
        case .incompatible: return "Helper 与 App 协议版本不兼容，请重新安装 Helper"
        }
    }
}

enum HelperClient {
    static let socketPath = "/var/run/binerp-helper.sock"
    static let protocolVersion = 2

    static var isInstalled: Bool {
        FileManager.default.fileExists(atPath: socketPath)
    }

    static func status() async throws -> HelperResponse {
        try await call(command: "status")
    }

    static func stop() async throws -> HelperResponse {
        try await call(command: "stop")
    }

    static func connect(
        profile: String,
        signature: String,
        backendOrigin: String,
        profilePublicKey: String
    ) async throws -> HelperResponse {
        try await call(
            command: "connect",
            backendOrigin: backendOrigin,
            profilePublicKey: profilePublicKey,
            profile: profile,
            signature: signature
        )
    }

    static func resetTrust(backendOrigin: String) async throws -> HelperResponse {
        try await call(command: "reset-trust", backendOrigin: backendOrigin)
    }

    static func call(
        command: String,
        backendOrigin: String? = nil,
        profilePublicKey: String? = nil,
        profile: String? = nil,
        signature: String? = nil
    ) async throws -> HelperResponse {
        try await Task.detached(priority: .utility) {
            try callSync(
                command: command,
                backendOrigin: backendOrigin,
                profilePublicKey: profilePublicKey,
                profile: profile,
                signature: signature
            )
        }.value
    }

    private static func callSync(
        command: String,
        backendOrigin: String?,
        profilePublicKey: String?,
        profile: String?,
        signature: String?
    ) throws -> HelperResponse {
        let fd = socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else {
            throw HelperError.socket("无法创建本地 socket")
        }
        defer { close(fd) }

        var timeout = timeval(tv_sec: 40, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))

        var address = sockaddr_un()
        address.sun_family = sa_family_t(AF_UNIX)
        let capacity = MemoryLayout.size(ofValue: address.sun_path)
        guard socketPath.utf8.count < capacity else {
            throw HelperError.socket("Helper socket 路径过长")
        }
        withUnsafeMutablePointer(to: &address.sun_path) { pointer in
            pointer.withMemoryRebound(to: CChar.self, capacity: capacity) { destination in
                _ = strlcpy(destination, socketPath, capacity)
            }
        }
        let connected = withUnsafePointer(to: &address) { pointer in
            pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) { raw in
                Darwin.connect(fd, raw, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        guard connected == 0 else {
            throw HelperError.socket("未安装 BinERP Helper，请先运行安装脚本")
        }

        let request = HelperRequest(
            protocolVersion: protocolVersion,
            cmd: command,
            backendOrigin: backendOrigin,
            profilePublicKey: profilePublicKey,
            profile: profile,
            signature: signature
        )
        var payload = try JSONEncoder().encode(request)
        payload.append(10)

        var written = 0
        let total = payload.count
        let writeResult = payload.withUnsafeBytes { raw -> Int in
            guard let base = raw.baseAddress else { return -1 }
            while written < total {
                let count = write(fd, base.advanced(by: written), total - written)
                if count <= 0 { return count }
                written += count
            }
            return written
        }
        guard writeResult == total else {
            throw HelperError.io("写入 Helper 失败")
        }

        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while true {
            let count = buffer.withUnsafeMutableBytes { raw in
                read(fd, raw.baseAddress, raw.count)
            }
            if count <= 0 { break }
            data.append(buffer, count: count)
            if data.contains(UInt8(10)) { break }
        }
        guard !data.isEmpty else {
            throw HelperError.io("Helper 没有返回数据")
        }
        let response: HelperResponse
        do {
            response = try JSONDecoder().decode(HelperResponse.self, from: data)
        } catch {
            throw HelperError.decode("无法解析 Helper 响应")
        }
        if let version = response.protocolVersion, version != protocolVersion {
            throw HelperError.incompatible
        }
        return response
    }
}

private struct HelperRequest: Encodable {
    let protocolVersion: Int
    let cmd: String
    let backendOrigin: String?
    let profilePublicKey: String?
    let profile: String?
    let signature: String?

    enum CodingKeys: String, CodingKey {
        case cmd, profile, signature
        case protocolVersion = "protocol"
        case backendOrigin = "backend_origin"
        case profilePublicKey = "profile_public_key"
    }
}
