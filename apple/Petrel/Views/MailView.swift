import SwiftUI

/// Folders, the list and the open message: three columns on Mac and iPad,
/// a stack on iPhone.
struct MailView: View {
    @Environment(MailModel.self) private var model
    @State private var composing = false

    var body: some View {
        @Bindable var model = model
        NavigationSplitView {
            Sidebar()
                .navigationTitle("Petrel")
                #if os(macOS)
                .navigationSplitViewColumnWidth(min: 190, ideal: 220)
                #endif
        } content: {
            MessageList()
                #if os(macOS)
                .navigationSplitViewColumnWidth(min: 300, ideal: 360)
                #endif
                .toolbar {
                    ToolbarItem(placement: .primaryAction) {
                        Button("New Message", systemImage: "square.and.pencil") { composing = true }
                    }
                }
        } detail: {
            if let id = model.selection, let summary = model.messages.first(where: { $0.id == id }) {
                ReaderView(summary: summary)
                    .id(id)
            } else {
                ContentUnavailableView("No message selected", systemImage: "envelope")
            }
        }
        .sheet(isPresented: $composing) {
            ComposeView()
        }
        .onReceive(NotificationCenter.default.publisher(for: .petrelCompose)) { _ in composing = true }
        .onChange(of: model.folder) {
            model.selection = nil
            model.messages = []
            Task { await model.loadList() }
        }
        .onChange(of: model.selection) { _, id in
            if let id { model.markSeen(id) }
        }
    }
}

struct Sidebar: View {
    @Environment(MailModel.self) private var model
    @State private var showFollowUps = false

    var body: some View {
        @Bindable var model = model
        List(selection: changes(\.folder, in: model)) {
            Section("Mailboxes") {
                ForEach(Folder.roles, id: \.role) { r in
                    Label(r.title, systemImage: r.icon)
                        .badge(r.role == "inbox" || r.role == "junk" ? model.unread(role: r.role) : 0)
                        .tag(Folder.role(r.role))
                }
            }
            if !model.followUps.isEmpty {
                let due = model.followUps.filter(\.due).count
                Button { showFollowUps = true } label: {
                    Label("Follow Up", systemImage: "bell")
                        .badge(due)
                }
                .foregroundStyle(.primary)
            }
            ForEach(model.accounts) { account in
                // Only a mailbox's own folders: the usual ones are above.
                let own = (account.mailboxes ?? []).filter { $0.role.isEmpty }
                if !own.isEmpty || account.error != nil {
                    Section(account.email) {
                        if let error = account.error {
                            Label(error, systemImage: "exclamationmark.triangle")
                                .foregroundStyle(.red)
                                .font(.footnote)
                        }
                        ForEach(own) { box in
                            Label(box.name, systemImage: "folder")
                                .badge(box.unread)
                                .tag(Folder.mailbox(account: account.id, id: box.id, name: box.name))
                        }
                    }
                }
            }
            Section {
                Button("Sign Out", systemImage: "rectangle.portrait.and.arrow.right") {
                    Task { await model.signOut() }
                }
            }
        }
        .refreshable { await model.reload() }
        .sheet(isPresented: $showFollowUps) { FollowUpsView() }
    }
}

/// Sent messages waiting for a reply: those nobody answered in time first.
struct FollowUpsView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                ForEach(model.followUps) { f in
                    VStack(alignment: .leading, spacing: 3) {
                        Label(f.due ? "No reply, sent \(f.sentAt.formatted(.relative(presentation: .named)))" : "Waiting until \(f.dueAt.formatted(.dateTime.weekday().day().month().hour().minute()))",
                              systemImage: f.due ? "bell.fill" : "clock")
                            .font(.caption)
                            .foregroundStyle(f.due ? Color.accentColor : .secondary)
                        Text(f.subject.isEmpty ? "(no subject)" : f.subject).font(.headline).lineLimit(1)
                        Text("To \(f.recipients)").font(.subheadline).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .swipeActions {
                        Button(f.due ? "Done" : "Don’t Remind", systemImage: "checkmark") { model.dismissFollowUp(f) }
                            .tint(.green)
                    }
                    .contextMenu {
                        Button(f.due ? "Done" : "Don’t Remind", systemImage: "checkmark") { model.dismissFollowUp(f) }
                    }
                }
            }
            .overlay {
                if model.followUps.isEmpty {
                    ContentUnavailableView("Nothing to Follow Up", systemImage: "bell", description: Text("Messages you asked to be reminded about show here when nobody answers."))
                }
            }
            .navigationTitle("Follow Up")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .task { await model.loadExtras(recheck: true) }
        }
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 420)
        #endif
    }
}

struct MessageList: View {
    @Environment(MailModel.self) private var model
    @State private var searched = ""

    var body: some View {
        @Bindable var model = model
        List(selection: changes(\.selection, in: model)) {
            ForEach(model.messages) { m in
                MessageRow(message: m)
                    .tag(m.id)
                    .swipeActions(edge: .trailing) {
                        Button("Trash", systemImage: "trash", role: .destructive) { model.delete(m.id) }
                        Button("Archive", systemImage: "archivebox") { model.archive(m.id) }
                            .tint(.indigo)
                    }
                    .swipeActions(edge: .leading) {
                        Button(m.seen ? "Unread" : "Read", systemImage: m.seen ? "envelope.badge" : "envelope.open") { model.markSeen(m.id, !m.seen) }
                            .tint(.accentColor)
                    }
                    .contextMenu {
                        Button(m.seen ? "Mark as Unread" : "Mark as Read") { model.markSeen(m.id, !m.seen) }
                        Button(m.flagged ? "Unstar" : "Star") { model.toggleFlag(m.id) }
                        Divider()
                        Button("Archive") { model.archive(m.id) }
                        MessageMenus(summary: m)
                        Button("Move to Spam") { model.junk(m.id) }
                        Button("Move to Trash", role: .destructive) { model.delete(m.id) }
                    }
                    .onAppear {
                        if m.id == model.messages.last?.id { Task { await model.loadMore() } }
                    }
            }
        }
        .listStyle(.plain)
        .navigationTitle(model.folder?.title ?? "")
        .searchable(text: $model.search, prompt: "Search")
        .toolbar {
            ToolbarItem {
                Menu {
                    Picker("Show", selection: $model.filter) {
                        ForEach(ListFilter.allCases) { f in Label(f.title, systemImage: f.icon).tag(f) }
                    }
                    Divider()
                    Button("Mark All as Read", systemImage: "envelope.open") { model.markAllRead() }
                        .disabled(!model.messages.contains { !$0.seen })
                } label: {
                    Label("Filter", systemImage: model.filter == .all ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                }
            }
        }
        .onChange(of: model.filter) { Task { await model.loadList() } }
        // A pause in typing searches; clearing the field shows the folder again.
        .task(id: model.search) {
            guard model.search != searched else { return } // not on first showing
            try? await Task.sleep(for: .milliseconds(350))
            guard !Task.isCancelled else { return }
            searched = model.search
            await model.loadList()
        }
        .refreshable { await model.reload() }
        .overlay {
            if model.messages.isEmpty {
                if model.loading {
                    ProgressView()
                } else if let error = model.error {
                    ContentUnavailableView("Couldn’t load mail", systemImage: "exclamationmark.triangle", description: Text(error))
                } else if !model.search.isEmpty {
                    ContentUnavailableView.search(text: model.search)
                } else if model.filter != .all {
                    ContentUnavailableView("No Messages", systemImage: model.filter.icon, description: Text("Nothing here matches “\(model.filter.title)”."))
                } else {
                    ContentUnavailableView("No messages", systemImage: "tray")
                }
            }
        }
    }
}

struct MessageRow: View {
    let message: Summary

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Circle()
                .fill(message.seen ? Color.clear : Color.accentColor)
                .frame(width: 8, height: 8)
                .padding(.top, 6)
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline) {
                    Text(message.sender)
                        .fontWeight(message.seen ? .regular : .semibold)
                        .lineLimit(1)
                    Spacer()
                    if message.flagged {
                        Image(systemName: "star.fill").foregroundStyle(.yellow).font(.caption)
                    }
                    if message.hasAttachment {
                        Image(systemName: "paperclip").foregroundStyle(.secondary).font(.caption)
                    }
                    Text(message.date, format: Self.dateStyle(message.date))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Text(message.subject.isEmpty ? "(no subject)" : message.subject)
                    .font(.subheadline)
                    .fontWeight(message.seen ? .regular : .medium)
                    .lineLimit(1)
                Text(message.preview)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
        }
        .padding(.vertical, 2)
    }

    /// Today a time, this year a day and month, before that a date.
    static func dateStyle(_ date: Date) -> Date.FormatStyle {
        let cal = Calendar.current
        if cal.isDateInToday(date) { return .dateTime.hour().minute() }
        if cal.isDate(date, equalTo: .now, toGranularity: .year) { return .dateTime.day().month(.abbreviated) }
        return .dateTime.day().month(.abbreviated).year()
    }
}

extension View {
    /// A binding to the model that passes on only real changes. A list sets
    /// its selection again when its rows change (an unread count, say), and
    /// on iPhone the split view then pushes the open column a second time.
    @MainActor func changes<T: Equatable>(_ path: ReferenceWritableKeyPath<MailModel, T>, in model: MailModel) -> Binding<T> {
        Binding(get: { model[keyPath: path] }, set: { if model[keyPath: path] != $0 { model[keyPath: path] = $0 } })
    }
}
