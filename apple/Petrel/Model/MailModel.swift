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
    var folder: Folder? = .role("inbox")
    var messages: [Summary] = []
    var total = 0
    var selection: Summary.ID?
    /// Words to look for in the folder shown; empty shows all of it.
    var search = ""
    /// Unread, starred or with attachments only.
    var filter: ListFilter = .all
    var loading = false
    var error: String?

    var api: PetrelAPI? { server.map(PetrelAPI.init) }

    init() {
        server = UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:))
    }

    // MARK: Session

    /// On launch: signed in if the app's session still holds.
    func start() async {
        guard server != nil else { phase = .signedOut; return }
        await PetrelAPI.shareSession()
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
        await PetrelAPI.shareSession()
        await reload()
    }

    func signOut() async {
        await api?.signOut()
        await PetrelAPI.forgetSession()
        accounts = []
        messages = []
        selection = nil
        phase = .signedOut
        updateBadge() // signed out: no count on the icon
    }

    // MARK: Mail

    func reload() async {
        guard let api else { phase = .signedOut; return }
        do {
            accounts = try await api.accounts()
            phase = .signedIn
            updateBadge()
            await loadList()
        } catch PetrelAPI.Failure.signedOut {
            phase = .signedOut
        } catch {
            self.error = error.localizedDescription
            if phase == .checking { phase = .signedOut }
        }
    }

    func loadList() async {
        guard let api, let folder else { return }
        loading = true
        defer { loading = false }
        do {
            let query = search.trimmingCharacters(in: .whitespaces)
            let shown = filter
            let res = try await api.messages(in: folder, search: query, filter: shown)
            // Another folder, search or filter was picked meanwhile.
            guard folder == self.folder, query == search.trimmingCharacters(in: .whitespaces), shown == filter else { return }
            messages = res.messages ?? []
            total = res.total
            error = res.errors?.first
        } catch PetrelAPI.Failure.signedOut {
            phase = .signedOut
        } catch {
            self.error = error.localizedDescription
        }
    }

    func loadMore() async {
        guard let api, let folder, messages.count < total, !loading else { return }
        loading = true
        defer { loading = false }
        if let res = try? await api.messages(in: folder, offset: messages.count, search: search.trimmingCharacters(in: .whitespaces), filter: filter), folder == self.folder {
            let have = Set(messages.map(\.id))
            messages += (res.messages ?? []).filter { !have.contains($0.id) }
        }
    }

    /// Unread messages in a role across mailboxes, for the sidebar.
    /// The inbox's unread count on the app's icon, as Mail shows it.
    private func updateBadge() {
        let n = unread(role: "inbox")
        Task {
            let center = UNUserNotificationCenter.current()
            if await center.notificationSettings().authorizationStatus == .notDetermined {
                _ = try? await center.requestAuthorization(options: [.badge])
            }
            try? await center.setBadgeCount(n)
        }
    }

    func unread(role: String) -> Int {
        accounts.reduce(0) { n, a in n + (a.mailboxes ?? []).filter { $0.role == role }.reduce(0) { $0 + $1.unread } }
    }

    /// Marks every unread message the list has as read.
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
        if selection == id { selection = nil }
        messages.removeAll { $0.id == id }
        Task {
            do { try await api?.act([id], action, mailbox: mailbox, until: until) } catch {
                self.error = error.localizedDescription
                await loadList()
            }
            await refreshCounts()
        }
    }

    /// The folders' unread counts, after something changed them.
    private func refreshCounts() async {
        if let fresh = try? await api?.accounts() { accounts = fresh }
        updateBadge()
    }
}
