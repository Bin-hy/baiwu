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
            BrandMarkView(size: 62, radius: 16)
            Text("百务")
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
