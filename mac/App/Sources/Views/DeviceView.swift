import AppKit
import SwiftUI

struct DeviceView: View {
    @EnvironmentObject private var model: AppModel

    private var statusLabel: String {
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
                    Text("当前设备")
                        .font(.title2.weight(.semibold))
                    Text("这台 Mac 在 BinERP 中的注册与凭据信息。")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                HStack(spacing: 12) {
                    ConnectionStatusBadge(state: model.connectionState)
                    Text("设备状态：\(statusLabel)")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                if let notice = model.primaryNotice {
                    InfoBanner(style: .warning, text: notice)
                }

                card(title: "设备") {
                    DetailRow(label: "设备名称", value: model.deviceName)
                    Divider()
                    DetailRow(label: "设备 ID", value: model.deviceIDDisplay, monospaced: true)
                    Divider()
                    DetailRow(label: "平台", value: "macOS")
                    Divider()
                    DetailRow(label: "设备身份", value: "Keychain · P-256")
                    Divider()
                    DetailRow(label: "状态", value: statusLabel)
                }

                card(title: "网络与地址") {
                    DetailRow(label: "所属网络", value: model.networkDisplayName)
                    Divider()
                    DetailRow(label: "虚拟 IP", value: model.virtualIP.isEmpty ? "—" : model.virtualIP, monospaced: true)
                    Divider()
                    DetailRow(
                        label: "网络 ID",
                        value: model.lastNetworkID ?? "—",
                        monospaced: true
                    )
                }

                card(title: "凭据") {
                    DetailRow(
                        label: "凭据 ID",
                        value: model.credentialID ?? "—",
                        monospaced: true
                    )
                    Divider()
                    DetailRow(
                        label: "到期时间",
                        value: TimeFormat.timestamp(model.credentialExpiresAt)
                    )
                    Divider()
                    DetailRow(
                        label: "最近在线",
                        value: TimeFormat.relative(model.lastSeenAt)
                    )
                    Divider()
                    DetailRow(
                        label: "最后心跳",
                        value: TimeFormat.timestamp(model.lastSeenAt)
                    )
                }

                Text("设备由公司账号自动注册。切换网络、修改 IP 或轮换凭据请联系管理员。")
                    .font(.caption)
                    .foregroundStyle(.tertiary)
            }
            .frame(maxWidth: 820, alignment: .leading)
            .padding(24)
        }
        .navigationTitle("设备")
    }

    private func card<Content: View>(title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
                .font(.headline)
            VStack(spacing: 0) {
                content()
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
        }
    }
}
