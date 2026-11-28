import AppKit
import SwiftUI

struct SettingsView: View {
    @EnvironmentObject private var model: AppModel
    @State private var serverURL = ""
    @State private var error = ""
    @State private var saved = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            VStack(alignment: .leading, spacing: 4) {
                Text("BinERP")
                    .font(.title2.weight(.semibold))
                Text("企业网络客户端设置")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }

            GroupBox("控制面") {
                VStack(alignment: .leading, spacing: 10) {
                    TextField("https://binerp.example.com", text: $serverURL)
                        .textFieldStyle(.roundedBorder)
                    Text("修改服务地址会使当前登录失效，需要重新登录。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    HStack {
                        Button("保存") {
                            error = ""
                            saved = ""
                            if let issue = model.updateServerURL(serverURL) {
                                error = issue
                            } else {
                                saved = "已保存"
                                serverURL = model.serverURL
                            }
                        }
                        Spacer()
                        if !error.isEmpty {
                            Text(error).font(.caption).foregroundStyle(.red)
                        } else if !saved.isEmpty {
                            Text(saved).font(.caption).foregroundStyle(.green)
                        }
                    }
                }
                .padding(6)
            }

            GroupBox("Helper") {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(model.helperInstalled ? Color.green : Color.orange)
                            .frame(width: 8, height: 8)
                        Text(model.helperInstalled ? "已安装并运行" : "未安装或未启动")
                        Spacer()
                        Button("刷新") {
                            Task { await model.refreshNow() }
                        }
                        .controlSize(.small)
                    }
                    Text("Socket：/var/run/binerp-helper.sock")
                        .font(.caption.monospaced())
                        .foregroundStyle(.secondary)
                    Text("安装或升级 Helper 需要在终端执行交付包中的 install-helper.sh，并使用管理员权限。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                .padding(6)
            }

            GroupBox("当前账号") {
                VStack(alignment: .leading, spacing: 6) {
                    Text(model.accountText)
                    if !model.deviceStatus.isEmpty && model.deviceStatus != "active" {
                        Text(model.deviceStatus == "disabled" ? "设备已被禁用" : "设备已被撤销")
                            .font(.caption)
                            .foregroundStyle(.red)
                    }
                    if !model.connectionDetail.isEmpty {
                        Text(model.connectionDetail)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                .padding(6)
            }

            Spacer()
        }
        .padding(22)
        .frame(width: 480, height: 430, alignment: .topLeading)
        .onAppear {
            serverURL = model.serverURL
        }
    }
}
