import Foundation

enum AppConfig {
    static var defaultBaseURL: String {
        let raw = Bundle.main.object(forInfoDictionaryKey: "BinERPBaseURL") as? String ?? ""
        let value = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        return value.isEmpty ? "http://127.0.0.1:8080" : value.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    }

    static var updateFeed: String {
        (Bundle.main.object(forInfoDictionaryKey: "BinERPUpdateFeed") as? String ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
    }

    static var updateAssetName: String {
        let raw = Bundle.main.object(forInfoDictionaryKey: "BinERPUpdateAssetName") as? String ?? ""
        let value = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        return value.isEmpty ? "BinERP-macos-universal.pkg" : value
    }

    static var version: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0.0.0"
    }

    static func isDefaultServer(_ value: String) -> Bool {
        value.trimmingCharacters(in: CharacterSet(charactersIn: "/")) == defaultBaseURL
    }
}
