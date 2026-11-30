import CryptoKit
import Foundation

struct ClientRuntimeConfig: Decodable {
    let productName: String?
    let updateFeed: String?
    let updateAssetName: String?
    let updateAssets: [String: String]?
    let minimumSupportedVersion: String?

    enum CodingKeys: String, CodingKey {
        case productName = "product_name"
        case updateFeed = "update_feed"
        case updateAssetName = "update_asset_name"
        case updateAssets = "update_assets"
        case minimumSupportedVersion = "minimum_supported_version"
    }
}

struct UpdateInfo: Equatable {
    let version: String
    let downloadURL: URL
    let checksumURL: URL?
    let releaseURL: URL?
    let notes: String?
}

enum UpdateService {
    static func fetchClientConfig(baseURL: String) async -> ClientRuntimeConfig? {
        guard let url = URL(string: baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/api/client/config") else {
            return nil
        }
        var request = URLRequest(url: url)
        request.timeoutInterval = 10
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        guard let (data, response) = try? await URLSession.shared.data(for: request),
              let http = response as? HTTPURLResponse, http.statusCode == 200 else {
            return nil
        }
        return try? JSONDecoder().decode(ClientRuntimeConfig.self, from: data)
    }

    static func macOSAssetName(runtime: ClientRuntimeConfig?) -> String {
        let configured = runtime?.updateAssets?["macos"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !configured.isEmpty {
            return configured
        }
        let legacy = runtime?.updateAssetName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return legacy.isEmpty ? AppConfig.updateAssetName : legacy
    }

    static func checkLatest(feed: String, assetName: String, checksumName: String) async -> UpdateInfo? {
        let feed = feed.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !feed.isEmpty, let url = URL(string: feed) else { return nil }
        var request = URLRequest(url: url)
        request.timeoutInterval = 15
        request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        guard let (data, response) = try? await URLSession.shared.data(for: request),
              let http = response as? HTTPURLResponse, http.statusCode == 200 else {
            return nil
        }
        guard let release = try? JSONDecoder().decode(GitHubRelease.self, from: data),
              !release.tagName.isEmpty else {
            return nil
        }
        let version = release.tagName.trimmingCharacters(in: CharacterSet(charactersIn: "vV"))
        guard let asset = release.assets.first(where: { $0.name == assetName })
            ?? release.assets.first(where: { $0.name.lowercased().hasSuffix(".pkg") }),
              let downloadURL = URL(string: asset.browserDownloadURL) else {
            return nil
        }
        let checksumURL = release.assets.first(where: { $0.name == checksumName })
            .flatMap { URL(string: $0.browserDownloadURL) }
        guard let checksumURL else { return nil }
        return UpdateInfo(
            version: version,
            downloadURL: downloadURL,
            checksumURL: checksumURL,
            releaseURL: URL(string: release.htmlURL),
            notes: release.body?.trimmingCharacters(in: .whitespacesAndNewlines)
        )
    }

    static func verifySHA256(data: Data, expected: String) -> Bool {
        let digest = SHA256.hash(data: data)
        let actual = digest.map { String(format: "%02x", $0) }.joined()
        return actual.caseInsensitiveCompare(expected.trimmingCharacters(in: .whitespacesAndNewlines)) == .orderedSame
    }

    static func isNewer(_ candidate: String, than current: String) -> Bool {
        let candidateParts = numericParts(candidate)
        let currentParts = numericParts(current)
        let count = max(candidateParts.count, currentParts.count)
        for index in 0..<count {
            let left = index < candidateParts.count ? candidateParts[index] : 0
            let right = index < currentParts.count ? currentParts[index] : 0
            if left != right {
                return left > right
            }
        }
        return false
    }

    private static func numericParts(_ value: String) -> [Int] {
        value
            .trimmingCharacters(in: CharacterSet(charactersIn: "vV"))
            .split(separator: ".")
            .map { part in
                let digits = part.prefix { $0.isNumber }
                return Int(digits) ?? 0
            }
    }
}

private struct GitHubRelease: Decodable {
    let tagName: String
    let htmlURL: String
    let body: String?
    let assets: [GitHubAsset]

    enum CodingKeys: String, CodingKey {
        case body, assets
        case tagName = "tag_name"
        case htmlURL = "html_url"
    }
}

private struct GitHubAsset: Decodable {
    let name: String
    let browserDownloadURL: String

    enum CodingKeys: String, CodingKey {
        case name
        case browserDownloadURL = "browser_download_url"
    }
}
