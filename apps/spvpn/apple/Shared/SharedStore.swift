// Files shared by the app and the packet tunnel extension.
// With the App Group (signed builds) both use the group container; without
// it (unsigned CI builds) each uses its own Application Support folder.
import Foundation

enum SharedStore {
    /// App Group id from Info.plist (build setting SPVPN_APP_GROUP).
    static var groupID: String? {
        guard let g = Bundle.main.object(forInfoDictionaryKey: "SPVPNAppGroup") as? String,
              !g.isEmpty, !g.hasPrefix("$(") else { return nil }
        return g
    }

    /// Folder for the peer state (keys and node token).
    static func stateDir() -> String {
        var base: URL
        if let g = groupID, let u = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: g) {
            base = u
        } else {
            base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        }
        let dir = base.appendingPathComponent("spvpn", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.path
    }

    static var osName: String {
        #if os(iOS)
        return "ios"
        #else
        return "macos"
        #endif
    }
}
