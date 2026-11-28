import AppKit
import Combine
import Foundation

@MainActor
final class AppModel: ObservableObject {
    @Published var running = false
    @Published var ready = false
    @Published var busy = false
    @Published var message = "正在检查…"
    @Published var loggedIn = false
    @Published var userName = ""
    @Published var virtualIP = ""
    @Published var networkName = ""
    @Published var deviceStatus = "active"
    @Published var controlNotice = ""
    @Published var helperInstalled = false
    @Published var serverURL: String

    private var token: String?
    private var identity: DeviceIdentity?
    private var api: APIClient
    private var loginFlow: OIDCLogin?
    private var timer: Timer?
    private var tick = 0
    private var statusCheckInFlight = false
    private var lastNetworkID = ""
    private var lastIPv4 = ""
    private var lastCredentialID = ""

    private static let serverKey = "binerp.server.url"
    private static let tokenAccount = "session-token"
    private static let usernameAccount = "username"

    init() {
        let saved = UserDefaults.standard.string(forKey: Self.serverKey) ?? "http://127.0.0.1:8080"
        serverURL = saved
        api = APIClient(baseURL: saved)
        token = Keychain.string(account: Self.tokenAccount)
        loggedIn = token != nil
        userName = Keychain.string(account: Self.usernameAccount) ?? ""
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

    var statusText: String {
        if !helperInstalled { return "未安装 Helper" }
        if !controlNotice.isEmpty { return controlNotice }
        if deviceStatus == "disabled" { return "设备已被管理员禁用" }
        if deviceStatus == "revoked" { return "设备已被撤销" }
        if busy { return "正在连接…" }
        if running && ready {
            return virtualIP.isEmpty ? "已连接" : "已连接 · \(virtualIP)"
        }
        if running { return "正在同步路由…" }
        return "未连接"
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
        if loggedIn {
            await checkDeviceStatus(force: true)
        } else {
            message = "请使用公司账号登录"
        }
    }

    func login() {
        guard !busy else { return }
        guard validServerURL(serverURL) else {
            message = "服务地址无效"
            return
        }
        busy = true
        message = "正在打开登录页…"
        loginFlow = OIDCLogin(baseURL: serverURL) { [weak self] result in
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
            userName = session.username
            loggedIn = true
            deviceStatus = "active"
            controlNotice = ""
            busy = false
            message = "登录成功"
            await registerAndConnect()
        case .failure(let error):
            busy = false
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
            await connectInternal(token: token, identity: identity)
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
            Task { await stopTunnel() }
            message = "服务地址已更新，请重新登录"
        }
        return nil
    }

    private func checkDeviceStatus(force: Bool = false) async {
        guard loggedIn, let token, let identity, !statusCheckInFlight, !busy else { return }
        statusCheckInFlight = true
        defer { statusCheckInFlight = false }
        do {
            let status = try await api.fetchStatus(token: token, identity: identity)
            let previous = deviceStatus
            deviceStatus = status.status
            if status.status != "active" {
                controlNotice = status.status == "disabled" ? "设备已被管理员禁用" : "设备已被撤销"
                await stopTunnel()
                message = controlNotice
                return
            }
            if running {
                let networkChanged = !lastNetworkID.isEmpty && (status.networkID ?? "") != lastNetworkID
                let ipChanged = !lastIPv4.isEmpty && (status.ipv4 ?? "") != lastIPv4
                let credentialMissing = (status.credentialID ?? "").isEmpty
                let credentialChanged = !lastCredentialID.isEmpty && (status.credentialID ?? "") != lastCredentialID
                if credentialMissing || credentialChanged || networkChanged || ipChanged {
                    await stopTunnel()
                    controlNotice = "网络或凭证已变更，请重新连接"
                    message = controlNotice
                }
            } else if previous != "active" && !force {
                controlNotice = "设备已恢复，可重新连接"
                message = controlNotice
            }
            lastNetworkID = status.networkID ?? ""
            lastIPv4 = status.ipv4 ?? ""
            lastCredentialID = status.credentialID ?? ""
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
            Task { await stopTunnel() }
            message = "登录已过期，请重新登录"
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
        default:
            break
        }
    }

    private func refreshHelper(publishMessage: Bool) async {
        do {
            let response = try await HelperClient.status()
            helperInstalled = true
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
            if publishMessage && !busy {
                message = "未安装 BinERP Helper"
            }
        } catch {
            if publishMessage && !busy {
                message = error.localizedDescription
            }
        }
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
            }
            message = apiError.localizedDescription
        } else {
            message = error.localizedDescription
        }
    }

    private func clearLocalSession() {
        token = nil
        loggedIn = false
        userName = ""
        deviceStatus = "active"
        controlNotice = ""
        Keychain.delete(account: Self.tokenAccount)
        Keychain.delete(account: Self.usernameAccount)
    }

    private func validServerURL(_ value: String) -> Bool {
        guard let url = URL(string: value), let scheme = url.scheme?.lowercased(),
              scheme == "http" || scheme == "https", url.host != nil else {
            return false
        }
        return true
    }
}
