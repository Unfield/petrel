import SwiftUI

/// Snooze times, as the web app offers them.
enum SnoozeTime: CaseIterable, Identifiable {
    case laterToday, tomorrow, weekend, nextWeek
    var id: Self { self }

    var label: String {
        switch self {
        case .laterToday: String(localized: "Later Today")
        case .tomorrow: String(localized: "Tomorrow")
        case .weekend: String(localized: "This Weekend")
        case .nextWeek: String(localized: "Next Week")
        }
    }

    var icon: String {
        switch self {
        case .laterToday: "clock"
        case .tomorrow: "sunrise"
        case .weekend: "sofa"
        case .nextWeek: "calendar"
        }
    }

    /// When it comes back: in three hours, or at 8:00 on the day.
    func date(from now: Date = .now, calendar cal: Calendar = .current) -> Date {
        func at8(_ d: Date) -> Date { cal.date(bySettingHour: 8, minute: 0, second: 0, of: d) ?? d }
        switch self {
        case .laterToday:
            return now.addingTimeInterval(3 * 3600)
        case .tomorrow:
            return at8(cal.date(byAdding: .day, value: 1, to: now) ?? now)
        case .weekend:
            let sat = cal.nextDate(after: now, matching: DateComponents(weekday: 7), matchingPolicy: .nextTime) ?? now
            return at8(sat)
        case .nextWeek:
            let mon = cal.nextDate(after: now, matching: DateComponents(weekday: 2), matchingPolicy: .nextTime) ?? now
            return at8(mon)
        }
    }

    /// Later today makes no sense late in the evening.
    static func offered(now: Date = .now) -> [SnoozeTime] {
        let hour = Calendar.current.component(.hour, from: now)
        return allCases.filter { $0 != .laterToday || hour < 18 }
    }
}

/// "Snooze" and "Move to" menus for a message, for the reader and the list.
struct MessageMenus: View {
    @Environment(MailModel.self) private var model
    let summary: Summary

    var body: some View {
        Menu("Snooze", systemImage: "clock") {
            ForEach(SnoozeTime.offered()) { s in
                Button {
                    model.snooze(summary.id, until: s.date())
                } label: {
                    Label("\(s.label) – \(s.date().formatted(.dateTime.weekday(.abbreviated).hour().minute()))", systemImage: s.icon)
                }
            }
        }
        let thread = model.thread(of: summary.id)
        let ids = Set(thread.map(\.id)).union([summary.id])
        if model.isPinned(thread) {
            Button("Unpin", systemImage: "pin.slash") { model.pin(ids, on: false) }
        } else if summary.mailboxRole == "inbox" {
            Button("Pin to Top", systemImage: "pin") { model.pin(ids, on: true) }
        }
        if model.isMuted(summary) {
            Button("Unmute", systemImage: "bell") { model.unmute(summary) }
        } else {
            Button("Mute", systemImage: "bell.slash") { model.mute(summary) }
        }
        if !model.quickSteps.isEmpty {
            Menu("Quick Steps", systemImage: "bolt") {
                ForEach(Array(model.quickSteps.enumerated()), id: \.offset) { _, s in
                    Button(s.name, systemImage: "bolt") {
                        model.run(s, on: Set(model.thread(of: summary.id).map(\.id)).union([summary.id]))
                    }
                }
            }
        }
        if !model.labels.isEmpty {
            let current = model.messages.first { $0.id == summary.id } ?? summary
            let on = Set(model.labels(of: current).map(\.id))
            Menu("Labels", systemImage: "tag") {
                ForEach(model.labels) { l in
                    Toggle(l.name, isOn: Binding(
                        get: { on.contains(l.id) },
                        set: { model.setLabel(Set(model.thread(of: summary.id).map(\.id)).union([summary.id]), l, on: $0) }
                    ))
                }
            }
        }
        let folders = model.folders(for: summary)
        if !folders.isEmpty {
            Menu("Move to", systemImage: "folder") {
                ForEach(folders) { f in
                    Button(f.title, systemImage: Self.icon(f.role)) { model.move(summary.id, to: f) }
                }
            }
        }
        if let from = summary.from?.first, !model.isMine(from.email) {
            let who = from.name?.isEmpty == false ? from.name! : from.email
            Menu("From \(who)", systemImage: "person.crop.circle") {
                Button("Archive All in the Inbox", systemImage: "archivebox") { model.sweep(from: from.email, name: who, action: "archive") }
                Button("Delete All in the Inbox", systemImage: "trash", role: .destructive) { model.sweep(from: from.email, name: who, action: "trash") }
                Divider()
                Button("Create Rule …", systemImage: "line.3.horizontal.decrease.circle") {
                    model.creatingRule = .init(email: from.email, name: who, accountId: summary.accountId)
                }
                Button("Add to Contacts", systemImage: "person.crop.circle.badge.plus") { model.addContact(email: from.email, name: from.name ?? "") }
            }
        }
    }

    static func icon(_ role: String) -> String {
        switch role {
        case "inbox": "tray"
        case "sent": "paperplane"
        case "drafts": "doc"
        case "archive": "archivebox"
        case "junk": "xmark.bin"
        case "trash": "trash"
        default: "folder"
        }
    }
}

extension Image {
    /// A coloured dot that keeps its colour in menus, which draw symbols
    /// in one colour otherwise.
    static func dot(_ hex: String, checked: Bool = false) -> Image {
        let name = checked ? "checkmark.circle.fill" : "circle.fill"
        #if os(iOS)
        let img = UIImage(systemName: name)?.withTintColor(UIColor(Color(hex: hex)), renderingMode: .alwaysOriginal)
        return img.map(Image.init(uiImage:)) ?? Image(systemName: name)
        #else
        let img = NSImage(systemSymbolName: name, accessibilityDescription: nil)?
            .withSymbolConfiguration(.init(paletteColors: [NSColor(Color(hex: hex))]))
        return img.map(Image.init(nsImage:)) ?? Image(systemName: name)
        #endif
    }
}

extension Color {
    /// A colour from a web hex such as #3b82f6; grey when it can't be read.
    init(hex: String) {
        let h = hex.trimmingCharacters(in: CharacterSet(charactersIn: "#"))
        guard h.count == 6, let v = UInt32(h, radix: 16) else { self = .gray; return }
        self.init(red: Double(v >> 16 & 0xff) / 255, green: Double(v >> 8 & 0xff) / 255, blue: Double(v & 0xff) / 255)
    }
}

/// A message's labels as small coloured capsules, as in the web list.
struct LabelChips: View {
    let labels: [MailLabel]

    var body: some View {
        if !labels.isEmpty {
            HStack(spacing: 4) {
                ForEach(labels) { l in
                    Text(l.name)
                        .font(.caption2.weight(.medium))
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1)
                        .foregroundStyle(Color(hex: l.color))
                        .background(Color(hex: l.color).opacity(0.15), in: .capsule)
                }
            }
            .accessibilityElement(children: .combine)
        }
    }
}

/// Outlook's Create Rule: what to do with a sender's mail from now on,
/// saved as a filter on the mail server, and to what's in the inbox now.
struct RuleSheet: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let start: MailModel.RuleStart
    @State private var email: String
    @State private var steps = MailModel.RuleSteps()
    @State private var labelId = ""
    @State private var moveId = ""
    @State private var existing = true
    /// nil while asking the server.
    @State private var supported: Bool?
    @State private var busy = false
    @State private var failed: String?

    init(start: MailModel.RuleStart) {
        self.start = start
        _email = State(initialValue: start.email)
    }

    private var folders: [Mailbox] {
        (model.accounts.first { $0.id == start.accountId }?.mailboxes ?? [])
            .filter { !["inbox", "drafts", "sent", "trash"].contains($0.role) }
    }

    private var empty: Bool {
        !steps.read && !steps.star && labelId.isEmpty && moveId.isEmpty && !steps.trash
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("When a Message Is From") {
                    TextField("Sender", text: $email)
                        .textContentType(.emailAddress)
                        #if os(iOS)
                        .keyboardType(.emailAddress)
                        .textInputAutocapitalization(.never)
                        #endif
                        .autocorrectionDisabled()
                }
                Section("Then") {
                    Picker("Move to", selection: $moveId) {
                        Text("Don’t Move").tag("")
                        ForEach(folders) { f in Text(f.title).tag(f.id) }
                    }
                    .disabled(steps.trash)
                    if !model.labels.isEmpty {
                        Picker("Label", selection: $labelId) {
                            Text("None").tag("")
                            ForEach(model.labels) { l in Text(l.name).tag(l.id) }
                        }
                    }
                    Toggle("Mark as Read", isOn: $steps.read)
                    Toggle("Star", isOn: $steps.star)
                    Toggle("Move to Trash", isOn: $steps.trash)
                }
                Section {
                    Toggle("Also Apply to the Inbox Now", isOn: $existing)
                } footer: {
                    if supported == false {
                        Text("This mailbox’s server doesn’t run filters, so only the messages in the inbox now can be sorted.")
                    } else {
                        Text("The rule runs on the mail server, so it also sorts mail that arrives while Petrel is closed.")
                    }
                }
                if let failed {
                    Section { Text(failed).foregroundStyle(.red) }
                }
            }
            .formStyle(.grouped)
            .navigationTitle("Create Rule")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(supported == false ? "Sort" : "Create", action: save)
                        .disabled(empty || busy || supported == nil || (supported == false && !existing)
                            || email.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
            .task {
                supported = (try? await model.api?.rulesSupported(account: start.accountId)) ?? false
            }
        }
    }

    private func save() {
        var s = steps
        s.label = model.labels.first { $0.id == labelId }
        s.move = s.trash ? nil : folders.first { $0.id == moveId }
        let who = email.trimmingCharacters(in: .whitespaces)
        let onServer = supported == true
        busy = true
        failed = nil
        Task {
            do {
                let n = try await model.createRule(account: start.accountId, from: who, steps: s, onServer: onServer, existing: existing)
                let text = switch (onServer, n) {
                case (true, 0): String(localized: "Rule created")
                case (true, _): String(localized: "Rule created, \(n) messages sorted")
                default: String(localized: "\(n) messages sorted")
                }
                model.undo = .init(text: text)
                dismiss()
            } catch {
                failed = error.localizedDescription
                busy = false
            }
        }
    }
}
