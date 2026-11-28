import AppKit
import Combine
import Foundation

enum ConnectionState {
    case signedOut
    case helperMissing
    case disabled
    case revoked
    case connecting
    case syncing
    case connected
    case disconnected

    var title: String {
        switch self {
        case .signedOut: return "未登录"
        case .helperMissing: return "Helper 未安装"
        case .disabled: return "设备已禁用"
        case .revoked: return "设备已撤销"
        case .connecting: return "正在连接"
        case .syncing: return "正在同步路由"
        case .connected: return "已连接"
        case .disconnected: return "未连接"
        }
    }
}

@MainActor
final class AppModel: ObservableObject {
    static let shared = AppModel()

    @Published var running = false
    @Published var ready = false
    @Published var busy = false
    @Published var message = ""
    @Published var loggedIn = false
    @Published var sessionPhase: SessionPhase = .signedOut
    @Published var userName = ""
    @Published var email = ""
    @Published var virtualIP = ""
    @Published var networkName = ""
    @Published var deviceStatus = "active"
    @Published var controlNotice = ""
    @Published var helperInstalled = false
    @Published var helperVersion: String?
    @Published var serverURL: String
    @Published var deviceName: String
    @Published var loginError: String?
    @Published var credentialID: String?
    @Published var credentialExpiresAt: Int64?
    @Published var lastSeenAt: Int64?
    @Published var lastNetworkID: String?
    @Published var requestedSection: AppSection?

    private var token: String?
    private var identity: DeviceIdentity?
    private var api: APIClient
    private var loginFlow: OIDCLogin?
    private var timer: Timer?
    private var tick = 0
    private var statusCheckInFlight = false
    private var comparisonNetworkID = ""
    private var comparisonIPv4 = ""
    private var comparisonCredentialID = ""

    private static let serverKey = "binerp.server.url"
    private static let tokenAccount = "session-token"
    private static let usernameAccount = "username"
    private static let emailAccount = "email"

    init() {
        let saved = UserDefaults.standard.string(forKey: Self.serverKey) ?? "http://127.0.0.1:8080"
        serverURL = saved
        api = APIClient(baseURL: saved)
        deviceName = Host.current().localizedName ?? "Mac"
        token = Keychain.string(account: Self.tokenAccount)
        loggedIn = token != nil
        sessionPhase = token == nil ? .signedOut : .restoring
        userName = Keychain.string(account: Self.usernameAccount) ?? ""
        email = Keychain.string(account: Self.emailAccount) ?? ""
        message = token == nil ? "请使用公司账号登录" : "正在恢复会话…"
        do {
            identity = try DeviceIdentity.loadOrCreate()
        } catch {
            message = error.localizedDescription
        }
        Task { await bootstrap() }
        timer = Timer.scheduledTimer(withTimeInterval: 2.0, repeats: true) { [weak self] _ in
            Task { @MainActor in
                await self?.tickTimer()
            }
        }
    }

    deinit {
        timer?.invalidate()
    }

    var connectionState: ConnectionState {
        if sessionPhase != .signedIn {
            return .signedOut
        }
        if deviceStatus == "disabled" {
            return .disabled
        }
        if deviceStatus == "revoked" {
            return .revoked
        }
        if !helperInstalled {
            return .helperMissing
        }
        if busy {
            return .connecting
        }
        if running && ready {
            return .connected
        }
        if running {
            return .syncing
        }
        return .disconnected
    }

    var statusText: String {
        if let notice = primaryNotice {
            return notice
        }
        if connectionState == .connected && !virtualIP.isEmpty {
            return "已连接 · \(virtualIP)"
        }
        return connectionState.title
    }

    var primaryNotice: String? {
        if !controlNotice.isEmpty {
            return controlNotice
        }
        if deviceStatus == "disabled" {
            return "设备已被管理员禁用"
        }
        if deviceStatus == "revoked" {
            return "设备已被撤销"
        }
        return nil
    }

    var accountText: String {
        loggedIn ? userName : "未登录公司账号"
    }

    var connectionDetail: String {
        guard loggedIn else { return "" }
        if networkName.isEmpty && virtualIP.isEmpty { return "" }
        let network = networkName.isEmpty ? "未分配网络" : networkName
        return virtualIP.isEmpty ? network : "\(network) · \(virtualIP)"
    }

    var networkDisplayName: String {
        if !networkName.isEmpty {
            return networkName
        }
        if let lastNetworkID, !lastNetworkID.isEmpty {
            return String(lastNetworkID.prefix(12))
        }
        return "未分配"
    }

    var sessionEmail: String {
        email.isEmpty ? "未知" : email
    }

    var deviceIDDisplay: String {
        identity?.deviceID ?? "—"
    }

    private func tickTimer() async {
        tick += 1
        if tick % 5 == 0 {
            await checkDeviceStatus()
        }
        guard !busy else { return }
        await refreshHelper(publishMessage: true)
    }

    func refreshNow() async {
        await refreshHelper(publishMessage: true)
        await checkDeviceStatus(force: true)
    }

    private func bootstrap() async {
        await refreshHelper(publishMessage: false)
        guard loggedIn else {
            sessionPhase = .signedOut
            message = "请使用公司账号登录"
            return
        }
        await checkDeviceStatus(force: true)
        sessionPhase = loggedIn ? .signedIn : .signedOut
        if message == "正在恢复会话…" {
            message = helperInstalled ? "未连接" : "未安装 BinERP Helper"
        }
    }

    func login() {
        guard !busy else { return }
        guard validServerURL(serverURL) else {
            message = "服务地址无效"
            return
        }
        MainWindowBridge.shared.show()
        loginError = nil
        busy = true
        message = "正在打开公司登录…"
        loginFlow = OIDCLogin(
            baseURL: serverURL,
            presentationAnchor: { MainWindowBridge.shared.currentPresentationAnchor() }
        ) { [weak self] result in
            Task { @MainActor in
                await self?.finishLogin(result)
            }
        }
        loginFlow?.start()
    }

    private func finishLogin(_ result: Result<AuthSession, Error>) async {
        loginFlow = nil
        switch result {
        case .success(let session):
            token = session.token
            try? Keychain.setString(session.token, account: Self.tokenAccount)
            try? Keychain.setString(session.username, account: Self.usernameAccount)
            if session.email.isEmpty {
                Keychain.delete(account: Self.emailAccount)
            } else {
                try? Keychain.setString(session.email, account: Self.emailAccount)
            }
            userName = session.username
            email = session.email
            loggedIn = true
            sessionPhase = .signedIn
            loginError = nil
            requestedSection = .home
            deviceStatus = "active"
            controlNotice = ""
            busy = false
            message = "登录成功"
            await registerAndConnect()
        case .failure(let error):
            busy = false
            loginError = error.localizedDescription
            message = error.localizedDescription
        }
    }

    private func registerAndConnect() async {
        guard let token, let identity else {
            message = "设备密钥不可用"
            return
        }
        busy = true
        do {
            let name = Host.current().localizedName ?? "Mac"
            try await api.register(token: token, identity: identity, deviceName: name)
            if HelperClient.isInstalled {
                await connectInternal(token: token, identity: identity)
            } else {
                busy = false
                await refreshHelper(publishMessage: false)
                message = "登录成功；安装 Helper 后即可连接"
            }
        } catch {
            busy = false
            handle(error: error)
        }
    }

    func connect() {
        guard !busy else { return }
        guard let token, let identity else {
            message = "请先登录公司账号"
            return
        }
        guard helperInstalled else {
            message = "未安装 BinERP Helper，请先运行安装脚本"
            return
        }
        Task {
            busy = true
            await connectInternal(token: token, identity: identity)
        }
    }

    private func connectInternal(token: String, identity: DeviceIdentity) async {
        busy = true
        message = "正在获取连接配置…"
        do {
            let envelope = try await api.fetchProfile(token: token, identity: identity)
            if let summary = api.decodeProfile(envelope) {
                networkName = summary.networkName
                virtualIP = summary.ipv4.split(separator: "/").first.map(String.init) ?? summary.ipv4
            }
            message = "正在建立隧道…"
            let response = try await HelperClient.connect(profile: envelope.profile, signature: envelope.signature)
            running = response.running
            ready = response.ready
            helperInstalled = true
            if let version = response.version {
                helperVersion = version
            }
            resetConnectionComparison()
            if response.ready {
                controlNotice = ""
                message = "已连接"
            } else if let error = response.error, !error.isEmpty {
                message = error
            } else {
                message = "正在同步路由…"
            }
        } catch {
            handle(error: error)
        }
        busy = false
    }

    func disconnect() {
        guard !busy else { return }
        busy = true
        message = "正在断开…"
        Task {
            await stopTunnel()
            busy = false
            message = "未连接"
        }
    }

    func logout() {
        guard !busy else { return }
        busy = true
        Task {
            await stopTunnel()
            if let token {
                await api.logout(token: token)
            }
            clearLocalSession()
            loginError = nil
            busy = false
            message = "已退出登录"
        }
    }

    func updateServerURL(_ value: String) -> String? {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard validServerURL(trimmed) else {
            return "请输入有效的 http(s) 服务地址"
        }
        if trimmed == serverURL {
            return nil
        }
        UserDefaults.standard.set(trimmed, forKey: Self.serverKey)
        serverURL = trimmed
        api = APIClient(baseURL: trimmed)
        if loggedIn {
            clearLocalSession()
            loginError = "服务地址已更新，请重新登录"
            Task { await stopTunnel() }
            message = loginError ?? "服务地址已更新，请重新登录"
        }
        return nil
    }

    private func checkDeviceStatus(force: Bool = false) async {
        guard loggedIn, let token, let identity, !statusCheckInFlight, !busy else { return }
        statusCheckInFlight = true
        defer { statusCheckInFlight = false }
        do {
            let status = try await api.fetchStatus(token: token, identity: identity)
            let previousStatus = deviceStatus
            let previousNetworkID = comparisonNetworkID
            let previousIPv4 = comparisonIPv4
            let previousCredentialID = comparisonCredentialID

            deviceStatus = status.status
            lastNetworkID = status.networkID
            credentialID = status.credentialID
            credentialExpiresAt = status.credentialExpiresAt
            lastSeenAt = status.lastSeenAt

            if status.status != "active" {
                controlNotice = status.status == "disabled" ? "设备已被管理员禁用" : "设备已被撤销"
                await stopTunnel()
                message = controlNotice
                return
            }
            if running {
                let networkChanged = !previousNetworkID.isEmpty && (status.networkID ?? "") != previousNetworkID
                let ipChanged = !previousIPv4.isEmpty && (status.ipv4 ?? "") != previousIPv4
                let credentialMissing = (status.credentialID ?? "").isEmpty
                let credentialChanged = !previousCredentialID.isEmpty && (status.credentialID ?? "") != previousCredentialID
                if credentialMissing || credentialChanged || networkChanged || ipChanged {
                    await stopTunnel()
                    controlNotice = "网络或凭证已变更，请重新连接"
                    message = controlNotice
                }
            } else if previousStatus != "active" && !force {
                controlNotice = "设备已恢复，可重新连接"
                message = controlNotice
            }
            comparisonNetworkID = status.networkID ?? ""
            comparisonIPv4 = status.ipv4 ?? ""
            comparisonCredentialID = status.credentialID ?? ""
        } catch let error as APIError {
            handleStatusError(error)
        } catch {
            // 状态检查失败不主动断开现有隧道。
        }
    }

    private func handleStatusError(_ error: APIError) {
        switch error.code {
        case "unauthorized":
            clearLocalSession()
            loginError = "登录已过期，请重新登录"
            Task { await stopTunnel() }
            message = loginError ?? "登录已过期，请重新登录"
        case "device_disabled":
            deviceStatus = "disabled"
            controlNotice = "设备已被管理员禁用"
            Task { await stopTunnel() }
        case "device_revoked":
            deviceStatus = "revoked"
            controlNotice = "设备已被撤销"
            Task { await stopTunnel() }
        case "user_disabled":
            controlNotice = "账号已被管理员禁用"
            Task { await stopTunnel() }
        case "device_forbidden":
            clearLocalSession()
            loginError = "设备身份已变更，请重新登录"
            Task { await stopTunnel() }
            message = loginError ?? "设备身份已变更，请重新登录"
        default:
            break
        }
    }

    private func refreshHelper(publishMessage: Bool) async {
        do {
            let response = try await HelperClient.status()
            helperInstalled = true
            helperVersion = response.version
            running = response.running
            ready = response.ready
            if response.running && response.ready && deviceStatus == "active" {
                controlNotice = ""
            }
            if publishMessage && !busy {
                if response.running {
                    message = response.ready ? "已连接" : "正在同步路由…"
                } else {
                    message = "未连接"
                }
            }
        } catch HelperError.socket {
            helperInstalled = false
            helperVersion = nil
            running = false
            ready = false
            if publishMessage && !busy {
                message = "未安装 BinERP Helper"
            }
        } catch {
            if publishMessage && !busy {
                message = error.localizedDescription
            }
        }
    }

    private func resetConnectionComparison() {
        comparisonNetworkID = ""
        comparisonIPv4 = ""
        comparisonCredentialID = ""
    }

    private func stopTunnel() async {
        if HelperClient.isInstalled {
            _ = try? await HelperClient.stop()
        }
        running = false
        ready = false
        virtualIP = ""
    }

    private func handle(error: Error) {
        if let apiError = error as? APIError {
            if apiError.code == "unauthorized" {
                clearLocalSession()
                loginError = "登录已过期，请重新登录"
            }
            if apiError.code == "device_forbidden" {
                clearLocalSession()
                loginError = "设备身份已变更，请重新登录"
            }
            message = apiError.localizedDescription
        } else {
            message = error.localizedDescription
        }
    }

    private func clearLocalSession() {
        token = nil
        loggedIn = false
        sessionPhase = .signedOut
        userName = ""
        email = ""
        deviceStatus = "active"
        controlNotice = ""
        networkName = ""
        virtualIP = ""
        credentialID = nil
        credentialExpiresAt = nil
        lastSeenAt = nil
        lastNetworkID = nil
        requestedSection = nil
        comparisonNetworkID = ""
        comparisonIPv4 = ""
        comparisonCredentialID = ""
        Keychain.delete(account: Self.tokenAccount)
        Keychain.delete(account: Self.usernameAccount)
        Keychain.delete(account: Self.emailAccount)
    }

    private func validServerURL(_ value: String) -> Bool {
        guard let url = URL(string: value), let scheme = url.scheme?.lowercased(),
              scheme == "http" || scheme == "https", url.host != nil else {
            return false
        }
        return true
    }
}
