import Foundation
import Security

/// The app's server and session cookies, kept in the keychain group the app
/// shares with its extensions: the share extension sends mail with them
/// without a sign-in of its own.
struct ShareSession: Codable, Sendable {
    struct Cookie: Codable, Sendable {
        let name, value, domain, path: String
        let secure: Bool
    }
    let server: String
    let cookies: [Cookie]

    private static var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: "dev.unfield.petrel.share",
         kSecAttrAccount as String: "session",
         kSecAttrAccessGroup as String: InboxSnapshot.group]
    }

    /// Keeps the session the app has now for the server.
    static func save(server: URL) {
        #if os(iOS)
        let host = server.host() ?? ""
        let cookies = (HTTPCookieStorage.shared.cookies ?? [])
            .filter { host.hasSuffix($0.domain.trimmingCharacters(in: CharacterSet(charactersIn: "."))) }
            .map { Cookie(name: $0.name, value: $0.value, domain: $0.domain, path: $0.path, secure: $0.isSecure) }
        guard !cookies.isEmpty, let data = try? JSONEncoder().encode(ShareSession(server: server.absoluteString, cookies: cookies)) else { return }
        let set: [String: Any] = [kSecValueData as String: data, kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock]
        if SecItemUpdate(query as CFDictionary, set as CFDictionary) == errSecItemNotFound {
            SecItemAdd(query.merging(set) { $1 } as CFDictionary, nil)
        }
        #endif
    }

    static func clear() {
        SecItemDelete(query as CFDictionary)
    }

    /// The kept session, its cookies put into this process's storage.
    static func restore() -> URL? {
        var q = query
        q[kSecReturnData as String] = true
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data,
              let s = try? JSONDecoder().decode(ShareSession.self, from: data), let url = URL(string: s.server) else { return nil }
        for c in s.cookies {
            var props: [HTTPCookiePropertyKey: Any] = [.name: c.name, .value: c.value, .domain: c.domain, .path: c.path]
            if c.secure { props[.secure] = "TRUE" }
            if let cookie = HTTPCookie(properties: props) { HTTPCookieStorage.shared.setCookie(cookie) }
        }
        return url
    }
}
