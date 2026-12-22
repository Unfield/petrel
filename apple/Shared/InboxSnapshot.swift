import Foundation
import Security
#if canImport(WidgetKit)
import WidgetKit
#endif

/// The unread inbox mail the app last saw, for the Home Screen widget:
/// the widget shows it without signing in or going online itself.
struct InboxSnapshot: Codable, Sendable {
    struct Item: Codable, Hashable, Sendable, Identifiable {
        let id: String
        let sender: String
        let subject: String
        let date: Date
    }
    var unread: Int
    var items: [Item]
    var updated: Date

    /// A keychain group app and widget share: the team's wildcard profile
    /// allows it, where an app group would need registering first.
    static let group = "VYGZ53L7LH.dev.unfield.petrel.shared"
    private static let key = "inboxSnapshot"

    private static var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: "dev.unfield.petrel.widget",
         kSecAttrAccount as String: key,
         kSecAttrAccessGroup as String: group]
    }
    static let placeholder = InboxSnapshot(unread: 3, items: [
        Item(id: "1", sender: "Lena Fischer", subject: "Wochenende in Hamburg?", date: .now),
        Item(id: "2", sender: "Skyline Travel", subject: "Flight confirmation", date: .now.addingTimeInterval(-3600)),
        Item(id: "3", sender: "Omar Haddad", subject: "Book club: December pick", date: .now.addingTimeInterval(-7200)),
    ], updated: .now)

    static func load() -> InboxSnapshot? {
        var q = query
        q[kSecReturnData as String] = true
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return try? JSONDecoder().decode(InboxSnapshot.self, from: data)
    }

    /// Keeps it for the widget and has the widget redraw, if it changed.
    func save() {
        #if os(iOS)
        if let old = Self.load(), old.unread == unread, old.items == items { return }
        guard let data = try? JSONEncoder().encode(self) else { return }
        let set: [String: Any] = [kSecValueData as String: data, kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock]
        if SecItemUpdate(Self.query as CFDictionary, set as CFDictionary) == errSecItemNotFound {
            SecItemAdd(Self.query.merging(set) { $1 } as CFDictionary, nil)
        }
        WidgetCenter.shared.reloadAllTimelines()
        #endif
    }

    /// Starts a new message in the app.
    static let composeURL = URL(string: "petrel://compose")!

    /// Opens a message in the app.
    static func link(_ id: String) -> URL {
        var c = URLComponents()
        c.scheme = "petrel"
        c.host = "open"
        c.queryItems = [URLQueryItem(name: "id", value: id)]
        return c.url!
    }
}
