import AppKit
import SwiftUI

struct AccountView: View {
    @EnvironmentObject private var model: AppModel
    @State private var confirmingLogout = false

    private var deviceStatusLabel: String {
        switch model.deviceStatus {
        case "active": return "启用"
        case "disabled": return "禁用"
        case "revoked": return "已撤销"
        default: return model.deviceStatus
        }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("账号")
                        .font(.title2.weight(.semibold))
                    Text("公司身份与当前登录会话。")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                VStack(alignment: .leading, spacing: 0) {
                    DetailRow(label: "用户名", value: model.userName.isEmpty ? "未知" : model.userName)
                    Divider()
                    DetailRow(label: "邮箱", value: model.sessionEmail)
                    Divider()
                    DetailRow(label: "登录状态", value: model.sessionPhase == .signedIn ? "已登录" : "未登录")
                    Divider()
                    DetailRow(label: "设备状态", value: deviceStatusLabel)
                    Divider()
                    DetailRow(label: "会话存储", value: "macOS Keychain")
                }
                .padding(14)
                .background(
                    RoundedRectangle(cornerRadius: 10)
                        .fill(Color(nsColor: .controlBackgroundColor))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 10)
                        .stroke(Color(nsColor: .separatorColor), lineWidth: 1)
                )

                InfoBanner(
                    style: .info,
                    text: "退出登录会断开当前隧道并清除本机会话，但不会删除已注册的设备。"
                )

                Button("退出登录", role: .destructive) {
                    confirmingLogout = true
                }
                .controlSize(.large)
                .disabled(model.busy)

                Text("登录凭据由公司统一身份提供，客户端不保存账号密码。")
                    .font(.caption)
                    .foregroundStyle(.tertiary)
            }
            .frame(maxWidth: 760, alignment: .leading)
            .padding(24)
        }
        .navigationTitle("账号")
        .alert("退出登录？", isPresented: $confirmingLogout) {
            Button("取消", role: .cancel) {}
            Button("退出登录", role: .destructive) {
                model.logout()
            }
        } message: {
            Text("当前隧道会立即断开，下次使用需要重新完成公司账号登录。")
        }
    }
}
