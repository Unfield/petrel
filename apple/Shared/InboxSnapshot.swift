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

/// The next events the app last saw, for the Up Next widget, kept the same
/// way as the inbox.
struct AgendaSnapshot: Codable, Sendable {
    struct Item: Codable, Hashable, Sendable, Identifiable {
        let id: String
        let title: String
        let start: Date
        let end: Date
        let allDay: Bool
        var location: String?
        var color: String?
        /// The day it is on in the user's calendar (all-day ones are
        /// midnight UTC).
        var day: Date {
            guard allDay else { return Calendar.current.startOfDay(for: start) }
            var utc = Calendar(identifier: .gregorian)
            utc.timeZone = TimeZone(identifier: "UTC")!
            return Calendar.current.date(from: utc.dateComponents([.year, .month, .day], from: start)) ?? start
        }
        /// When it is over, in the user's calendar.
        var over: Date {
            guard allDay else { return end }
            return Calendar.current.date(byAdding: .day, value: max(1, Calendar.current.dateComponents([.day], from: start, to: end).day ?? 1), to: day) ?? end
        }
    }
    var items: [Item]
    var updated: Date

    private static var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: "dev.unfield.petrel.widget",
         kSecAttrAccount as String: "agendaSnapshot",
         kSecAttrAccessGroup as String: InboxSnapshot.group]
    }
    static let placeholder = AgendaSnapshot(items: [
        Item(id: "1", title: "Standup", start: .now.addingTimeInterval(1800), end: .now.addingTimeInterval(3600), allDay: false, location: "Raum 2", color: "#3b6cf6"),
        Item(id: "2", title: "Lunch with Lena", start: .now.addingTimeInterval(4 * 3600), end: .now.addingTimeInterval(5 * 3600), allDay: false, location: "Café Nord", color: "#0f9d8f"),
        Item(id: "3", title: "Project review", start: .now.addingTimeInterval(26 * 3600), end: .now.addingTimeInterval(27 * 3600), allDay: false, color: "#e8590c"),
    ], updated: .now)

    static func load() -> AgendaSnapshot? {
        var q = query
        q[kSecReturnData as String] = true
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return try? JSONDecoder().decode(AgendaSnapshot.self, from: data)
    }

    /// The events still to come or going on at a time.
    func upcoming(at date: Date) -> [Item] { items.filter { $0.over > date } }

    func save() {
        #if os(iOS)
        if let old = Self.load(), old.items == items { return }
        guard let data = try? JSONEncoder().encode(self) else { return }
        let set: [String: Any] = [kSecValueData as String: data, kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock]
        if SecItemUpdate(Self.query as CFDictionary, set as CFDictionary) == errSecItemNotFound {
            SecItemAdd(Self.query.merging(set) { $1 } as CFDictionary, nil)
        }
        WidgetCenter.shared.reloadTimelines(ofKind: "agenda")
        #endif
    }

    /// Opens the calendar in the app.
    static let calendarURL = URL(string: "petrel://calendar")!
}
