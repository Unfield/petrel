import SwiftUI

/// The app's settings: those shared with the web app, saved with the
/// account, and the swipe, which stays on this device.
struct SettingsView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @AppStorage("swipeArchive") private var swipeArchive = false
    @AppStorage("swipeRight") private var swipeRight = "read"

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Toggle("Conversation View", isOn: Binding(
                        get: { model.shared.threads },
                        set: { on in model.setShared("threads", on) { $0.threads = on } }
                    ))
                    Picker("Undo Send", selection: Binding(
                        get: { model.shared.undoSend },
                        set: { s in model.setShared("undoSend", s) { $0.undoSend = s } }
                    )) {
                        ForEach([5, 10, 20, 30], id: \.self) { s in Text("\(s) seconds").tag(s) }
                    }
                    Picker("After Archiving or Deleting", selection: Binding(
                        get: { model.shared.advance },
                        set: { a in model.setShared("advance", a) { $0.advance = a } }
                    )) {
                        Text("Show Older Message").tag("older")
                        Text("Show Newer Message").tag("newer")
                        Text("Back to List").tag("list")
                    }
                    if model.accounts.count > 1 {
                        Picker("Main Mailbox", selection: Binding(
                            get: { model.shared.primary ?? 0 },
                            set: { id in model.setShared("primary", id == 0 ? nil : id) { $0.primary = id == 0 ? nil : id } }
                        )) {
                            Text("None").tag(0)
                            ForEach(model.accounts) { a in Text(a.email).tag(a.id) }
                        }
                    }
                } footer: {
                    Text("These settings apply in the web app too.")
                }
                #if os(iOS)
                Section {
                    Picker("Full Swipe Left", selection: $swipeArchive) {
                        Label("Trash", systemImage: "trash").tag(false)
                        Label("Archive", systemImage: "archivebox").tag(true)
                    }
                    Picker("Full Swipe Right", selection: $swipeRight) {
                        Label("Mark as Read", systemImage: "envelope.open").tag("read")
                        Label("Star", systemImage: "star").tag("star")
                        Label("Archive", systemImage: "archivebox").tag("archive")
                        Label("Trash", systemImage: "trash").tag("trash")
                        Text("None").tag("none")
                    }
                } footer: {
                    Text("Only on this device.")
                }
                #endif
                if let server = model.server {
                    Section {
                        LabeledContent("Server", value: server.host() ?? server.absoluteString)
                        if let v = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String {
                            LabeledContent("Version", value: v)
                        }
                    }
                }
            }
            .formStyle(.grouped)
            .navigationTitle("Settings")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .task { await model.loadExtras() }
        }
        #if os(macOS)
        .frame(minWidth: 420, minHeight: 360)
        #endif
    }
}
