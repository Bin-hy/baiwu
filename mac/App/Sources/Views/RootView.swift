import AppKit
import SwiftUI

struct RootView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        Group {
            switch model.sessionPhase {
            case .restoring:
                restoringView
            case .signedOut:
                LoginView()
            case .signedIn:
                MainShellView()
            }
        }
        .frame(minWidth: 960, minHeight: 640)
        .background(Color(nsColor: .windowBackgroundColor))
        .animation(.easeInOut(duration: 0.18), value: model.sessionPhase)
    }

    private var restoringView: some View {
        VStack(spacing: 16) {
            Image(systemName: "shield.lefthalf.filled")
                .font(.system(size: 30, weight: .medium))
                .foregroundStyle(.white)
                .frame(width: 62, height: 62)
                .background(Color.accentColor, in: RoundedRectangle(cornerRadius: 16))
            Text("BinERP")
                .font(.title2.weight(.semibold))
            ProgressView("正在恢复会话…")
                .controlSize(.small)
            if !model.message.isEmpty {
                Text(model.message)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}
