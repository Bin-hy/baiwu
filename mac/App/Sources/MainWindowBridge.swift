import AppKit

@MainActor
final class MainWindowBridge: NSObject, NSWindowDelegate {
    static let shared = MainWindowBridge()

    private weak var window: NSWindow?
    private var terminating = false

    var isVisible: Bool {
        window?.isVisible ?? false
    }

    func install(_ window: NSWindow) {
        self.window = window
        window.isReleasedWhenClosed = false
        window.delegate = self
    }

    func show() {
        NSApp.unhide(nil)
        NSApp.activate(ignoringOtherApps: true)
        guard let window else { return }
        if window.isMiniaturized {
            window.deminiaturize(nil)
        }
        window.makeKeyAndOrderFront(nil)
    }

    func hide() {
        window?.orderOut(nil)
    }

    func toggle() {
        if isVisible {
            hide()
        } else {
            show()
        }
    }

    func markTerminating() {
        terminating = true
    }

    func currentPresentationAnchor() -> NSWindow? {
        window
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        if terminating {
            return true
        }
        hide()
        return false
    }
}
