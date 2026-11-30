import AppKit
import SwiftUI

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var mainWindowController: MainWindowController?

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.regular)
        let controller = MainWindowController(model: AppModel.shared)
        mainWindowController = controller
        MainWindowBridge.shared.show()
    }

    func applicationDidBecomeActive(_ notification: Notification) {
        AppModel.shared.checkInstalledVersion()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        false
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        MainWindowBridge.shared.show()
        return false
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        MainWindowBridge.shared.markTerminating()
        return .terminateNow
    }
}

@MainActor
final class MainWindowController: NSWindowController {
    init(model: AppModel) {
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 1180, height: 760),
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        window.title = "百务"
        window.identifier = NSUserInterfaceItemIdentifier("BinERP.MainWindow")
        window.contentMinSize = NSSize(width: 960, height: 640)
        window.isReleasedWhenClosed = false
        window.isRestorable = false
        window.tabbingMode = .disallowed
        window.collectionBehavior.insert(.fullScreenPrimary)
        window.contentViewController = NSHostingController(
            rootView: RootView().environmentObject(model)
        )
        if !window.setFrameUsingName("BinERP.MainWindow") || !isFrameOnScreen(window.frame) {
            window.center()
            window.saveFrame(usingName: "BinERP.MainWindow")
        }
        window.setFrameAutosaveName("BinERP.MainWindow")
        super.init(window: window)
        MainWindowBridge.shared.install(window)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }
}

private func isFrameOnScreen(_ frame: NSRect) -> Bool {
    NSScreen.screens.contains { screen in
        let visible = screen.visibleFrame.intersection(frame)
        return visible.width >= 160 && visible.height >= 160
    }
}
