import Foundation

enum SessionPhase: Equatable {
    case restoring
    case signedOut
    case signedIn
}

enum AppSection: String, CaseIterable, Identifiable, Hashable {
    case home
    case device
    case account
    case settings

    var id: String { rawValue }

    var title: String {
        switch self {
        case .home: return "首页"
        case .device: return "设备"
        case .account: return "账号"
        case .settings: return "设置"
        }
    }

    var systemImage: String {
        switch self {
        case .home: return "house"
        case .device: return "laptopcomputer"
        case .account: return "person.crop.circle"
        case .settings: return "gearshape"
        }
    }
}
