import AppKit
import SwiftUI

@main
struct BinERPApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = AppModel.shared

    var body: some Scene {
        MenuBarExtra("BinERP", systemImage: model.running ? "lock.shield.fill" : "lock.shield") {
            MenuContent()
                .environmentObject(model)
        }
        .menuBarExtraStyle(.menu)
    }
}
