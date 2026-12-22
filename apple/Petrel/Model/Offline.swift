import Foundation

/// Mail kept on this device, so the app shows it without a connection:
/// the mailboxes, each folder's first page and the messages opened, as the
/// server last answered. Kept in Caches, per server; signing out clears it.
enum Offline {
    /// How many opened messages are kept; the oldest go first.
    static let maxMessages = 300

    private static var root: URL {
        FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0].appending(path: "Offline", directoryHint: .isDirectory)
    }

    private static func file(_ server: URL, _ name: String) -> URL {
        let safe = { (s: String) in String(s.map { $0.isLetter || $0.isNumber || "._-".contains($0) ? $0 : "_" }) }
        return root.appending(path: safe(server.host() ?? "server"), directoryHint: .isDirectory).appending(path: safe(name) + ".json")
    }

    static func save(_ data: Data, server: URL, name: String) {
        let url = file(server, name)
        Task.detached(priority: .utility) {
            let fm = FileManager.default
            try? fm.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            if name.hasPrefix("msg-") { prune(url.deletingLastPathComponent()) }
        }
    }

    static func load(server: URL, name: String) -> Data? {
        try? Data(contentsOf: file(server, name))
    }

    /// Everything kept, as on signing out.
    static func clear() {
        try? FileManager.default.removeItem(at: root)
        try? FileManager.default.removeItem(at: outboxFile)
    }

    /// Messages written without a connection, waiting to be sent. Kept
    /// apart from Caches, which the system may empty.
    static var outboxFile: URL {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appending(path: "Outbox.json")
    }

    static func loadOutbox() -> [PetrelAPI.Outgoing] {
        (try? Data(contentsOf: outboxFile)).flatMap { try? JSONDecoder().decode([PetrelAPI.Outgoing].self, from: $0) } ?? []
    }

    static func saveOutbox(_ list: [PetrelAPI.Outgoing]) {
        let url = outboxFile
        if list.isEmpty { try? FileManager.default.removeItem(at: url); return }
        try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? JSONEncoder().encode(list).write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    private static func prune(_ dir: URL) {
        let fm = FileManager.default
        guard let files = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: [.contentModificationDateKey]) else { return }
        let msgs = files.filter { $0.lastPathComponent.hasPrefix("msg-") }
        guard msgs.count > maxMessages else { return }
        let date = { (u: URL) in (try? u.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast }
        for u in msgs.sorted(by: { date($0) < date($1) }).prefix(msgs.count - maxMessages) { try? fm.removeItem(at: u) }
    }
}

extension Folder {
    /// The name its list is kept under.
    var offlineName: String {
        switch self {
        case .role(let r): "list-role-" + r
        case .mailbox(let a, let id, _): "list-box-\(a)-" + id
        case .label(_, let k): "list-label-" + k
        }
    }
}
