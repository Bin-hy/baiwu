import AppKit
import SwiftUI

struct SettingsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var serverValue = ""
    @State private var confirmingLogout = false

    private var appVersion: String {
        let short = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "0.1.0"
        let build = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "1"
        return "\(short) (\(build))"
    }

    private var installCommand: String {
        "sudo ./mac/install-helper.sh --server \(model.serverURL) --core /path/to/easytier-core"
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("设置")
                        .font(.title2.weight(.semibold))
                    Text("控制面地址、Helper 与客户端信息。")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                card(title: "控制面") {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("修改服务地址会使当前登录失效，需要重新登录。")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        ServerAddressEditor(value: $serverValue) { value in
                            let issue = model.updateServerURL(value)
                            if issue == nil {
                                serverValue = model.serverURL
                            }
                            return issue
                        }
                        .disabled(model.busy)
                    }
                }

                card(title: "BinERP Helper") {
                    VStack(alignment: .leading, spacing: 12) {
                        HStack(spacing: 10) {
                            Circle()
                                .fill(model.helperInstalled ? Color.green : Color.orange)
                                .frame(width: 8, height: 8)
                            Text(model.helperInstalled ? "已安装并运行" : "未安装或未启动")
                                .font(.callout.weight(.medium))
                            if let version = model.helperVersion {
                                Text(version)
                                    .font(.system(.caption, design: .monospaced))
                                    .foregroundStyle(.secondary)
                            }
                            Spacer()
                            Button("重新检测") {
                                Task { await model.refreshNow() }
                            }
                            .disabled(model.busy)
                        }

                        DetailRow(label: "Socket", value: "/var/run/binerp-helper.sock", monospaced: true)

                        if !model.helperInstalled {
                            InfoBanner(
                                style: .warning,
                                text: "Helper 需要一次管理员授权安装，安装后连接网络不再需要提权。"
                            )
                            Text(installCommand)
                                .font(.system(.caption, design: .monospaced))
                                .textSelection(.enabled)
                                .padding(10)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(
                                    RoundedRectangle(cornerRadius: 8)
                                        .fill(Color(nsColor: .textBackgroundColor))
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: 8)
                                        .stroke(Color(nsColor: .separatorColor), lineWidth: 1)
                                )
                        }
                    }
                }

                card(title: "关于") {
                    VStack(spacing: 0) {
                        DetailRow(label: "应用", value: "BinERP")
                        Divider()
                        DetailRow(label: "版本", value: appVersion)
                        Divider()
                        DetailRow(label: "设备", value: model.deviceName)
                        Divider()
                        DetailRow(label: "服务地址", value: model.serverURL)
                    }
                }

                Button("退出登录", role: .destructive) {
                    confirmingLogout = true
                }
                .controlSize(.large)
                .disabled(model.busy)
            }
            .frame(maxWidth: 820, alignment: .leading)
            .padding(24)
        }
        .navigationTitle("设置")
        .onAppear {
            serverValue = model.serverURL
        }
        .alert("退出登录？", isPresented: $confirmingLogout) {
            Button("取消", role: .cancel) {}
            Button("退出登录", role: .destructive) {
                model.logout()
            }
        } message: {
            Text("当前隧道会立即断开，下次使用需要重新完成公司账号登录。")
        }
    }

    private func card<Content: View>(title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
                .font(.headline)
            content()
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(
                    RoundedRectangle(cornerRadius: 10)
                        .fill(Color(nsColor: .controlBackgroundColor))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 10)
                        .stroke(Color(nsColor: .separatorColor), lineWidth: 1)
                )
        }
    }
}
