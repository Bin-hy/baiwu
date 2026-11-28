import SwiftUI

struct ConnectionStatusBadge: View {
    let state: ConnectionState

    private var color: Color {
        switch state {
        case .connected: return .green
        case .connecting, .syncing, .helperMissing: return .orange
        case .disabled, .revoked: return .red
        case .signedOut, .disconnected: return .secondary
        }
    }

    private var symbol: String {
        switch state {
        case .connected: return "checkmark.circle.fill"
        case .connecting, .syncing: return "arrow.triangle.2.circlepath"
        case .helperMissing: return "wrench.and.screwdriver"
        case .disabled, .revoked: return "xmark.shield"
        case .signedOut: return "person.crop.circle.badge.questionmark"
        case .disconnected: return "shield"
        }
    }

    var body: some View {
        Label(state.title, systemImage: symbol)
            .font(.caption.weight(.semibold))
            .foregroundStyle(color)
            .padding(.horizontal, 9)
            .padding(.vertical, 4)
            .background(color.opacity(0.11), in: Capsule())
            .accessibilityLabel("连接状态：\(state.title)")
    }
}
