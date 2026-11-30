import AppKit
import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var model: AppModel
    let onOpenSettings: () -> Void

    private var actionableMessage: String? {
        guard !model.busy, model.helperInstalled, model.trustMismatch == nil else { return nil }
        let message = model.message
        let routine = ["", "未连接", "已连接", "正在同步路由…", "登录成功"]
        guard !routine.contains(message), message != model.statusText else { return nil }
        return message
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("VPN 连接")
                        .font(.title2.weight(.semibold))
                    Text("查看当前网络状态，连接或断开公司网络。")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }

                connectionCard

                if let installed = model.installedUpdateVersion {
                    InfoBanner(
                        style: .success,
                        text: "已更新到 v\(installed)（当前运行 \(AppConfig.version)）",
                        actionTitle: "重启应用",
                        action: { model.relaunch() }
                    )
                }

                if let update = model.updateInfo {
                    HStack(alignment: .top, spacing: 8) {
                        InfoBanner(
                            style: .info,
                            text: "发现新版本 v\(update.version)（当前 \(AppConfig.version)）",
                            actionTitle: model.downloadingUpdate ? "下载中…" : "下载更新",
                            action: { model.downloadUpdate() }
                        )
                        Button("稍后") {
                            model.skipUpdate()
                        }
                        .buttonStyle(.link)
                        .font(.callout)
                    }
                }

                if let updateError = model.updateError {
                    InfoBanner(style: .error, text: "更新下载失败：\(updateError)")
                }

                if let notice = model.primaryNotice {
                    InfoBanner(style: .warning, text: notice)
                } else if let message = actionableMessage {
                    InfoBanner(style: .error, text: message)
                }

                if let mismatch = model.trustMismatch {
                    InfoBanner(
                        style: .warning,
                        text: "\(mismatch.message) 后端：\(mismatch.origin)",
                        actionTitle: "信任并重连",
                        action: { model.trustCurrentBackend() }
                    )
                } else if !model.helperInstalled {
                    InfoBanner(
                        style: .warning,
                        text: "百务 Helper 未安装，当前无法建立隧道。",
                        actionTitle: "前往设置",
                        action: onOpenSettings
                    )
                }

                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 175), spacing: 12)],
                    alignment: .leading,
                    spacing: 12
                ) {
                    MetricTile(
                        title: "所属网络",
                        value: model.networkDisplayName,
                        detail: model.lastNetworkID == nil ? "等待管理员分配" : "由控制面分配",
                        systemImage: "network"
                    )
                    MetricTile(
                        title: "虚拟 IP",
                        value: model.virtualIP.isEmpty ? "—" : model.virtualIP,
                        detail: "utun 隧道地址",
                        systemImage: "point.3.connected.trianglepath.dotted"
                    )
                    MetricTile(
                        title: "凭据到期",
                        value: TimeFormat.timestamp(model.credentialExpiresAt),
                        detail: model.credentialID == nil ? "尚无凭据" : "重新连接自动续签",
                        systemImage: "key.horizontal"
                    )
                    MetricTile(
                        title: "最近在线",
                        value: TimeFormat.relative(model.lastSeenAt),
                        detail: TimeFormat.timestamp(model.lastSeenAt),
                        systemImage: "clock"
                    )
                }

                helperFooter
            }
            .frame(maxWidth: 1040, alignment: .leading)
            .padding(24)
        }
        .navigationTitle("首页")
    }

    private var connectionCard: some View {
        HStack(alignment: .center, spacing: 20) {
            VStack(alignment: .leading, spacing: 8) {
                ConnectionStatusBadge(state: model.connectionState)
                Text(model.connectionDetail.isEmpty ? "尚未接入公司网络" : model.connectionDetail)
                    .font(.headline)
                    .lineLimit(2)
                Text(model.statusText)
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }

            Spacer(minLength: 12)

            if model.busy {
                ProgressView()
                    .controlSize(.small)
                    .frame(width: 130)
            } else if model.running {
                Button("断开公司网络", role: .destructive) {
                    model.disconnect()
                }
                .buttonStyle(.bordered)
                .controlSize(.large)
            } else {
                Button("连接公司网络") {
                    model.connect()
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .disabled(!model.helperInstalled || model.deviceStatus != "active")
            }
        }
        .padding(18)
        .background(
            RoundedRectangle(cornerRadius: 12)
                .fill(Color(nsColor: .controlBackgroundColor))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 12)
                .stroke(Color(nsColor: .separatorColor), lineWidth: 1)
        )
    }

    private var helperFooter: some View {
        HStack(spacing: 8) {
            Image(systemName: model.helperInstalled ? "checkmark.seal" : "wrench.and.screwdriver")
                .foregroundStyle(model.helperInstalled ? .green : .orange)
            Text(model.helperInstalled ? "Helper 已就绪" : "Helper 未安装")
                .font(.callout)
            if let version = model.helperVersion {
                Text(version)
                    .font(.system(.caption, design: .monospaced))
                    .foregroundStyle(.secondary)
            }
            Spacer()
            Button("管理 Helper") {
                onOpenSettings()
            }
            .buttonStyle(.link)
            .font(.callout)
        }
        .padding(.top, 2)
    }
}
