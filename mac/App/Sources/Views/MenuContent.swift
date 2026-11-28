import AppKit
import SwiftUI

struct MenuContent: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        Text(model.statusText)
        if !model.connectionDetail.isEmpty {
            Text(model.connectionDetail)
        }
        if !model.message.isEmpty && model.message != model.statusText {
            Text(model.message)
        }
        Text(model.accountText)
        Divider()

        Button("打开主窗口") {
            MainWindowBridge.shared.show()
        }

        if let update = model.updateInfo {
            Button("发现新版本 v\(update.version)…") {
                model.requestedSection = .home
                MainWindowBridge.shared.show()
            }
        }

        Button("登录公司账号…") {
            MainWindowBridge.shared.show()
        }
        .disabled(model.busy || model.loggedIn)

        Button("退出登录") {
            model.logout()
        }
        .disabled(model.busy || !model.loggedIn)

        Divider()

        Button(model.running ? "断开公司网络" : "连接公司网络") {
            if model.running {
                model.disconnect()
            } else {
                model.connect()
            }
        }
        .disabled(model.busy || !model.loggedIn || !model.helperInstalled)

        Button("刷新状态") {
            Task { await model.refreshNow() }
        }

        Button("设置…") {
            model.requestedSection = .settings
            MainWindowBridge.shared.show()
        }
        .disabled(!model.loggedIn)

        Divider()
        Text(model.helperInstalled ? "Helper 已安装" : "Helper 未安装")
        Button("退出 BinERP") {
            NSApp.terminate(nil)
        }
    }
}
