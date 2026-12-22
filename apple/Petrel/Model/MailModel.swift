import Foundation
import Observation
import UserNotifications

/// The app's state: which server, whether signed in, and the mail shown.
@MainActor
@Observable
final class MailModel {
    enum Phase { case checking, signedOut, signedIn }

    var phase: Phase = .checking
    var server: URL? {
        didSet { UserDefaults.standard.set(server?.absoluteString, forKey: "server") }
    }

    var accounts: [Account] = []
    /// The labels made in the web app, in its order.
    var labels: [MailLabel] = []
    var folder: Folder? = .role("inbox")
    var messages: [Summary] = []
    var total = 0
    var selection: Summary.ID?
    /// A file chip tapped in the list: the reader opens that file once its message is in.
    var wantFile: String?
    /// A message to open once the list shows it (a tapped notification).
    private var pendingOpen: Summary.ID?
    /// Words to look for in the folder shown; empty shows all of it.
    var search = ""
    /// Keeps a search to the folder shown; otherwise it looks in every
    /// folder but Trash and Spam, as Gmail's does.
    var searchHere = false
    /// Muted conversations, by thread ID: new replies skip the inbox.
    var muted: Set<String> = []
    /// Sent messages waiting for a reply, due ones first.
    var followUps: [FollowUp] = []
    /// The addresses with the user's own OpenPGP keys, and whether they're open.
    var pgpKeys: [String] = []
    var pgpUnlocked = false
    /// To-dos in the user's calendars, open ones first.
    var tasks: [TaskItem] = []
    /// Settings shared with the web app.
    var shared = Shared()
    /// The provider's file picker, such as "keel Office"; "" for none.
    var picker = ""
    /// The picker also files invoices (keel), for PDF and XML attachments.
    var pickerInvoices = false

    struct Shared {
        /// Messages of a conversation together, as Gmail shows them.
        var threads = true
        /// The main mailbox: new messages start there when no other was used.
        var primary: Int?
        /// The mailbox last written from, on any device.
        var lastAccount: Int?
        /// Seconds a sent message waits, so Undo can still stop it.
        var undoSend = 5
        /// Folders kept at the top of the sidebar, in order, as the web keeps them.
        var favorites: [Favorite] = []
        /// The last searches, newest first, as the web keeps them.
        var recentSearches: [String] = []
        /// The calendar last given an event: new events start there.
        var lastCalendar: String?
        /// The inbox in tabs, as Gmail sorts it (on unless turned off on the web).
        var tabs = true
        /// Newsletters left from Manage Subscriptions, on any device.
        var unsubscribed: [String] = []
        /// Where the reader goes once its message is archived or deleted:
        /// "older", "newer" or "list", as the web keeps it.
        var advance = "older"
        /// Working hours for Share Availability, as the web keeps them.
        var workStart = 9
        var workEnd = 17
        /// Seconds an open message waits before it's marked read; -1 never, as the web keeps it.
        var markRead = 0
        /// "Received 3 days ago. Reply?" on unanswered mail, as Gmail's nudges.
        var nudges = true
    }

    /// The message to show once the open one goes: as Settings say, the
    /// older or newer conversation, or none (back to the list).
    private func neighbour(leaving ids: Set<Summary.ID>) -> Summary.ID? {
        guard let s = selection, ids.contains(s) else { return selection }
        let list = threads.compactMap { $0.last?.id }
        guard shared.advance != "list", let i = list.firstIndex(of: s) else { return nil }
        let older = list[(i + 1)...].first { !ids.contains($0) }
        let newer = list[..<i].reversed().first { !ids.contains($0) }
        return shared.advance == "newer" ? (newer ?? older) : (older ?? newer)
    }

    /// A favorite: a role, "label:" keyword or folder ID, in one mailbox
    /// (a) or in all (a nil).
    struct Favorite: Hashable {
        let f: String
        let a: Int?
        var json: [String: Any] { ["f": f, "a": a.map { $0 as Any } ?? "all"] }
    }

    /// A favorite as the sidebar shows it, or nil once its folder, label
    /// or mailbox is gone.
    struct ShownFavorite: Identifiable {
        let fav: Favorite
        let folder: Folder
        let title: String
        let sub: String
        let icon: String
        var color: String?
        let unread: Int
        var id: Favorite { fav }
    }

    var favorites: [ShownFavorite] {
        shared.favorites.compactMap { v in
            let acc = v.a.flatMap { id in accounts.first { $0.id == id } }
            if v.a != nil && acc == nil { return nil }
            let where_ = acc?.email ?? (accounts.count > 1 ? String(localized: "All Mailboxes") : "")
            if v.f.hasPrefix("label:") {
                guard let l = labels.first(where: { "label:" + $0.keyword == v.f }) else { return nil }
                return ShownFavorite(fav: v, folder: .label(name: l.name, keyword: l.keyword), title: l.name, sub: where_, icon: "tag.fill", color: l.color, unread: 0)
            }
            if let r = Folder.roles.first(where: { $0.role == v.f }) {
                guard let acc else {
                    return ShownFavorite(fav: v, folder: .role(r.role), title: r.title, sub: where_, icon: r.icon, unread: r.role == "inbox" || r.role == "junk" ? unread(role: r.role) : 0)
                }
                // Starred has no folder: it stays across mailboxes.
                guard let box = (acc.mailboxes ?? []).first(where: { $0.role == r.role }) else {
                    return r.role == "starred" ? ShownFavorite(fav: v, folder: .role("starred"), title: r.title, sub: where_, icon: r.icon, unread: 0) : nil
                }
                return ShownFavorite(fav: v, folder: .mailbox(account: acc.id, id: box.id, name: r.title), title: r.title, sub: where_, icon: r.icon, unread: r.role == "inbox" || r.role == "junk" ? box.unread : 0)
            }
            for a in acc.map({ [$0] }) ?? accounts {
                if let b = (a.mailboxes ?? []).first(where: { $0.id == v.f }) {
                    return ShownFavorite(fav: v, folder: .mailbox(account: a.id, id: b.id, name: b.name), title: b.name, sub: a.email, icon: "folder", unread: b.unread)
                }
            }
            return nil
        }
    }

    func isFavorite(_ f: String, _ a: Int?) -> Bool { shared.favorites.contains(Favorite(f: f, a: a)) }

    /// Adds a folder to Favorites, or takes it off, here and in the web app.
    func toggleFavorite(_ f: String, _ a: Int?) {
        let v = Favorite(f: f, a: a)
        var list = shared.favorites
        if let i = list.firstIndex(of: v) { list.remove(at: i) } else { list.append(v) }
        setShared("favorites", list.map(\.json)) { $0.favorites = list }
    }
    /// Messages waiting to be sent later, soonest first.
    var scheduled: [ScheduledMail] = []
    /// Unread, starred or with attachments only.
    var filter: ListFilter = .all
    /// The inbox tab shown, when the inbox is in tabs.
    var tab: InboxTab = .primary
    /// The calendar sheet, also opened from the Up Next widget.
    var calendarShown = false
    /// The inbox is sorted into tabs: the setting is on and nothing is searched.
    var tabbed: Bool { folder == .role("inbox") && shared.tabs && search.trimmingCharacters(in: .whitespaces).isEmpty }
    var loading = false
    var error: String?
    /// The last move, which Undo can still take back.
    var undo: Undo?
    /// Sheets open that show the Undo bar themselves.
    var sheetBars = 0
    /// One-click actions made in the web's settings, as Outlook's Quick Steps.
    var quickSteps: [QuickStep] = []
    /// Conditional formatting from the web's settings; the first match wins.
    var highlights: [Highlight] = []
    /// A second time zone beside the calendar's hours (IANA name), set on the web.
    var zone2 = ""

    struct Undo: Identifiable {
        let id = UUID()
        let text: String
        /// How long the bar stays.
        var seconds = 6.0
        /// Puts things back; nil for a plain notice.
        var restore: (@MainActor () async -> Void)?
    }

    /// A draft to open in a new compose window: a send taken back.
    var reopen: Message?
    /// The sender a new rule is being made for, as Outlook's Create Rule.
    var creatingRule: RuleStart?

    struct RuleStart: Identifiable {
        let id = UUID()
        let email: String
        let name: String
        let accountId: Int
    }

    /// What a rule does to a message.
    struct RuleSteps {
        var read = false
        var star = false
        var label: MailLabel?
        var move: Mailbox?
        var trash = false
    }
    /// Messages waiting out their Undo time: each sends now when called.
    private var outbox: [UUID: () -> Void] = [:]

    var api: PetrelAPI? { server.map(PetrelAPI.init) }

    /// The mailboxes the current Focus shows (Settings › Focus › Petrel),
    /// as Apple Mail's Focus filter; nil: all.
    var focus: Set<Int>? = FocusMailboxes.current

    init() {
        server = UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:))
        NotificationCenter.default.addObserver(forName: FocusMailboxes.changed, object: nil, queue: .main) { [weak self] _ in
            MainActor.assumeIsolated { self?.focus = FocusMailboxes.current }
        }
        #if DEBUG
        Self.testSession(&server)
        #endif
    }

    #if DEBUG
    /// For tests on a simulator, which can't use the sign-in window: the
    /// launch arguments -PetrelTestServer <url> -PetrelTestCookie <name=value>
    /// sign in with a session from a local test server. Debug builds only.
    private static func testSession(_ server: inout URL?) {
        let d = UserDefaults.standard
        guard let s = d.string(forKey: "PetrelTestServer").flatMap(URL.init(string:)),
              let pair = d.string(forKey: "PetrelTestCookie"), let eq = pair.firstIndex(of: "=") else { return }
        server = s
        let props: [HTTPCookiePropertyKey: Any] = [.originURL: s, .path: "/", .name: String(pair[..<eq]), .value: String(pair[pair.index(after: eq)...])]
        HTTPCookieStorage.shared.removeCookies(since: .distantPast) // an old session would win
        if let c = HTTPCookie(properties: props) { HTTPCookieStorage.shared.setCookie(c) }
    }
    #endif

    // MARK: Session

    /// On launch: signed in if the app's session still holds.
    func start() async {
        guard server != nil else { phase = .signedOut; return }
        await PetrelAPI.shareSession(server: server)
        await reload()
    }

    /// After the sign-in window came back with a one-time code.
    func signedIn(code: String, verifier: String) async {
        guard let api else { return }
        do {
            try await api.takeHandOff(code: code, verifier: verifier)
        } catch {
            self.error = error.localizedDescription
            return
        }
        await PetrelAPI.shareSession(server: server)
        await reload()
    }

    func signOut() async {
        await api?.signOut()
        await PetrelAPI.forgetSession()
        Offline.clear()
        Spotlight.clear()
        waiting = []
        accounts = []
        messages = []
        selection = nil
        phase = .signedOut
        updateBadge() // signed out: no count on the icon
    }

    // MARK: Mail

    /// Shows a message wherever it is, as one a task was made from: asks
    /// the server which folder holds it, then opens it there.
    func openAnywhere(_ id: Summary.ID) {
        Task {
            guard let m = try? await api?.message(id) else { return open(id) }
            let role = m.mailboxRole ?? ""
            if Folder.roles.contains(where: { $0.role == role }) {
                return open(id, role: role)
            }
            let box = accounts.first { $0.id == m.accountId }?.mailboxes?.first { $0.id == m.mailboxId }
            guard let box else { return open(id) }
            pendingOpen = id
            search = ""
            filter = .all
            let target = Folder.mailbox(account: m.accountId, id: box.id, name: box.name)
            if folder == target { await loadList() } else { folder = target }
        }
    }

    /// Shows a message, as from a tapped notification or Spotlight: from
    /// the inbox, or the folder role given.
    func open(_ id: Summary.ID, role: String = "inbox") {
        pendingOpen = id
        search = ""
        filter = .all
        let target = Folder.role(Folder.roles.contains { $0.role == role } ? role : "inbox")
        if folder == target {
            Task { await loadList() }
        } else {
            folder = target // the folder change loads the list
        }
    }

    func reload() async {
        guard let api else { phase = .signedOut; return }
        do {
            accounts = try await api.accounts()
            FocusMailboxes.remember(accounts)
            phase = .signedIn
            updateBadge()
            Task { await loadExtras() }
            Task { await sendWaiting() }
            Task { await EventReminders.refresh(api) }
            await loadList()
        } catch PetrelAPI.Failure.signedOut {
            phase = .signedOut
        } catch {
            // No connection: the mail kept on this device, if there is some.
            if accounts.isEmpty, let saved = api.savedAccounts(), !saved.isEmpty {
                accounts = saved
                phase = .signedIn
                await loadList()
                return
            }
            self.error = error.localizedDescription
            if phase == .checking { phase = .signedOut }
        }
    }

    /// No connection: the list shows the mail kept on this device.
    var offline = false

    func loadList() async {
        guard let api, let folder else { return }
        loading = true
        defer { loading = false }
        // The folder as last seen shows at once, until the server answers.
        if messages.isEmpty, search.trimmingCharacters(in: .whitespaces).isEmpty, filter == .all, !tabbed || tab == .primary, let saved = api.savedList(folder) {
            messages = saved.messages ?? []
            total = saved.total
        }
        do {
            let query = search.trimmingCharacters(in: .whitespaces)
            let shown = filter
            let category = tabbed ? tab : nil
            let res = try await api.messages(in: folder, search: query, filter: shown, everywhere: !searchHere, category: category)
            // Another folder, search, filter or tab was picked meanwhile.
            guard folder == self.folder, query == search.trimmingCharacters(in: .whitespaces), shown == filter, category == (tabbed ? tab : nil) else { return }
            // Pinned messages older than the first page come along on top.
            let page = res.messages ?? []
            let have = Set(page.map(\.id))
            let extra = (res.pinned ?? []).filter { !have.contains($0.id) }
            pinnedExtra = extra.count
            messages = extra + page
            total = res.total
            offline = false
            if query.isEmpty, shown == .all { Spotlight.index(messages) }
            if !waiting.isEmpty { Task { await sendWaiting() } }
            saveWidget()
            error = res.errors?.first
            if let id = pendingOpen, messages.contains(where: { $0.id == id }) {
                pendingOpen = nil
                selection = id
            }
        } catch PetrelAPI.Failure.signedOut {
            phase = .signedOut
        } catch {
            if !messages.isEmpty, Self.isOffline(error) {
                offline = true
            } else {
                self.error = error.localizedDescription
            }
        }
    }

    /// Whether an error means there's no connection.
    static func isOffline(_ error: Error) -> Bool {
        guard let e = error as? URLError else { return false }
        return [.notConnectedToInternet, .networkConnectionLost, .timedOut, .cannotConnectToHost, .cannotFindHost, .dataNotAllowed, .internationalRoamingOff].contains(e.code)
    }

    func loadMore() async {
        guard let api, let folder, messages.count < total, !loading else { return }
        loading = true
        defer { loading = false }
        if let res = try? await api.messages(in: folder, offset: messages.count - pinnedExtra, search: search.trimmingCharacters(in: .whitespaces), filter: filter, everywhere: !searchHere, category: tabbed ? tab : nil), folder == self.folder {
            let have = Set(messages.map(\.id))
            messages += (res.messages ?? []).filter { !have.contains($0.id) }
        }
    }

    /// Unread messages in a role across mailboxes, for the sidebar.
    /// The inbox's unread count on the app's icon, as Mail shows it.
    /// The widget: the inbox's unread mail, newest first.
    private func saveWidget() {
        let n = unread(role: "inbox")
        // The inbox as shown, once its list is in.
        if folder == .role("inbox"), search.isEmpty, filter == .all, !(messages.isEmpty && n > 0) {
            InboxSnapshot(unread: n, items: messages.filter { !$0.seen }.prefix(6).map(\.widgetItem), updated: .now).save()
        } else if let old = InboxSnapshot.load(), old.unread != n {
            InboxSnapshot(unread: n, items: n == 0 ? [] : old.items, updated: .now).save()
        }
    }

    private func updateBadge() {
        let n = unread(role: "inbox")
        // What the open app showed is no news for the background check.
        if folder == .role("inbox") { NewMail.markSeen(messages.map(\.date).max()) }
        saveWidget()
        Task {
            let center = UNUserNotificationCenter.current()
            if await center.notificationSettings().authorizationStatus == .notDetermined {
                _ = try? await center.requestAuthorization(options: [.badge, .alert, .sound])
            }
            try? await center.setBadgeCount(n)
        }
    }

    func unread(role: String) -> Int {
        accounts.reduce(0) { n, a in n + (a.mailboxes ?? []).filter { $0.role == role }.reduce(0) { $0 + $1.unread } }
    }

    /// Mutes and follow-ups, beside the list; failing quietly keeps the last.
    func loadExtras(recheck: Bool = false) async {
        guard let api else { return }
        if let m = try? await api.muted() { muted = Set(m) }
        if let l = try? await api.labels() { labels = l }
        if let f = try? await api.followUps(recheck: recheck) { followUps = f }
        await loadTasks()
        if let p = try? await api.pickerName() { (picker, pickerInvoices) = p }
        if let s = try? await api.pgpStatus() { (pgpKeys, pgpUnlocked) = s }
        if let p = try? await api.prefs() {
            let tabsBefore = shared.tabs
            shared = Shared(threads: p["threads"] as? Bool ?? true, primary: p["primary"] as? Int, lastAccount: p["lastAccount"] as? Int, undoSend: p["undoSend"] as? Int ?? 5,
                            favorites: (p["favorites"] as? [[String: Any]] ?? []).compactMap { d in
                                guard let f = d["f"] as? String else { return nil }
                                return Favorite(f: f, a: d["a"] as? Int)
                            },
                            recentSearches: p["recentSearches"] as? [String] ?? [],
                            lastCalendar: p["lastCalendar"] as? String,
                            tabs: p["tabs"] as? Bool ?? true,
                            unsubscribed: p["unsubscribed"] as? [String] ?? [],
                            advance: p["advance"] as? String ?? "older",
                            workStart: p["workStart"] as? Int ?? 9,
                            workEnd: p["workEnd"] as? Int ?? 17,
                            markRead: p["markRead"] as? Int ?? 0,
                            nudges: p["nudges"] as? Bool ?? true)
            quickSteps = (p["quickSteps"] as? [[String: Any]] ?? []).compactMap { d in
                guard let name = d["name"] as? String, !name.isEmpty else { return nil }
                return QuickStep(name: name, read: d["read"] as? Bool ?? false, star: d["star"] as? Bool ?? false,
                                 label: (d["label"] as? String).flatMap { $0.isEmpty ? nil : $0 }, move: (d["move"] as? String).flatMap { $0.isEmpty ? nil : $0 })
            }
            highlights = (p["highlights"] as? [[String: Any]] ?? []).compactMap { d in
                guard let color = d["color"] as? String else { return nil }
                let from = (d["from"] as? String)?.trimmingCharacters(in: .whitespaces).lowercased(), subject = (d["subject"] as? String)?.trimmingCharacters(in: .whitespaces).lowercased()
                return Highlight(color: color, from: from?.isEmpty == false ? from : nil, subject: subject?.isEmpty == false ? subject : nil, toMe: d["toMe"] as? Bool ?? false)
            }
            zone2 = p["zone2"] as? String ?? ""
            // Tabs turned on or off on the web: the inbox shows all again, or the tab.
            if shared.tabs != tabsBefore, folder == .role("inbox") { await loadList() }
        }
        if let s = try? await api.scheduled() { scheduled = s.sorted { $0.sendAt < $1.sendAt } }
    }

    /// Sends a scheduled message now, or puts it back in Drafts.
    func scheduled(_ s: ScheduledMail, _ action: String) {
        guard let api else { return }
        scheduled.removeAll { $0.id == s.id }
        Task {
            do { try await api.scheduled(s.id, action) } catch { self.error = error.localizedDescription }
            await loadExtras()
            await refreshCounts()
            if folder == .role("drafts") || folder == .role("sent") { await loadList() }
        }
    }

    func isMuted(_ m: Summary) -> Bool { muted.contains(m.threadId) }

    /// Mutes a conversation and archives the message, as Gmail does.
    func mute(_ m: Summary) {
        muted.insert(m.threadId)
        Task {
            do { try await api?.mute([m.threadId], true) } catch { self.error = error.localizedDescription }
        }
        if folder != .role("archive") && folder != .role("trash") && m.mailboxRole == "inbox" { archive(m.id) }
    }

    func unmute(_ m: Summary) {
        muted.remove(m.threadId)
        Task {
            do { try await api?.mute([m.threadId], false) } catch { self.error = error.localizedDescription }
        }
    }

    func dismissFollowUp(_ f: FollowUp) {
        followUps.removeAll { $0.id == f.id }
        Task {
            do { try await api?.dismissFollowUp(f.id) } catch {
                self.error = error.localizedDescription
                await loadExtras()
            }
        }
    }

    /// Marks every unread message the list has as read.
    /// Trash or Spam is open: it can be emptied.
    var canEmpty: Bool {
        switch folder {
        case .role(let r): r == "trash" || r == "junk"
        case .mailbox(let a, let id, _):
            accounts.first { $0.id == a }?.mailboxes?.first { $0.id == id }.map { $0.role == "trash" || $0.role == "junk" } ?? false
        default: false
        }
    }

    /// Deletes everything in the open Trash or Spam, in every mailbox shown.
    func emptyFolder() {
        guard let api, canEmpty else { return }
        let ids: [String]
        switch folder {
        case .role(let r): ids = accounts.flatMap { ($0.mailboxes ?? []).filter { $0.role == r }.map(\.id) }
        case .mailbox(_, let id, _): ids = [id]
        default: ids = []
        }
        messages = []
        total = 0
        Task {
            for id in ids {
                do { try await api.emptyFolder(id) } catch { self.error = error.localizedDescription }
            }
            await refreshCounts()
            await loadList()
        }
    }

    func markAllRead() {
        let ids = messages.filter { !$0.seen }.map(\.id)
        guard !ids.isEmpty else { return }
        for i in messages.indices { messages[i].seen = true }
        if filter == .unread { messages = [] }
        Task {
            do { try await api?.act(ids, "read") } catch { self.error = error.localizedDescription }
            await refreshCounts()
            updateBadge()
        }
    }

    func markSeen(_ id: Summary.ID, _ seen: Bool = true) {
        guard let i = messages.firstIndex(where: { $0.id == id }), messages[i].seen != seen else { return }
        messages[i].seen = seen
        Task {
            try? await api?.act([id], seen ? "read" : "unread")
            await refreshCounts()
        }
    }

    func toggleFlag(_ id: Summary.ID) {
        guard let i = messages.firstIndex(where: { $0.id == id }) else { return }
        messages[i].flagged.toggle()
        let on = messages[i].flagged
        Task {
            try? await api?.act([id], on ? "flag" : "unflag")
            await refreshCounts()
        }
    }

    /// The labels on a message, in the web app's order.
    func labels(of m: Summary) -> [MailLabel] {
        let on = Set(m.keywords ?? [])
        return labels.filter { on.contains($0.keyword) }
    }

    /// Messages dropped on a sidebar item, as on the web: a folder,
    /// Starred or a label. Each payload holds message IDs, one per line.
    @discardableResult
    func drop(_ payload: [String], on target: Folder) -> Bool {
        let known = Set(messages.map(\.id))
        let ids = Set(payload.flatMap { $0.split(separator: "\n").map(String.init) }).intersection(known)
        guard !ids.isEmpty, target != folder else { return false }
        switch target {
        case .role("starred"):
            flag(ids, true)
            undo = Undo(text: String(localized: "Starred"), restore: nil)
        case .role(let r) where ["inbox", "archive", "trash", "junk"].contains(r):
            remove(ids, action: r)
        case .role:
            return false
        case .label(_, let keyword):
            guard let l = labels.first(where: { $0.keyword == keyword }) else { return false }
            setLabel(ids, l, on: true)
            undo = Undo(text: String(localized: "Labeled \(l.name)"), restore: nil)
        case .mailbox(let account, let id, _):
            // A folder takes its own mailbox's messages only.
            let fits = Set(messages.filter { ids.contains($0.id) && $0.accountId == account }.map(\.id))
            guard !fits.isEmpty else {
                error = String(localized: "Messages can only move to folders of their own mailbox.")
                return false
            }
            remove(fits, action: "move", mailbox: id)
        }
        return true
    }

    /// Puts a label on the messages given, or takes it off.
    func setLabel(_ ids: Set<Summary.ID>, _ label: MailLabel, on: Bool) {
        for i in messages.indices where ids.contains(messages[i].id) {
            var k = messages[i].keywords ?? []
            k.removeAll { $0 == label.keyword }
            if on { k.append(label.keyword) }
            messages[i].keywords = k
        }
        Task {
            do { try await api?.setLabel(Array(ids), label, on: on) } catch { self.error = error.localizedDescription }
        }
    }

    func archive(_ id: Summary.ID) { remove(id, action: "archive") }
    func delete(_ id: Summary.ID) { remove(id, action: "trash") }
    func junk(_ id: Summary.ID) { remove(id, action: "junk") }

    /// Moves a message to another folder of its mailbox.
    func move(_ id: Summary.ID, to mailbox: Mailbox) { remove(id, action: "move", mailbox: mailbox.id) }

    /// Puts a message away until a time; it comes back to the inbox, unread.
    func snooze(_ id: Summary.ID, until: Date) { remove(id, action: "snooze", until: until) }

    /// The folders a message can move to: its mailbox's others.
    func folders(for m: Summary) -> [Mailbox] {
        (accounts.first { $0.id == m.accountId }?.mailboxes ?? []).filter { $0.id != m.mailboxId }
    }

    private func remove(_ id: Summary.ID, action: String, mailbox: String? = nil, until: Date? = nil) {
        remove([id], action: action, mailbox: mailbox, until: until)
    }

    /// What the bar says after a move, for Undo.
    private func undoText(_ action: String, _ n: Int, mailbox: String?) -> String {
        switch action {
        case "archive": n == 1 ? String(localized: "Archived") : String(localized: "\(n) messages archived")
        case "trash": n == 1 ? String(localized: "Moved to Trash") : String(localized: "\(n) messages moved to Trash")
        case "junk": n == 1 ? String(localized: "Moved to Spam") : String(localized: "\(n) messages moved to Spam")
        case "snooze": String(localized: "Snoozed")
        default: String(localized: "Moved to \(mailbox ?? "")")
        }
    }

    /// The mailbox a new message starts in: the one last written from (on
    /// any device), else the main one, else the first.
    var defaultAccount: Int {
        // Not a shared mailbox I may only read.
        let sendable = accounts.filter(\.canSend)
        let ids = Set(sendable.map(\.id))
        let local = UserDefaults.standard.integer(forKey: "lastAccount")
        return [shared.lastAccount, local, shared.primary].compactMap { $0 }.first { ids.contains($0) } ?? sendable.first?.id ?? accounts.first?.id ?? 0
    }

    /// Saves a shared setting, here at once and for the web app.
    /// The folder a search result is in, when the search spans folders and
    /// it isn't the inbox; nil otherwise.
    func folderName(of m: Summary) -> String? {
        guard !search.trimmingCharacters(in: .whitespaces).isEmpty, !searchHere,
              folder?.searchesEverywhere ?? false, m.mailboxRole != "inbox" else { return nil }
        if let r = Folder.roles.first(where: { $0.role == m.mailboxRole }) { return r.title }
        return accounts.lazy.compactMap { $0.mailboxes?.first { $0.id == m.mailboxId }?.name }.first
    }

    /// Keeps the search shown among the recent ones, newest first.
    func rememberSearch() {
        let q = search.trimmingCharacters(in: .whitespaces)
        guard !q.isEmpty else { return }
        let list = Array(([q] + shared.recentSearches.filter { $0 != q }).prefix(8))
        guard list != shared.recentSearches else { return }
        setShared("recentSearches", list) { $0.recentSearches = list }
    }

    func clearRecentSearches() {
        setShared("recentSearches", [String]()) { $0.recentSearches = [] }
    }

    func setShared(_ key: String, _ value: Any?, _ change: (inout Shared) -> Void) {
        change(&shared)
        Task {
            do { try await api?.setPrefs([key: value]) } catch { self.error = error.localizedDescription }
        }
    }

    /// Sends after a few seconds (Settings: Undo Send), as the web app
    /// does: Undo keeps it as a draft and opens it again to change.
    /// Sends, then archives `archive` (Send & Archive: the conversation
    /// answered leaves the inbox).
    func send(_ out: PetrelAPI.Outgoing, archive: Set<Summary.ID> = []) {
        guard let api else { return }
        let key = UUID()
        let wait = Double(min(30, max(5, shared.undoSend)))
        var done = false
        let go: () -> Void = { [weak self] in
            guard !done else { return }
            done = true
            self?.outbox[key] = nil
            Task { [weak self] in
                do {
                    try await api.send(out)
                    self?.wroteFrom(out.accountId)
                    if !archive.isEmpty { self?.remove(archive, action: "archive") }
                    try? await Task.sleep(for: .seconds(1))
                    await self?.reload()
                } catch where MailModel.isOffline(error) {
                    // No connection: it waits in the outbox, as in Mail.
                    self?.queue(out)
                } catch {
                    self?.error = error.localizedDescription
                    await self?.keepAsDraft(out)
                }
            }
        }
        outbox[key] = go
        undo = Undo(text: String(localized: "Sending…"), seconds: wait) { [weak self] in
            guard !done else { return }
            done = true
            self?.outbox[key] = nil
            await self?.keepAsDraft(out)
        }
        Task {
            try? await Task.sleep(for: .seconds(wait))
            go()
        }
    }

    /// Messages written without a connection, sent once there is one.
    var waiting: [PetrelAPI.Outgoing] = Offline.loadOutbox()

    private func queue(_ out: PetrelAPI.Outgoing) {
        waiting.append(out)
        Offline.saveOutbox(waiting)
        offline = true
        undo = Undo(text: String(localized: "No connection: it goes once you’re online"), restore: nil)
    }

    /// Sends what waits in the outbox, oldest first; stops while offline.
    func sendWaiting() async {
        guard let api, !waiting.isEmpty, !sendingWaiting else { return }
        sendingWaiting = true
        defer { sendingWaiting = false }
        var sent = 0
        while let out = waiting.first {
            do {
                try await api.send(out)
                sent += 1
                wroteFrom(out.accountId)
            } catch where Self.isOffline(error) {
                break
            } catch {
                self.error = error.localizedDescription
                await keepAsDraft(out)
            }
            waiting.removeFirst()
            Offline.saveOutbox(waiting)
        }
        if sent > 0 { undo = Undo(text: sent == 1 ? String(localized: "Message sent") : String(localized: "\(sent) messages sent"), restore: nil) }
    }
    private var sendingWaiting = false

    /// Sends every waiting message now, as the app leaves the screen.
    func flushOutbox() {
        for go in outbox.values { go() }
    }

    /// A message that wasn't sent, saved to Drafts and opened again.
    private func keepAsDraft(_ out: PetrelAPI.Outgoing) async {
        guard let api else { return }
        do {
            let id = try await api.saveDraft(out)
            if !id.isEmpty { reopen = try await api.message(id) }
            if folder == .role("drafts") { await loadList() }
        } catch {
            self.error = error.localizedDescription
        }
    }

    /// The colours the web app gives new labels, in turn.
    static let labelPalette = ["#3b82f6", "#e64980", "#2f9e44", "#f59f00", "#7c5cff", "#0f9d8f", "#e8590c"]
    static let labelColorNames = [String(localized: "Blue"), String(localized: "Pink"), String(localized: "Green"), String(localized: "Yellow"), String(localized: "Purple"), String(localized: "Teal"), String(localized: "Orange")]

    /// Saves the labels, here at once and for the web app.
    func saveLabels(_ list: [MailLabel]) {
        labels = list
        let json = list.map { ["name": $0.name, "color": $0.color] }
        Task {
            do { try await api?.setPrefs(["labels": json]) } catch { self.error = error.localizedDescription }
        }
    }

    func addLabel(_ name: String) {
        let n = name.trimmingCharacters(in: .whitespaces)
        guard !n.isEmpty, !labels.contains(where: { $0.keyword == MailLabel(name: n, color: "").keyword }) else { return }
        saveLabels(labels + [MailLabel(name: n, color: Self.labelPalette[labels.count % Self.labelPalette.count])])
    }

    func editLabel(_ l: MailLabel, name: String? = nil, color: String? = nil) {
        let now = MailLabel(name: name?.trimmingCharacters(in: .whitespaces) ?? l.name, color: color ?? l.color)
        guard !now.name.isEmpty else { return }
        guard now.keyword != l.keyword else {
            saveLabels(labels.map { $0 == l ? now : $0 })
            return
        }
        // Its messages and a favorite of it follow the new name, saved in
        // one go so neither write undoes the other.
        labels = labels.map { $0 == l ? now : $0 }
        let from = "label:" + l.keyword, to = "label:" + now.keyword
        shared.favorites = shared.favorites.map { $0.f == from ? Favorite(f: to, a: $0.a) : $0 }
        if case .label(_, l.keyword) = folder { folder = .label(name: now.name, keyword: now.keyword) }
        Task {
            do {
                try await api?.setPrefs(["labels": labels.map { ["name": $0.name, "color": $0.color] }, "favorites": shared.favorites.map(\.json)])
                _ = try await api?.renameLabel(from: l.name, to: now.name)
                await loadList()
            } catch { self.error = error.localizedDescription }
        }
    }

    /// Remembers the mailbox just written from, here and for the web app.
    func wroteFrom(_ account: Int) {
        UserDefaults.standard.set(account, forKey: "lastAccount")
        guard shared.lastAccount != account else { return }
        setShared("lastAccount", account) { $0.lastAccount = account }
    }

    // MARK: Conversations

    /// Pinned messages on top that the list's first page didn't bring.
    private var pinnedExtra = 0

    /// Pins conversations to the top of the inbox, or unpins them.
    func pin(_ ids: Set<Summary.ID>, on: Bool) {
        for i in messages.indices where ids.contains(messages[i].id) { messages[i].pinned = on }
        undo = Undo(text: on ? String(localized: "Pinned to the top of the inbox") : String(localized: "Unpinned"))
        Task {
            do { _ = try await api?.act(Array(ids), on ? "pin" : "unpin") } catch {
                self.error = error.localizedDescription
                await loadList()
            }
        }
    }

    func isPinned(_ thread: [Summary]) -> Bool { thread.contains { $0.pinned == true } }

    /// Gmail's nudge, as the web shows it: how many days ago a conversation
    /// that seems to wait for an answer came in, if it is still unanswered
    /// after two days (up to two weeks), from a person, in the inbox; else 0.
    func nudge(_ thread: [Summary]) -> Int {
        guard shared.nudges, folder == .role("inbox"), let m = thread.last else { return 0 }
        let mine = Set(accounts.map { $0.email.lowercased() })
        if !(m.category ?? "").isEmpty || ["sent", "drafts"].contains(m.mailboxRole) { return 0 }
        if thread.contains(where: { $0.answered == true || $0.mailboxRole == "sent" || mine.contains($0.from?.first?.email.lowercased() ?? "") }) { return 0 }
        let from = m.from?.first?.email.lowercased() ?? ""
        if from.isEmpty || from.range(of: #"^(no-?reply|do-?not-?reply|mailer-daemon|postmaster|notifications?|info|news(letter)?)@"#, options: .regularExpression) != nil { return 0 }
        let cal = Calendar.current
        let days = cal.dateComponents([.day], from: cal.startOfDay(for: m.date), to: cal.startOfDay(for: .now)).day ?? 0
        guard (2...14).contains(days) else { return 0 }
        let text = m.subject + " " + m.preview
        let asks = text.contains("?") || text.range(of: #"\b(please|could you|can you|let me know|bitte|kannst du|könntest du|können sie|könnten sie|gib mir bescheid|sag mir|rückmeldung)\b"#, options: [.regularExpression, .caseInsensitive]) != nil
        return asks ? days : 0
    }

    /// The list as conversations, as Gmail groups them: the messages of a
    /// thread together, oldest first, in the order the list has them. In
    /// the inbox, pinned ones come first, as Outlook shows them.
    var threads: [[Summary]] {
        let list = grouped
        guard folder == .role("inbox"), search.trimmingCharacters(in: .whitespaces).isEmpty else { return list }
        let pinned = list.filter(isPinned)
        return pinned.isEmpty ? list : pinned + list.filter { !isPinned($0) }
    }

    private var grouped: [[Summary]] {
        // In a Focus that shows some mailboxes only, the others' mail stays out.
        let messages = focus.map { f in self.messages.filter { f.contains($0.accountId) } } ?? self.messages
        if !shared.threads { return messages.map { [$0] } }
        var order: [String] = []
        var groups: [String: [Summary]] = [:]
        for m in messages {
            if groups[m.threadId] == nil { order.append(m.threadId) }
            groups[m.threadId, default: []].append(m)
        }
        return order.map { groups[$0]!.sorted { $0.date < $1.date } }
    }

    /// The conversation a message is in, oldest first.
    func thread(of id: Summary.ID) -> [Summary] {
        guard let m = messages.first(where: { $0.id == id }) else { return [] }
        if !shared.threads { return [m] }
        return messages.filter { $0.threadId == m.threadId }.sorted { $0.date < $1.date }
    }

    /// The messages given and the rest of their conversations.
    func expand(_ ids: Set<Summary.ID>) -> Set<Summary.ID> {
        let threadIds = Set(messages.filter { ids.contains($0.id) }.map(\.threadId))
        return ids.union(messages.filter { threadIds.contains($0.threadId) }.map(\.id))
    }

    // MARK: Several at once

    /// Archives, trashes, marks spam, moves or snoozes messages in one
    /// request; Undo puts each back in the folder it came from.
    func remove(_ ids: Set<Summary.ID>, action: String, mailbox: String? = nil, until: Date? = nil) {
        guard !ids.isEmpty else { return }
        let gone = messages.filter { ids.contains($0.id) }
        selection = neighbour(leaving: ids)
        messages.removeAll { ids.contains($0.id) }
        let name = mailbox.flatMap { m in accounts.flatMap { $0.mailboxes ?? [] }.first { $0.id == m }?.name }
        let job = Task { () -> [String: String]? in
            do {
                let moved = try await api?.act(Array(ids), action, mailbox: mailbox, until: until) ?? [:]
                await refreshCounts()
                return moved
            } catch {
                self.error = error.localizedDescription
                await loadList()
                return nil
            }
        }
        undo = Undo(text: undoText(action, ids.count, mailbox: name)) { [weak self] in
            guard let self, let moved = await job.value else { return }
            // Each message back to its folder, by its ID where it is now.
            let byBox = Dictionary(grouping: gone, by: \.mailboxId)
            for (box, list) in byBox {
                try? await self.api?.act(list.map { moved[$0.id] ?? $0.id }, "move", mailbox: box)
            }
            await self.loadList()
            await self.refreshCounts()
        }
    }

    // MARK: Tasks

    func loadTasks() async {
        if let t = try? await api?.tasks() { tasks = t }
    }

    /// Makes a to-do of a message: its subject, linking back to it.
    func addTask(_ s: Summary) {
        Task {
            do {
                try await api?.saveTask(account: s.accountId, title: s.subject.isEmpty ? String(localized: "(no subject)") : s.subject, message: s.id)
                await loadTasks()
                undo = Undo(text: String(localized: "Added to Tasks"), restore: nil)
            } catch { self.error = error.localizedDescription }
        }
    }

    func newTask(_ title: String) {
        let t = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty, let account = accounts.first?.id else { return }
        Task {
            do {
                try await api?.saveTask(account: shared.lastAccount ?? shared.primary ?? account, title: t)
                await loadTasks()
            } catch { self.error = error.localizedDescription }
        }
    }

    /// Changes a to-do: ticked off, renamed or given another due day.
    func update(_ task: TaskItem) {
        if let i = tasks.firstIndex(where: { $0.id == task.id }) { tasks[i] = task }
        Task {
            do {
                try await api?.saveTask(id: task.id, title: task.title, note: task.note ?? "", due: task.dueDay, done: task.done)
                if let api { await EventReminders.refresh(api) }
            } catch {
                self.error = error.localizedDescription
                await loadTasks()
            }
        }
    }

    func delete(_ task: TaskItem) {
        tasks.removeAll { $0.id == task.id }
        Task {
            do {
                try await api?.deleteCalendarItem(task.id)
                if let api { await EventReminders.refresh(api) }
            } catch {
                self.error = error.localizedDescription
                await loadTasks()
            }
        }
    }

    /// The emoji a message can be reacted with, as in the web app.
    static let reactions = ["👍", "❤️", "😂", "😮", "😢", "🙏"]

    /// Reacts to a message with an emoji, as Gmail does: a short reply to
    /// everyone on it that Gmail and Petrel show as a reaction, and other
    /// mail programs as its text.
    func react(to m: Message, with emoji: String) {
        let from = m.from ?? []
        let mine = from.contains { isMine($0.email) }
        let target = mine ? (m.to ?? []) : ((m.replyTo?.isEmpty == false ? m.replyTo : nil) ?? from)
        var seen = Set(target.map { $0.email.lowercased() })
        var cc: [String] = []
        for a in (m.to ?? []) + (m.cc ?? []) where !isMine(a.email) && !seen.contains(a.email.lowercased()) {
            seen.insert(a.email.lowercased())
            cc.append(a.email)
        }
        let acc = accounts.first { $0.id == m.accountId }
        let who = (acc?.displayName).flatMap { $0.isEmpty ? nil : $0 } ?? acc?.email ?? ""
        let text = String(localized: "\(who) reacted with \(emoji)")
        let escaped = text.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;")
        let subject = m.subject.replacing(try! Regex("(?i)^((re|aw)\\s*:\\s*)+"), with: "")
        var out = PetrelAPI.Outgoing(accountId: m.accountId, to: target.map(\.email).joined(separator: ", "), subject: "Re: " + subject, html: "<p>\(escaped)</p>", text: text)
        out.cc = cc.joined(separator: ", ")
        out.replyTo = m.id
        out.reaction = emoji
        Task {
            do {
                try await api?.send(out)
                undo = Undo(text: String(localized: "Reacted with \(emoji)"), restore: nil)
                await loadList()
            } catch { self.error = error.localizedDescription }
        }
    }

    /// Whether an address is one of the user's own mailboxes or identities.
    /// The colour conditional formatting gives a conversation: the first
    /// rule one of its messages matches.
    func highlight(_ thread: [Summary]) -> String? {
        for r in highlights where r.from != nil || r.subject != nil || r.toMe {
            let hit = thread.contains { m in
                (r.from.map { f in (m.from ?? []).contains { $0.email.lowercased().contains(f) || ($0.name ?? "").lowercased().contains(f) } } ?? true)
                    && (r.subject.map { m.subject.lowercased().contains($0) } ?? true)
                    && (!r.toMe || (m.to ?? []).contains { isMine($0.email) })
            }
            if hit { return r.color }
        }
        return nil
    }

    func isMine(_ email: String) -> Bool {
        let e = email.lowercased()
        return accounts.contains { $0.email.lowercased() == e || ($0.identities ?? []).contains { $0.email.lowercased() == e } }
    }

    /// Saves a sender to the address book Petrel's web app keeps.
    func addContact(email: String, name: String) {
        Task {
            do {
                try await api?.addContact(email: email, name: name)
                undo = Undo(text: String(localized: "\(name.isEmpty ? email : name) added to Contacts"), restore: nil)
            } catch { self.error = error.localizedDescription }
        }
    }

    /// Archives or trashes everything in the inboxes from one sender, as
    /// the web's "Archive all from …" does; Undo puts it all back.
    /// Makes a rule for a sender's mail and, if asked, does the same to
    /// their messages in the inbox now (Gmail's "Also apply to matching
    /// conversations"). Answers how many messages it sorted.
    func createRule(account: Int, from email: String, steps s: RuleSteps, onServer: Bool, existing: Bool) async throws -> Int {
        guard let api, onServer || existing else { return 0 }
        var acts: [PetrelAPI.Rule.Action] = []
        if s.read { acts.append(.init(type: "read")) }
        if s.star { acts.append(.init(type: "star")) }
        if let l = s.label { acts.append(.init(type: "label", value: l.keyword)) }
        if s.trash {
            acts.append(.init(type: "delete"))
        } else if let m = s.move {
            acts.append(.init(type: "move", value: m.path ?? m.name))
        }
        // The server runs it on the inbox too, with the filter's own tests.
        let rule = PetrelAPI.Rule(name: email, conditions: [.init(field: "from", op: "contains", value: email)], actions: acts)
        let n = try await api.addRule(account: account, rule, save: onServer, apply: existing)
        if n > 0 {
            if s.trash || s.move != nil, let sel = selection, let m = messages.first(where: { $0.id == sel }),
               m.accountId == account, m.from?.contains(where: { $0.email.lowercased().contains(email.lowercased()) }) == true {
                selection = nil
            }
            await loadList()
            await refreshCounts()
        }
        return n
    }

    func sweep(from email: String, name: String, action: String) {
        Task {
            guard let api else { return }
            do {
                let res = try await api.messages(in: .role("inbox"), search: "from:" + email)
                let ids = (res.messages ?? []).filter { $0.from?.contains { $0.email.lowercased() == email.lowercased() } ?? false }.map(\.id)
                guard !ids.isEmpty else {
                    undo = Undo(text: String(localized: "No messages from \(name) in the inbox"), restore: {})
                    return
                }
                if let s = selection, ids.contains(s) { selection = nil }
                messages.removeAll { ids.contains($0.id) }
                let moved = try await api.act(ids, action)
                await refreshCounts()
                let n = ids.count
                let text = switch (action, n) {
                case ("archive", 1): String(localized: "Archived 1 from \(name)")
                case ("archive", _): String(localized: "Archived \(n) from \(name)")
                case (_, 1): String(localized: "Deleted 1 from \(name)")
                default: String(localized: "Deleted \(n) from \(name)")
                }
                undo = Undo(text: text) { [weak self] in
                    guard let self else { return }
                    try? await self.api?.act(ids.map { moved[$0] ?? $0 }, "inbox")
                    await self.loadList()
                    await self.refreshCounts()
                }
            } catch {
                self.error = error.localizedDescription
                await loadList()
            }
        }
    }

    /// Marks several messages read or unread.
    func markSeen(_ ids: Set<Summary.ID>, _ seen: Bool) {
        let change = messages.filter { ids.contains($0.id) && $0.seen != seen }.map(\.id)
        guard !change.isEmpty else { return }
        for i in messages.indices where ids.contains(messages[i].id) { messages[i].seen = seen }
        Task {
            try? await api?.act(change, seen ? "read" : "unread")
            await refreshCounts()
        }
    }

    /// Keeps the Quick Steps, here and for the web app.
    func saveHighlights(_ rules: [Highlight]) {
        highlights = rules
        let json: [[String: Any]] = rules.map { r in
            var d: [String: Any] = ["color": r.color]
            if let f = r.from { d["from"] = f }
            if let s = r.subject { d["subject"] = s }
            if r.toMe { d["toMe"] = true }
            return d
        }
        Task {
            do { try await api?.setPrefs(["highlights": json]) } catch { self.error = error.localizedDescription }
        }
    }

    func saveQuickSteps(_ steps: [QuickStep]) {
        quickSteps = steps
        let json: [[String: Any]] = steps.map { s in
            var d: [String: Any] = ["name": s.name]
            if s.read { d["read"] = true }
            if s.star { d["star"] = true }
            if let l = s.label { d["label"] = l }
            if let m = s.move { d["move"] = m }
            return d
        }
        Task {
            do { try await api?.setPrefs(["quickSteps": json]) } catch { self.error = error.localizedDescription }
        }
    }

    /// Runs a Quick Step: marks first, in order, then moves, so the
    /// server sees each change on the messages where they still are.
    func run(_ s: QuickStep, on ids: Set<Summary.ID>) {
        let ids = ids.filter { id in messages.contains { $0.id == id } }
        guard !ids.isEmpty, let api else { return }
        let label = s.label.map { k in labels.first { $0.keyword == k } ?? MailLabel(name: k, color: "#7d8798") }
        for i in messages.indices where ids.contains(messages[i].id) {
            if s.read { messages[i].seen = true }
            if s.star { messages[i].flagged = true }
            if let label {
                var k = messages[i].keywords ?? []
                if !k.contains(label.keyword) { k.append(label.keyword) }
                messages[i].keywords = k
            }
        }
        // Where it moves: a role, or a folder of one mailbox (that mailbox's messages only).
        var moveIDs = ids
        var action: String?
        var box: String?
        if let m = s.move, folder != .role(m) {
            if ["archive", "trash", "inbox", "junk"].contains(m) {
                action = m
            } else if let owner = accounts.first(where: { ($0.mailboxes ?? []).contains { $0.id == m } }) {
                action = "move"
                box = m
                moveIDs = Set(messages.filter { ids.contains($0.id) && $0.accountId == owner.id }.map(\.id))
            }
        }
        Task {
            do {
                if s.read { _ = try await api.act(Array(ids), "read") }
                if s.star { _ = try await api.act(Array(ids), "flag") }
                if let label { try await api.setLabel(Array(ids), label, on: true) }
            } catch {
                self.error = error.localizedDescription
            }
            if let action, !moveIDs.isEmpty {
                remove(moveIDs, action: action, mailbox: box)
            } else {
                await refreshCounts()
                undo = Undo(text: String(localized: "\(s.name): done"), seconds: 3)
            }
        }
    }

    /// Stars or unstars several messages.
    func flag(_ ids: Set<Summary.ID>, _ on: Bool) {
        let change = messages.filter { ids.contains($0.id) && $0.flagged != on }.map(\.id)
        guard !change.isEmpty else { return }
        for i in messages.indices where ids.contains(messages[i].id) { messages[i].flagged = on }
        Task {
            try? await api?.act(change, on ? "flag" : "unflag")
            await refreshCounts()
        }
    }

    /// The folders' unread counts, after something changed them.
    /// Keeps the list and counts current while the app is open, as the web
    /// does: Petrel says when a mailbox changes; a burst of changes is one
    /// refresh. Reconnects after a dropped stream, a little later each time.
    func watch() async {
        var wait = 2.0
        var pending: Task<Void, Never>?
        while !Task.isCancelled, phase == .signedIn, let api {
            do {
                try await api.events { [weak self] _ in
                    wait = 2
                    pending?.cancel()
                    pending = Task { [weak self] in
                        try? await Task.sleep(for: .milliseconds(600))
                        guard !Task.isCancelled, let self else { return }
                        await self.refreshCounts()
                        await self.loadList()
                    }
                }
            } catch PetrelAPI.Failure.signedOut {
                phase = .signedOut
                return
            } catch {}
            try? await Task.sleep(for: .seconds(wait))
            wait = min(wait * 2, 60)
        }
    }

    /// Makes, renames or deletes a folder; a deleted one that was open
    /// leaves for the inbox.
    func folderOp(_ op: String, account: Int, folder: String = "", name: String = "") async {
        guard let api else { return }
        do {
            try await api.folderOp(op, account: account, folder: folder, name: name)
            if op != "create", case .mailbox(account, folder, _) = self.folder {
                self.folder = op == "delete" ? .role("inbox") : .mailbox(account: account, id: folder, name: name)
            }
            await refreshCounts()
        } catch {
            self.error = error.localizedDescription
        }
    }

    /// The accounts with the main mailbox first, as the web lists them.
    /// How many mailboxes the current Focus hides.
    var hiddenByFocus: Int { focus == nil ? 0 : accounts.count - ordered.count }

    var ordered: [Account] {
        let shown = focus.map { f in accounts.filter { f.contains($0.id) } } ?? accounts
        guard let p = shared.primary, let a = shown.first(where: { $0.id == p }) else { return shown }
        return [a] + shown.filter { $0.id != p }
    }

    private func refreshCounts() async {
        if let fresh = try? await api?.accounts() { accounts = fresh }
        updateBadge()
    }
}

extension MailModel {
    /// Opens the user's OpenPGP keys; the error to show, or nil.
    func unlockKeys(_ passphrase: String) async -> String? {
        guard let api else { return nil }
        do {
            try await api.unlockKeys(passphrase)
            pgpUnlocked = true
            return nil
        } catch {
            return error.localizedDescription
        }
    }
}
