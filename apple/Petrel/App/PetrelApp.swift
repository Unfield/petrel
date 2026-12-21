import SwiftUI

@main
struct PetrelApp: App {
    @State private var model = MailModel()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(model)
                .task { await model.start() }
                // Back in front: new mail may have come meanwhile.
                .onChange(of: scenePhase) { _, phase in
                    if phase == .active, model.phase == .signedIn { Task { await model.reload() } }
                }
        }
        #if os(macOS)
        .defaultSize(width: 1200, height: 760)
        .commands {
            CommandGroup(after: .newItem) {
                Button("New Message") { NotificationCenter.default.post(name: .petrelCompose, object: nil) }
                    .keyboardShortcut("n")
            }
            CommandGroup(after: .toolbar) {
                Button("Refresh") { Task { await model.reload() } }
                    .keyboardShortcut("r")
            }
        }
        #endif
    }
}

extension Notification.Name {
    static let petrelCompose = Notification.Name("petrel.compose")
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
