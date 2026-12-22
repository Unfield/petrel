import Foundation

// The shapes Petrel's mail API sends (internal/app/views.go). Go writes
// empty lists as null, so lists are optional here and read through `?? []`.

struct Address: Codable, Hashable, Sendable {
    var name: String?
    var email: String

    var display: String {
        if let name, !name.isEmpty { return name }
        return email
    }
}

struct Mailbox: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let name: String
    let role: String
    let total: Int
    let unread: Int
    /// The full name on the server, such as "Work/Clients", which filters use.
    var path: String? = nil

    /// Its name in the app's language for the usual folders, as the sidebar
    /// shows them, else the server's.
    var title: String {
        role.isEmpty ? name : Folder.roles.first { $0.role == role }?.title ?? name
    }
}

struct Account: Codable, Hashable, Identifiable, Sendable {
    let id: Int
    let email: String
    let displayName: String
    let color: String?
    let mailboxes: [Mailbox]?
    let error: String?
    /// The names and addresses it sends as, with their signatures.
    var identities: [Identity]? = nil
    /// Set on a mailbox someone else shares with me.
    var shared: SharedFrom? = nil

    /// Mine, or shared with me to send from.
    var canSend: Bool { shared.map { $0.send != "none" } ?? true }
}

/// Whose a shared mailbox is and what I may do with it: send is "none",
/// "as" (as the mailbox) or "behalf" (on its owner's behalf).
struct SharedFrom: Codable, Hashable, Sendable {
    let owner: String
    let ownerMail: String
    let send: String
}

/// Text kept to insert while writing.
struct Template: Codable, Hashable, Identifiable, Sendable {
    let id: Int
    let name: String
    let subject: String
    let html: String
}

/// A name and address a mailbox sends as, with its signature (HTML).
struct Identity: Codable, Hashable, Identifiable, Sendable {
    let id: Int
    let accountId: Int
    let name: String
    let email: String
    let signature: String
    let `default`: Bool

    var display: String { name.isEmpty ? email : "\(name) <\(email)>" }
}

struct Summary: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let threadId: String
    let mailboxId: String
    let mailboxRole: String
    let accountId: Int
    let from: [Address]?
    let to: [Address]?
    let subject: String
    let preview: String
    let date: Date
    var seen: Bool
    var flagged: Bool
    let hasAttachment: Bool
    /// Its attachments' names, for chips in the list (IMAP mailboxes).
    var files: [String]? = nil
    /// The sender marked it high importance.
    var important: Bool? = nil
    /// Its labels' keywords, as the web app makes them.
    var keywords: [String]? = nil
    /// Pinned to the top of the inbox, as Outlook's Pin.
    var pinned: Bool? = nil
    /// Answered from this mailbox.
    var answered: Bool? = nil
    /// The inbox tab it belongs in: nil or empty for what people wrote.
    var category: String? = nil

    var sender: String { from?.first?.display ?? "?" }
    var widgetItem: InboxSnapshot.Item { InboxSnapshot.Item(id: id, sender: sender, subject: subject, date: date) }
}

/// A label the user made in the web app, with its colour.
struct MailLabel: Codable, Hashable, Identifiable, Sendable {
    let name: String
    let color: String
    var id: String { keyword }

    /// The keyword on the server, as the web app's keywordOf makes it.
    var keyword: String {
        String(name.trimmingCharacters(in: .whitespaces).lowercased().compactMap { c -> Character? in
            if c == " " { return "-" }
            if c.isASCII { return (c.isLetter || c.isNumber || "-_.".contains(c)) ? c : nil }
            return c
        })
    }
}

struct Attachment: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let name: String
    let type: String
    let size: Int64
    let cid: String?
    let inline: Bool
    let url: String
}

struct MessageBody: Codable, Hashable, Sendable {
    let html: String
    let plain: Bool
    let hasRemote: Bool
}

struct Message: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let accountId: Int
    let from: [Address]?
    let to: [Address]?
    let cc: [Address]?
    /// Only on my own messages, such as drafts.
    var bcc: [Address]? = nil
    let replyTo: [Address]?
    let subject: String
    let date: Date
    let body: MessageBody
    let attachments: [Attachment]?
    /// The sender marked it high importance.
    var important: Bool? = nil
    /// The sender asks for a read receipt, not answered yet.
    var receipt: Receipt? = nil
    /// How to leave the mailing list it came from (List-Unsubscribe).
    var unsubscribe: Unsubscribe? = nil
    /// The message is an emoji reaction (Gmail's kind) to the one it answers.
    var reaction: String? = nil
    /// The message says the one it answers was read (a read receipt).
    var readReceipt: Bool? = nil
    /// The receiving server's checks failed: the sender may be forged.
    var spoofed: Bool? = nil
    /// The sender looks like someone else, or is new.
    var caution: Caution? = nil
    /// The sender asks to vote between these (Outlook's voting buttons).
    var vote: [String]? = nil
    /// The votes so far, on a message I sent that asks for them.
    var poll: Poll? = nil
    /// OpenPGP: encrypted and read, waiting for the key, or signed.
    var pgp: PGPInfo? = nil

    struct Poll: Codable, Hashable, Sendable {
        let choices: [Choice]
        struct Choice: Codable, Hashable, Sendable {
            let name: String
            let voters: [Address]?
        }
    }

    struct Caution: Codable, Hashable, Sendable {
        /// impersonation, nameEmail, lookalike or first.
        let kind: String
        var known: String? = nil
    }
    /// The folder it is in: its ID, and its role ("" for a folder of the user's).
    var mailboxId: String? = nil
    var mailboxRole: String? = nil

    /// A calendar invitation (iTIP) in the message, with my answer so far.
    var invite: Invite? = nil

    struct Receipt: Codable, Hashable, Sendable { let to: String }
    struct Invite: Codable, Hashable, Sendable {
        let method: String
        let event: Event
        let part: String
        var status: String?
        var checked: Bool?
        var conflicts: [String]?

        struct Event: Codable, Hashable, Sendable {
            let title: String
            let start: Date
            let end: Date
            var allDay: Bool?
            var location: String?
            var organizer: Person?
        }
        struct Person: Codable, Hashable, Sendable { let email: String; var name: String? }
    }
    struct Unsubscribe: Codable, Hashable, Sendable { var url: String?; var mailto: String?; var oneClick: Bool? }

    var sender: String { from?.first?.display ?? "?" }
}

/// A sent message waiting for a reply ("remind me if there's no reply").
/// A message waiting to be sent at a set time.
struct ScheduledMail: Codable, Hashable, Identifiable, Sendable {
    let id: Int
    let accountId: Int
    let sendAt: Date
    let subject: String
    let recipients: String
    /// The last try's error, if sending failed.
    var error: String? = nil
}

/// An inbox tab, as Gmail sorts the inbox and the web shows it.
enum InboxTab: String, CaseIterable, Identifiable, Sendable {
    case primary, newsletters, notifications
    var id: Self { self }
    var title: String {
        switch self {
        case .primary: String(localized: "Primary")
        case .newsletters: String(localized: "Newsletters")
        // Gmail's short name: the whole word doesn't fit a phone's tab.
        case .notifications: String(localized: "Updates")
        }
    }
    var icon: String {
        switch self {
        case .primary: "tray"
        case .newsletters: "newspaper"
        case .notifications: "bell"
        }
    }
}

/// An event in one of the user's calendars, as the web's calendar shows it.
struct EventItem: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let account: Int
    let title: String
    let start: Date
    let end: Date
    let allDay: Bool
    var location: String? = nil
    var description: String? = nil
    var color: String? = nil
    var url: String? = nil
    var `repeat`: String? = nil
    var organizer: Address? = nil
    var attendees: [Attendee]? = nil
    /// The calendar it is in (account~path), and whether it marks me away.
    var calendar: String? = nil
    var away: Bool? = nil
    /// Minutes before the start a reminder goes off.
    var reminder: Int? = nil

    struct Attendee: Codable, Hashable, Sendable {
        var name: String?
        var email: String
        var status: String?
    }

    /// The day it starts on in the user's calendar: an all-day event's
    /// date is midnight UTC.
    var day: Date {
        if allDay {
            var utc = Calendar(identifier: .gregorian)
            utc.timeZone = TimeZone(identifier: "UTC")!
            return Calendar.current.date(from: utc.dateComponents([.year, .month, .day], from: start)) ?? start
        }
        return Calendar.current.startOfDay(for: start)
    }
}

/// A to-do in one of the user's calendars (VTODO), as the web app's
/// Tasks: keel keeps them beside the events.
struct TaskItem: Codable, Hashable, Identifiable, Sendable {
    let id: String
    let account: Int
    var title: String
    var note: String? = nil
    /// A date: midnight UTC.
    var due: Date? = nil
    var done: Bool
    /// The message it was made from, if any.
    var message: String? = nil

    /// The due day as the user's calendar shows it.
    var dueDay: Date? {
        guard let due else { return nil }
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        return Calendar.current.date(from: utc.dateComponents([.year, .month, .day], from: due))
    }
    var overdue: Bool { !done && (dueDay.map { $0 < Calendar.current.startOfDay(for: .now) } ?? false) }
}

struct FollowUp: Codable, Hashable, Identifiable, Sendable {
    let id: Int
    let accountId: Int
    let subject: String
    let recipients: String
    let sentAt: Date
    let dueAt: Date
    /// The time came and nobody answered.
    let due: Bool
    let sentId: String?
}

/// Which messages of a folder the list shows.
enum ListFilter: String, CaseIterable, Identifiable, Sendable {
    case all, unread, tome, flagged, attachments
    var id: Self { self }
    var title: String {
        switch self {
        case .all: String(localized: "All")
        case .unread: String(localized: "Unread")
        case .tome: String(localized: "To Me")
        case .flagged: String(localized: "Starred")
        case .attachments: String(localized: "With Attachments")
        }
    }
    var icon: String {
        switch self {
        case .all: "tray"
        case .unread: "envelope.badge"
        case .tome: "person.crop.circle"
        case .flagged: "star"
        case .attachments: "paperclip"
        }
    }
    /// The list's query parameter, none for all.
    var query: String? { self == .all ? nil : rawValue }
}

struct ListResult: Codable, Sendable {
    let messages: [Summary]?
    /// The inbox's pinned messages, on its first page without a search.
    var pinned: [Summary]? = nil
    let total: Int
    let errors: [String]?
}

/// What the list shows: a role across all mailboxes, or one folder.
enum Folder: Hashable, Sendable {
    case role(String)
    case mailbox(account: Int, id: String, name: String)
    /// A label's messages across all mailboxes, as the web shows them.
    case label(name: String, keyword: String)

    static var roles: [(role: String, title: String, icon: String)] { [
        ("inbox", String(localized: "Inbox"), "tray"),
        ("starred", String(localized: "Starred"), "star"),
        ("snoozed", String(localized: "Snoozed"), "clock"),
        ("drafts", String(localized: "Drafts"), "doc"),
        ("sent", String(localized: "Sent"), "paperplane"),
        ("archive", String(localized: "Archive Folder", defaultValue: "Archive"), "archivebox"),
        ("junk", String(localized: "Junk"), "xmark.bin"),
        ("trash", String(localized: "Trash"), "trash"),
    ] }

    var title: String {
        switch self {
        case .role(let r): Folder.roles.first { $0.role == r }?.title ?? r.capitalized
        case .mailbox(_, _, let name): name
        case .label(let name, _): name
        }
    }

    var query: [URLQueryItem] {
        switch self {
        case .role(let r): [.init(name: "account", value: "all"), .init(name: "mailbox", value: r)]
        case .mailbox(let a, let id, _): [.init(name: "account", value: String(a)), .init(name: "mailbox", value: id)]
        case .label(_, let k): [.init(name: "account", value: "all"), .init(name: "mailbox", value: "label:" + k)]
        }
    }

    /// Whether a search here may look in all folders: not from Trash, Spam
    /// or Drafts, whose searches stay there.
    var searchesEverywhere: Bool {
        if case .role(let r) = self { return !["trash", "junk", "drafts"].contains(r) }
        return true
    }

    /// The query for a search in every folder but Trash and Spam, of this
    /// folder's mailbox (or all of them).
    var everywhereQuery: [URLQueryItem] {
        if case .mailbox(let a, _, _) = self { return [.init(name: "account", value: String(a)), .init(name: "mailbox", value: "all")] }
        return [.init(name: "account", value: "all"), .init(name: "mailbox", value: "all")]
    }
}

/// Several actions in one click, as the web's Quick Steps (Outlook's):
/// mark read, star, label, then move (archive, trash, inbox, junk or a
/// folder's ID).
/// A colour for messages in the list, as Outlook's conditional formatting,
/// set on the web: from a sender, with words in the subject, or to me.
struct Highlight: Hashable, Sendable {
    var color: String
    var from: String?
    var subject: String?
    var toMe = false
}

struct QuickStep: Hashable, Sendable {
    var name: String
    var read = false
    var star = false
    var label: String?
    var move: String?
}

/// What Petrel made of a message's OpenPGP.
struct PGPInfo: Codable, Hashable, Sendable {
    var encrypted = false
    var decrypted = false
    /// The user's keys must be unlocked to read it.
    var locked = false
    var error: String?
    var signature: Signature?

    struct Signature: Codable, Hashable, Sendable {
        /// good, bad, or unknown (a key Petrel doesn't have).
        let status: String
        var email: String?
    }
}
