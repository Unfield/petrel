import SwiftUI

/// The user's coming events, day by day, from the calendars Petrel finds
/// for their mailboxes (keel's included): what the web's calendar shows,
/// as a list that fits a phone.
struct AgendaView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State private var events: [EventItem] = []
    @State private var loading = true
    @State private var error: String?
    @State private var weeks = 4
    @State private var adding = false
    @State private var deleting: EventItem?
    /// A month to pick days from, as Apple Calendar, or the list of what's coming.
    @AppStorage("calendarMonth") private var monthView = false
    @State private var day = Calendar.current.startOfDay(for: .now)
    @State private var monthEvents: [EventItem] = []
    @State private var loadedMonth: Date?

    private var days: [(day: Date, events: [EventItem])] {
        let groups = Dictionary(grouping: events, by: \.day)
        return groups.keys.sorted().map { d in
            (d, groups[d]!.sorted { ($0.allDay ? 0 : 1, $0.start) < ($1.allDay ? 0 : 1, $1.start) })
        }
    }

    var body: some View {
        NavigationStack {
            Group {
                if monthView { month } else { agenda }
            }
            .navigationTitle("Calendar")
            .navigationDestination(for: EventItem.self) { EventDetailView(event: $0) { Task { await reloadAll() } } }
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
                ToolbarItem(placement: .principal) {
                    Picker("View", selection: $monthView) {
                        Text("List").tag(false)
                        Text("Month").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .fixedSize()
                }
                ToolbarItem(placement: .primaryAction) {
                    Button("New Event", systemImage: "plus") { adding = true }
                }
            }
            .sheet(isPresented: $adding, onDismiss: { Task { await reloadAll() } }) { EventFromMailView() }
            .alert(deleting.map { String(localized: "Delete “\($0.title)”?") } ?? "", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } })) {
                Button("Cancel", role: .cancel) {}
                Button("Delete", role: .destructive) {
                    if let e = deleting { delete(e) }
                }
            } message: {
                Text("It goes from your calendar everywhere, keel included.")
            }
        }
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 520)
        #endif
    }

    /// The month, then the picked day's events.
    private var month: some View {
        let cal = Calendar.current
        let dayEnd = cal.date(byAdding: .day, value: 1, to: day) ?? day
        let todays = monthEvents.filter { $0.start < dayEnd && ($0.end > day || ($0.allDay && cal.isDate($0.start, inSameDayAs: day))) }
            .sorted { ($0.allDay ? 0 : 1, $0.start) < ($1.allDay ? 0 : 1, $1.start) }
        return List {
            Section {
                DatePicker("Day", selection: $day, displayedComponents: .date)
                    .datePickerStyle(.graphical)
                    .labelsHidden()
            }
            Section {
                if todays.isEmpty {
                    Text(loading ? "…" : String(localized: "No Events"))
                        .foregroundStyle(.secondary)
                }
                ForEach(todays) { e in
                    NavigationLink(value: e) { row(e) }
                        .swipeActions {
                            Button("Delete", systemImage: "trash", role: .destructive) { deleting = e }
                        }
                }
            } header: {
                Text(Self.dayTitle(day))
            }
        }
        .refreshable { await loadMonth(force: true) }
        .task(id: cal.dateInterval(of: .month, for: day)?.start) { await loadMonth() }
    }

    private func loadMonth(force: Bool = false) async {
        guard let api = model.api, let m = Calendar.current.dateInterval(of: .month, for: day) else { return }
        if !force && loadedMonth == m.start { return }
        loading = true
        defer { loading = false }
        do {
            monthEvents = try await api.events(from: m.start, to: m.end)
            loadedMonth = m.start
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func reloadAll() async {
        if monthView { await loadMonth(force: true) } else { await load() }
    }

    private var agenda: some View {
            List {
                ForEach(days, id: \.day) { d in
                    Section {
                        ForEach(d.events) { e in
                            NavigationLink(value: e) { row(e) }
                                .swipeActions {
                                    Button("Delete", systemImage: "trash", role: .destructive) { deleting = e }
                                }
                                .contextMenu {
                                    Button("Delete", systemImage: "trash", role: .destructive) { deleting = e }
                                }
                        }
                    } header: {
                        Text(Self.dayTitle(d.day))
                    }
                }
                if !events.isEmpty || !loading {
                    Button("Show More") {
                        weeks += 4
                        Task { await load() }
                    }
                }
            }
            .overlay {
                if loading && events.isEmpty {
                    ProgressView()
                } else if let error, events.isEmpty {
                    ContentUnavailableView("Calendar Unavailable", systemImage: "calendar.badge.exclamationmark", description: Text(error))
                } else if events.isEmpty {
                    ContentUnavailableView("Nothing Coming Up", systemImage: "calendar", description: Text("Events in your calendars show here, keel’s too."))
                }
            }
            .refreshable { await load() }
            .task { await load() }
    }

    private func row(_ e: EventItem) -> some View {
        HStack(alignment: .top, spacing: 10) {
            RoundedRectangle(cornerRadius: 2)
                .fill(e.color.map { Color(hex: $0) } ?? .accentColor)
                .frame(width: 4)
            VStack(alignment: .leading, spacing: 2) {
                Text(e.title.isEmpty ? String(localized: "(no title)") : e.title)
                    .font(.body)
                    .lineLimit(2)
                Text(Self.time(e))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                if let l = e.location, !l.isEmpty {
                    Text("\(Image(systemName: "mappin")) \(l)")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        guard let api = model.api else { return }
        loading = true
        defer { loading = false }
        let from = Calendar.current.startOfDay(for: .now)
        let to = Calendar.current.date(byAdding: .day, value: weeks * 7, to: from) ?? from
        do {
            // Today's events that are over are left out, as in an agenda.
            events = try await api.events(from: from, to: to).filter { $0.allDay || $0.end > .now }
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func delete(_ e: EventItem) {
        events.removeAll { $0.id == e.id }
        monthEvents.removeAll { $0.id == e.id }
        Task {
            do { try await model.api?.deleteCalendarItem(e.id) } catch {
                self.error = error.localizedDescription
                await load()
            }
        }
    }

    static func dayTitle(_ d: Date) -> String {
        let cal = Calendar.current
        if cal.isDateInToday(d) { return String(localized: "Today") }
        if cal.isDateInTomorrow(d) { return String(localized: "Tomorrow") }
        return d.formatted(.dateTime.weekday(.wide).day().month(.wide))
    }

    static func time(_ e: EventItem) -> String {
        if e.allDay { return String(localized: "All Day") }
        let t = Date.FormatStyle.dateTime.hour().minute()
        if Calendar.current.isDate(e.start, inSameDayAs: e.end) {
            return "\(e.start.formatted(t)) – \(e.end.formatted(t))"
        }
        return "\(e.start.formatted(t)) – \(e.end.formatted(.dateTime.day().month().hour().minute()))"
    }
}

/// One event: when, where, who, and its notes, with links in them live.
struct EventDetailView: View {
    @State var event: EventItem
    /// Tells the agenda the event changed.
    var changed: () -> Void = {}
    @Environment(MailModel.self) private var model
    @Environment(\.openURL) private var openURL
    @State private var editing = false
    @State private var answering = false

    /// My place on someone else's invitation, to answer it here.
    private var mine: EventItem.Attendee? {
        guard let o = event.organizer, !model.isMine(o.email) else { return nil }
        return event.attendees?.first { model.isMine($0.email) }
    }

    /// Mine to change: no organizer, or I organize it.
    private var editable: Bool { event.organizer.map { model.isMine($0.email) } ?? true }

    var body: some View {
        Form {
            Section {
                Text(event.title.isEmpty ? String(localized: "(no title)") : event.title)
                    .font(.title3.bold())
                    .textSelection(.enabled)
                Label {
                    VStack(alignment: .leading) {
                        Text(AgendaView.dayTitle(event.day))
                        Text(AgendaView.time(event)).foregroundStyle(.secondary)
                    }
                } icon: { Image(systemName: "clock") }
                if let r = event.`repeat`, !r.isEmpty {
                    Label(String(localized: "Repeats"), systemImage: "repeat")
                }
                if let l = event.location, !l.isEmpty {
                    Label {
                        if let u = URL(string: l), u.scheme?.hasPrefix("http") == true {
                            Link(l, destination: u)
                        } else {
                            Text(l).textSelection(.enabled)
                        }
                    } icon: { Image(systemName: "mappin.and.ellipse") }
                }
            }
            if let me = mine {
                Section("Going?") {
                    HStack(spacing: 8) {
                        ForEach([("ACCEPTED", String(localized: "Yes")), ("TENTATIVE", String(localized: "Maybe")), ("DECLINED", String(localized: "No"))], id: \.0) { code, label in
                            // The answer given is filled, as in Calendar.
                            if me.status == code {
                                Button { answer(code) } label: { Text(label).frame(maxWidth: .infinity) }
                                    .buttonStyle(.borderedProminent)
                            } else {
                                Button { answer(code) } label: { Text(label).frame(maxWidth: .infinity) }
                                    .buttonStyle(.bordered)
                            }
                        }
                    }
                    .disabled(answering)
                }
            }
            if let people = event.attendees, !people.isEmpty {
                Section("People") {
                    let organizer = event.organizer?.email.lowercased()
                    if let o = event.organizer, !people.contains(where: { $0.email.lowercased() == organizer }) {
                        Label(o.display, systemImage: "person.crop.circle.badge.checkmark")
                    }
                    ForEach(people, id: \.email) { p in
                        Label {
                            HStack {
                                Text(p.name?.isEmpty == false ? p.name! : p.email)
                                if p.email.lowercased() == organizer {
                                    Spacer()
                                    Text("Organizer").font(.caption).foregroundStyle(.secondary)
                                }
                            }
                        } icon: { Image(systemName: Self.icon(p.status)) }
                            .foregroundStyle(p.status == "DECLINED" ? .secondary : .primary)
                    }
                }
            }
            if let d = event.description, !d.isEmpty {
                Section("Notes") {
                    Text(.init(Self.linked(d)))
                        .textSelection(.enabled)
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("Event")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .toolbar {
            if editable {
                ToolbarItem(placement: .primaryAction) { Button("Edit") { editing = true } }
            }
        }
        .sheet(isPresented: $editing, onDismiss: reload) { EventFromMailView(editing: event) }
    }

    /// Shows the event as saved, after Edit.
    private func reload() {
        Task {
            let around = event.start.addingTimeInterval(-86400 * 2)
            if let list = try? await model.api?.events(from: around, to: around.addingTimeInterval(86400 * 400)),
               let fresh = list.first(where: { $0.id == event.id }) {
                event = fresh
            }
            changed()
        }
    }

    private func answer(_ status: String) {
        answering = true
        Task {
            defer { answering = false }
            do {
                try await model.api?.answerEvent(event.id, status: status.lowercased())
                if var people = event.attendees, let i = people.firstIndex(where: { model.isMine($0.email) }) {
                    people[i].status = status
                    event.attendees = people
                }
                model.undo = MailModel.Undo(text: status == "DECLINED" ? String(localized: "Declined") : status == "TENTATIVE" ? String(localized: "Answered Maybe") : String(localized: "Accepted"), restore: nil)
                changed()
            } catch {
                model.error = error.localizedDescription
            }
        }
    }

    static func icon(_ status: String?) -> String {
        switch status {
        case "ACCEPTED": "checkmark.circle.fill"
        case "DECLINED": "xmark.circle"
        case "TENTATIVE": "questionmark.circle"
        default: "circle"
        }
    }

    /// The notes as Markdown with their links tappable, as a message
    /// made into an event links back to it.
    static func linked(_ text: String) -> String {
        let escaped = text.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "*", with: "\\*").replacingOccurrences(of: "_", with: "\\_")
        guard let re = try? NSRegularExpression(pattern: #"https?://[^\s<>()]+"#) else { return escaped }
        let ns = escaped as NSString
        var out = ""
        var last = 0
        for m in re.matches(in: escaped, range: NSRange(location: 0, length: ns.length)) {
            out += ns.substring(with: NSRange(location: last, length: m.range.location - last))
            let url = ns.substring(with: m.range)
            out += "[\(url)](\(url.replacingOccurrences(of: "\\_", with: "_")))"
            last = m.range.location + m.range.length
        }
        return out + ns.substring(from: last)
    }
}
