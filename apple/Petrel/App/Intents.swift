import AppIntents
import SwiftUI

/// Hands what Siri, Shortcuts or Spotlight asked for to the app's window,
/// once it is up: an intent may start the app.
@MainActor
final class AppRoute {
    static let shared = AppRoute()
    enum Action { case compose, search(String), calendar }
    /// Runs an action; set when the mail view is showing.
    var run: ((Action) -> Void)?
    /// An action asked for before the window was ready.
    var waiting: Action?

    func perform(_ action: Action) {
        if let run { run(action) } else { waiting = action }
    }
}

/// Which mailboxes the current Focus shows, as the Focus filter set it
/// (kept on the device; empty: all).
enum FocusMailboxes {
    static let changed = Notification.Name("PetrelFocusMailboxesChanged")
    private static let key = "focusMailboxes"
    private static let listKey = "focusMailboxList"

    static var current: Set<Int>? {
        let ids = UserDefaults.standard.array(forKey: key) as? [Int] ?? []
        return ids.isEmpty ? nil : Set(ids)
    }

    static func set(_ ids: [Int]) {
        UserDefaults.standard.set(ids, forKey: key)
        NotificationCenter.default.post(name: changed, object: nil)
    }

    /// The mailboxes, for the Focus filter's list, which Settings shows
    /// while the app may not be running.
    static func remember(_ accounts: [Account]) {
        UserDefaults.standard.set(accounts.map { ["id": $0.id, "email": $0.email] as [String: Any] }, forKey: listKey)
    }

    static var known: [MailboxEntity] {
        (UserDefaults.standard.array(forKey: listKey) as? [[String: Any]] ?? []).compactMap { d in
            guard let id = d["id"] as? Int, let email = d["email"] as? String else { return nil }
            return MailboxEntity(id: id, email: email)
        }
    }
}

/// A mailbox, as the Focus filter offers them.
struct MailboxEntity: AppEntity {
    let id: Int
    let email: String
    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Mailbox"
    static let defaultQuery = MailboxQuery()
    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(email)") }
}

struct MailboxQuery: EntityQuery {
    func entities(for identifiers: [Int]) async throws -> [MailboxEntity] {
        FocusMailboxes.known.filter { identifiers.contains($0.id) }
    }
    func suggestedEntities() async throws -> [MailboxEntity] { FocusMailboxes.known }
}

/// A Focus filter, as Apple Mail has: while a Focus is on, Petrel shows
/// only the mailboxes picked for it, and only their mail makes a sound.
struct PetrelFocusFilter: SetFocusFilterIntent {
    static let title: LocalizedStringResource = "Set Mailboxes"
    static let description: IntentDescription? = IntentDescription("Show and notify only these mailboxes while this Focus is on.")

    @Parameter(title: "Mailboxes")
    var mailboxes: [MailboxEntity]?

    var displayRepresentation: DisplayRepresentation {
        let names = (mailboxes ?? []).map(\.email)
        return DisplayRepresentation(title: names.isEmpty ? "All Mailboxes" : "\(names.joined(separator: ", "))")
    }

    var appContext: FocusFilterAppContext {
        let ids = (mailboxes ?? []).map { String($0.id) }
        return FocusFilterAppContext(notificationFilterPredicate: ids.isEmpty ? nil : NSPredicate(format: "SELF IN %@", ids))
    }

    func perform() async throws -> some IntentResult {
        let ids = (mailboxes ?? []).map(\.id)
        await MainActor.run { FocusMailboxes.set(ids) }
        return .result()
    }
}

struct NewMessageIntent: AppIntent {
    static let title: LocalizedStringResource = "New Email"
    static let description = IntentDescription("Starts a new email in Petrel.")
    static let openAppWhenRun = true

    @MainActor
    func perform() async throws -> some IntentResult {
        AppRoute.shared.perform(.compose)
        return .result()
    }
}

struct SearchMailIntent: AppIntent {
    static let title: LocalizedStringResource = "Search Mail"
    static let description = IntentDescription("Searches all your mail in Petrel.")
    static let openAppWhenRun = true

    @Parameter(title: "Search For", requestValueDialog: "What should Petrel look for?")
    var query: String

    @MainActor
    func perform() async throws -> some IntentResult {
        AppRoute.shared.perform(.search(query))
        return .result()
    }
}

/// "How many unread emails do I have?": answered from what the app last
/// saw, without opening it.
struct UnreadMailIntent: AppIntent {
    static let title: LocalizedStringResource = "Unread Mail"
    static let description = IntentDescription("Tells how many unread emails are in your inbox, and the newest ones.")

    func perform() async throws -> some IntentResult & ReturnsValue<Int> & ProvidesDialog {
        guard let s = InboxSnapshot.load() else {
            return .result(value: 0, dialog: "Open Petrel once to see your unread mail here.")
        }
        guard s.unread > 0 else { return .result(value: 0, dialog: "No unread emails. Your inbox is all read.") }
        let newest = s.items.prefix(3).map { "\($0.sender): \($0.subject)" }.joined(separator: "\n")
        let head: LocalizedStringResource = s.unread == 1 ? "1 unread email." : "\(s.unread) unread emails."
        return .result(value: s.unread, dialog: IntentDialog("\(String(localized: head))\n\(newest)"))
    }
}

/// The signed-in server, for intents that answer without opening the app.
private func intentAPI() -> PetrelAPI? {
    UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:)).map { PetrelAPI(server: $0) }
}

/// "What's my next meeting?", as Siri answers for Calendar: the next event
/// in the user's keel calendars, without opening the app.
struct NextEventIntent: AppIntent {
    static let title: LocalizedStringResource = "Next Event"
    static let description = IntentDescription("Tells what's next in your calendar: when, where and with whom.")

    func perform() async throws -> some IntentResult & ProvidesDialog {
        guard let api = intentAPI() else { return .result(dialog: "Sign in to Petrel first.") }
        let now = Date.now
        let events = try await api.events(from: now.addingTimeInterval(-3600), to: now.addingTimeInterval(14 * 86400))
        // The next one still to come, or one going on now; all-day ones
        // only if nothing else is on the same day.
        let timed = events.filter { !$0.allDay && $0.end > now }.sorted { $0.start < $1.start }
        guard let e = timed.first ?? events.filter({ $0.allDay && $0.end > now }).min(by: { $0.start < $1.start }) else {
            return .result(dialog: "Nothing in your calendar for the next two weeks.")
        }
        let title = e.title.isEmpty ? String(localized: "Event") : e.title
        var when: String
        if e.allDay {
            when = e.start.formatted(.dateTime.weekday(.wide).day().month(.wide))
        } else if e.start <= now {
            when = String(localized: "now, until \(e.end.formatted(date: .omitted, time: .shortened))")
        } else {
            let day = Calendar.current.isDateInToday(e.start) ? String(localized: "today") : Calendar.current.isDateInTomorrow(e.start) ? String(localized: "tomorrow") : e.start.formatted(.dateTime.weekday(.wide).day().month(.wide))
            when = "\(day), \(e.start.formatted(date: .omitted, time: .shortened))"
        }
        var lines = ["\(title): \(when)"]
        if let l = e.location, !l.isEmpty { lines.append(l) }
        let people = (e.attendees ?? []).compactMap { $0.name?.isEmpty == false ? $0.name : $0.email }.prefix(4)
        if !people.isEmpty { lines.append(String(localized: "with \(people.joined(separator: ", "))", comment: "In the middle of a sentence: the next event's guests")) }
        // One sentence: dialogs show no line breaks, and Siri reads it out.
        return .result(dialog: IntentDialog(stringLiteral: lines.joined(separator: ", ")))
    }
}

/// "Add a task in Petrel": a to-do in the keel calendar, as Outlook's tasks,
/// with a due day if one is said.
struct AddTaskIntent: AppIntent {
    static let title: LocalizedStringResource = "Add Task"
    static let description = IntentDescription("Adds a to-do to your tasks in Petrel and keel.")

    @Parameter(title: "Task", requestValueDialog: "What should the task be?")
    var name: String
    @Parameter(title: "Due")
    var due: Date?

    static var parameterSummary: some ParameterSummary { Summary("Add \(\.$name) due \(\.$due)") }

    func perform() async throws -> some IntentResult & ProvidesDialog {
        guard let api = intentAPI() else { return .result(dialog: "Sign in to Petrel first.") }
        let title = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty else { return .result(dialog: "The task needs a name.") }
        // The last used mailbox's calendar, as the app does, else the first.
        let accounts = Set(try await api.calendars().filter { $0.shared != true }.map(\.account))
        let last = UserDefaults.standard.integer(forKey: "lastAccount")
        guard let account = accounts.contains(last) ? last : accounts.min() else {
            return .result(dialog: "None of your mailboxes has a calendar for tasks.")
        }
        try await api.saveTask(account: account, title: title, due: due)
        await EventReminders.refresh(api)
        if let due {
            return .result(dialog: "Added “\(title)”, due \(due.formatted(date: .abbreviated, time: .omitted)).")
        }
        return .result(dialog: "Added “\(title)” to your tasks.")
    }
}

struct PetrelShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: NewMessageIntent(), phrases: ["New email in \(.applicationName)", "Write an email with \(.applicationName)"], shortTitle: "New Email", systemImageName: "square.and.pencil")
        AppShortcut(intent: UnreadMailIntent(), phrases: ["Unread mail in \(.applicationName)", "What's new in \(.applicationName)", "Check \(.applicationName)"], shortTitle: "Unread Mail", systemImageName: "envelope.badge")
        AppShortcut(intent: SearchMailIntent(), phrases: ["Search \(.applicationName)", "Search mail in \(.applicationName)"], shortTitle: "Search Mail", systemImageName: "magnifyingglass")
        AppShortcut(intent: NextEventIntent(), phrases: ["Next event in \(.applicationName)", "What's next in \(.applicationName)", "My next meeting in \(.applicationName)"], shortTitle: "Next Event", systemImageName: "calendar")
        AppShortcut(intent: AddTaskIntent(), phrases: ["Add a task in \(.applicationName)", "New task in \(.applicationName)", "Remind me in \(.applicationName)"], shortTitle: "Add Task", systemImageName: "checklist")
    }
}
