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
                    Toggle("Nudges", isOn: Binding(
                        get: { model.shared.nudges },
                        set: { v in model.setShared("nudges", v) { $0.nudges = v } }
                    ))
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
                    NavigationLink { FiltersView() } label: {
                        Label("Filters", systemImage: "line.3.horizontal.decrease.circle")
                    }
                    NavigationLink { QuickStepsView() } label: {
                        Label("Quick Steps", systemImage: "bolt")
                    }
                    NavigationLink { HighlightsView() } label: {
                        Label("Conditional Formatting", systemImage: "paintpalette")
                    }
                    NavigationLink { TemplatesView() } label: {
                        Label("Templates", systemImage: "text.badge.plus")
                    }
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
                        Label("Pin to Top", systemImage: "pin").tag("pin")
                        Label("Snooze", systemImage: "clock").tag("snooze")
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

/// Quick Steps, as Outlook's: several actions in one, run from a
/// message's menu. The same list as the web's settings.
/// Outlook's conditional formatting: colours for mail in the list.
struct HighlightsView: View {
    @Environment(MailModel.self) private var model
    @State private var adding = false

    var body: some View {
        List {
            ForEach(Array(model.highlights.enumerated()), id: \.offset) { i, r in
                NavigationLink {
                    HighlightEditor(rule: r) { save(i, $0) }
                } label: {
                    HStack(spacing: 12) {
                        Circle().fill(Color(hex: r.color)).frame(width: 14, height: 14)
                        Text(Self.summary(r)).lineLimit(2)
                    }
                }
                .swipeActions {
                    Button("Delete", systemImage: "trash", role: .destructive) { model.saveHighlights(model.highlights.enumerated().filter { $0.offset != i }.map(\.element)) }
                }
            }
            .onMove { from, to in
                var l = model.highlights
                l.move(fromOffsets: from, toOffset: to)
                model.saveHighlights(l)
            }
        }
        .overlay {
            if model.highlights.isEmpty {
                ContentUnavailableView("No Rules", systemImage: "paintpalette", description: Text("Colour mail from a sender or domain, with words in the subject, or sent to you directly."))
            }
        }
        .navigationTitle("Conditional Formatting")
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button("New Rule", systemImage: "plus") { adding = true }
            }
            #if os(iOS)
            if model.highlights.count > 1 {
                ToolbarItem(placement: .secondaryAction) { EditButton() }
            }
            #endif
        }
        .navigationDestination(isPresented: $adding) {
            HighlightEditor(rule: Highlight(color: HighlightEditor.palette[model.highlights.count % HighlightEditor.palette.count])) { save(nil, $0) }
        }
    }

    private func save(_ i: Int?, _ r: Highlight) {
        var l = model.highlights
        if let i, l.indices.contains(i) { l[i] = r } else { l.append(r) }
        model.saveHighlights(l)
    }

    /// The rule in words: "From lena · Subject invoice · To me".
    static func summary(_ r: Highlight) -> String {
        var parts: [String] = []
        if let f = r.from { parts.append(String(localized: "From \(f)")) }
        if let s = r.subject { parts.append(String(localized: "Subject \(s)")) }
        if r.toMe { parts.append(String(localized: "To Me")) }
        return parts.isEmpty ? String(localized: "Matches nothing yet") : parts.joined(separator: " · ")
    }
}

struct HighlightEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State private var color: String
    @State private var from: String
    @State private var subject: String
    @State private var toMe: Bool
    let saved: (Highlight) -> Void

    /// The web's colours for new rules, and a few more.
    static let palette = ["#e5484d", "#3b82f6", "#16a34a", "#d97706", "#9333ea", "#0d9488", "#db2777", "#64748b"]
    static let names: [String: String] = [
        "#e5484d": String(localized: "Red"), "#3b82f6": String(localized: "Blue"), "#16a34a": String(localized: "Green"), "#d97706": String(localized: "Orange"),
        "#9333ea": String(localized: "Purple"), "#0d9488": String(localized: "Teal"), "#db2777": String(localized: "Pink"), "#64748b": String(localized: "Grey"),
    ]

    init(rule: Highlight, saved: @escaping (Highlight) -> Void) {
        _color = State(initialValue: rule.color)
        _from = State(initialValue: rule.from ?? "")
        _subject = State(initialValue: rule.subject ?? "")
        _toMe = State(initialValue: rule.toMe)
        self.saved = saved
    }

    var body: some View {
        Form {
            Section("Colour") {
                HStack(spacing: 10) {
                    ForEach(Self.palette.contains(color.lowercased()) ? Self.palette : Self.palette + [color], id: \.self) { c in
                        Button { color = c } label: {
                            Circle().fill(Color(hex: c)).frame(width: 30, height: 30)
                                .overlay { if c.lowercased() == color.lowercased() { Image(systemName: "checkmark").font(.caption.bold()).foregroundStyle(.white) } }
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(Self.names[c.lowercased()] ?? String(localized: "Custom Colour"))
                        .accessibilityAddTraits(c.lowercased() == color.lowercased() ? .isSelected : [])
                    }
                }
            }
            Section {
                TextField("From contains", text: $from)
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    #endif
                TextField("Subject contains", text: $subject)
                Toggle("Sent to Me Directly", isOn: $toMe)
            } footer: {
                Text("Every condition you fill in must hold. The first matching rule colours the conversation; nothing about the messages changes.")
            }
        }
        .navigationTitle("Rule")
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Save") {
                    let f = from.trimmingCharacters(in: .whitespaces).lowercased(), s = subject.trimmingCharacters(in: .whitespaces).lowercased()
                    saved(Highlight(color: color, from: f.isEmpty ? nil : f, subject: s.isEmpty ? nil : s, toMe: toMe))
                    dismiss()
                }
                .disabled(from.trimmingCharacters(in: .whitespaces).isEmpty && subject.trimmingCharacters(in: .whitespaces).isEmpty && !toMe)
            }
        }
    }
}

struct QuickStepsView: View {
    @Environment(MailModel.self) private var model
    @State private var adding = false

    var body: some View {
        List {
            ForEach(Array(model.quickSteps.enumerated()), id: \.offset) { i, s in
                NavigationLink {
                    QuickStepEditor(step: s) { save(i, $0) }
                } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(s.name)
                        Text(Self.summary(s, model: model)).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                    }
                }
                .swipeActions {
                    Button("Delete", systemImage: "trash", role: .destructive) { model.saveQuickSteps(model.quickSteps.enumerated().filter { $0.offset != i }.map(\.element)) }
                }
            }
            .onMove { from, to in
                var l = model.quickSteps
                l.move(fromOffsets: from, toOffset: to)
                model.saveQuickSteps(l)
            }
        }
        .overlay {
            if model.quickSteps.isEmpty {
                ContentUnavailableView("No Quick Steps", systemImage: "bolt", description: Text("Do several things to a message in one go, such as mark it read, label it and archive it."))
            }
        }
        .navigationTitle("Quick Steps")
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button("New Quick Step", systemImage: "plus") { adding = true }
            }
            #if os(iOS)
            if model.quickSteps.count > 1 {
                ToolbarItem(placement: .secondaryAction) { EditButton() }
            }
            #endif
        }
        .navigationDestination(isPresented: $adding) {
            QuickStepEditor(step: QuickStep(name: model.quickSteps.isEmpty ? String(localized: "Quick Step Done", defaultValue: "Done") : String(localized: "Quick Step \(model.quickSteps.count + 1)"), read: true, move: "archive")) { save(nil, $0) }
        }
    }

    private func save(_ i: Int?, _ s: QuickStep) {
        var l = model.quickSteps
        if let i, l.indices.contains(i) { l[i] = s } else { l.append(s) }
        model.saveQuickSteps(l)
    }

    /// What it does, in words: "Mark read, Label Work, Move to Archive".
    static func summary(_ s: QuickStep, model: MailModel) -> String {
        var parts: [String] = []
        if s.read { parts.append(String(localized: "Mark as Read")) }
        if s.star { parts.append(String(localized: "Star")) }
        if let k = s.label { parts.append(String(localized: "Label \(model.labels.first { $0.keyword == k }?.name ?? k)")) }
        if let m = s.move { parts.append(String(localized: "Move to \(QuickStepEditor.destinations(model).first { $0.id == m }?.name ?? m)")) }
        return parts.isEmpty ? String(localized: "Does nothing yet") : parts.joined(separator: ", ")
    }
}

struct QuickStepEditor: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var step: QuickStep
    let saved: (QuickStep) -> Void

    init(step: QuickStep, saved: @escaping (QuickStep) -> Void) {
        _step = State(initialValue: step)
        self.saved = saved
    }

    struct Destination: Identifiable { let id: String; let name: String }

    /// Where a Quick Step can move to: the roles, and every mailbox's own folders.
    static func destinations(_ model: MailModel) -> [Destination] {
        var l = ["archive", "trash", "inbox"].map { r in Destination(id: r, name: Folder.roles.first { $0.role == r }?.title ?? r) }
        for a in model.accounts {
            for b in a.mailboxes ?? [] where b.role.isEmpty {
                l.append(Destination(id: b.id, name: model.accounts.count > 1 ? "\(b.name) (\(a.email))" : b.name))
            }
        }
        return l
    }

    var body: some View {
        Form {
            Section {
                TextField("Name", text: $step.name)
            }
            Section {
                Toggle("Mark as Read", isOn: $step.read)
                Toggle("Star", isOn: $step.star)
                Picker("Label", selection: $step.label) {
                    Text("None").tag(String?.none)
                    ForEach(model.labels) { l in Text(l.name).tag(Optional(l.keyword)) }
                }
                Picker("Move to", selection: $step.move) {
                    Text("Don’t Move").tag(String?.none)
                    ForEach(Self.destinations(model)) { d in Text(d.name).tag(Optional(d.id)) }
                }
            } footer: {
                Text("In this order: marks first, then moves.")
            }
        }
        .formStyle(.grouped)
        .navigationTitle(step.name.isEmpty ? String(localized: "Quick Step") : step.name)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Save") {
                    var s = step
                    s.name = s.name.trimmingCharacters(in: .whitespaces)
                    saved(s)
                    dismiss()
                }
                .disabled(step.name.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
    }
}

/// Templates, as Outlook's My Templates: what's kept to insert while
/// writing. New ones come from a message (Save as Template) or here.
struct TemplatesView: View {
    @Environment(MailModel.self) private var model
    @State private var list: [Template]?
    @State private var error: String?
    @State private var adding = false

    var body: some View {
        List {
            if let error { Text(error).foregroundStyle(.red) }
            ForEach(list ?? []) { tpl in
                NavigationLink {
                    TemplateEditor(template: tpl) { saved in replace(tpl.id, with: saved) }
                } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(tpl.name)
                        let preview = tpl.subject.isEmpty ? ComposeView.text(of: tpl.html) : tpl.subject
                        Text(preview).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    }
                }
                .swipeActions {
                    Button("Delete", systemImage: "trash", role: .destructive) { delete(tpl) }
                }
                .contextMenu {
                    Button("Delete", systemImage: "trash", role: .destructive) { delete(tpl) }
                }
            }
        }
        .overlay {
            if list == nil {
                ProgressView()
            } else if list?.isEmpty == true {
                ContentUnavailableView("No Templates", systemImage: "text.badge.plus", description: Text("Save a message you write often as a template, from Templates while writing, or add one here."))
            }
        }
        .navigationTitle("Templates")
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button("New Template", systemImage: "plus") { adding = true }
            }
        }
        .navigationDestination(isPresented: $adding) {
            TemplateEditor(template: nil) { saved in replace(nil, with: saved) }
        }
        .task { await load() }
    }

    private func load() async {
        do { list = try await model.api?.templates() ?? [] } catch { self.error = error.localizedDescription; list = list ?? [] }
    }

    private func replace(_ id: Int?, with saved: Template) {
        var l = list ?? []
        l.removeAll { $0.id == saved.id || $0.id == id || $0.name == saved.name }
        l.append(saved)
        list = l.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }

    private func delete(_ tpl: Template) {
        list?.removeAll { $0.id == tpl.id }
        Task {
            do { try await model.api?.deleteTemplate(tpl.id) } catch {
                self.error = error.localizedDescription
                await load()
            }
        }
    }
}

/// One template's name, subject and text. A template with formatting,
/// links or images is changed on the web, as a signature is.
struct TemplateEditor: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let template: Template?
    let saved: (Template) -> Void
    @State private var name = ""
    @State private var subject = ""
    @State private var text = ""
    @State private var busy = false
    @State private var error: String?

    init(template: Template?, saved: @escaping (Template) -> Void) {
        self.template = template
        self.saved = saved
        _name = State(initialValue: template?.name ?? "")
        _subject = State(initialValue: template?.subject ?? "")
        _text = State(initialValue: template.map { ComposeView.text(of: $0.html) } ?? "")
    }

    private var rich: Bool {
        (template?.html ?? "").range(of: #"(?i)<(img|a|b|strong|i|em|u|span|font|table|ul|ol|h[1-6])\b|style="#, options: .regularExpression) != nil
    }

    var body: some View {
        Form {
            Section {
                TextField("Name", text: $name)
                TextField("Subject", text: $subject)
            }
            Section {
                TextField("Text", text: $text, axis: .vertical).lineLimit(6...16)
            } footer: {
                if rich { Text("Saving replaces the formatting, links and images with this text.") }
            }
            if let error { Text(error).foregroundStyle(.red) }
        }
        .formStyle(.grouped)
        .navigationTitle(template == nil ? String(localized: "New Template") : (template?.name ?? ""))
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Save") { save() }
                    .disabled(busy || name.trimmingCharacters(in: .whitespaces).isEmpty || text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }

    private func save() {
        guard let api = model.api else { return }
        busy = true
        error = nil
        Task {
            do {
                let t = try await api.saveTemplate(id: template?.id ?? 0, name: name.trimmingCharacters(in: .whitespaces), subject: subject, html: SignatureEditor.html(text))
                saved(t)
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            busy = false
        }
    }
}

/// A mailbox's filters, as the web's settings list them: switch one off,
/// run it on the inbox now, or delete it. New ones come from a sender's
/// menu (Create Rule) or the web, which edits them in full.
struct FiltersView: View {
    @Environment(MailModel.self) private var model
    @State private var account = 0
    @State private var list: [PetrelAPI.Rule]?
    @State private var supported = true
    @State private var error: String?
    @State private var running: String?

    var body: some View {
        List {
            if model.accounts.count > 1 {
                Picker("Mailbox", selection: $account) {
                    ForEach(model.accounts) { Text($0.email).tag($0.id) }
                }
            }
            if let list, supported {
                Section {
                    ForEach(list) { r in
                        Toggle(isOn: Binding(get: { r.enabled }, set: { on in change { $0 = $0.map { $0.id == r.id ? with($0, enabled: on) : $0 } } })) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(r.name)
                                Text(Self.summary(r, folders: folders, labels: model.labels))
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(2)
                            }
                        }
                        .swipeActions {
                            Button("Delete", role: .destructive) { change { $0.removeAll { $0.id == r.id } } }
                            if r.canRun {
                                Button("Run Now") { run(r) }.tint(.accentColor)
                            }
                        }
                        .contextMenu {
                            if r.canRun {
                                Button("Run Now on the Inbox", systemImage: "play") { run(r) }
                            }
                            Button("Delete", systemImage: "trash", role: .destructive) { change { $0.removeAll { $0.id == r.id } } }
                        }
                        .disabled(running != nil)
                    }
                    .onMove { from, to in change { $0.move(fromOffsets: from, toOffset: to) } }
                } footer: {
                    if !list.isEmpty {
                        Text("Filters run on the mail server, top to bottom. Make new ones with Create Rule in a sender’s menu; edit them in full on the web.")
                    }
                }
            }
        }
        .overlay {
            if !supported {
                ContentUnavailableView("No Filters", systemImage: "line.3.horizontal.decrease.circle", description: Text("This mailbox’s server doesn’t run filters."))
            } else if list?.isEmpty == true {
                ContentUnavailableView("No Filters", systemImage: "line.3.horizontal.decrease.circle", description: Text("Make one with Create Rule in a sender’s menu: move, label or mark their mail as it arrives."))
            } else if list == nil {
                if let error {
                    ContentUnavailableView("Couldn’t Load", systemImage: "exclamationmark.triangle", description: Text(error))
                } else {
                    ProgressView()
                }
            }
        }
        // The list's bar sits under this sheet: say the result here.
        .overlay(alignment: .bottom) {
            if let undo = model.undo {
                UndoBar(undo: undo).transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.snappy, value: model.undo?.id)
        .navigationTitle("Filters")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { if list?.isEmpty == false { EditButton() } }
        #endif
        .task(id: account) {
            if account == 0 { account = model.shared.primary ?? model.accounts.first?.id ?? 0 }
            await load()
        }
        .refreshable { await load() }
    }

    private var folders: [Mailbox] { model.accounts.first { $0.id == account }?.mailboxes ?? [] }

    private func with(_ r: PetrelAPI.Rule, enabled: Bool) -> PetrelAPI.Rule {
        var r = r
        r.enabled = enabled
        return r
    }

    private func load() async {
        guard account != 0, let api = model.api else { return }
        do {
            let res = try await api.rules(account: account)
            list = res.rules
            supported = res.supported
            error = nil
        } catch {
            list = nil
            self.error = error.localizedDescription
        }
    }

    /// Changes the list here at once, then saves it.
    private func change(_ edit: (inout [PetrelAPI.Rule]) -> Void) {
        guard var next = list else { return }
        edit(&next)
        list = next
        let acc = account
        Task {
            do { try await model.api?.saveRules(account: acc, next) } catch {
                model.error = error.localizedDescription
                await load()
            }
        }
    }

    private func run(_ r: PetrelAPI.Rule) {
        running = r.id
        let acc = account
        Task {
            defer { running = nil }
            do {
                let n = try await model.api?.addRule(account: acc, r, save: false, apply: true) ?? 0
                model.undo = .init(text: n == 0 ? String(localized: "No messages in the inbox matched") : String(localized: "\(n) messages sorted"))
                if n > 0 { await model.reload() }
            } catch {
                model.error = error.localizedDescription
            }
        }
    }

    /// "From contains ada@… → Move to Archive, Mark as Read", as the web shows it.
    static func summary(_ r: PetrelAPI.Rule, folders: [Mailbox], labels: [MailLabel]) -> String {
        let conds = r.conditions.map { c -> String in
            let field: String = switch c.field {
            case "from": String(localized: "From")
            case "to": String(localized: "To")
            case "subject": String(localized: "Subject")
            case "body": String(localized: "Text")
            case "list": String(localized: "Mailing List")
            case "size": String(localized: "Size")
            default: String(c.field.dropFirst("header:".count))
            }
            let op: String = switch c.op {
            case "contains": String(localized: "contains")
            case "notContains": String(localized: "doesn’t contain")
            case "is": String(localized: "is")
            case "matches": String(localized: "matches")
            case "over": ">"
            default: "<"
            }
            return c.field == "size" ? "\(field) \(op) \(c.value) KB" : "\(field) \(op) „\(c.value)“"
        }
        let acts = r.actions.map { a -> String in
            let box = folders.first { $0.path == a.value || $0.name == a.value }?.title ?? a.value
            return switch a.type {
            case "move": String(localized: "Move to \(box)")
            case "copy": String(localized: "Copy to \(box)")
            case "label": String(localized: "Label \(labels.first { $0.keyword == a.value }?.name ?? a.value)")
            case "read": String(localized: "Mark as Read")
            case "star": String(localized: "Star")
            case "forward": String(localized: "Forward to \(a.value)")
            case "delete": String(localized: "Move to Trash")
            default: String(localized: "Stop")
            }
        }
        let join = r.any ? String(localized: " or ") : String(localized: " and ")
        return conds.joined(separator: join) + " → " + acts.joined(separator: ", ")
    }
}
