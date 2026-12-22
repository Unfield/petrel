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

struct PetrelShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: NewMessageIntent(), phrases: ["New email in \(.applicationName)", "Write an email with \(.applicationName)"], shortTitle: "New Email", systemImageName: "square.and.pencil")
        AppShortcut(intent: SearchMailIntent(), phrases: ["Search \(.applicationName)", "Search mail in \(.applicationName)"], shortTitle: "Search Mail", systemImageName: "magnifyingglass")
    }
}
