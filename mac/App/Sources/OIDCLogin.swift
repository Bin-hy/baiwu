import AppKit
import AuthenticationServices
import Foundation
import Network

enum OIDCError: LocalizedError {
    case message(String)

    var errorDescription: String? {
        switch self {
        case .message(let text): return text
        }
    }
}

final class OIDCLogin: NSObject, ASWebAuthenticationPresentationContextProviding {
    private let baseURL: String
    private let presentationAnchor: () -> NSWindow?
    private let completion: (Result<AuthSession, Error>) -> Void

    private var listener: NWListener?
    private var authSession: ASWebAuthenticationSession?
    private var anchorWindow: NSWindow?
    private var expectedState: String?
    private var completed = false
    private var timeout: DispatchWorkItem?

    init(
        baseURL: String,
        presentationAnchor: @escaping () -> NSWindow?,
        completion: @escaping (Result<AuthSession, Error>) -> Void
    ) {
        self.baseURL = baseURL
        self.presentationAnchor = presentationAnchor
        self.completion = completion
    }

    func start() {
        guard let url = URL(string: baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/api/auth/start") else {
            finish(.failure(OIDCError.message("服务地址无效")))
            return
        }
        URLSession.shared.dataTask(with: url) { [weak self] data, response, error in
            guard let self else { return }
            if let error {
                DispatchQueue.main.async { self.finish(.failure(error)) }
                return
            }
            guard let http = response as? HTTPURLResponse,
                  let data,
                  let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
                DispatchQueue.main.async { self.finish(.failure(OIDCError.message("控制面没有返回登录信息"))) }
                return
            }
            guard http.statusCode == 200,
                  let authorize = object["authorize_url"] as? String,
                  let state = object["state"] as? String,
                  let authorizeURL = URL(string: authorize) else {
                let detail = (object["error"] as? [String: Any])?["message"] as? String
                DispatchQueue.main.async {
                    self.finish(.failure(OIDCError.message(detail ?? "无法开始 OIDC 登录（HTTP \(http.statusCode)）")))
                }
                return
            }
            DispatchQueue.main.async {
                self.beginListener(authorizeURL: authorizeURL, state: state)
            }
        }.resume()
    }

    func cancel() {
        finish(.failure(OIDCError.message("已取消登录")))
    }

    private func beginListener(authorizeURL: URL, state: String) {
        guard let anchor = presentationAnchor() ?? NSApp.keyWindow ?? NSApp.windows.first else {
            finish(.failure(OIDCError.message("请先打开 BinERP 主窗口后重试")))
            return
        }
        anchorWindow = anchor
        expectedState = state
        do {
            let parameters = NWParameters.tcp
            parameters.allowLocalEndpointReuse = true
            parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: 53682)
            let listener = try NWListener(using: parameters)
            self.listener = listener
            listener.stateUpdateHandler = { [weak self] listenerState in
                guard let self else { return }
                switch listenerState {
                case .ready:
                    self.startAuthorization(authorizeURL: authorizeURL)
                case .failed(let error):
                    self.finish(.failure(OIDCError.message("本地回调端口 53682 启动失败：\(error.localizedDescription)")))
                default:
                    break
                }
            }
            listener.newConnectionHandler = { [weak self] connection in
                self?.handle(connection)
            }
            listener.start(queue: .main)
        } catch {
            finish(.failure(OIDCError.message("无法监听 127.0.0.1:53682：\(error.localizedDescription)")))
        }
    }

    private func startAuthorization(authorizeURL: URL) {
        let work = DispatchWorkItem { [weak self] in
            self?.finish(.failure(OIDCError.message("登录超时，请重试")))
        }
        timeout = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 300, execute: work)

        let session = ASWebAuthenticationSession(
            url: authorizeURL,
            callbackURLScheme: nil
        ) { [weak self] _, error in
            guard let self, !self.completed else { return }
            if let authError = error as? ASWebAuthenticationSessionError,
               authError.code == .canceledLogin {
                self.finish(.failure(OIDCError.message("已取消登录")))
                return
            }
            if let error {
                self.finish(.failure(OIDCError.message("登录窗口失败：\(error.localizedDescription)")))
                return
            }
            self.finish(.failure(OIDCError.message("登录回调未完成，请重试")))
        }
        session.presentationContextProvider = self
        session.prefersEphemeralWebBrowserSession = false
        guard session.start() else {
            finish(.failure(OIDCError.message("系统登录窗口无法启动，请重试")))
            return
        }
        authSession = session
    }

    func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        anchorWindow ?? NSApp.keyWindow ?? NSApp.windows.first ?? NSWindow()
    }

    private func handle(_ connection: NWConnection) {
        connection.start(queue: .main)
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65536) { [weak self] data, _, _, error in
            guard let self else { return }
            if let error {
                self.respond(connection, status: "400 Bad Request", body: "登录回调失败")
                self.finish(.failure(error))
                return
            }
            guard let data,
                  let request = String(data: data, encoding: .utf8),
                  let firstLine = request.components(separatedBy: "\r\n").first else {
                self.respond(connection, status: "400 Bad Request", body: "无效请求")
                return
            }
            let parts = firstLine.split(separator: " ")
            guard parts.count >= 2 else {
                self.respond(connection, status: "400 Bad Request", body: "无效请求")
                return
            }
            let target = String(parts[1])
            let absolute = target.hasPrefix("http") ? target : "http://127.0.0.1:53682\(target)"
            guard let components = URLComponents(string: absolute), components.path == "/callback" else {
                self.respond(connection, status: "404 Not Found", body: "Not Found")
                return
            }
            var query: [String: String] = [:]
            for item in components.queryItems ?? [] {
                if let value = item.value {
                    query[item.name] = value
                }
            }
            if let idpError = query["error"] {
                self.respond(connection, status: "400 Bad Request", body: "身份提供方拒绝了授权：\(idpError)")
                self.finish(.failure(OIDCError.message("身份提供方拒绝了登录请求")))
                return
            }
            guard let code = query["code"], let state = query["state"] else {
                self.respond(connection, status: "400 Bad Request", body: "缺少 code/state")
                return
            }
            guard state == self.expectedState else {
                self.respond(connection, status: "400 Bad Request", body: "state 不匹配")
                self.finish(.failure(OIDCError.message("登录 state 校验失败")))
                return
            }
            self.exchange(code: code, state: state, connection: connection)
        }
    }

    private func exchange(code: String, state: String, connection: NWConnection) {
        guard let url = URL(string: baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/api/auth/callback") else {
            respond(connection, status: "500 Internal Server Error", body: "服务地址无效")
            finish(.failure(OIDCError.message("服务地址无效")))
            return
        }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.timeoutInterval = 20
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try? JSONSerialization.data(withJSONObject: ["code": code, "state": state])
        URLSession.shared.dataTask(with: request) { [weak self] data, response, error in
            guard let self else { return }
            if let error {
                DispatchQueue.main.async {
                    self.respond(connection, status: "502 Bad Gateway", body: "无法连接控制面")
                    self.finish(.failure(OIDCError.message("无法连接控制面：\(error.localizedDescription)")))
                }
                return
            }
            let http = response as? HTTPURLResponse
            var object: [String: Any] = [:]
            if let data,
               let parsed = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                object = parsed
            }
            guard let http, http.statusCode == 200,
                  let token = object["token"] as? String else {
                let message = (object["error"] as? [String: Any])?["message"] as? String
                DispatchQueue.main.async {
                    self.respond(connection, status: "502 Bad Gateway", body: "登录交换失败")
                    self.finish(.failure(OIDCError.message(message ?? "登录交换失败（HTTP \(http?.statusCode ?? 0)）")))
                }
                return
            }
            let user = object["user"] as? [String: Any] ?? [:]
            let session = AuthSession(
                token: token,
                username: user["username"] as? String ?? user["email"] as? String ?? "user",
                email: user["email"] as? String ?? ""
            )
            DispatchQueue.main.async {
                self.respond(connection, status: "200 OK", body: "登录成功，正在返回 BinERP…")
                self.finish(.success(session))
            }
        }.resume()
    }

    private func respond(_ connection: NWConnection, status: String, body: String) {
        let html = "<!doctype html><html><meta charset=\"utf-8\"><body style=\"font-family:-apple-system;padding:40px\"><h3>\(body)</h3></body></html>"
        let response = "HTTP/1.1 \(status)\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: \(html.utf8.count)\r\nConnection: close\r\n\r\n\(html)"
        connection.send(content: Data(response.utf8), completion: .contentProcessed { _ in
            connection.cancel()
        })
    }

    private func finish(_ result: Result<AuthSession, Error>) {
        guard !completed else { return }
        completed = true
        timeout?.cancel()
        timeout = nil
        listener?.cancel()
        listener = nil
        authSession?.cancel()
        authSession = nil
        completion(result)
    }
}
