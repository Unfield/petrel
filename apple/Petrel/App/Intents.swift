import AppIntents
import SwiftUI

/// Hands what Siri, Shortcuts or Spotlight asked for to the app's window,
/// once it is up: an intent may start the app.
@MainActor
final class AppRoute {
    static let shared = AppRoute()
    enum Action { case compose, search(String) }
    /// Runs an action; set when the mail view is showing.
    var run: ((Action) -> Void)?
    /// An action asked for before the window was ready.
    var waiting: Action?

    func perform(_ action: Action) {
        if let run { run(action) } else { waiting = action }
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

struct PetrelShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: NewMessageIntent(), phrases: ["New email in \(.applicationName)", "Write an email with \(.applicationName)"], shortTitle: "New Email", systemImageName: "square.and.pencil")
        AppShortcut(intent: UnreadMailIntent(), phrases: ["Unread mail in \(.applicationName)", "What's new in \(.applicationName)", "Check \(.applicationName)"], shortTitle: "Unread Mail", systemImageName: "envelope.badge")
        AppShortcut(intent: SearchMailIntent(), phrases: ["Search \(.applicationName)", "Search mail in \(.applicationName)"], shortTitle: "Search Mail", systemImageName: "magnifyingglass")
    }
}
