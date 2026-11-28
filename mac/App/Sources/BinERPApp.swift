import AppKit
import SwiftUI

struct MenuContent: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.openWindow) private var openWindow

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

        Button("登录公司账号") {
            model.login()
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
            Task {
                await model.refreshNow()
            }
        }

        Button("设置…") {
            openWindow(id: "settings")
        }

        Divider()
        Text(model.helperInstalled ? "Helper 已安装" : "Helper 未安装")
        Button("退出") {
            NSApplication.shared.terminate(nil)
        }
    }
}

@main
struct BinERPApp: App {
    @StateObject private var model = AppModel()

    var body: some Scene {
        MenuBarExtra("BinERP", systemImage: model.running ? "lock.shield.fill" : "lock.shield") {
            MenuContent()
                .environmentObject(model)
        }
        .menuBarExtraStyle(.menu)

        Window("BinERP 设置", id: "settings") {
            SettingsView()
                .environmentObject(model)
        }
        .defaultSize(width: 480, height: 380)
        .windowResizability(.contentSize)
    }
}
