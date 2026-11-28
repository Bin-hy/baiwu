import AppKit
import SwiftUI

struct LoginView: View {
    @EnvironmentObject private var model: AppModel
    @State private var serverValue = ""
    @State private var editingServer = false

    private var errorStyle: InfoBanner.Style {
        guard let error = model.loginError else { return .error }
        return error.contains("取消") ? .warning : .error
    }

    var body: some View {
        ScrollView {
            VStack(spacing: 22) {
                Spacer(minLength: 32)

                VStack(spacing: 12) {
                    Image(systemName: "shield.lefthalf.filled")
                        .font(.system(size: 30, weight: .medium))
                        .foregroundStyle(.white)
                        .frame(width: 62, height: 62)
                        .background(
                            LinearGradient(
                                colors: [Color.accentColor, Color.accentColor.opacity(0.72)],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            ),
                            in: RoundedRectangle(cornerRadius: 16)
                        )
                        .shadow(color: Color.accentColor.opacity(0.25), radius: 12, y: 4)
                    Text("BinERP")
                        .font(.system(size: 30, weight: .semibold))
                    Text("企业网络与工作台")
                        .font(.title3)
                        .foregroundStyle(.secondary)
                }

                VStack(alignment: .leading, spacing: 16) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("使用公司账号登录")
                            .font(.title3.weight(.semibold))
                        Text("登录后自动登记设备，并接入管理员分配的公司网络。")
                            .font(.callout)
                            .foregroundStyle(.secondary)
                    }

                    if let error = model.loginError {
                        InfoBanner(style: errorStyle, text: error)
                    }

                    Button {
                        model.login()
                    } label: {
                        HStack(spacing: 8) {
                            if model.busy {
                                ProgressView()
                                    .controlSize(.small)
                            } else {
                                Image(systemName: "person.badge.key")
                            }
                            Text(model.busy ? "正在打开公司登录…" : "登录公司账号")
                                .frame(maxWidth: .infinity)
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .disabled(model.busy)
                    .keyboardShortcut(.defaultAction)

                    Divider()

                    HStack(spacing: 8) {
                        Text("后端")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Spacer()
                        Text(model.serverURL)
                            .font(.system(.caption, design: .monospaced))
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .foregroundStyle(.secondary)
                        Button(editingServer ? "收起" : "自建部署") {
                            withAnimation(.easeInOut(duration: 0.15)) {
                                editingServer.toggle()
                            }
                        }
                        .buttonStyle(.link)
                        .font(.caption)
                    }

                    if editingServer {
                        ServerAddressEditor(
                            value: $serverValue,
                            requiresConfirmation: { model.requiresServerConfirmation($0) }
                        ) { value in
                            let issue = model.updateServerURL(value)
                            if issue == nil {
                                serverValue = model.serverURL
                            }
                            return issue
                        }
                        HStack(spacing: 8) {
                            Text("默认后端：\(AppConfig.defaultBaseURL)")
                                .font(.caption2)
                                .foregroundStyle(.tertiary)
                                .lineLimit(1)
                            Spacer()
                            if !model.usingDefaultServer {
                                Button("恢复默认") {
                                    model.resetServerURL()
                                    serverValue = model.serverURL
                                }
                                .buttonStyle(.link)
                                .font(.caption2)
                            }
                        }
                    }

                    if !model.helperInstalled && !model.busy {
                        InfoBanner(
                            style: .warning,
                            text: "Helper 尚未安装。登录可正常完成，安装 Helper 后才能建立隧道。"
                        )
                    }
                }
                .padding(22)
                .background(
                    RoundedRectangle(cornerRadius: 14)
                        .fill(Color(nsColor: .controlBackgroundColor))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 14)
                        .stroke(Color(nsColor: .separatorColor), lineWidth: 1)
                )

                Text("员工账号由公司统一身份提供，不需要单独设置密码。")
                    .font(.caption)
                    .foregroundStyle(.tertiary)

                Spacer(minLength: 24)
            }
            .frame(maxWidth: 520)
            .frame(maxWidth: .infinity)
            .padding(32)
        }
        .background(Color(nsColor: .windowBackgroundColor))
        .onAppear {
            serverValue = model.serverURL
        }
        .onChange(of: model.serverURL) { newValue in
            if !editingServer {
                serverValue = newValue
            }
        }
    }
}
