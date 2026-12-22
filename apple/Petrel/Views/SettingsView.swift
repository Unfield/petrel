import SwiftUI

/// The app's settings: those shared with the web app, saved with the
/// account, and the swipe, which stays on this device.
struct SettingsView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @AppStorage("swipeArchive") private var swipeArchive = false
    @AppStorage("swipeRight") private var swipeRight = "read"
    @AppStorage("previewLines") private var previewLines = 2
    @AppStorage("showAvatars") private var showAvatars = true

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
                    Picker("Working Hours From", selection: Binding(
                        get: { model.shared.workStart },
                        set: { h in let v = min(h, model.shared.workEnd - 1); model.setShared("workStart", v) { $0.workStart = v } }
                    )) {
                        ForEach(0..<23, id: \.self) { h in Text(String(format: "%02d:00", h)).tag(h) }
                    }
                    Picker("Working Hours To", selection: Binding(
                        get: { model.shared.workEnd },
                        set: { h in let v = max(h, model.shared.workStart + 1); model.setShared("workEnd", v) { $0.workEnd = v } }
                    )) {
                        ForEach(1..<24, id: \.self) { h in Text(String(format: "%02d:00", h)).tag(h) }
                    }
                    Picker("Mark as Read", selection: Binding(
                        get: { model.shared.markRead },
                        set: { s in model.setShared("markRead", s) { $0.markRead = s } }
                    )) {
                        Text("When Opened").tag(0)
                        Text("After 5 Seconds").tag(5)
                        Text("Never").tag(-1)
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
                let identities = model.accounts.flatMap { $0.identities ?? [] }
                if !identities.isEmpty {
                    Section {
                        ForEach(identities) { i in
                            NavigationLink {
                                SignatureEditor(identity: i)
                            } label: {
                                LabeledContent {
                                    Text(i.signature.isEmpty ? String(localized: "No Signature") : ComposeView.text(of: i.signature).components(separatedBy: "\n").first ?? "")
                                        .lineLimit(1)
                                } label: {
                                    Text(i.email)
                                }
                            }
                        }
                    } header: {
                        Text("Signatures")
                    } footer: {
                        Text("Added to new messages and replies, on the web and here.")
                    }
                }
                Section {
                    NavigationLink { BlockedView() } label: {
                        Label("Blocked Addresses", systemImage: "hand.raised")
                    }
                }
                Section {
                    Picker("List Preview", selection: $previewLines) {
                        Text("None").tag(0)
                        Text("1 Line").tag(1)
                        Text("2 Lines").tag(2)
                        Text("3 Lines").tag(3)
                    }
                    Toggle("Show Sender Initials", isOn: $showAvatars)
                } footer: {
                    Text("How much of each message the list shows. Only on this device.")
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

/// Senders whose mail goes to the trash, to unblock: Gmail's Blocked
/// addresses.
struct BlockedView: View {
    @Environment(MailModel.self) private var model
    @State private var list: [PetrelAPI.BlockedSender]?
    @State private var error: String?

    var body: some View {
        List {
            if let list {
                Section {
                    ForEach(list) { b in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(b.email)
                            if model.accounts.count > 1 { Text(b.account).font(.caption).foregroundStyle(.secondary) }
                        }
                        .swipeActions {
                            Button("Unblock") { unblock(b) }.tint(.accentColor)
                        }
                        .contextMenu {
                            Button("Unblock", systemImage: "hand.raised.slash") { unblock(b) }
                        }
                    }
                } footer: {
                    if !list.isEmpty { Text("Swipe left to unblock. Their new mail arrives in the inbox again.") }
                }
            }
        }
        .overlay {
            if list?.isEmpty == true {
                ContentUnavailableView("No One Blocked", systemImage: "hand.raised", description: Text("Block a sender from a message’s menu: their mail goes straight to the Trash."))
            } else if list == nil {
                if let error {
                    ContentUnavailableView("Couldn’t Load", systemImage: "exclamationmark.triangle", description: Text(error))
                } else {
                    ProgressView()
                }
            }
        }
        .navigationTitle("Blocked Addresses")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            list = try await model.api?.blocked() ?? []
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func unblock(_ b: PetrelAPI.BlockedSender) {
        list?.removeAll { $0 == b }
        Task {
            do { try await model.api?.unblock(b) } catch {
                self.error = error.localizedDescription
                await load()
            }
        }
    }
}

/// A sending address's name and signature. Signatures are written as
/// text here; one with formatting, links or a logo (made on the web) is
/// shown first, and only replaced with text when the user says so.
struct SignatureEditor: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let identity: Identity
    @State private var name: String
    @State private var text: String
    @State private var plainAnyway = false
    @State private var busy = false
    @State private var error: String?

    init(identity: Identity) {
        self.identity = identity
        _name = State(initialValue: identity.name)
        _text = State(initialValue: ComposeView.text(of: identity.signature))
    }

    /// More than lines of text: what editing as text would lose.
    private var rich: Bool {
        identity.signature.range(of: #"(?i)<(img|a|b|strong|i|em|u|span|font|table|ul|ol|h[1-6])\b|style="#, options: .regularExpression) != nil
    }

    var body: some View {
        Form {
            Section("Name") {
                TextField("Name", text: $name).textContentType(.name)
            }
            Section {
                if rich && !plainAnyway {
                    Text(text.isEmpty ? " " : text).foregroundStyle(.secondary)
                    Button("Edit as Plain Text") { plainAnyway = true }
                } else {
                    TextField("Signature", text: $text, axis: .vertical).lineLimit(4...12)
                }
            } header: {
                Text("Signature")
            } footer: {
                if rich {
                    Text(plainAnyway ? "Saving replaces the formatting, links and images with this text." : "This signature has formatting, links or images. Change it on the web to keep them.")
                }
            }
            if let error {
                Text(error).foregroundStyle(.red)
            }
        }
        .formStyle(.grouped)
        .navigationTitle(identity.email)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Save") { save() }
                    .disabled(busy || (name == identity.name && (rich && !plainAnyway || text == ComposeView.text(of: identity.signature))))
            }
        }
    }

    private func save() {
        guard let api = model.api else { return }
        busy = true
        error = nil
        let html = rich && !plainAnyway ? identity.signature : Self.html(text)
        Task {
            do {
                try await api.saveIdentity(identity, name: name.trimmingCharacters(in: .whitespaces), signature: html)
                await model.reload()
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            busy = false
        }
    }

    /// Lines of text as the web editor writes them: a div each.
    static func html(_ text: String) -> String {
        let t = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty { return "" }
        return t.components(separatedBy: "\n").map { $0.isEmpty ? "<div><br></div>" : "<div>\(ComposeView.escape($0))</div>" }.joined()
    }
}
