import CoreSpotlight
import SwiftUI
import UserNotifications

@main
struct PetrelApp: App {
    @State private var model = MailModel()
    @Environment(\.scenePhase) private var scenePhase

    init() {
        UNUserNotificationCenter.current().delegate = NotificationHandler.shared
        NewMail.registerActions()
    }

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(model)
                .task {
                    await model.start()
                    // A tapped notification opens its message.
                    let model = model
                    NotificationHandler.shared.open = { id in model.open(id) }
                    #if DEBUG
                    // Tests: -PetrelTestIntent compose or search:<words>.
                    if let t = UserDefaults.standard.string(forKey: "PetrelTestIntent") {
                        AppRoute.shared.perform(t.hasPrefix("search:") ? .search(String(t.dropFirst(7))) : .compose)
                    }
                    #endif
                    if let id = NotificationHandler.shared.waiting {
                        NotificationHandler.shared.waiting = nil
                        model.open(id)
                    }
                }
                // The widget: petrel://open?id=<message>.
                .onOpenURL { url in
                    // The Control Center button: petrel://compose.
                    if url.scheme == "petrel", url.host == "compose" { AppRoute.shared.perform(.compose); return }
                    // The Up Next widget: petrel://calendar.
                    if url.scheme == "petrel", url.host == "calendar" { AppRoute.shared.perform(.calendar); return }
                    // Back from picking files in the browser: compose takes them.
                    if url.scheme == "petrel", url.host == "picked" { NotificationCenter.default.post(name: .petrelPicked, object: nil); return }
                    guard url.scheme == "petrel", url.host == "open",
                          let id = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "id" })?.value else { return }
                    model.open(id)
                }
                // Handoff from another device: open that message.
                // A message found in Spotlight.
                .onContinueUserActivity(CSSearchableItemActionType) { act in
                    if let key = act.userInfo?[CSSearchableItemActivityIdentifier] as? String, let t = Spotlight.target(key) { model.open(t.id, role: t.role) }
                }
                .onContinueUserActivity("dev.unfield.petrel.message") { act in
                    if let id = act.userInfo?["id"] as? String { model.open(id) }
                }
                // Back in front: new mail may have come meanwhile.
                .onChange(of: scenePhase) { _, phase in
                    if phase == .active, model.phase == .signedIn { Task { await model.reload() } }
                    if phase == .background, model.phase == .signedIn {
                        // Waiting sends go now rather than be lost with the app.
                        model.flushOutbox()
                        NewMail.schedule()
                    }
                    #if DEBUG && os(iOS)
                    // Tests: -PetrelTestNewMail runs the background check
                    // a moment after leaving the app, as iOS would later.
                    if phase == .background, UserDefaults.standard.bool(forKey: "PetrelTestNewMail") {
                        let task = UIApplication.shared.beginBackgroundTask()
                        Task {
                            try? await Task.sleep(for: .seconds(8))
                            await NewMail.check()
                            UIApplication.shared.endBackgroundTask(task)
                        }
                    }
                    #endif
                }
        }
        #if os(iOS)
        .backgroundTask(.appRefresh(NewMail.task)) {
            await NewMail.check()
            NewMail.schedule()
        }
        #endif
        #if os(macOS)
        .defaultSize(width: 1200, height: 760)
        #endif
        // The shortcuts of Apple Mail, on the Mac and an iPad's keyboard.
        .commands {
            CommandGroup(after: .newItem) {
                Button("New Message") { NotificationCenter.default.post(name: .petrelCompose, object: nil) }
                    .keyboardShortcut("n")
            }
            CommandGroup(after: .toolbar) {
                Button("Get New Mail") { Task { await model.reload() } }
                    .keyboardShortcut("n", modifiers: [.command, .shift])
            }
            // Apple Mail's ⌘1… for the usual folders, ⌥⌘F to search.
            CommandMenu("Mailbox") {
                ForEach(Array(["inbox", "starred", "drafts", "sent", "archive", "trash"].enumerated()), id: \.element) { i, role in
                    let title = Folder.roles.first { $0.role == role }?.title ?? role
                    Button(title) { model.folder = .role(role) }
                        .keyboardShortcut(KeyEquivalent(Character(String(i + 1))))
                        .disabled(model.phase != .signedIn)
                }
                Divider()
                Button("Search Mail") { NotificationCenter.default.post(name: .petrelSearch, object: nil) }
                    .keyboardShortcut("f", modifiers: [.command, .option])
                    .disabled(model.phase != .signedIn)
            }
        }
    }
}

extension Notification.Name {
    static let petrelCompose = Notification.Name("petrel.compose")
    static let petrelSearch = Notification.Name("petrel.search")
}

struct RootView: View {
    @Environment(MailModel.self) private var model

    var body: some View {
        switch model.phase {
        case .checking:
            ProgressView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .signedOut:
            SignInView()
        case .signedIn:
            MailView()
        }
    }
}

extension Notification.Name {
    /// The browser has picked files in the file picker for the message
    /// being written.
    static let petrelPicked = Notification.Name("petrelPicked")
}
