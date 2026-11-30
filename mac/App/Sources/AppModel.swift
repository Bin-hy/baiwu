import AppKit
import Combine
import Foundation

struct TrustMismatch: Equatable {
    let origin: String
    let message: String
}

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
    @Published var trustMismatch: TrustMismatch?
    @Published var serverURL: String
    @Published var deviceName: String
    @Published var loginError: String?
    @Published var credentialID: String?
    @Published var credentialExpiresAt: Int64?
    @Published var lastSeenAt: Int64?
    @Published var lastNetworkID: String?
    @Published var requestedSection: AppSection?
    @Published var updateInfo: UpdateInfo?
    @Published var updateError: String?
    @Published var installedUpdateVersion: String?
    @Published var checkingUpdate = false
    @Published var downloadingUpdate = false

    private var token: String?
    private var identity: DeviceIdentity?
    private var api: APIClient
    private var loginFlow: OIDCLogin?
    private var timer: Timer?
    private var tick = 0
    private var statusCheckInFlight = false
    private var updateCheckInFlight = false
    private var comparisonNetworkID = ""
    private var comparisonIPv4 = ""
    private var comparisonCredentialID = ""

    private static let serverKey = "binerp.server.url"
    private static let tokenAccount = "session-token"
    private static let usernameAccount = "username"
    private static let emailAccount = "email"
    private static let updateCheckKey = "binerp.update.lastCheckAt"
    private static let skippedUpdateKey = "binerp.update.skippedVersion"
    private static let installedAppPath = "/Applications/百务.app"

    init() {
        let override = UserDefaults.standard.string(forKey: Self.serverKey)?
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let saved = (override?.isEmpty == false ? override! : AppConfig.defaultBaseURL)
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
        Task { await checkForUpdates() }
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

    var usingDefaultServer: Bool {
        AppConfig.isDefaultServer(serverURL)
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
        if tick % 1800 == 0 {
            await checkForUpdates()
        }
        if tick % 30 == 0 {
            checkInstalledVersion()
        }
        guard !busy else { return }
        await refreshHelper(publishMessage: true)
    }

    func checkForUpdates(force: Bool = false) async {
        guard !updateCheckInFlight else { return }
        if !force,
           let last = UserDefaults.standard.object(forKey: Self.updateCheckKey) as? Date,
           Date().timeIntervalSince(last) < 24 * 60 * 60 {
            return
        }
        updateCheckInFlight = true
        checkingUpdate = true
        defer {
            updateCheckInFlight = false
            checkingUpdate = false
        }
        UserDefaults.standard.set(Date(), forKey: Self.updateCheckKey)

        let runtime = await UpdateService.fetchClientConfig(baseURL: serverURL)
        let feed = runtime?.updateFeed?.trimmingCharacters(in: .whitespacesAndNewlines)
        let fallback = AppConfig.updateFeed
        let effectiveFeed = (feed?.isEmpty == false ? feed! : fallback)
        guard !effectiveFeed.isEmpty else {
            updateInfo = nil
            return
        }
        let asset = UpdateService.macOSAssetName(runtime: runtime)
        let checksum = asset + ".sha256"
        guard let latest = await UpdateService.checkLatest(feed: effectiveFeed, assetName: asset, checksumName: checksum),
              UpdateService.isNewer(latest.version, than: AppConfig.version) else {
            updateInfo = nil
            return
        }
        if UserDefaults.standard.string(forKey: Self.skippedUpdateKey) == latest.version {
            updateInfo = nil
            return
        }
        updateInfo = latest
        updateError = nil
    }

    func skipUpdate() {
        guard let version = updateInfo?.version else { return }
        UserDefaults.standard.set(version, forKey: Self.skippedUpdateKey)
        updateInfo = nil
        updateError = nil
    }

    func downloadUpdate() {
        guard let info = updateInfo, !downloadingUpdate else { return }
        downloadingUpdate = true
        updateError = nil
        message = "正在下载更新…"
        Task {
            do {
                guard let checksumURL = info.checksumURL else {
                    throw OIDCError.message("更新源未提供校验值，已取消下载")
                }
                let (checksumData, checksumResponse) = try await URLSession.shared.data(from: checksumURL)
                guard let checksumHTTP = checksumResponse as? HTTPURLResponse, (200..<300).contains(checksumHTTP.statusCode) else {
                    throw OIDCError.message("下载校验值失败（HTTP \((checksumResponse as? HTTPURLResponse)?.statusCode ?? 0)）")
                }
                let checksumText = String(decoding: checksumData, as: UTF8.self)
                let expected = checksumText.split(whereSeparator: { $0.isWhitespace }).first.map(String.init) ?? ""
                guard !expected.isEmpty else {
                    throw OIDCError.message("更新校验值格式无效")
                }

                let (temporary, response) = try await URLSession.shared.download(from: info.downloadURL)
                guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                    throw OIDCError.message("下载更新失败（HTTP \((response as? HTTPURLResponse)?.statusCode ?? 0)）")
                }
                let payload = try Data(contentsOf: temporary)
                guard UpdateService.verifySHA256(data: payload, expected: expected) else {
                    try? FileManager.default.removeItem(at: temporary)
                    throw OIDCError.message("更新包 SHA-256 校验失败，已取消安装")
                }
                let downloads = FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask).first
                    ?? FileManager.default.temporaryDirectory
                var destination = downloads.appendingPathComponent("BAIWU-\(info.version).pkg")
                if FileManager.default.fileExists(atPath: destination.path) {
                    destination = downloads.appendingPathComponent("BAIWU-\(info.version)-\(UUID().uuidString.prefix(8)).pkg")
                }
                try FileManager.default.moveItem(at: temporary, to: destination)
                downloadingUpdate = false
                message = "更新已下载，正在打开安装程序…"
                NSWorkspace.shared.open(destination)
            } catch {
                downloadingUpdate = false
                updateError = error.localizedDescription
                message = updateError ?? "下载更新失败"
            }
        }
    }

    func checkInstalledVersion() {
        let installedURL = URL(fileURLWithPath: Self.installedAppPath).resolvingSymlinksInPath().standardizedFileURL
        let runningURL = Bundle.main.bundleURL.resolvingSymlinksInPath().standardizedFileURL
        guard runningURL.path == installedURL.path,
              let bundle = Bundle(url: installedURL),
              let version = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String else {
            installedUpdateVersion = nil
            return
        }
        installedUpdateVersion = UpdateService.isNewer(version, than: AppConfig.version) ? version : nil
    }

    func relaunch() {
        let url = URL(fileURLWithPath: Self.installedAppPath)
        NSWorkspace.shared.openApplication(at: url, configuration: NSWorkspace.OpenConfiguration()) { [weak self] _, error in
            Task { @MainActor in
                guard let self else { return }
                if let error {
                    self.updateError = "重启失败：\(error.localizedDescription)"
                    return
                }
                NSApp.terminate(nil)
            }
        }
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
            message = helperInstalled ? "未连接" : "未安装百务 Helper"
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
            trustMismatch = nil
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
            message = "未安装百务 Helper，请先运行安装脚本"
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
            let profilePublicKey = try await api.fetchProfilePublicKey()
            if let summary = api.decodeProfile(envelope) {
                networkName = summary.networkName
                virtualIP = summary.ipv4.split(separator: "/").first.map(String.init) ?? summary.ipv4
            }
            message = "正在建立隧道…"
            let response = try await HelperClient.connect(
                profile: envelope.profile,
                signature: envelope.signature,
                backendOrigin: serverURL,
                profilePublicKey: profilePublicKey
            )
            if response.code == "profile_trust_mismatch" {
                let origin = serverURL
                trustMismatch = TrustMismatch(origin: origin, message: "当前后端的 profile 公钥与 Helper 已信任的公钥不一致。确认信任新后端后才能连接。")
                message = trustMismatch?.message ?? ""
                busy = false
                return
            }
            trustMismatch = nil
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

    func requiresServerConfirmation(_ value: String) -> Bool {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return trimmed != serverURL && validServerURL(trimmed)
    }

    func updateServerURL(_ value: String) -> String? {        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard validServerURL(trimmed) else {
            return "请输入有效的 http(s) 服务地址"
        }
        if trimmed == serverURL {
            return nil
        }
        if AppConfig.isDefaultServer(trimmed) {
            UserDefaults.standard.removeObject(forKey: Self.serverKey)
        } else {
            UserDefaults.standard.set(trimmed, forKey: Self.serverKey)
        }
        serverURL = trimmed
        api = APIClient(baseURL: trimmed)
        trustMismatch = nil
        updateInfo = nil
        updateError = nil
        UserDefaults.standard.removeObject(forKey: Self.updateCheckKey)
        Task { await checkForUpdates(force: true) }
        if loggedIn {
            clearLocalSession()
            loginError = "后端已切换，请重新登录"
            Task { await stopTunnel() }
            message = loginError ?? "后端已切换，请重新登录"
        }
        return nil
    }

    func trustCurrentBackend() {
        guard let mismatch = trustMismatch, !busy else { return }
        busy = true
        message = "正在更新后端信任…"
        Task {
            do {
                let response = try await HelperClient.resetTrust(backendOrigin: mismatch.origin)
                guard response.ok else {
                    busy = false
                    message = response.error ?? "无法更新后端信任"
                    return
                }
                trustMismatch = nil
                busy = false
                connect()
            } catch {
                busy = false
                message = error.localizedDescription
            }
        }
    }

    func resetServerURL() {
        guard !usingDefaultServer else { return }
        UserDefaults.standard.removeObject(forKey: Self.serverKey)
        serverURL = AppConfig.defaultBaseURL
        api = APIClient(baseURL: serverURL)
        trustMismatch = nil
        updateInfo = nil
        updateError = nil
        UserDefaults.standard.removeObject(forKey: Self.updateCheckKey)
        Task { await checkForUpdates(force: true) }
        if loggedIn {
            clearLocalSession()
            loginError = "已恢复默认后端，请重新登录"
            Task { await stopTunnel() }
            message = loginError ?? "已恢复默认后端，请重新登录"
        }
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
                message = "未安装百务 Helper"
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
        trustMismatch = nil
        comparisonNetworkID = ""
        comparisonIPv4 = ""
        comparisonCredentialID = ""
        Keychain.delete(account: Self.tokenAccount)
        Keychain.delete(account: Self.usernameAccount)
        Keychain.delete(account: Self.emailAccount)
    }

    private func validServerURL(_ value: String) -> Bool {
        guard let url = URL(string: value), let scheme = url.scheme?.lowercased(),
              let host = url.host, !host.isEmpty else {
            return false
        }
        if scheme == "https" {
            return true
        }
        guard scheme == "http" else { return false }
        let loopback = host == "localhost" || host == "127.0.0.1" || host == "::1"
        return loopback
    }
}
