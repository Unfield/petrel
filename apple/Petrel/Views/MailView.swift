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
                ReaderView(summary: summary, earlier: model.thread(of: id).filter { $0.id != id })
                    .id(id)
            } else {
                ContentUnavailableView("No message selected", systemImage: "envelope")
            }
        }
        .sheet(isPresented: $composing) {
            ComposeView()
        }
        .sheet(item: $model.reopen) { m in
            ComposeView(mode: .draft(m))
        }
        .sheet(item: $model.creatingRule) { r in
            RuleSheet(start: r)
        }
        // The calendar sheet shows the bar itself, above it.
        // A sheet open shows the bar itself, above it.
        .undoBar(model, hidden: model.sheetBars > 0)
        .onReceive(NotificationCenter.default.publisher(for: .petrelCompose)) { _ in composing = true }
        // Siri and Shortcuts: a new email, or a search.
        .onAppear {
            let route = AppRoute.shared
            route.run = { action in
                switch action {
                case .compose: composing = true
                case .calendar: model.calendarShown = true
                case .search(let q):
                    if model.folder != .role("inbox") { model.folder = .role("inbox") }
                    model.search = q
                }
            }
            if let action = route.waiting {
                route.waiting = nil
                route.run?(action)
            }
        }
        .task(id: model.phase) { if model.phase == .signedIn { await model.watch() } }
        .onChange(of: model.folder) {
            model.selection = nil
            model.messages = []
            Task { await model.loadList() }
        }
        .onChange(of: model.selection) { _, id in
            if let id {
                // At once, after a few seconds still open, or never, as set.
                let wait = model.shared.markRead
                if wait == 0 {
                    model.markSeen(model.expand([id]), true)
                } else if wait > 0 {
                    Task {
                        try? await Task.sleep(for: .seconds(wait))
                        if model.selection == id { model.markSeen(model.expand([id]), true) }
                    }
                }
                model.rememberSearch()
            }
        }
    }
}

/// "Archived · Undo" at the bottom after a message leaves the list.
extension Sidebar {
    /// Pins a folder at the top of the sidebar, or takes it off, as the web app does.
    @ViewBuilder func favoriteButton(_ f: String, _ a: Int?) -> some View {
        if model.isFavorite(f, a) {
            Button("Remove from Favorites", systemImage: "pin.slash") { model.toggleFavorite(f, a) }
        } else {
            Button("Add to Favorites", systemImage: "pin") { model.toggleFavorite(f, a) }
        }
    }
}

extension View {
    /// The bar after a move or a save, with Undo, at the bottom; it goes
    /// after a few seconds.
    /// In a sheet, it counts itself, so the one behind steps aside.
    func undoBar(_ model: MailModel, hidden: Bool = false, inSheet: Bool = false) -> some View {
        onAppear { if inSheet { model.sheetBars += 1 } }
        .onDisappear { if inSheet { model.sheetBars -= 1 } }
        .overlay(alignment: .bottom) {
            if let undo = model.undo, !hidden {
                UndoBar(undo: undo)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .task(id: undo.id) {
                        try? await Task.sleep(for: .seconds(undo.seconds))
                        if model.undo?.id == undo.id { withAnimation { model.undo = nil } }
                    }
            }
        }
        .animation(.snappy, value: model.undo?.id)
    }
}

struct UndoBar: View {
    @Environment(MailModel.self) private var model
    let undo: MailModel.Undo

    var body: some View {
        HStack(spacing: 16) {
            Text(undo.text)
                .lineLimit(1)
            if let restore = undo.restore {
                Button("Undo") {
                    model.undo = nil
                    Task { await restore() }
                }
                .bold()
            }
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 12)
        .background(.regularMaterial, in: Capsule())
        .shadow(color: .black.opacity(0.15), radius: 10, y: 4)
        .padding(.bottom, 24)
    }
}

struct Sidebar: View {
    @Environment(MailModel.self) private var model
    @State private var showFollowUps = false
    @State private var showTasks = false
    @State private var showFiles = false
    @State private var showContacts = false
    @State private var showVacation = false
    @State private var showScheduled = false
    @State private var showSettings = false
    /// A folder being made or renamed, and its name as typed.
    @State private var naming: Naming?
    @State private var name = ""
    @State private var deleting: (account: Int, box: Mailbox)?

    enum Naming: Identifiable {
        case create(account: Int)
        case rename(account: Int, box: Mailbox)
        case newLabel
        case renameLabel(MailLabel)
        var id: String {
            switch self {
            case .newLabel: "label"
            case .renameLabel(let l): "label-" + l.keyword
            case .create(let a): "new-\(a)"
            case .rename(let a, let b): "\(a)-\(b.id)"
            }
        }
    }

    var body: some View {
        @Bindable var model = model
        List(selection: changes(\.folder, in: model)) {
            let favs = model.favorites
            if !favs.isEmpty {
                Section("Favorites") {
                    ForEach(favs) { v in
                        Label {
                            VStack(alignment: .leading, spacing: 1) {
                                Text(v.title)
                                if !v.sub.isEmpty { Text(v.sub).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
                            }
                        } icon: {
                            Image(systemName: v.icon).foregroundStyle(v.color.map { Color(hex: $0) } ?? .accentColor)
                        }
                        .badge(v.unread)
                        .tag(v.folder)
                        .dropDestination(for: String.self) { items, _ in model.drop(items, on: v.folder) }
                        .contextMenu { favoriteButton(v.fav.f, v.fav.a) }
                    }
                }
            }
            Section("Mailboxes") {
                ForEach(Folder.roles.filter { $0.role != "snoozed" || model.accounts.contains { ($0.mailboxes ?? []).contains { $0.role == "snoozed" } } }, id: \.role) { r in
                    Label(r.title, systemImage: r.icon)
                        .badge(r.role == "inbox" || r.role == "junk" ? model.unread(role: r.role) : 0)
                        .tag(Folder.role(r.role))
                        .dropDestination(for: String.self) { items, _ in model.drop(items, on: .role(r.role)) }
                        .contextMenu { favoriteButton(r.role, nil) }
                }
            }
            if !model.scheduled.isEmpty {
                Button { showScheduled = true } label: {
                    Label("Scheduled", systemImage: "clock.badge")
                        .badge(model.scheduled.count)
                }
                .foregroundStyle(model.scheduled.contains { $0.error != nil } ? .red : .primary)
            }
            Button { showFiles = true } label: {
                Label("Files", systemImage: "paperclip")
            }
            .foregroundStyle(.primary)
            Button { model.calendarShown = true } label: {
                Label("Calendar", systemImage: "calendar")
            }
            .foregroundStyle(.primary)
            Button { showContacts = true } label: {
                Label("Contacts", systemImage: "person.2")
            }
            .foregroundStyle(.primary)
            if !model.tasks.isEmpty {
                Button { showTasks = true } label: {
                    Label("Tasks", systemImage: "checklist")
                        .badge(model.tasks.filter { !$0.done }.count)
                }
                .foregroundStyle(.primary)
            }
            if !model.followUps.isEmpty {
                let due = model.followUps.filter(\.due).count
                Button { showFollowUps = true } label: {
                    Label("Follow Up", systemImage: "bell")
                        .badge(due)
                }
                .foregroundStyle(.primary)
            }
            Group {
                Section("Labels") {
                    ForEach(model.labels) { l in
                        Label {
                            Text(l.name)
                        } icon: {
                            Image(systemName: "tag.fill").foregroundStyle(Color(hex: l.color))
                        }
                        .tag(Folder.label(name: l.name, keyword: l.keyword))
                        .dropDestination(for: String.self) { items, _ in model.drop(items, on: .label(name: l.name, keyword: l.keyword)) }
                        .contextMenu {
                            favoriteButton("label:" + l.keyword, nil)
                            Button("Rename…", systemImage: "pencil") { naming = .renameLabel(l); name = l.name }
                            Menu("Color", systemImage: "paintpalette") {
                                ForEach(Array(MailModel.labelPalette.enumerated()), id: \.element) { i, c in
                                    Button { model.editLabel(l, color: c) } label: {
                                        Label { Text(MailModel.labelColorNames[i]) } icon: { Image.dot(c, checked: c == l.color) }
                                    }
                                }
                            }
                            Button("Delete Label", systemImage: "trash", role: .destructive) { model.saveLabels(model.labels.filter { $0 != l }) }
                        }
                    }
                    Button { naming = .newLabel; name = "" } label: {
                        Label("New Label", systemImage: "tag")
                    }
                    .foregroundStyle(.secondary)
                }
            }
            ForEach(model.ordered) { account in
                // Only a mailbox's own folders: the usual ones are above.
                let own = (account.mailboxes ?? []).filter { $0.role.isEmpty }
                Group {
                    Section(account.shared.map { "\(account.email) · " + String(localized: "Shared by \($0.owner)") } ?? account.email) {
                        if let error = account.error {
                            Label(error, systemImage: "exclamationmark.triangle")
                                .foregroundStyle(.red)
                                .font(.footnote)
                        }
                        ForEach(own) { box in
                            Label(box.name, systemImage: "folder")
                                .badge(box.unread)
                                .tag(Folder.mailbox(account: account.id, id: box.id, name: box.name))
                                .dropDestination(for: String.self) { items, _ in model.drop(items, on: .mailbox(account: account.id, id: box.id, name: box.name)) }
                                .contextMenu {
                                    favoriteButton(box.id, account.id)
                                    Button("Rename…", systemImage: "pencil") { naming = .rename(account: account.id, box: box); name = box.name }
                                    Button("Delete Folder…", systemImage: "trash", role: .destructive) { deleting = (account.id, box) }
                                }
                        }
                        if account.error == nil {
                            Button { naming = .create(account: account.id); name = "" } label: {
                                Label("New Folder", systemImage: "folder.badge.plus")
                            }
                            .foregroundStyle(.secondary)
                        }
                    }
                }
            }
            Section {
                Button("Out of Office", systemImage: "airplane.departure") { showVacation = true }
                Button("Settings", systemImage: "gearshape") { showSettings = true }
                Button("Sign Out", systemImage: "rectangle.portrait.and.arrow.right") {
                    Task { await model.signOut() }
                }
            }
        }
        .refreshable { await model.reload() }
        .sheet(isPresented: $showFollowUps) { FollowUpsView().undoBar(model, inSheet: true) }
        .sheet(isPresented: $showTasks) { TasksView().undoBar(model, inSheet: true) }
        .sheet(isPresented: $showFiles) { FilesView().undoBar(model, inSheet: true) }
        .sheet(isPresented: Binding(get: { model.calendarShown }, set: { model.calendarShown = $0 })) { AgendaView() }
        .sheet(isPresented: $showContacts) { ContactsView().undoBar(model, inSheet: true) }
        .sheet(isPresented: $showVacation) { VacationView().undoBar(model, inSheet: true) }
        .sheet(isPresented: $showScheduled) { ScheduledView().undoBar(model, inSheet: true) }
        .sheet(isPresented: $showSettings) { SettingsView().undoBar(model, inSheet: true) }
        .alert(naming.map {
            switch $0 {
            case .create: String(localized: "New Folder")
            case .rename: String(localized: "Rename Folder")
            case .newLabel: String(localized: "New Label")
            case .renameLabel: String(localized: "Rename Label")
            }
        } ?? "", isPresented: Binding(get: { naming != nil }, set: { if !$0 { naming = nil } })) {
            TextField("Name", text: $name)
            Button("Cancel", role: .cancel) { naming = nil }
            Button("Save") {
                let n = name.trimmingCharacters(in: .whitespaces)
                guard let what = naming, !n.isEmpty else { return }
                Task {
                    switch what {
                    case .create(let a): await model.folderOp("create", account: a, name: n)
                    case .rename(let a, let b): await model.folderOp("rename", account: a, folder: b.id, name: n)
                    case .newLabel: model.addLabel(n)
                    case .renameLabel(let l): model.editLabel(l, name: n)
                    }
                }
            }
        }
        .alert(deleting.map { String(localized: "Delete “\($0.box.name)”?") } ?? "", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } })) {
            Button("Cancel", role: .cancel) {}
            Button("Delete Folder", role: .destructive) {
                if let d = deleting { Task { await model.folderOp("delete", account: d.account, folder: d.box.id) } }
            }
        } message: {
            Text("Its messages are deleted with it. This can’t be undone.")
        }
    }
}

/// To-dos in the user's calendars, as the web's Tasks: tick them off, give
/// them a day, open the message one was made from.
struct TasksView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State private var title = ""

    var body: some View {
        NavigationStack {
            List {
                Section {
                    TextField("New Task", text: $title)
                        .onSubmit { model.newTask(title); title = "" }
                        .submitLabel(.done)
                }
                Section {
                    ForEach(model.tasks.filter { !$0.done }) { row($0) }
                }
                let done = model.tasks.filter(\.done)
                if !done.isEmpty {
                    Section("Completed") {
                        ForEach(done) { row($0) }
                    }
                }
            }
            .overlay {
                if model.tasks.isEmpty {
                    ContentUnavailableView("No Tasks", systemImage: "checklist", description: Text("Add a message to Tasks from its More menu. They’re kept in your calendar, so keel shows them too."))
                }
            }
            .navigationTitle("Tasks")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .refreshable { await model.loadTasks() }
            .task { await model.loadTasks() }
        }
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 420)
        #endif
    }

    private func row(_ t: TaskItem) -> some View {
        HStack(alignment: .top, spacing: 12) {
            Button {
                var n = t
                n.done.toggle()
                model.update(n)
            } label: {
                Image(systemName: t.done ? "checkmark.circle.fill" : "circle")
                    .font(.title3)
                    .foregroundStyle(t.done ? Color.accentColor : .secondary)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(t.done ? "Completed" : "Not completed")
            VStack(alignment: .leading, spacing: 3) {
                Text(t.title)
                    .strikethrough(t.done)
                    .foregroundStyle(t.done ? .secondary : .primary)
                if let day = t.dueDay {
                    // Icon and date close together, as a caption.
                    Text("\(Image(systemName: "calendar")) \(t.overdue ? String(localized: "Overdue · \(day.formatted(.dateTime.day().month()))") : day.formatted(.dateTime.weekday().day().month()))")
                        .font(.caption)
                        .foregroundStyle(t.overdue ? .red : .secondary)
                }
            }
            Spacer()
            if let m = t.message {
                Button("Open Message", systemImage: "envelope") {
                    dismiss()
                    model.openAnywhere(m)
                }
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
            }
        }
        .swipeActions {
            Button("Delete", systemImage: "trash", role: .destructive) { model.delete(t) }
        }
        .contextMenu {
            Section("Due") {
                Button("Today") { due(t, 0) }
                Button("Tomorrow") { due(t, 1) }
                Button("Next Week") { due(t, 7) }
                if t.due != nil { Button("No Due Date") { due(t, nil) } }
            }
            Button("Delete", systemImage: "trash", role: .destructive) { model.delete(t) }
        }
    }

    private func due(_ t: TaskItem, _ days: Int?) {
        var n = t
        if let days {
            // As UTC midnight of that day, which dueDay reads back.
            let day = Calendar.current.date(byAdding: .day, value: days, to: .now) ?? .now
            let d = Calendar.current.dateComponents([.year, .month, .day], from: day)
            var utc = Calendar(identifier: .gregorian)
            utc.timeZone = TimeZone(identifier: "UTC")!
            n.due = utc.date(from: d)
        } else {
            n.due = nil
        }
        model.update(n)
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

/// Messages waiting to be sent at a set time: send one now, or put it
/// back in Drafts to change it.
struct ScheduledView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            List {
                ForEach(model.scheduled) { s in
                    VStack(alignment: .leading, spacing: 3) {
                        Label("Sends \(s.sendAt.formatted(.dateTime.weekday().day().month().hour().minute()))", systemImage: "clock")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text(s.subject.isEmpty ? "(no subject)" : s.subject).font(.headline).lineLimit(1)
                        Text("To \(s.recipients)").font(.subheadline).foregroundStyle(.secondary).lineLimit(1)
                        if let e = s.error {
                            Label(e, systemImage: "exclamationmark.triangle").font(.caption).foregroundStyle(.red)
                        }
                    }
                    .swipeActions {
                        Button("Send Now", systemImage: "paperplane") { model.scheduled(s, "now") }
                            .tint(.accentColor)
                        Button("Back to Drafts", systemImage: "doc") { model.scheduled(s, "cancel") }
                            .tint(.orange)
                    }
                    .contextMenu {
                        Button("Send Now", systemImage: "paperplane") { model.scheduled(s, "now") }
                        Button("Back to Drafts", systemImage: "doc") { model.scheduled(s, "cancel") }
                    }
                }
            }
            .overlay {
                if model.scheduled.isEmpty {
                    ContentUnavailableView("Nothing Scheduled", systemImage: "clock", description: Text("Messages you send later wait here until their time."))
                }
            }
            .navigationTitle("Scheduled")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .task { await model.loadExtras() }
        }
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 420)
        #endif
    }
}

struct MessageList: View {
    /// Search opened from the Mailbox menu (⌥⌘F).
    @State private var searchOpen = false
    @Environment(MailModel.self) private var model
    @State private var managing = false

    /// The inbox's tabs, as Gmail sorts it: a row above the messages.
    private struct SearchFilter { let title: LocalizedStringKey; let icon: String; let query: String }
    /// What Petrel can search for without typing operators, as Gmail's chips.
    private static let searchFilters: [SearchFilter] = [
        .init(title: "Unread", icon: "envelope.badge", query: "is:unread"),
        .init(title: "Starred", icon: "star", query: "is:starred"),
        .init(title: "Has Attachment", icon: "paperclip", query: "has:attachment"),
        .init(title: "Last 7 Days", icon: "calendar", query: "newer_than:7d"),
        .init(title: "Larger Than 5 MB", icon: "externaldrive", query: "larger:5M"),
    ]

    static func lastWord(_ s: String) -> String {
        guard let last = s.last, !last.isWhitespace else { return "" }
        return String(s.split(separator: " ").last ?? "")
    }

    static func replacingLastWord(_ s: String, with w: String) -> String {
        let word = lastWord(s)
        return String(s.dropLast(word.count)) + w
    }

    @ViewBuilder private var tabPicker: some View {
        if model.tabbed {
            @Bindable var model = model
            Picker("Inbox Categories", selection: $model.tab) {
                ForEach(InboxTab.allCases) { t in
                    Label(t.title, systemImage: t.icon).tag(t)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .listRowSeparator(.hidden)
            .selectionDisabled()
            if model.tab == .newsletters {
                Button { managing = true } label: {
                    Label("Manage Subscriptions", systemImage: "bell.slash")
                        .font(.subheadline)
                }
                .listRowSeparator(.hidden)
                .selectionDisabled()
            }
        }
    }
    /// A full swipe to the left archives instead of deleting.
    @AppStorage("swipeArchive") var swipeArchive = false
    /// What a full swipe to the right does: read, star, pin, snooze,
    /// archive, trash or none.
    @AppStorage("swipeRight") var swipeRight = "read"
    @State private var confirmEmpty = false
    /// The conversation a swipe is snoozing, while its times are offered.
    @State var snoozing: Set<Summary.ID>?
    @State private var searched = ""
    /// People matching the word being typed in search, for "From …".
    @State private var people: [PetrelAPI.Suggestion] = []
    /// Choosing several messages for one action, as Mail's Select does.
    @State private var selecting = false
    @State private var picked = Set<Summary.ID>()

    var body: some View {
        @Bindable var model = model
        Group {
            if selecting {
                List(selection: $picked) { tabPicker; rows }
                    #if os(iOS)
                    .environment(\.editMode, .constant(.active))
                    #endif
            } else {
                List(selection: changes(\.selection, in: model)) { tabPicker; rows }
            }
        }
        .listStyle(.plain)
        .searchable(text: $model.search, isPresented: $searchOpen, prompt: "Search")
        .onReceive(NotificationCenter.default.publisher(for: .petrelSearch)) { _ in searchOpen = true }
        .searchSuggestions {
            if model.search.isEmpty {
                if !model.shared.recentSearches.isEmpty {
                    Section {
                        ForEach(model.shared.recentSearches, id: \.self) { q in
                            Label(q, systemImage: "clock.arrow.circlepath").searchCompletion(q)
                        }
                        Button("Clear Recent Searches", role: .destructive) { model.clearRecentSearches() }
                    } header: { Text("Recent Searches") }
                }
                Section {
                    ForEach(Self.searchFilters, id: \.query) { f in
                        Label(f.title, systemImage: f.icon).searchCompletion(f.query + " ")
                    }
                } header: { Text("Search For") }
            } else if !people.isEmpty {
                // Gmail's people in search: the word typed becomes from:.
                Section {
                    ForEach(people) { p in
                        Label {
                            Text(p.name?.isEmpty == false ? p.name! : p.email)
                            if p.name?.isEmpty == false { Text(p.email) }
                        } icon: {
                            Image(systemName: "person.crop.circle")
                        }
                        .searchCompletion(Self.replacingLastWord(model.search, with: "from:" + p.email) + " ")
                    }
                } header: { Text("From") }
            }
        }
        .task(id: model.search) {
            let word = Self.lastWord(model.search)
            guard word.count >= 2, !word.contains(":"), let api = model.api else { people = []; return }
            try? await Task.sleep(for: .milliseconds(200))
            guard !Task.isCancelled else { return }
            people = Array(((try? await api.suggest(word)) ?? []).filter { $0.members == nil }.prefix(4))
        }
        .onSubmit(of: .search) { model.rememberSearch() }
        .searchScopes(Binding(get: { model.searchHere }, set: { model.searchHere = $0; Task { await model.loadList() } }), activation: .onSearchPresentation) {
            if model.folder?.searchesEverywhere ?? false {
                Text("All Folders").tag(false)
                Text(model.folder?.title ?? "").tag(true)
            }
        }
        .navigationTitle(selecting ? (picked.isEmpty ? String(localized: "Select Messages") : String(localized: "\(picked.count) Selected")) : (model.folder?.title ?? ""))
        .toolbar {
            if selecting { selectionBar }
            ToolbarItem(placement: .cancellationAction) {
                if selecting {
                    Button(picked.count == model.threads.count ? "Deselect All" : "Select All") {
                        picked = picked.count == model.threads.count ? [] : Set(model.threads.compactMap(\.last?.id))
                    }
                }
            }
            ToolbarItem {
                Button(selecting ? "Done" : "Select") {
                    picked = []
                    selecting.toggle()
                }
                .disabled(model.messages.isEmpty && !selecting)
            }
            ToolbarItem {
                Menu {
                    Picker("Show", selection: $model.filter) {
                        ForEach(ListFilter.allCases) { f in Label(f.title, systemImage: f.icon).tag(f) }
                    }
                    Divider()
                    Button("Mark All as Read", systemImage: "envelope.open") { model.markAllRead() }
                        .disabled(!model.messages.contains { !$0.seen })
                    if model.canEmpty {
                        Button(model.folder == .role("junk") ? "Empty Spam" : "Empty Trash", systemImage: "trash.slash", role: .destructive) { confirmEmpty = true }
                            .disabled(model.messages.isEmpty)
                    }
                } label: {
                    Label("Filter", systemImage: model.filter == .all ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                }
            }
        }
        .confirmationDialog("Snooze until …", isPresented: Binding(get: { snoozing != nil }, set: { if !$0 { snoozing = nil } }), titleVisibility: .visible) {
            ForEach(SnoozeTime.offered()) { s in
                Button("\(s.label) – \(s.date().formatted(.dateTime.weekday(.abbreviated).hour().minute()))") {
                    if let ids = snoozing { model.remove(ids, action: "snooze", until: s.date()) }
                    snoozing = nil
                }
            }
        }
        .confirmationDialog(model.folder == .role("junk") ? "Empty Spam?" : "Empty Trash?", isPresented: $confirmEmpty, titleVisibility: .visible) {
            Button("Delete All", role: .destructive) { model.emptyFolder() }
        } message: {
            Text("The messages will be deleted for good. This can’t be undone.")
        }
        .onChange(of: model.filter) { Task { await model.loadList() } }
        .sheet(isPresented: $managing, onDismiss: { Task { await model.loadList() } }) { SubscriptionsView() }
        .onChange(of: model.tab) {
            model.messages = []
            Task { await model.loadList() }
        }
        .onChange(of: model.folder) { picked = []; selecting = false }
        // A pause in typing searches; clearing the field shows the folder again.
        .task(id: model.search) {
            guard model.search != searched else { return } // not on first showing
            try? await Task.sleep(for: .milliseconds(350))
            guard !Task.isCancelled else { return }
            searched = model.search
            await model.loadList()
        }
        .refreshable { await model.reload() }
        .safeAreaInset(edge: .top) {
            if !model.waiting.isEmpty {
                Label(model.waiting.count == 1 ? String(localized: "1 message waiting to send") : String(localized: "\(model.waiting.count) messages waiting to send"), systemImage: "tray.and.arrow.up")
                    .font(.footnote.weight(.medium))
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(.thinMaterial, in: Capsule())
                    .padding(.top, 4)
            } else if model.offline {
                Label("Offline · mail saved on this device", systemImage: "wifi.slash")
                    .font(.footnote.weight(.medium))
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(.thinMaterial, in: Capsule())
                    .padding(.top, 4)
                    .transition(.move(edge: .top).combined(with: .opacity))
            } else if model.hiddenByFocus > 0 && !isMailbox(model.folder) {
                // A Focus shows some mailboxes only: say so, or the inbox seems empty.
                FocusNotice(hidden: model.hiddenByFocus)
            }
        }
        .animation(.snappy, value: model.offline)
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

/// Says a Focus hides some mailboxes, or the inbox would seem empty.
private struct FocusNotice: View {
    let hidden: Int
    var body: some View {
        Label(hidden == 1 ? String(localized: "Focus · 1 mailbox hidden") : String(localized: "Focus · \(hidden) mailboxes hidden"), systemImage: "moon.fill")
            .font(.footnote.weight(.medium))
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(.thinMaterial, in: Capsule())
            .padding(.top, 4)
    }
}

/// Whether the folder is one mailbox's own (not a view over all of them).
private func isMailbox(_ f: Folder?) -> Bool {
    if case .mailbox = f { return true }
    return false
}

struct MessageRow: View {
    @Environment(MailModel.self) private var model
    let message: Summary
    /// Messages in its conversation, this one included.
    var count = 1
    /// Some message of the conversation is unread.
    var unread: Bool? = nil
    /// The conversation's attachments, newest first, as Gmail shows them.
    var files: [String] = []
    /// Pinned to the top of the inbox.
    var pinned = false
    /// Days since it came in, unanswered, as Gmail's nudge: 0 for none.
    var nudge = 0
    /// Its colour from conditional formatting.
    var tint: Color? = nil
    /// Lines of preview text, as Apple Mail's List Preview: 0 shows none.
    @AppStorage("previewLines") private var previewLines = 2
    @AppStorage("showAvatars") private var showAvatars = true
    private var seen: Bool { !(unread ?? !message.seen) }

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Circle()
                .fill(seen ? Color.clear : Color.accentColor)
                .frame(width: 8, height: 8)
                .padding(.top, 6)
            if showAvatars {
                // Whom it's with: the sender, or in Sent and Drafts the recipient.
                let who = ["sent", "drafts"].contains(message.mailboxRole) ? (message.to?.first ?? message.from?.first) : message.from?.first
                SenderAvatar(name: who?.display ?? "?", key: who?.email ?? "?")
                    .padding(.top, 2)
            }
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline) {
                    if message.mailboxRole == "drafts" {
                        Text("Draft").foregroundStyle(.red).fontWeight(.medium)
                    }
                    Text(message.sender)
                        .fontWeight(seen ? .regular : .semibold)
                        .foregroundStyle(tint ?? .primary)
                        .lineLimit(1)
                    if count > 1 {
                        Text("\(count)").font(.caption).foregroundStyle(.secondary)
                            .accessibilityLabel(String(localized: "\(count) Messages"))
                    }
                    Spacer()
                    if pinned {
                        Image(systemName: "pin.fill").foregroundStyle(.tint).font(.caption)
                            .accessibilityLabel("Pinned")
                    }
                    if message.flagged {
                        Image(systemName: "star.fill").foregroundStyle(.yellow).font(.caption)
                    }
                    if message.important == true && message.mailboxRole != "sent" {
                        Image(systemName: "exclamationmark").foregroundStyle(.red).font(.caption.bold())
                            .accessibilityLabel("Important")
                    }
                    if message.hasAttachment {
                        Image(systemName: "paperclip").foregroundStyle(.secondary).font(.caption)
                    }
                    Text(message.date, format: Self.dateStyle(message.date))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                HStack(spacing: 6) {
                    Text(message.subject.isEmpty ? "(no subject)" : message.subject)
                        .font(.subheadline)
                        .fontWeight(seen ? .regular : .medium)
                        .lineLimit(1)
                    if let f = model.folderName(of: message) {
                        Text(f)
                            .font(.caption2.weight(.medium))
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1)
                            .foregroundStyle(.secondary)
                            .background(.secondary.opacity(0.15), in: .capsule)
                            .accessibilityLabel(String(localized: "In \(f)"))
                    }
                    LabelChips(labels: model.labels(of: message))
                }
                if previewLines > 0 && !message.preview.isEmpty {
                    Text(message.preview)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(previewLines)
                }
                if nudge > 0 {
                    HStack(spacing: 4) {
                        Image(systemName: "arrowshape.turn.up.left")
                        Text(String(localized: "Received \(nudge) days ago. Reply?"))
                    }
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.orange)
                }
                if !files.isEmpty {
                    HStack(spacing: 6) {
                        ForEach(files.prefix(2), id: \.self) { f in
                            // Opens the message and shows this file, as Gmail's chips do.
                            Button {
                                model.wantFile = f
                                model.selection = message.id
                            } label: {
                                HStack(spacing: 4) {
                                    Image(systemName: Self.fileIcon(f))
                                    Text(f).lineLimit(1).truncationMode(.middle)
                                }
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .overlay(Capsule().strokeBorder(.secondary.opacity(0.35)))
                                .contentShape(Capsule())
                            }
                            .buttonStyle(.borderless)
                            .tint(.secondary) // grey like the text around, not a link
                            .accessibilityLabel(Text("Open \(f)"))
                        }
                        if files.count > 2 {
                            Text("+\(files.count - 2)").font(.caption.weight(.semibold)).foregroundStyle(.secondary)
                        }
                    }
                    .padding(.top, 4)
                    .accessibilityElement(children: .combine)
                }
            }
        }
        .padding(.vertical, 2)
    }

    static func fileIcon(_ name: String) -> String {
        switch (name as NSString).pathExtension.lowercased() {
        case "png", "jpg", "jpeg", "gif", "heic", "webp", "svg": "photo"
        case "pdf": "doc.richtext"
        case "zip": "doc.zipper"
        default: "doc"
        }
    }

    /// Today a time, this year a day and month, before that a date.
    static func dateStyle(_ date: Date) -> Date.FormatStyle {
        let cal = Calendar.current
        if cal.isDateInToday(date) { return .dateTime.hour().minute() }
        if cal.isDate(date, equalTo: .now, toGranularity: .year) { return .dateTime.day().month(.abbreviated) }
        return .dateTime.day().month(.abbreviated).year()
    }
}

extension MessageList {
    @ViewBuilder var rows: some View {
        ForEach(model.threads, id: \.last!.id) { t in
            let m = t.last!
            let ids = Set(t.map(\.id))
            let unread = t.contains { !$0.seen }
            let tint = model.highlight(t).map { Color(hex: $0) }
            MessageRow(message: m, count: t.count, unread: unread, files: t.reversed().flatMap { $0.files ?? [] }.reduce(into: [String]()) { if !$0.contains($1) { $0.append($1) } }, pinned: model.folder == .role("inbox") && model.isPinned(t), nudge: model.nudge(t), tint: tint)
                .tag(m.id)
                .listRowBackground(tint.map { $0.opacity(0.1) })
                // Onto a folder or label in the sidebar: the picked
                // messages if this one is among them, else its conversation.
                .draggable((selecting && picked.contains(m.id) ? model.expand(picked) : ids).sorted().joined(separator: "\n")) {
                    let n = selecting && picked.contains(m.id) ? picked.count : 1
                    Label(n > 1 ? String(localized: "\(n) messages") : (m.subject.isEmpty ? "—" : m.subject), systemImage: "envelope")
                        .padding(8)
                        .background(.tint, in: Capsule())
                        .foregroundStyle(.white)
                }
                .swipeActions(edge: .trailing) {
                    // The first button is the one a full swipe takes.
                    if swipeArchive {
                        Button("Archive", systemImage: "archivebox") { model.remove(ids, action: "archive") }
                            .tint(.indigo)
                        Button("Trash", systemImage: "trash", role: .destructive) { model.remove(ids, action: "trash") }
                    } else {
                        Button("Trash", systemImage: "trash", role: .destructive) { model.remove(ids, action: "trash") }
                        Button("Archive", systemImage: "archivebox") { model.remove(ids, action: "archive") }
                            .tint(.indigo)
                    }
                }
                .swipeActions(edge: .leading) {
                    // The chosen action first (a full swipe takes it), then Read.
                    switch swipeRight {
                    case "star":
                        Button(m.flagged ? "Unstar" : "Star", systemImage: m.flagged ? "star.slash" : "star") { model.toggleFlag(m.id) }
                            .tint(.yellow)
                    case "archive":
                        Button("Archive", systemImage: "archivebox") { model.remove(ids, action: "archive") }
                            .tint(.indigo)
                    case "trash":
                        Button("Trash", systemImage: "trash") { model.remove(ids, action: "trash") }
                            .tint(.red)
                    case "pin":
                        if model.isPinned(t) {
                            Button("Unpin", systemImage: "pin.slash") { model.pin(ids, on: false) }
                                .tint(.orange)
                        } else if m.mailboxRole == "inbox" {
                            Button("Pin", systemImage: "pin") { model.pin(ids, on: true) }
                                .tint(.orange)
                        }
                    case "snooze":
                        if m.mailboxRole != "drafts" {
                            Button("Snooze", systemImage: "clock") { snoozing = ids }
                                .tint(.purple)
                        }
                    default:
                        EmptyView()
                    }
                    if swipeRight != "none" {
                        Button(unread ? "Read" : "Unread", systemImage: unread ? "envelope.open" : "envelope.badge") { model.markSeen(ids, unread) }
                            .tint(.accentColor)
                    }
                }
                .contextMenu {
                    Button(unread ? "Mark as Read" : "Mark as Unread") { model.markSeen(ids, unread) }
                    Button(m.flagged ? "Unstar" : "Star") { model.toggleFlag(m.id) }
                    Divider()
                    Button("Archive") { model.remove(ids, action: "archive") }
                    MessageMenus(summary: m)
                    Button("Move to Spam") { model.remove(ids, action: "junk") }
                    Button("Move to Trash", role: .destructive) { model.remove(ids, action: "trash") }
                }
                .onAppear {
                    if m.id == model.threads.last?.last?.id { Task { await model.loadMore() } }
                }
        }
    }

    private var pickedMessages: [Summary] { model.messages.filter { model.expand(picked).contains($0.id) } }

    /// The actions for the messages picked, in the bottom bar.
    @ToolbarContentBuilder var selectionBar: some ToolbarContent {
        #if os(iOS)
        let placement = ToolbarItemPlacement.bottomBar
        #else
        let placement = ToolbarItemPlacement.automatic
        #endif
        ToolbarItemGroup(placement: placement) {
            let unread = pickedMessages.contains { !$0.seen }
            Button(unread ? "Read" : "Unread", systemImage: unread ? "envelope.open" : "envelope.badge") {
                model.markSeen(model.expand(picked), unread)
                done()
            }
            Spacer()
            Button("Star", systemImage: "star") {
                model.flag(picked, pickedMessages.contains { !$0.flagged })
                done()
            }
            Spacer()
            Button("Archive", systemImage: "archivebox") { model.remove(model.expand(picked), action: "archive"); done() }
            Spacer()
            Button("Move to Spam", systemImage: "xmark.bin") { model.remove(model.expand(picked), action: "junk"); done() }
            Spacer()
            Button("Move to Trash", systemImage: "trash", role: .destructive) { model.remove(model.expand(picked), action: "trash"); done() }
        }
    }

    private func done() {
        picked = []
        selecting = false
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

/// Someone's initials on a colour of their own, as the web app's list shows
/// them: the same address gets the same colour there and here.
struct SenderAvatar: View {
    let name: String
    let key: String
    var size: CGFloat = 40
    @Environment(\.colorScheme) private var scheme

    static func initials(_ name: String) -> String {
        let words = name.split(whereSeparator: { " .@_-".contains($0) || $0.isWhitespace }).filter { $0.first?.isLetter == true }
        let s = words.prefix(2).compactMap(\.first).map(String.init).joined().uppercased()
        return s.isEmpty ? "?" : s
    }

    /// The web app's hue(): h = (h * 31 + code) % 360 over UTF-16 code units.
    static func hue(_ s: String) -> Double {
        var h = 0
        for c in s.utf16 { h = (h * 31 + Int(c)) % 360 }
        return Double(h) / 360
    }

    var body: some View {
        let h = Self.hue(key)
        let dark = scheme == .dark
        Text(Self.initials(name))
            .font(.system(size: size * 0.37, weight: .semibold))
            .foregroundStyle(Color(hue: h, saturation: dark ? 0.35 : 0.6, brightness: dark ? 0.92 : 0.42))
            .frame(width: size, height: size)
            .background(Color(hue: h, saturation: dark ? 0.4 : 0.22, brightness: dark ? 0.34 : 0.96), in: .circle)
            .accessibilityHidden(true)
    }
}
