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
    /// The new-event sheet, with where it starts (nil: the next hour).
    @State private var adding: NewEvent?
    struct NewEvent: Identifiable {
        let id = UUID()
        var at: Date?
    }
    @State private var deleting: EventItem?
    /// A month to pick days from, as Apple Calendar, or the list of what's coming.
    /// What's coming as a list, a month to pick days from, or one day by
    /// the hour, as Apple Calendar.
    @AppStorage("calendarView") private var mode = "list"
    private var monthView: Bool { mode == "month" }
    @State private var day = Calendar.current.startOfDay(for: .now)
    @State private var monthEvents: [EventItem] = []
    @State private var loadedMonth: Date?
    /// Search, as on the web: events half a year back to seven months ahead.
    @State private var query = ""
    @State private var pool: [EventItem]?
    @State private var searching = false

    private var days: [(day: Date, events: [EventItem])] {
        let groups = Dictionary(grouping: events, by: \.day)
        return groups.keys.sorted().map { d in
            (d, groups[d]!.sorted { ($0.allDay ? 0 : 1, $0.start) < ($1.allDay ? 0 : 1, $1.start) })
        }
    }

    /// Where the calendar has gone: an event opened from the timeline.
    @State private var path = NavigationPath()

    var body: some View {
        NavigationStack(path: $path) {
            Group {
                if !query.trimmingCharacters(in: .whitespaces).isEmpty { found }
                else if mode == "day" { dayPage } else if mode == "week" { weekPage } else if monthView { month } else { agenda }
            }
            .searchable(text: $query, prompt: Text("Search Events"))
            .task(id: query.isEmpty) { if !query.isEmpty { await loadPool() } }
            .navigationTitle("Calendar")
            .navigationDestination(for: EventItem.self) { EventDetailView(event: $0) { Task { await reloadAll() } } }
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
                ToolbarItem(placement: .principal) {
                    Picker("View", selection: $mode) {
                        Text("List").tag("list")
                        Text("Day").tag("day")
                        Text(span == 7 ? "Week" : "3 Days").tag("week")
                        Text("Month").tag("month")
                    }
                    .pickerStyle(.segmented)
                    .fixedSize()
                }
                ToolbarItem(placement: .primaryAction) {
                    Button("New Event", systemImage: "plus") {
                        // On another day in the day view: that day, in the morning.
                        let cal = Calendar.current
                        let first = mode == "week" ? weekStart : day
                        let shown = mode == "week" ? (0..<span).contains { cal.isDateInToday(cal.date(byAdding: .day, value: $0, to: first) ?? first) } : cal.isDateInToday(day)
                        adding = NewEvent(at: (mode == "day" || mode == "week") && !shown ? cal.date(bySettingHour: 9, minute: 0, second: 0, of: first) : nil)
                    }
                }
            }
            .sheet(item: $adding, onDismiss: { Task { await reloadAll() } }) { EventFromMailView(at: $0.at) }
            .undoBar(model, inSheet: true)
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

    /// Search results: the events whose title, place, notes or people hold
    /// every word; of a series its next time (or its last, once over).
    private var results: [EventItem] {
        let words = query.lowercased().split(whereSeparator: \.isWhitespace).map(String.init)
        guard !words.isEmpty, let pool else { return [] }
        let now = Date.now
        var best: [String: EventItem] = [:]
        for e in pool {
            let text = ([e.title, e.location, e.description, e.organizer?.name, e.organizer?.email] + (e.attendees ?? []).flatMap { [$0.name, $0.email] })
                .compactMap { $0 }.joined(separator: " ").lowercased()
            guard words.allSatisfy({ text.contains($0) }) else { continue }
            let k = (e.calendar ?? "") + " " + e.id
            guard let had = best[k] else { best[k] = e; continue }
            let future = e.end >= now, hadFuture = had.end >= now
            if future && (!hadFuture || e.start < had.start) { best[k] = e }
            else if !future && !hadFuture && e.start > had.start { best[k] = e }
        }
        return best.values.sorted { $0.start < $1.start }
    }

    private var found: some View {
        List {
            if pool == nil || searching {
                HStack { Spacer(); ProgressView(); Spacer() }
            } else if results.isEmpty {
                ContentUnavailableView.search(text: query)
            }
            ForEach(results) { e in
                NavigationLink(value: e) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(Self.dayTitle(e.day) + (Calendar.current.isDate(e.day, equalTo: .now, toGranularity: .year) ? "" : " " + e.day.formatted(.dateTime.year())))
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(e.end < .now ? .tertiary : .secondary)
                        row(e)
                    }
                }
                .opacity(e.end < .now ? 0.6 : 1)
            }
        }
    }

    private func loadPool() async {
        guard pool == nil, !searching, let api = model.api else { return }
        searching = true
        defer { searching = false }
        let cal = Calendar.current, today = cal.startOfDay(for: .now)
        do {
            pool = try await api.events(from: cal.date(byAdding: .day, value: -180, to: today) ?? today, to: cal.date(byAdding: .day, value: 210, to: today) ?? today)
        } catch {
            self.error = error.localizedDescription
        }
    }

    /// One day by the hour, with its all-day events above.
    private var dayPage: some View {
        let cal = Calendar.current
        let allDay = monthEvents.filter { $0.allDay && MonthGrid.days(of: $0).contains(day) }
        return VStack(spacing: 0) {
            HStack(spacing: 14) {
                Button("Previous Day", systemImage: "chevron.left") { shiftDay(-1) }
                    .labelStyle(.iconOnly)
                Text(day.formatted(.dateTime.weekday(.wide).day().month(.wide)))
                    .font(.headline)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Button("Next Day", systemImage: "chevron.right") { shiftDay(1) }
                    .labelStyle(.iconOnly)
                Spacer()
                Button("Today") { day = cal.startOfDay(for: .now) }
                    .disabled(cal.isDateInToday(day))
            }
            .padding(.horizontal)
            .padding(.vertical, 10)
            if !allDay.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(allDay) { e in
                            NavigationLink(value: e) {
                                Text(e.title)
                                    .font(.caption.weight(.medium))
                                    .lineLimit(1)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 5)
                                    .background((e.color.map { Color(hex: $0) } ?? .accentColor).opacity(0.22), in: Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal)
                }
                .padding(.bottom, 8)
            }
            Divider()
            DayTimeline(day: day, events: monthEvents, zone2: model.zone2, add: { adding = NewEvent(at: $0) }, canMove: canMove, move: move, open: { path.append($0) })
                // A sideways swipe turns the day, as in Apple Calendar;
                // scrolling up and down stays the timeline's.
                .simultaneousGesture(
                    DragGesture(minimumDistance: 30)
                        .onEnded { g in
                            let dx = g.translation.width, dy = g.translation.height
                            guard abs(dx) > 60, abs(dx) > abs(dy) * 2 else { return }
                            withAnimation(.snappy) { shiftDay(dx < 0 ? 1 : -1) }
                        }
                )
        }
        .overlay {
            if loading && monthEvents.isEmpty { ProgressView() }
        }
        .task(id: cal.dateInterval(of: .month, for: day)?.start) { await loadMonth() }
    }

    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var sizeClass
    /// A week on wide screens; three days on a phone, as Apple Calendar.
    private var span: Int { sizeClass == .compact ? 3 : 7 }
    #else
    private var span: Int { 7 }
    #endif

    /// The first day the week view shows.
    private var weekStart: Date {
        let cal = Calendar.current
        return span == 7 ? (cal.dateInterval(of: .weekOfYear, for: day)?.start ?? day) : cal.startOfDay(for: day)
    }

    /// Several days by the hour side by side, as Outlook's and Apple
    /// Calendar's week; a day's name opens it alone.
    private var weekPage: some View {
        let cal = Calendar.current
        let start = weekStart
        let dates = (0..<span).compactMap { cal.date(byAdding: .day, value: $0, to: start) }
        let end = cal.date(byAdding: .day, value: span, to: start) ?? start
        return VStack(spacing: 0) {
            HStack(spacing: 14) {
                Button(span == 7 ? "Previous Week" : "Previous Days", systemImage: "chevron.left") { shiftDay(-span) }
                    .labelStyle(.iconOnly)
                Text((start..<end.addingTimeInterval(-1)).formatted(.interval.day().month(.abbreviated)))
                    .font(.headline)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Button(span == 7 ? "Next Week" : "Next Days", systemImage: "chevron.right") { shiftDay(span) }
                    .labelStyle(.iconOnly)
                Spacer()
                Button("Today") { day = cal.startOfDay(for: .now) }
                    .disabled(dates.contains { cal.isDateInToday($0) })
            }
            .padding(.horizontal)
            .padding(.vertical, 10)
            HStack(alignment: .top, spacing: 0) {
                Color.clear.frame(width: DayTimeline.gutter(zone2: model.zone2), height: 1)
                ForEach(dates, id: \.self) { d in
                    let allDay = monthEvents.filter { $0.allDay && MonthGrid.days(of: $0).contains(d) }
                    VStack(spacing: 3) {
                        Button {
                            day = d
                            mode = "day"
                        } label: {
                            VStack(spacing: 1) {
                                Text(d.formatted(.dateTime.weekday(.abbreviated)))
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                                Text(d.formatted(.dateTime.day()))
                                    .font(.subheadline.weight(cal.isDateInToday(d) ? .bold : .regular))
                                    .foregroundStyle(cal.isDateInToday(d) ? .white : .primary)
                                    .frame(width: 28, height: 28)
                                    .background(cal.isDateInToday(d) ? Color.red : .clear, in: Circle())
                            }
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(d.formatted(.dateTime.weekday(.wide).day().month(.wide)))
                        if let e = allDay.first {
                            NavigationLink(value: e) {
                                Text(allDay.count > 1 ? "\(e.title) +\(allDay.count - 1)" : e.title)
                                    .font(.caption2.weight(.medium))
                                    .lineLimit(1)
                                    .padding(.horizontal, 4)
                                    .padding(.vertical, 2)
                                    .frame(maxWidth: .infinity)
                                    .background((e.color.map { Color(hex: $0) } ?? .accentColor).opacity(0.22), in: RoundedRectangle(cornerRadius: 4))
                            }
                            .buttonStyle(.plain)
                            .padding(.horizontal, 2)
                        }
                    }
                    .frame(maxWidth: .infinity)
                }
                Color.clear.frame(width: 4, height: 1)
            }
            .padding(.bottom, 6)
            Divider()
            DayTimeline(day: start, events: monthEvents, zone2: model.zone2, days: span, add: { adding = NewEvent(at: $0) }, canMove: canMove, move: move, open: { path.append($0) })
                .simultaneousGesture(
                    DragGesture(minimumDistance: 30)
                        .onEnded { g in
                            let dx = g.translation.width, dy = g.translation.height
                            guard abs(dx) > 60, abs(dx) > abs(dy) * 2 else { return }
                            withAnimation(.snappy) { shiftDay(dx < 0 ? span : -span) }
                        }
                )
        }
        .overlay {
            if loading && monthEvents.isEmpty { ProgressView() }
        }
        .task(id: cal.dateInterval(of: .month, for: day)?.start) { await loadMonth() }
    }

    /// Only my own single, timed events move by dragging; a series or
    /// someone else's invitation opens in its editor instead, as on the web.
    private func canMove(_ e: EventItem) -> Bool {
        !e.allDay && (e.repeat ?? "").isEmpty && e.calendar != nil && (e.organizer.map { model.isMine($0.email) } ?? true)
    }

    /// Saves an event dragged to a new time; Undo puts it back.
    private func move(_ e: EventItem, _ s: Date, _ en: Date) {
        guard let api = model.api else { return }
        func at(_ s: Date, _ en: Date, id: String) -> EventItem {
            EventItem(id: id, account: e.account, title: e.title, start: s, end: en, allDay: false, location: e.location, description: e.description,
                      color: e.color, url: e.url, repeat: e.repeat, organizer: e.organizer, attendees: e.attendees, calendar: e.calendar, away: e.away, reminder: e.reminder)
        }
        func save(_ id: String, _ s: Date, _ en: Date) async throws -> String {
            let new = try await api.createEvent(id: id, calendar: e.calendar ?? "", title: e.title, start: s, end: en, allDay: false,
                                                location: e.location ?? "", description: e.description ?? "", url: e.url ?? "", away: e.away ?? false, reminder: e.reminder)
            return new.isEmpty ? id : new
        }
        // There at once; the calendar's answer follows.
        if let i = monthEvents.firstIndex(where: { $0.id == e.id && $0.start == e.start }) { monthEvents[i] = at(s, en, id: e.id) }
        Task {
            do {
                let id = try await save(e.id, s, en)
                model.undo = MailModel.Undo(text: String(localized: "Event moved")) {
                    _ = try? await save(id, e.start, e.end)
                    await loadMonth(force: true)
                }
                if let r = model.api { Task { await EventReminders.refresh(r) } }
            } catch {
                model.error = error.localizedDescription
            }
            await loadMonth(force: true)
        }
    }

    private func shiftDay(_ n: Int) {
        if let d = Calendar.current.date(byAdding: .day, value: n, to: day) { day = d }
    }

    /// The month, then the picked day's events.
    private var month: some View {
        let cal = Calendar.current
        let dayEnd = cal.date(byAdding: .day, value: 1, to: day) ?? day
        let todays = monthEvents.filter { $0.allDay ? MonthGrid.days(of: $0).contains(day) : ($0.start < dayEnd && $0.end > day) }
            .sorted { ($0.allDay ? 0 : 1, $0.start) < ($1.allDay ? 0 : 1, $1.start) }
        return List {
            Section {
                MonthGrid(day: $day, events: monthEvents)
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
            let cal = Calendar.current
            monthEvents = try await api.events(from: cal.date(byAdding: .day, value: -7, to: m.start) ?? m.start,
                                               to: cal.date(byAdding: .day, value: 7, to: m.end) ?? m.end)
            loadedMonth = m.start
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func reloadAll() async {
        pool = nil
        if !query.isEmpty { await loadPool() }
        if mode != "list" { await loadMonth(force: true) } else { await load() }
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
    @State private var copying = false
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
                    Label(Self.repeatText(r), systemImage: "repeat")
                }
                if let m = event.reminder {
                    Label(EventFromMailView.reminderText(m), systemImage: "bell")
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
            ToolbarItem(placement: .secondaryAction) { Button("Duplicate", systemImage: "plus.square.on.square") { copying = true } }
        }
        .sheet(isPresented: $editing, onDismiss: reload) { EventFromMailView(editing: event) }
        .sheet(isPresented: $copying) { EventFromMailView(copying: event) }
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

/// A month of days to pick from, with a dot under each day that has events,
/// as Apple Calendar shows it.
extension EventDetailView {
    /// How an event repeats, in words.
    static func repeatText(_ r: String) -> String {
        switch r {
        case "daily": String(localized: "Every Day")
        case "weekly": String(localized: "Every Week")
        case "monthly": String(localized: "Every Month")
        case "yearly": String(localized: "Every Year")
        default: String(localized: "Repeats")
        }
    }
}

struct MonthGrid: View {
    @Binding var day: Date
    let events: [EventItem]
    private let cal = Calendar.current

    private var monthStart: Date { cal.dateInterval(of: .month, for: day)?.start ?? day }

    /// The days on the grid: blanks before the 1st so it starts on the locale's first weekday.
    private var cells: [Date?] {
        guard let range = cal.range(of: .day, in: .month, for: monthStart) else { return [] }
        let lead = (cal.component(.weekday, from: monthStart) - cal.firstWeekday + 7) % 7
        return Array(repeating: nil, count: lead) + range.compactMap { cal.date(byAdding: .day, value: $0 - 1, to: monthStart) }
    }

    /// Start of each day that has something on it.
    private var busy: Set<Date> {
        events.reduce(into: Set<Date>()) { $0.formUnion(Self.days(of: $1)) }
    }

    /// The local days an event is on. All-day events are dates, sent as UTC
    /// midnights with the end the day after: read them as dates, not times,
    /// or they spill into a day either side away from UTC.
    static func days(of e: EventItem) -> [Date] {
        let cal = Calendar.current
        var first: Date, last: Date
        if e.allDay {
            var utc = Calendar(identifier: .gregorian)
            utc.timeZone = TimeZone(identifier: "UTC")!
            let local = { (d: Date) in cal.date(from: utc.dateComponents([.year, .month, .day], from: d)) ?? d }
            first = local(e.start)
            last = max(first, local(e.end.addingTimeInterval(-86400)))
        } else {
            first = cal.startOfDay(for: e.start)
            // Ending at midnight doesn't put it on the next day.
            last = cal.startOfDay(for: e.end > e.start ? e.end.addingTimeInterval(-1) : e.start)
        }
        var out: [Date] = []
        var d = first
        while d <= last && out.count < 62 {
            out.append(d)
            guard let n = cal.date(byAdding: .day, value: 1, to: d) else { break }
            d = n
        }
        return out
    }

    private func move(_ months: Int) {
        if let d = cal.date(byAdding: .month, value: months, to: monthStart) { day = d }
    }

    var body: some View {
        let busy = busy
        let symbols = cal.veryShortStandaloneWeekdaySymbols
        let weekdays = (0..<7).map { symbols[(($0 + cal.firstWeekday - 1) % 7)] }
        VStack(spacing: 8) {
            HStack {
                Text(monthStart.formatted(.dateTime.month(.wide).year()))
                    .font(.headline)
                Spacer()
                Button("Today") { day = cal.startOfDay(for: .now) }
                    .disabled(cal.isDate(day, inSameDayAs: .now))
                Button("Previous Month", systemImage: "chevron.left") { move(-1) }
                    .labelStyle(.iconOnly)
                Button("Next Month", systemImage: "chevron.right") { move(1) }
                    .labelStyle(.iconOnly)
            }
            .buttonStyle(.borderless)
            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 0), count: 7), spacing: 4) {
                ForEach(Array(weekdays.enumerated()), id: \.offset) { _, w in
                    Text(w).font(.caption2.weight(.semibold)).foregroundStyle(.secondary)
                }
                ForEach(Array(cells.enumerated()), id: \.offset) { _, d in
                    if let d { cell(d, busy: busy.contains(d)) } else { Color.clear.frame(height: 44) }
                }
            }
        }
        .padding(.vertical, 4)
        .gesture(DragGesture(minimumDistance: 30).onEnded { v in
            if abs(v.translation.width) > abs(v.translation.height) { move(v.translation.width < 0 ? 1 : -1) }
        })
    }

    private func cell(_ d: Date, busy: Bool) -> some View {
        let picked = cal.isDate(d, inSameDayAs: day)
        let today = cal.isDateInToday(d)
        return Button { day = d } label: {
            VStack(spacing: 3) {
                Text(d.formatted(.dateTime.day()))
                    .font(.body.weight(today || picked ? .semibold : .regular))
                    .foregroundStyle(picked ? Color.white : today ? Color.accentColor : Color.primary)
                    .frame(width: 32, height: 32)
                    .background(picked ? (today ? Color.accentColor : Color.primary) : Color.clear, in: .circle)
                Circle()
                    .fill(busy ? Color.secondary : Color.clear)
                    .frame(width: 5, height: 5)
            }
            .frame(maxWidth: .infinity, minHeight: 44)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(d.formatted(.dateTime.weekday(.wide).day().month(.wide))))
        .accessibilityValue(busy ? Text("Has events") : Text(""))
        .accessibilityAddTraits(picked ? .isSelected : [])
    }
}

/// A day by the hour: timed events where they fall, side by side when they
/// overlap, a line at the time now, and a second time zone beside the
/// hours if the user picked one, as the web's day view.
struct DayTimeline: View {
    /// The first day shown.
    let day: Date
    let events: [EventItem]
    var zone2 = ""
    /// How many days side by side (a week view shows several).
    var days = 1
    /// A free slot tapped: a new event there, on the half hour.
    var add: (Date) -> Void = { _ in }
    /// Which events a long press may drag, and where one was dropped (its
    /// new start and end), as in Apple Calendar.
    var canMove: (EventItem) -> Bool = { _ in false }
    var move: (EventItem, Date, Date) -> Void = { _, _, _ in }
    /// An event tapped: open it.
    var open: (EventItem) -> Void = { _ in }
    private let hour: CGFloat = 52
    private let cal = Calendar.current
    @State private var width: CGFloat = 0
    /// The event being dragged: how far, in quarter hours and days.
    @State private var dragging: (id: String, quarters: Int, days: Int)?

    private var dates: [Date] {
        let start = cal.startOfDay(for: day)
        return (0..<max(1, days)).compactMap { cal.date(byAdding: .day, value: $0, to: start) }
    }

    private struct Placed: Identifiable {
        let e: EventItem
        let col: Int
        var cols = 1
        let top: CGFloat
        let height: CGFloat
        var id: String { e.id + "@\(e.start.timeIntervalSince1970)" }
    }

    private var other: TimeZone? { zone2.isEmpty ? nil : TimeZone(identifier: zone2) }
    private var gutter: CGFloat { Self.gutter(zone2: zone2) }
    /// The hours' column: wider with a second time zone.
    static func gutter(zone2: String) -> CGFloat { zone2.isEmpty || TimeZone(identifier: zone2) == nil ? 46 : 96 }

    /// Timed events on a day, in columns: each takes the first column
    /// free at its start; events that overlap share the width.
    private func placed(on date: Date) -> [Placed] {
        let start = cal.startOfDay(for: date)
        guard let end = cal.date(byAdding: .day, value: 1, to: start) else { return [] }
        let timed = events.filter { !$0.allDay && $0.start < end && $0.end > start }
            .sorted { $0.start != $1.start ? $0.start < $1.start : $0.end > $1.end }
        var out: [Placed] = [], group: [Int] = [], colEnds: [Date] = []
        var groupEnd = Date.distantPast
        func close() {
            for i in group { out[i].cols = colEnds.count }
            group = []
            colEnds = []
        }
        for e in timed {
            let s = max(e.start, start)
            let en = min(max(e.end, s.addingTimeInterval(20 * 60)), end)
            if s >= groupEnd {
                close()
                groupEnd = en
            } else {
                groupEnd = max(groupEnd, en)
            }
            let col = colEnds.firstIndex { $0 <= s } ?? colEnds.count
            if col == colEnds.count { colEnds.append(en) } else { colEnds[col] = en }
            group.append(out.count)
            out.append(Placed(e: e, col: col, top: CGFloat(s.timeIntervalSince(start) / 3600) * hour,
                              height: max(22, CGFloat(en.timeIntervalSince(s) / 3600) * hour - 2)))
        }
        close()
        return out
    }

    private func label(_ h: Int, in zone: TimeZone? = nil) -> String {
        guard let at = cal.date(byAdding: .hour, value: h, to: cal.startOfDay(for: day)) else { return "" }
        var f = Date.FormatStyle.dateTime.hour()
        if let zone {
            f.timeZone = zone
            if zone.secondsFromGMT(for: at) % 3600 != 0 { f = f.minute() }
        }
        return at.formatted(f)
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                ZStack(alignment: .topLeading) {
                    VStack(spacing: 0) {
                        ForEach(0..<24, id: \.self) { h in
                            HStack(alignment: .top, spacing: 0) {
                                HStack(spacing: 4) {
                                    if let other {
                                        Text(h == 0 ? "" : label(h, in: other))
                                            .foregroundStyle(.tertiary)
                                            .frame(maxWidth: .infinity, alignment: .trailing)
                                    }
                                    Text(h == 0 ? "" : label(h))
                                        .foregroundStyle(.secondary)
                                        .frame(maxWidth: .infinity, alignment: .trailing)
                                }
                                .font(.caption2.monospacedDigit())
                                .lineLimit(1)
                                .minimumScaleFactor(0.7)
                                .frame(width: gutter - 8)
                                .offset(y: -7)
                                .padding(.trailing, 8)
                                VStack(spacing: 0) {
                                    Divider()
                                    Spacer(minLength: 0)
                                }
                            }
                            .frame(height: hour)
                            .id(h)
                        }
                    }
                    .contentShape(Rectangle())
                    .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
                    .onTapGesture { p in
                        guard p.x > gutter else { return }
                        let colWidth = max(1, (width - gutter - 4) / CGFloat(dates.count))
                        let i = min(dates.count - 1, Int((p.x - gutter) / colWidth))
                        let halves = Int(max(0, p.y) / (hour / 2))
                        if let at = cal.date(byAdding: .minute, value: min(halves, 47) * 30, to: dates[i]) { add(at) }
                    }
                    GeometryReader { g in
                        let colWidth = (g.size.width - gutter - 4) / CGFloat(dates.count)
                        ForEach(Array(dates.enumerated()), id: \.offset) { i, date in
                            let x0 = gutter + CGFloat(i) * colWidth
                            if dates.count > 1 && i > 0 {
                                Rectangle().fill(.separator).frame(width: 0.5, height: hour * 24)
                                    .offset(x: x0 - 1)
                                    .allowsHitTesting(false)
                            }
                            ForEach(placed(on: date)) { p in
                                let w = colWidth / CGFloat(p.cols)
                                let d = dragging?.id == p.id ? dragging : nil
                                // A tap, not a button: releasing a dragged event mustn't open it.
                                block(p, moving: d.map { ($0.quarters, $0.days) })
                                    .onTapGesture { open(p.e) }
                                    .accessibilityAddTraits(.isButton)
                                    .accessibilityAction { open(p.e) }
                                    .frame(width: max(w - 2, 10), height: p.height)
                                    .offset(x: x0 + CGFloat(p.col) * w + CGFloat(d?.days ?? 0) * colWidth,
                                            y: p.top + 1 + CGFloat(d?.quarters ?? 0) * hour / 4)
                                    .zIndex(d == nil ? 0 : 1)
                                    .simultaneousGesture(canMove(p.e) ? drag(p, day: i, colWidth: colWidth) : nil)
                            }
                            if cal.isDateInToday(date) {
                                let y = CGFloat(Date.now.timeIntervalSince(date) / 3600) * hour
                                HStack(spacing: 0) {
                                    Circle().fill(.red).frame(width: 8, height: 8)
                                    Rectangle().fill(.red).frame(width: colWidth - 4, height: 1.5)
                                }
                                .offset(x: x0 - 4, y: y - 4)
                                .allowsHitTesting(false)
                            }
                        }
                    }
                }
                .frame(height: hour * 24)
                .padding(.top, 10)
                .padding(.bottom, 20)
            }
            .scrollDisabled(dragging != nil)
            .onAppear { scroll(proxy) }
            .onChange(of: day) { scroll(proxy) }
            .onChange(of: events) { scroll(proxy) }
        }
        .accessibilityElement(children: .contain)
    }

    /// To the first event, or the time now today, or the morning.
    private func scroll(_ proxy: ScrollViewProxy) {
        let first = dates.flatMap { placed(on: $0) }.map(\.top).min().map { Int($0 / hour) }
        let now = dates.contains { cal.isDateInToday($0) } ? cal.component(.hour, from: .now) : nil
        proxy.scrollTo(max(0, min(first ?? 8, now ?? 8) - 1), anchor: .top)
    }

    /// Long press, then drag: moves the event in quarter hours, and to
    /// another day shown beside it.
    private func drag(_ p: Placed, day i: Int, colWidth: CGFloat) -> some Gesture {
        LongPressGesture(minimumDuration: 0.35)
            .sequenced(before: DragGesture(minimumDistance: 0))
            .onChanged { v in
                guard case .second(true, let g) = v else { return }
                let q = Int(((g?.translation.height ?? 0) / (hour / 4)).rounded()).clamped(-96, 96)
                let dd = colWidth > 0 ? Int(((g?.translation.width ?? 0) / colWidth).rounded()).clamped(-i, dates.count - 1 - i) : 0
                if dragging?.id != p.id || dragging?.quarters != q || dragging?.days != dd { dragging = (p.id, q, dd) }
            }
            .onEnded { _ in
                guard let d = dragging, d.id == p.id else { return }
                dragging = nil
                guard d.quarters != 0 || d.days != 0 else { return }
                let shift = TimeInterval(d.quarters * 15 * 60)
                guard let s = cal.date(byAdding: .day, value: d.days, to: p.e.start.addingTimeInterval(shift)),
                      let e = cal.date(byAdding: .day, value: d.days, to: p.e.end.addingTimeInterval(shift)) else { return }
                move(p.e, s, e)
            }
    }

    private func block(_ p: Placed, moving: (quarters: Int, days: Int)? = nil) -> some View {
        let color = p.e.color.map { Color(hex: $0) } ?? .accentColor
        return HStack(spacing: 0) {
            Rectangle().fill(color).frame(width: 3)
            VStack(alignment: .leading, spacing: 1) {
                Text(p.e.title)
                    .font(.caption.weight(.semibold))
                    .lineLimit(p.height > 40 ? 2 : 1)
                if let m = moving {
                    // Where it lands, while dragged.
                    let shift = TimeInterval(m.quarters * 15 * 60)
                    let s = cal.date(byAdding: .day, value: m.days, to: p.e.start.addingTimeInterval(shift)) ?? p.e.start
                    let e = cal.date(byAdding: .day, value: m.days, to: p.e.end.addingTimeInterval(shift)) ?? p.e.end
                    Text(s.formatted(date: .omitted, time: .shortened) + " – " + e.formatted(date: .omitted, time: .shortened))
                        .font(.caption2.weight(.semibold).monospacedDigit())
                        .lineLimit(1)
                } else if p.height > 34 {
                    Text(AgendaView.time(p.e) + (p.e.location.map { $0.isEmpty ? "" : " · " + $0 } ?? ""))
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            .padding(.horizontal, 5)
            .padding(.vertical, 3)
            Spacer(minLength: 0)
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .background(color.opacity(moving == nil ? 0.18 : 0.4))
        .background(moving == nil ? AnyShapeStyle(Color.clear) : AnyShapeStyle(.background))
        .clipShape(RoundedRectangle(cornerRadius: 5))
        .shadow(color: .black.opacity(moving == nil ? 0 : 0.25), radius: 6, y: 3)
        .sensoryFeedback(.selection, trigger: moving == nil)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}

private extension Int {
    func clamped(_ lo: Int, _ hi: Int) -> Int { Swift.min(Swift.max(self, lo), hi) }
}
