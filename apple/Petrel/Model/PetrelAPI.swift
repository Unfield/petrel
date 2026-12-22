import Foundation
import WebKit

/// Talks to a Petrel server's JSON API with the app's own session, which
/// the server hands over after sign-in in the system's sign-in window.
struct PetrelAPI: Sendable {
    let server: URL

    enum Failure: LocalizedError {
        case signedOut
        case server(String)

        var errorDescription: String? {
            switch self {
            case .signedOut: String(localized: "Signed out")
            case .server(let msg): msg
            }
        }
    }

    private static let session: URLSession = {
        let config = URLSessionConfiguration.default
        config.httpCookieStorage = .shared
        config.httpCookieAcceptPolicy = .always
        return URLSession(configuration: config)
    }()

    private static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { decoder in
            let s = try decoder.singleValueContainer().decode(String.self)
            // Go writes fractional seconds only when there are some.
            return ISO8601DateFormatter.fractional.date(from: s) ?? ISO8601DateFormatter.plain.date(from: s) ?? .distantPast
        }
        return d
    }()

    // MARK: Requests

    private func request(_ path: String, query: [URLQueryItem] = [], method: String = "GET", body: (any Encodable)? = nil, raw: (data: Data, type: String)? = nil) async throws -> Data {
        var url = server.appending(path: path)
        if !query.isEmpty { url.append(queryItems: query) }
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try JSONEncoder().encode(body)
        } else if let raw {
            req.setValue(raw.type, forHTTPHeaderField: "Content-Type")
            req.httpBody = raw.data
        }
        let (data, res) = try await Self.session.data(for: req)
        guard let http = res as? HTTPURLResponse else { throw Failure.server(String(localized: "No answer")) }
        if http.statusCode == 401 || http.statusCode == 403 { throw Failure.signedOut }
        guard (200..<300).contains(http.statusCode) else {
            struct ErrorBody: Decodable { let message: String?; let error: String? }
            let msg = (try? JSONDecoder().decode(ErrorBody.self, from: data)).flatMap { $0.message ?? $0.error }
            throw Failure.server(msg ?? HTTPURLResponse.localizedString(forStatusCode: http.statusCode))
        }
        // A page instead of JSON means the session is gone: Petrel sent the sign-in page.
        if http.value(forHTTPHeaderField: "Content-Type")?.hasPrefix("text/html") == true { throw Failure.signedOut }
        return data
    }

    /// Follows Petrel's event stream and calls changed with the mailbox
    /// whenever new mail arrives or something changes there, until the
    /// stream ends or the task is cancelled.
    func events(_ changed: @MainActor (Int) async -> Void) async throws {
        var req = URLRequest(url: server.appending(path: "api/mail/events"))
        req.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        req.timeoutInterval = 3600
        let (bytes, res) = try await Self.session.bytes(for: req)
        guard let http = res as? HTTPURLResponse else { throw URLError(.badServerResponse) }
        if http.statusCode == 401 || http.statusCode == 403 { throw Failure.signedOut }
        guard http.statusCode == 200, http.mimeType == "text/event-stream" else { throw URLError(.badServerResponse) }
        struct Change: Decodable { let accountId: Int }
        var event = ""
        for try await line in bytes.lines {
            if line.hasPrefix("event:") {
                event = line.dropFirst(6).trimmingCharacters(in: .whitespaces)
            } else if line.hasPrefix("data:"), event == "change" {
                if let c = try? JSONDecoder().decode(Change.self, from: Data(line.dropFirst(5).utf8)) { await changed(c.accountId) }
                event = ""
            }
        }
    }

    private func get<T: Decodable>(_ path: String, query: [URLQueryItem] = []) async throws -> T {
        try Self.decoder.decode(T.self, from: try await request(path, query: query))
    }

    // MARK: Mail

    func accounts() async throws -> [Account] {
        let data = try await request("api/mail/accounts")
        let accounts = try Self.decoder.decode([Account].self, from: data)
        Offline.save(data, server: server, name: "accounts")
        return accounts
    }

    // MARK: Offline

    /// The mailboxes as last seen, for opening without a connection.
    func savedAccounts() -> [Account]? {
        Offline.load(server: server, name: "accounts").flatMap { try? Self.decoder.decode([Account].self, from: $0) }
    }

    /// A folder's first page as last seen.
    func savedList(_ folder: Folder) -> ListResult? {
        Offline.load(server: server, name: folder.offlineName).flatMap { try? Self.decoder.decode(ListResult.self, from: $0) }
    }

    /// A message as last opened.
    func savedMessage(_ id: String) -> Message? {
        Offline.load(server: server, name: "msg-" + id).flatMap { try? Self.decoder.decode(Message.self, from: $0) }
    }

    func messages(in folder: Folder, offset: Int = 0, search: String = "", filter: ListFilter = .all, everywhere: Bool = false, category: InboxTab? = nil) async throws -> ListResult {
        let all = everywhere && !search.isEmpty && folder.searchesEverywhere
        var query = (all ? folder.everywhereQuery : folder.query) + [.init(name: "limit", value: "50"), .init(name: "offset", value: String(offset))]
        if !search.isEmpty { query.append(.init(name: "q", value: search)) }
        if let name = filter.query { query.append(.init(name: name, value: "true")) }
        if let category { query.append(.init(name: "category", value: category.rawValue)) }
        let data = try await request("api/mail/messages", query: query)
        let res = try Self.decoder.decode(ListResult.self, from: data)
        // The folder as it opens, kept for reading offline.
        if offset == 0, search.isEmpty, filter == .all, category == nil || category == .primary { Offline.save(data, server: server, name: folder.offlineName) }
        return res
    }

    /// A person, or a contact group with its members (and no email of its own).
    struct Suggestion: Decodable, Hashable, Sendable, Identifiable {
        let name: String?
        let email: String
        let members: [Address]?
        var id: String { members == nil ? email : "group:" + (name ?? "") }
    }

    /// Address suggestions while writing, from the address book and mail.
    func suggest(_ q: String) async throws -> [Suggestion] {
        try await get("api/mail/contacts", query: [.init(name: "q", value: q)])
    }

    func message(_ id: String) async throws -> Message {
        let data = try await request("api/mail/message", query: [.init(name: "id", value: id)])
        let m = try Self.decoder.decode(Message.self, from: data)
        // Kept for reading offline, unless it came encrypted (OpenPGP).
        let pgp = (try? JSONSerialization.jsonObject(with: data) as? [String: Any])?["pgp"] as? [String: Any]
        if pgp?["encrypted"] as? Bool != true { Offline.save(data, server: server, name: "msg-" + id) }
        return m
    }

    /// Changes messages: read, flag, archive, move (to mailbox), snooze (until) and more.
    /// Acts on messages; a move answers each message's ID in its new folder.
    @discardableResult
    /// Answers an invitation that came by mail: accepted, tentative or declined.
    func respond(_ id: String, part: String, status: String) async throws {
        struct Body: Encodable { let id: String; let part: String; let status: String }
        _ = try await request("api/cal/respond", method: "POST", body: Body(id: id, part: part, status: status))
    }

    /// Empties a folder (Trash or Spam) for good; answers how many went.
    @discardableResult
    /// Makes, renames or deletes a mailbox's own folder.
    func folderOp(_ op: String, account: Int, folder: String = "", name: String = "") async throws {
        struct Body: Encodable { let op: String; let account: Int; let folder: String; let name: String }
        _ = try await request("api/mail/folders", method: "POST", body: Body(op: op, account: account, folder: folder, name: name))
    }

    func emptyFolder(_ id: String) async throws -> Int {
        struct Body: Encodable { let op = "empty"; let folder: String }
        struct Answer: Decodable { let changed: Int }
        let data = try await request("api/mail/folders", method: "POST", body: Body(folder: id))
        return (try? Self.decoder.decode(Answer.self, from: data).changed) ?? 0
    }

    /// A newsletter sender in the inbox, as Manage Subscriptions lists them.
    struct Subscription: Decodable, Hashable, Identifiable, Sendable {
        let name: String
        let email: String
        let count: Int
        let unread: Int
        let latest: Date
        let subject: String
        let message: String
        var id: String { email }
    }

    func subscriptions() async throws -> [Subscription] { try await get("api/mail/subscriptions") }

    /// Leaves a message's mailing list: done, or a page to finish it on.
    func unsubscribe(_ id: String) async throws -> (done: Bool, url: URL?) {
        struct Body: Encodable { let id: String }
        struct Answer: Decodable { let done: Bool; let url: String? }
        let data = try await request("api/mail/unsubscribe", method: "POST", body: Body(id: id))
        let a = try Self.decoder.decode(Answer.self, from: data)
        return (a.done, a.url.flatMap(URL.init(string:)))
    }

    /// The settings the web app and the app share, as saved.
    func prefs() async throws -> [String: Any] {
        try JSONSerialization.jsonObject(with: try await request("api/mail/prefs")) as? [String: Any] ?? [:]
    }

    /// Changes some shared settings and keeps the rest: the server saves
    /// the whole object, so the current one is read first. nil removes one.
    func setPrefs(_ change: [String: Any?]) async throws {
        var p = try await prefs()
        for (k, v) in change { p[k] = v }
        let data = try JSONSerialization.data(withJSONObject: p)
        _ = try await request("api/mail/prefs", method: "POST", raw: (data, "application/json"))
    }

    /// Gives a renamed label's messages the new name; how many changed.
    /// Saves someone to the user's address book (the web's Contacts).
    func addContact(email: String, name: String) async throws {
        struct Body: Encodable { let email: String; let name: String }
        _ = try await request("api/mail/contacts", method: "POST", body: Body(email: email, name: name))
    }

    func renameLabel(from: String, to: String) async throws -> Int {
        struct Body: Encodable { let from: String; let to: String }
        struct Answer: Decodable { let changed: Int }
        let data = try await request("api/mail/labels", method: "POST", body: Body(from: from, to: to))
        return (try? JSONDecoder().decode(Answer.self, from: data).changed) ?? 0
    }

    // MARK: Calendar

    /// A calendar of the user's, from their mailboxes (keel's included).
    struct CalendarInfo: Decodable, Hashable, Identifiable, Sendable {
        let id: String
        let account: Int
        let email: String
        let name: String
        let color: String
        var shared: Bool? = nil
        /// Its events can get a keel Chat video call.
        var meetings: Bool? = nil
    }

    struct Meeting: Decodable, Sendable { let callUrl: String; let chatUrl: String }

    /// A busy time, from a calendar server's free/busy answer.
    struct Busy: Decodable, Hashable, Sendable { let start: Date; let end: Date }

    /// When people and rooms are busy (keel and other servers with RFC 6638).
    func freeBusy(calendar: String, emails: [String], from: Date, to: Date) async throws -> [String: [Busy]] {
        struct Body: Encodable { let calendar: String; let emails: [String]; let from, to: String }
        let iso = ISO8601DateFormatter()
        let data = try await request("api/cal/freebusy", method: "POST", body: Body(calendar: calendar, emails: emails, from: iso.string(from: from), to: iso.string(from: to)))
        let map = try Self.decoder.decode([String: [Busy]?].self, from: data)
        return Dictionary(uniqueKeysWithValues: map.map { ($0.key.lowercased(), $0.value ?? []) })
    }

    /// A room or a piece of equipment the calendar's account can book.
    struct Room: Decodable, Hashable, Identifiable, Sendable {
        let email: String
        let name: String
        let kind: String
        var id: String { email }
    }

    func rooms(calendar: String) async throws -> [Room] {
        try Self.decoder.decode([Room]?.self, from: try await request("api/cal/rooms", query: [.init(name: "calendar", value: calendar)])) ?? []
    }

    /// Makes an event's video call in keel Chat, with a room for the people invited.
    func meeting(calendar: String, uid: String, title: String, start: Date, end: Date, attendees: [String]) async throws -> Meeting {
        struct Body: Encodable { let calendar, uid, title, start, end: String; let attendees: [String] }
        let iso = ISO8601DateFormatter()
        return try Self.decoder.decode(Meeting.self, from: try await request("api/cal/meeting", method: "POST", body: Body(calendar: calendar, uid: uid, title: title, start: iso.string(from: start), end: iso.string(from: end), attendees: attendees)))
    }

    func calendars() async throws -> [CalendarInfo] { try await get("api/cal/calendars") }

    /// The events in the user's calendars between two times.
    func events(from: Date, to: Date) async throws -> [EventItem] {
        let iso = ISO8601DateFormatter()
        return try await get("api/cal/events", query: [.init(name: "from", value: iso.string(from: from)), .init(name: "to", value: iso.string(from: to))])
    }

    /// Saves a new event; answers its ID.
    @discardableResult
    /// Adds an event, or with id changes one (keeping how it repeats, its
    /// link and who is invited).
    func createEvent(id: String = "", calendar: String, title: String, start: Date, end: Date, allDay: Bool, location: String, description: String, attendees: [Address] = [], room: Room? = nil, repeating: String = "", url: String = "", away: Bool = false, uid: String = "", reminder: Int? = nil) async throws -> String {
        struct Person: Encodable { let email: String; let name: String; let status = "NEEDS-ACTION"; var kind: String? = nil }
        struct Body: Encodable { let id: String; let calendar, title: String; let start, end: String; let allDay: Bool; let location, description: String; let invite: Bool; let attendees: [Person]; let `repeat`: String; let url: String; let away: Bool; let uid: String; let reminder: Int? }
        struct Answer: Decodable { let id: String }
        let iso = ISO8601DateFormatter()
        var s = start, e = end
        if allDay {
            // A day's events run from midnight UTC, as the web sends them.
            var cal = Calendar(identifier: .gregorian)
            cal.timeZone = .current
            let d = cal.dateComponents([.year, .month, .day], from: start), d2 = cal.dateComponents([.year, .month, .day], from: end)
            var utc = Calendar(identifier: .gregorian)
            utc.timeZone = TimeZone(identifier: "UTC")!
            s = utc.date(from: d) ?? start
            e = (utc.date(from: d2) ?? s).addingTimeInterval(86400)
        }
        let data = try await request("api/cal/event", method: "POST", body: Body(id: id, calendar: calendar, title: title, start: iso.string(from: s), end: iso.string(from: e), allDay: allDay, location: location, description: description, invite: !attendees.isEmpty || room != nil, attendees: attendees.map { Person(email: $0.email, name: $0.name ?? "") } + (room.map { [Person(email: $0.email, name: $0.name, kind: $0.kind)] } ?? []), repeat: repeating, url: url, away: away, uid: uid, reminder: reminder))
        return (try? JSONDecoder().decode(Answer.self, from: data).id) ?? ""
    }

    /// Answers an invitation in the user's calendar; the organizer hears by mail.
    func answerEvent(_ id: String, status: String) async throws {
        struct Body: Encodable { let id, status: String }
        _ = try await request("api/cal/answer", method: "POST", body: Body(id: id, status: status))
    }

    /// The labels the user made in the web app.
    func labels() async throws -> [MailLabel] {
        struct Prefs: Decodable { let labels: [MailLabel]? }
        let p: Prefs = try await get("api/mail/prefs", query: [])
        return p.labels ?? [MailLabel(name: "Work", color: "#3b82f6"), MailLabel(name: "Personal", color: "#e64980")]
    }

    func setLabel(_ ids: [String], _ label: MailLabel, on: Bool) async throws {
        struct Body: Encodable { let ids: [String]; let action: String; let label: String }
        _ = try await request("api/mail/actions", method: "POST", body: Body(ids: ids, action: on ? "label" : "unlabel", label: label.name))
    }

    func act(_ ids: [String], _ action: String, mailbox: String? = nil, until: Date? = nil) async throws -> [String: String] {
        struct Body: Encodable { let ids: [String]; let action: String; let mailbox: String?; let until: Int64? }
        struct Answer: Decodable { let moved: [String: String]? }
        let ms = until.map { Int64($0.timeIntervalSince1970 * 1000) }
        let data = try await request("api/mail/actions", method: "POST", body: Body(ids: ids, action: action, mailbox: mailbox, until: ms))
        return (try? Self.decoder.decode(Answer.self, from: data).moved) ?? [:]
    }

    // MARK: Mute and follow-ups

    /// The muted conversations' thread IDs.
    func muted() async throws -> [String] { try await get("api/mail/mute") }

    func mute(_ threads: [String], _ on: Bool) async throws {
        struct Body: Encodable { let threads: [String]; let mute: Bool }
        _ = try await request("api/mail/mute", method: "POST", body: Body(threads: threads, mute: on))
    }

    /// Sent messages waiting for a reply; recheck looks again for replies.
    func scheduled() async throws -> [ScheduledMail] {
        try await get("api/mail/scheduled")
    }

    /// "cancel" puts a scheduled message back in Drafts, "now" sends it.
    func scheduled(_ id: Int, _ action: String) async throws {
        struct Body: Encodable { let id: Int; let action: String }
        _ = try await request("api/mail/scheduled", method: "POST", body: Body(id: id, action: action))
    }

    func followUps(recheck: Bool = false) async throws -> [FollowUp] {
        try await get("api/mail/followups", query: recheck ? [.init(name: "recheck", value: "true")] : [])
    }

    /// The addresses the user has OpenPGP keys for, and whether they're open.
    func pgpStatus() async throws -> (keys: [String], unlocked: Bool) {
        struct Answer: Decodable { let keys: [String]; let unlocked: Bool }
        let a: Answer = try await get("api/pgp/status")
        return (a.keys, a.unlocked)
    }

    /// Opens the user's OpenPGP keys for a while.
    func unlockKeys(_ passphrase: String) async throws {
        struct Body: Encodable { let passphrase: String }
        _ = try await request("api/pgp/unlock", method: "POST", body: Body(passphrase: passphrase))
    }

    /// Which of these addresses have an OpenPGP key, looking up those
    /// that don't (WKD, keys.openpgp.org).
    func recipientKeys(_ emails: [String]) async throws -> [String: Bool] {
        try await get("api/pgp/recipients", query: [.init(name: "lookup", value: "1"), .init(name: "emails", value: emails.joined(separator: ","))])
    }

    /// Keeps the public key attached to a message; the addresses it's for.
    func importKey(message: String, part: String) async throws -> [String] {
        struct Body: Encodable { let id, part: String }
        struct Answer: Decodable { let emails: [String] }
        let data = try await request("api/pgp/keyfile", method: "POST", body: Body(id: message, part: part))
        return try Self.decoder.decode(Answer.self, from: data).emails
    }

    /// The user's templates, by name.
    func templates() async throws -> [Template] { try await get("api/mail/templates") }

    /// Keeps a template; one of the same name is replaced, as on the web.
    @discardableResult
    func saveTemplate(id: Int = 0, name: String, subject: String, html: String) async throws -> Template {
        struct Body: Encodable { let id: Int; let name, subject, html: String }
        return try Self.decoder.decode(Template.self, from: try await request("api/mail/templates", method: "POST", body: Body(id: id, name: name, subject: subject, html: html)))
    }

    func deleteTemplate(_ id: Int) async throws {
        struct Body: Encodable { let id: Int; let delete = true }
        _ = try await request("api/mail/templates", method: "POST", body: Body(id: id))
    }

    /// Sends the read receipt a message asks for, or ignores it.
    func answerReceipt(_ id: String, send: Bool) async throws {
        struct Body: Encodable { let id: String; let send: Bool }
        _ = try await request("api/mail/receipt", method: "POST", body: Body(id: id, send: send))
    }

    /// The to-dos in the user's calendars.
    func tasks() async throws -> [TaskItem] { try await get("api/cal/tasks") }

    /// Saves a to-do: a new one in the account's calendar when id is "".
    /// due is a day in the user's calendar.
    func saveTask(id: String = "", account: Int = 0, title: String, note: String = "", due: Date? = nil, done: Bool = false, message: String = "") async throws {
        struct Body: Encodable { let id: String; let account: Int; let title, note: String; let due: String?; let done: Bool; let message: String }
        var dueText: String?
        if let due {
            let d = Calendar.current.dateComponents([.year, .month, .day], from: due)
            dueText = String(format: "%04d-%02d-%02dT00:00:00Z", d.year ?? 0, d.month ?? 0, d.day ?? 0)
        }
        _ = try await request("api/cal/tasks", method: "POST", body: Body(id: id, account: account, title: title, note: note, due: dueText, done: done, message: message))
    }

    /// Deletes an event or a to-do.
    func deleteCalendarItem(_ id: String) async throws {
        struct Body: Encodable { let id: String }
        _ = try await request("api/cal/delete", method: "POST", body: Body(id: id))
    }

    func dismissFollowUp(_ id: Int) async throws {
        struct Body: Encodable { let id: Int }
        _ = try await request("api/mail/followups", method: "POST", body: Body(id: id))
    }

    /// A file to send: here, a part of a message being forwarded.
    /// A file that goes along: one uploaded, or a part of another message.
    struct FileRef: Codable {
        var upload: String? = nil
        var message: String? = nil
        var part: String? = nil
        /// An image the HTML shows as cid:…, not an attachment.
        var cid: String? = nil
    }

    /// A file kept on the server until the message is sent.
    struct Upload: Decodable, Hashable, Sendable {
        let id: String
        let name: String
        let type: String
        let size: Int64
    }

    /// Uploads a file to attach to the message being written.
    func upload(name: String, type: String, data: Data) async throws -> Upload {
        let boundary = "petrel-\(UUID().uuidString)"
        let safe = name.replacingOccurrences(of: "\"", with: "'").replacingOccurrences(of: "\r", with: "").replacingOccurrences(of: "\n", with: "")
        var body = Data()
        body.append(Data("--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"\(safe)\"\r\nContent-Type: \(type)\r\n\r\n".utf8))
        body.append(data)
        body.append(Data("\r\n--\(boundary)--\r\n".utf8))
        let out = try await request("api/mail/upload", method: "POST", raw: (body, "multipart/form-data; boundary=\(boundary)"))
        return try Self.decoder.decode(Upload.self, from: out)
    }

    struct Outgoing: Codable {
        var accountId: Int
        var identityId = 0 // the mailbox's default sender
        var to: String
        var cc = ""
        var bcc = ""
        var subject: String
        var html: String
        var text: String
        var replyTo = ""
        var draftId = ""
        var attachments: [FileRef] = []
        var encrypt = false
        var sign = false
        /// Days to wait for a reply before reminding; 0: don't.
        var followUp = 0
        /// Sent as high importance.
        var important = false
        /// Asks for a read receipt.
        var receipt = false
        /// One copy to each To recipient, merge fields filled in (Gmail's multi-send).
        var separately = false
        /// Choices to vote between (Outlook's voting buttons).
        var vote: [String] = []
        /// Sends it as an emoji reaction to replyTo.
        var reaction = ""
        /// When to send it, for /api/mail/schedule (ISO 8601).
        var sendAt: String?
    }

    /// Keeps a message on the server to send at a time.
    func schedule(_ m: Outgoing, at: Date) async throws {
        var m = m
        m.sendAt = at.ISO8601Format()
        _ = try await request("api/mail/schedule", method: "POST", body: m)
    }

    func send(_ m: Outgoing) async throws {
        _ = try await request("api/mail/send", method: "POST", body: m)
    }

    private struct Saved: Decodable { let id: String }

    /// Saves a message to its mailbox's Drafts, replacing m.draftId; the
    /// new draft's ID, or "" where the mailbox keeps no drafts (POP3).
    func saveDraft(_ m: Outgoing) async throws -> String {
        try JSONDecoder().decode(Saved.self, from: try await request("api/mail/draft", method: "POST", body: m)).id
    }

    /// Downloads an attachment with the app's session into a temporary
    /// folder of its own, under its own name, for Quick Look and sharing.
    /// The provider's file picker (keel Office), or "", and whether it
    /// also files invoices.
    func pickerName() async throws -> (name: String, invoices: Bool) {
        struct Answer: Decodable { let name: String; var invoices: Bool? }
        let a: Answer = try await get("api/native/handoff")
        return (a.name, a.invoices ?? false)
    }

    /// An address for the browser that puts an attachment into the file
    /// picker: kept there (save), or a copy opened in its editor (edit).
    /// Part "raw" hands off the whole message, named after subject.
    func handOff(message: String, part: String, mode: String, subject: String = "") async throws -> URL {
        struct Body: Encodable { let id, part, mode, subject: String }
        struct Answer: Decodable { let path: String }
        let data = try await request("api/native/handoff", method: "POST", body: Body(id: message, part: part, mode: mode, subject: subject))
        let a = try Self.decoder.decode(Answer.self, from: data)
        guard let url = URL(string: a.path, relativeTo: server.appending(path: "")) else { throw URLError(.badURL) }
        return url.absoluteURL
    }

    /// An address for the browser to pick files in the file picker with,
    /// and the token the app takes them with once they're picked.
    func pickFromFiles() async throws -> (url: URL, token: String) {
        struct Body: Encodable { let mode = "open" }
        struct Answer: Decodable { let path: String; let token: String }
        let data = try await request("api/native/handoff", method: "POST", body: Body())
        let a = try Self.decoder.decode(Answer.self, from: data)
        guard let url = URL(string: a.path, relativeTo: server.appending(path: "")) else { throw URLError(.badURL) }
        return (url.absoluteURL, a.token)
    }

    struct PickedLink: Decodable, Hashable, Sendable {
        let name: String
        let url: String
    }

    /// What the browser picked: done once the picking has ended. The
    /// files are uploads already, as the app's own attachments are.
    struct Picked: Decodable, Sendable {
        let done: Bool
        let files: [Upload]
        let links: [PickedLink]
    }

    func picked(_ token: String) async throws -> Picked {
        try await get("api/native/picked", query: [.init(name: "t", value: token)])
    }

    struct BlockedSender: Decodable, Hashable, Sendable, Identifiable {
        let accountId: Int
        let account: String
        let email: String
        var id: String { "\(accountId):\(email)" }
    }

    /// Senders whose mail goes to the trash, in every mailbox.
    func blocked() async throws -> [BlockedSender] {
        try await get("api/mail/blocked")
    }

    func unblock(_ b: BlockedSender) async throws {
        struct Body: Encodable { let accountId: Int; let email: String }
        _ = try await request("api/mail/blocked", method: "POST", body: Body(accountId: b.accountId, email: b.email))
    }

    /// Changes a sending identity's name and signature (HTML).
    func saveIdentity(_ i: Identity, name: String, signature: String) async throws {
        struct Body: Encodable { let id, accountId: Int; let name, signature: String }
        _ = try await request("api/mail/identity", method: "POST", body: Body(id: i.id, accountId: i.accountId, name: name, signature: signature))
    }

    struct Contact: Codable, Hashable, Sendable, Identifiable {
        var email: String
        var name: String
        var phone: String
        var company: String
        var notes: String
        var groups: [String]
        var saved: Bool
        var uses: Int
        var id: String { email.lowercased() }
    }

    /// The address book: people saved, then people learned from mail.
    /// The address book; with a search, also who else matches in the
    /// accounts' address books (keel's team directory).
    func contacts(_ q: String = "") async throws -> (saved: [Contact], learned: [Contact], directory: [Contact]) {
        struct Answer: Decodable { let saved: [Contact]?; let learned: [Contact]?; let directory: [Address]? }
        let a: Answer = try await get("api/contacts/list", query: q.isEmpty ? [] : [.init(name: "q", value: q)])
        let dir = (a.directory ?? []).map { Contact(email: $0.email, name: $0.name ?? "", phone: "", company: "", notes: "", groups: [], saved: false, uses: 0) }
        return (a.saved ?? [], a.learned ?? [], dir)
    }

    /// Saves a contact (was: its address before, if it changed), or removes it.
    func saveContact(_ c: Contact, was: String = "", remove: Bool = false) async throws {
        struct Body: Encodable { let was, email, name, phone, company, notes: String; let groups: [String]; let remove: Bool }
        _ = try await request("api/contacts/list", method: "POST", body: Body(was: was, email: c.email, name: c.name, phone: c.phone, company: c.company, notes: c.notes, groups: c.groups, remove: remove))
    }

    /// Saves the people in a vCard attached to a message; how many.
    func addContacts(message: String, part: String) async throws -> Int {
        struct Body: Encodable { let id, part: String }
        struct Answer: Decodable { let added: Int }
        let data = try await request("api/mail/contacts/attached", method: "POST", body: Body(id: message, part: part))
        return try Self.decoder.decode(Answer.self, from: data).added
    }

    /// A message attached to another (.eml), read to show in Petrel.
    struct AttachedMessage: Decodable {
        let subject: String
        let from, to, cc: [Address]?
        let date: Date?
        let body: MessageBody
        let attachments: [Attachment]?
    }

    func attached(_ file: Attachment) async throws -> AttachedMessage {
        guard let q = URLComponents(string: file.url)?.queryItems,
              let id = q.first(where: { $0.name == "id" })?.value,
              let part = q.first(where: { $0.name == "part" })?.value else { throw URLError(.badURL) }
        return try await get("api/mail/attached", query: [.init(name: "id", value: id), .init(name: "part", value: part)])
    }

    func download(_ file: Attachment) async throws -> URL {
        guard let url = url(file.url) else { throw URLError(.badURL) }
        let (data, res) = try await Self.session.data(from: url)
        if let http = res as? HTTPURLResponse {
            if http.mimeType == "text/html" && !file.type.hasPrefix("text/html") { throw Failure.signedOut }
            guard (200..<300).contains(http.statusCode) else { throw URLError(.badServerResponse) }
        }
        let dir = FileManager.default.temporaryDirectory.appending(path: "attachments/\(UUID().uuidString)", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var name = file.name.replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: ":", with: "_")
        if name.isEmpty || name.hasPrefix(".") { name = "attachment" + name }
        let out = dir.appending(path: name)
        try data.write(to: out, options: .atomic)
        return out
    }

    /// The whole message as an .eml file in a temporary folder of its own.
    func raw(_ id: String, subject: String) async throws -> URL {
        try await file("api/mail/raw", id: id, name: subject, fallback: String(localized: "Message"), ext: "eml")
    }

    /// All of a message's attachments in one ZIP file, named after it.
    func attachmentsZip(_ id: String, subject: String) async throws -> URL {
        try await file("api/mail/attachments", id: id, name: subject, fallback: String(localized: "Attachments"), ext: "zip")
    }

    private func file(_ path: String, id: String, name subject: String, fallback: String, ext: String) async throws -> URL {
        var c = URLComponents(url: server.appending(path: path), resolvingAgainstBaseURL: false)!
        c.queryItems = [.init(name: "download", value: "1"), .init(name: "id", value: id)]
        let (data, res) = try await Self.session.data(from: c.url!)
        if let http = res as? HTTPURLResponse {
            if http.mimeType == "text/html" { throw Failure.signedOut }
            guard (200..<300).contains(http.statusCode) else { throw URLError(.badServerResponse) }
        }
        let dir = FileManager.default.temporaryDirectory.appending(path: "messages/\(UUID().uuidString)", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var name = subject.components(separatedBy: CharacterSet(charactersIn: "\\/:*?\"<>|").union(.controlCharacters)).joined(separator: " ")
            .split(separator: " ", omittingEmptySubsequences: true).joined(separator: " ")
        if name.isEmpty { name = fallback }
        let out = dir.appending(path: String(name.prefix(120)) + "." + ext)
        try data.write(to: out, options: .atomic)
        return out
    }

    /// A mailbox's vacation reply (out of office).
    struct Vacation: Codable, Sendable {
        var enabled = false
        var from = ""   // 2006-01-02, or empty
        var until = ""
        var subject = ""
        var text = ""
    }
    struct VacationState: Decodable, Sendable {
        let vacation: Vacation
        let supported: Bool
    }

    func vacation(account: Int) async throws -> VacationState {
        try await get("api/mail/vacation", query: [.init(name: "account", value: String(account))])
    }

    func setVacation(account: Int, _ v: Vacation) async throws {
        struct Body: Encodable { let account: Int; let enabled: Bool; let from, until, subject, text: String }
        _ = try await request("api/mail/vacation", method: "POST", body: Body(account: account, enabled: v.enabled, from: v.from, until: v.until, subject: v.subject, text: v.text))
    }

    // MARK: Rules

    /// A mail filter, as the web's settings make them; it runs on the server.
    /// Read and sent back whole, so what the app can't edit stays as it is.
    struct Rule: Codable, Sendable, Identifiable, Hashable {
        struct Condition: Codable, Sendable, Hashable { var field: String; var op: String; var value: String }
        struct Action: Codable, Sendable, Hashable { var type: String; var value = "" }
        var id = ""
        var name: String
        var enabled = true
        var any = false
        var conditions: [Condition]
        var actions: [Action]
        enum CodingKeys: String, CodingKey { case id, name, enabled, any, conditions = "if", actions = "then" }

        /// The server can run it on mail already received: it tests only
        /// sender, recipients and subject.
        var canRun: Bool { conditions.allSatisfy { ["from", "to", "subject"].contains($0.field) } }
    }

    struct RuleList: Decodable, Sendable {
        let rules: [Rule]
        /// The mailbox's server runs filters (Sieve).
        let supported: Bool
    }

    func rules(account: Int) async throws -> RuleList {
        try await get("api/mail/rules", query: [.init(name: "account", value: String(account))])
    }

    /// Whether a mailbox's server runs filters (Sieve).
    func rulesSupported(account: Int) async throws -> Bool {
        try await rules(account: account).supported
    }

    /// Saves a mailbox's whole list of filters: switched off, reordered or removed.
    func saveRules(account: Int, _ rules: [Rule]) async throws {
        struct Body: Encodable { let account: Int; let replace = true; let rules: [Rule] }
        _ = try await request("api/mail/rules", method: "POST", body: Body(account: account, rules: rules))
    }

    /// Adds a rule after the mailbox's others (save), runs it on the inbox
    /// now (apply), or both. Answers how many messages it was run on.
    func addRule(account: Int, _ rule: Rule, save: Bool, apply: Bool) async throws -> Int {
        struct Body: Encodable { let account: Int; let rule: Rule; let apply: Bool; let applyOnly: Bool }
        struct Answer: Decodable { let applied: Int? }
        let data = try await request("api/mail/rules", method: "POST", body: Body(account: account, rule: rule, apply: apply, applyOnly: !save))
        return (try? Self.decoder.decode(Answer.self, from: data).applied) ?? 0
    }

    /// Sends a message's sender to the trash from now on; answers the address.
    func block(_ id: String) async throws -> String {
        struct Body: Encodable { let id: String }
        struct Answer: Decodable { let email: String }
        let data = try await request("api/mail/block", method: "POST", body: Body(id: id))
        return try Self.decoder.decode(Answer.self, from: data).email
    }

    /// An attachment's or inline image's address on the server.
    func url(_ path: String) -> URL? { URL(string: path, relativeTo: server)?.absoluteURL }

    // MARK: Session

    /// Where sign-in starts: Petrel's page that hands a signed-in session
    /// to the app. Signed out, the server shows its sign-in page first.
    func signInURL(challenge: String) -> URL {
        server.appending(path: "native/signed-in").appending(queryItems: [URLQueryItem(name: "challenge", value: challenge)])
    }

    /// Trades the one-time code from the sign-in window for the app's own
    /// session; the server sets its cookie.
    func takeHandOff(code: String, verifier: String) async throws {
        struct Body: Encodable { let code: String; let verifier: String }
        _ = try await request("api/native/session", method: "POST", body: Body(code: code, verifier: verifier))
    }

    /// Gives the message views the app's session, for inline images.
    @MainActor
    static func shareSession(server: URL?) async {
        let store = WKWebsiteDataStore.default().httpCookieStore
        for c in HTTPCookieStorage.shared.cookies ?? [] { await store.setCookie(c) }
        // And Share › Petrel, which sends with it.
        if let server { ShareSession.save(server: server) }
    }

    /// Ends the session on the server, as the web app's sign-out does: in
    /// direct mode that also forgets the mailbox password.
    func signOut() async {
        var req = URLRequest(url: server.appending(path: "logout"))
        req.httpMethod = "POST"
        req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        req.httpBody = Data()
        req.timeoutInterval = 5 // signing out must not hang on a server that is gone
        _ = try? await Self.session.data(for: req)
    }

    /// Forgets the session everywhere: URLSession and the web views.
    @MainActor
    static func forgetSession() async {
        HTTPCookieStorage.shared.removeCookies(since: .distantPast)
        ShareSession.clear()
        let store = WKWebsiteDataStore.default()
        let records = await store.dataRecords(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes())
        await store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), for: records)
    }
}

extension ISO8601DateFormatter {
    nonisolated(unsafe) static let fractional: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    nonisolated(unsafe) static let plain = ISO8601DateFormatter()
}
