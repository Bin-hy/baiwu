import Foundation

enum TimeFormat {
    private static let timestampFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = "yyyy/MM/dd HH:mm:ss"
        return formatter
    }()

    static func timestamp(_ epoch: Int64?) -> String {
        guard let epoch, epoch > 0 else { return "—" }
        return timestampFormatter.string(from: Date(timeIntervalSince1970: TimeInterval(epoch)))
    }

    static func relative(_ epoch: Int64?) -> String {
        guard let epoch, epoch > 0 else { return "从未" }
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.unitsStyle = .short
        return formatter.localizedString(
            for: Date(timeIntervalSince1970: TimeInterval(epoch)),
            relativeTo: Date()
        )
    }
}
