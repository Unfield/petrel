import SwiftUI

/// A new event from a message, as the web's "Create event" makes it: the
/// subject as its title, the first date in the text as its time, and the
/// text below. It goes to one of the user's calendars on the server.
struct EventFromMailView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    /// The message it is made from; none for a new, blank event.
    var message: Message? = nil
    /// The event to change, instead of making a new one.
    var editing: EventItem? = nil
    /// An event to start a new one from, as Duplicate does: its time,
    /// details and (if it is mine) its guests.
    var copying: EventItem? = nil
    /// A new event's start, where it was asked for (a free slot in the day view).
    var at: Date? = nil

    @State private var calendars: [PetrelAPI.CalendarInfo] = []
    @State private var calendar = ""
    @State private var title = ""
    @State private var start = Date()
    @State private var end = Date()
    @State private var allDay = false
    @State private var location = ""
    @State private var notes = ""
    @State private var saving = false
    @State private var error: String?
    @State private var loaded = false
    /// The message's people, to invite (Outlook's "Reply with Meeting").
    @State private var people: [Address] = []
    @State private var invited = Set<String>()
    /// A keel Chat video call for the event, made when it's added.
    @State private var videoCall = false
    /// Answer mail automatically while it runs (keel).
    @State private var away = false
    /// How it repeats: "", daily, weekly, monthly, yearly, or custom (kept as it is).
    @State private var repeating = ""
    /// Minutes before the start; -1 for none.
    @State private var reminder = -1
    static let reminders = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080]
    /// A guest typed in, with suggestions from the address book.
    @State private var guest = ""
    /// Rooms the calendar's account can book, the one picked, and when
    /// guests and rooms are busy around the event.
    @State private var rooms: [PetrelAPI.Room] = []
    @State private var room = ""
    @State private var busy: [String: [PetrelAPI.Busy]] = [:]
    @State private var guestSuggestions: [PetrelAPI.Suggestion] = []
    /// How long the event runs, kept when the start moves.
    @State private var length: TimeInterval = 3600

    var body: some View {
        NavigationStack {
            ScrollViewReader { proxy in
            Form {
                Section {
                    TextField("Title", text: $title)
                    TextField("Location", text: $location)
                }
                Section {
                    Toggle("All Day", isOn: $allDay)
                    DatePicker("Starts", selection: $start, displayedComponents: allDay ? .date : [.date, .hourAndMinute])
                    DatePicker("Ends", selection: $end, in: start..., displayedComponents: allDay ? .date : [.date, .hourAndMinute])
                    Picker("Repeat", selection: $repeating) {
                        Text("Never").tag("")
                        Text("Every Day").tag("daily")
                        Text("Every Week").tag("weekly")
                        Text("Every Month").tag("monthly")
                        Text("Every Year").tag("yearly")
                        if repeating == "custom" { Text("Custom").tag("custom") }
                    }
                    Picker("Reminder", selection: $reminder) {
                        Text("None").tag(-1)
                        ForEach(Self.reminders + (Self.reminders.contains(reminder) || reminder < 0 ? [] : [reminder]), id: \.self) { m in
                            Text(Self.reminderText(m)).tag(m)
                        }
                    }
                }
                if calendars.count > 1 && editing == nil {
                    Picker("Calendar", selection: $calendar) {
                        ForEach(calendars) { c in
                            Label { Text(c.name) } icon: { Image.dot(c.color) }.tag(c.id)
                        }
                    }
                }
                if editing == nil || !people.isEmpty {
                    Section {
                        ForEach(people, id: \.email) { p in
                            Toggle(isOn: Binding(get: { invited.contains(p.email) }, set: { on in
                                if on { invited.insert(p.email) } else { invited.remove(p.email) }
                            })) {
                                VStack(alignment: .leading, spacing: 1) {
                                    Text(p.display)
                                    if p.display != p.email { Text(p.email).font(.caption).foregroundStyle(.secondary) }
                                    if invited.contains(p.email) { Availability(busy: busyNow(p.email)) }
                                }
                            }
                        }
                        if editing == nil {
                            // Above the field, so the keyboard doesn't cover them.
                            ForEach(guestSuggestions) { s in
                                Button {
                                    for a in s.members ?? [Address(name: s.name, email: s.email)] { addGuest(a) }
                                } label: {
                                    VStack(alignment: .leading, spacing: 1) {
                                        Text(s.name ?? s.email)
                                        Text(s.members.map { String(localized: "\($0.count) people") } ?? s.email).font(.caption).foregroundStyle(.secondary)
                                    }
                                }
                            }
                            TextField("Add Guest", text: $guest)
                                .textContentType(.emailAddress)
                                #if os(iOS)
                                .keyboardType(.emailAddress)
                                .textInputAutocapitalization(.never)
                                #endif
                                .autocorrectionDisabled()
                                .onSubmit { addGuest(Address(name: nil, email: guest)) }
                                .onChange(of: guest) { _, q in suggestGuests(q) }
                                .id("guest")
                        }
                    } header: {
                        Text("Invite")
                    } footer: {
                        if !invited.isEmpty { Text("Invitations go out by email when you add the event.") }
                    }
                }
                if editing == nil, !rooms.isEmpty {
                    Section {
                        Picker(selection: $room) {
                            Text("None").tag("")
                            ForEach(rooms) { r in
                                Text(busyNow(r.email) == true ? String(localized: "\(r.name) (busy)") : r.name).tag(r.email)
                            }
                        } label: {
                            Label("Room", systemImage: "door.left.hand.open")
                        }
                        if !room.isEmpty { Availability(busy: busyNow(room)) }
                    } footer: {
                        Text("The room is invited like a guest and books itself if it's free.")
                    }
                }
                Section {
                        if editing == nil, calendars.first(where: { $0.id == calendar })?.meetings == true {
                            Toggle(isOn: $videoCall) { Label("Video Call", systemImage: "video") }
                        }
                        Toggle(isOn: $away) { Label("Away", systemImage: "airplane") }
                    } footer: {
                        if videoCall { Text("The call gets a keel Chat room with the people invited; its link goes into the event.") }
                        else if away { Text("While the event runs, your mailbox answers mail automatically if the server supports it (keel). The reply is the notes, or else a short note with the day you are back.") }
                }
                Section("Notes") {
                    TextEditor(text: $notes).frame(minHeight: 120)
                }
                if let error {
                    Text(error).foregroundStyle(.red)
                }
            }
            // New suggestions push the field down: keep it above the keyboard.
            .onChange(of: guestSuggestions) { withAnimation { proxy.scrollTo("guest", anchor: .center) } }
            }
            .navigationTitle(editing == nil ? "New Event" : "Edit Event")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(editing == nil ? "Add" : "Save") { save() }
                        .disabled(saving || calendar.isEmpty || title.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
            .onChange(of: start) { _, new in end = new.addingTimeInterval(length) }
            .onChange(of: end) { _, new in length = max(0, new.timeIntervalSince(start)) }
            .task { await load() }
            .task(id: calendar) { await loadRooms() }
            .task(id: BusyKey(calendar: calendar, allDay: allDay, emails: invited.sorted() + rooms.map(\.email), start: start, end: end)) { await loadBusy() }
        }
    }

    private struct BusyKey: Hashable { let calendar: String; let allDay: Bool; let emails: [String]; let start, end: Date }

    /// Whether email is busy while the event runs; nil: unknown.
    private func busyNow(_ email: String) -> Bool? {
        guard let list = busy[email.lowercased()] else { return nil }
        let to = max(end, start.addingTimeInterval(60))
        return list.contains { $0.start < to && $0.end > start }
    }

    private func loadRooms() async {
        guard editing == nil, !calendar.isEmpty, let api = model.api else { return }
        rooms = (try? await api.rooms(calendar: calendar)) ?? []
        if !rooms.contains(where: { $0.email == room }) { room = "" }
    }

    private func loadBusy() async {
        let emails = invited.sorted() + (room.isEmpty ? [] : [room]) + rooms.map(\.email).filter { $0 != room }
        guard editing == nil, !allDay, !calendar.isEmpty, !emails.isEmpty, let api = model.api else { return }
        try? await Task.sleep(for: .milliseconds(300)) // typing a time: ask once it settles
        guard !Task.isCancelled else { return }
        if let b = try? await api.freeBusy(calendar: calendar, emails: Array(Set(emails)).prefix(50).map { $0 }, from: start.addingTimeInterval(-3600), to: max(end, start).addingTimeInterval(3600)) {
            busy = b
        }
    }

    private func load() async {
        guard !loaded else { return }
        loaded = true
        if let e = editing {
            title = e.title
            location = e.location ?? ""
            notes = e.description ?? ""
            allDay = e.allDay
            start = e.allDay ? e.day : e.start
            // An all-day event ends at midnight after its last day.
            let last = e.allDay ? Calendar.current.date(byAdding: .day, value: -1, to: e.day.addingTimeInterval(e.end.timeIntervalSince(e.start))) ?? start : e.end
            length = max(0, last.timeIntervalSince(start))
            end = last
            calendar = e.calendar ?? ""
            repeating = e.`repeat` ?? ""
            away = e.away ?? false
            reminder = e.reminder ?? -1
            return
        }
        if let e = copying {
            title = String(localized: "\(e.title) (copy)")
            location = e.location ?? ""
            notes = e.description ?? ""
            allDay = e.allDay
            start = e.allDay ? e.day : e.start
            let last = e.allDay ? Calendar.current.date(byAdding: .day, value: -1, to: e.day.addingTimeInterval(e.end.timeIntervalSince(e.start))) ?? start : e.end
            length = max(0, last.timeIntervalSince(start))
            end = last
            repeating = e.`repeat` ?? ""
            away = e.away ?? false
            reminder = e.reminder ?? -1
            if e.organizer.map({ model.isMine($0.email) }) ?? true {
                people = (e.attendees ?? []).filter { !model.isMine($0.email) }.map { Address(name: $0.name, email: $0.email) }
                invited = Set(people.map(\.email))
            }
            await loadCalendars(account: e.account)
            if let c = e.calendar, calendars.contains(where: { $0.id == c }) { calendar = c }
            return
        }
        guard let message else {
            let hour = Calendar.current.nextDate(after: .now, matching: DateComponents(minute: 0), matchingPolicy: .nextTime) ?? .now
            start = at ?? hour
            length = 3600
            reminder = 15
            end = start.addingTimeInterval(length)
            await loadCalendars(account: nil)
            return
        }
        title = message.subject.replacing(try! Regex("(?i)^((re|fwd?|aw|wg)\\s*:\\s*)+"), with: "")
        let text = Self.text(of: message)
        let when = Self.firstDate(in: message.subject + "\n" + text)
        let hour = Calendar.current.nextDate(after: .now, matching: DateComponents(minute: 0), matchingPolicy: .nextTime) ?? .now
        start = when?.date ?? hour
        allDay = when?.allDay ?? false
        reminder = allDay ? -1 : 15
        length = allDay ? 0 : 3600
        end = start.addingTimeInterval(length)
        var seen = Set<String>()
        people = ((message.from ?? []) + (message.to ?? []) + (message.cc ?? [])).filter { a in
            let e = a.email.lowercased()
            return !e.isEmpty && !model.isMine(e) && seen.insert(e).inserted
        }.prefix(100).map { $0 }
        invited = Set(people.map(\.email))
        let excerpt = text.count > 2000 ? String(text.prefix(2000)) + "…" : text
        notes = excerpt + "\n\n" + String(localized: "From the email") + ": " + (model.api?.server.appending(path: "mail").absoluteString ?? "") + "?open=" + (message.id.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? message.id)
        await loadCalendars(account: message.accountId)
    }

    private func loadCalendars(account: Int?) async {
        do {
            calendars = (try await model.api?.calendars() ?? []).filter { $0.shared != true }
            let mine = calendars.filter { $0.account == account }
            calendar = [model.shared.lastCalendar].compactMap { $0 }.first { id in calendars.contains { $0.id == id } } ?? mine.first?.id ?? calendars.first?.id ?? ""
            if calendars.isEmpty { error = String(localized: "None of your mailboxes has a calendar.") }
        } catch { self.error = error.localizedDescription }
    }

    private func save() {
        saving = true
        error = nil
        Task {
            do {
                if let e = editing {
                    _ = try await model.api?.createEvent(id: e.id, calendar: calendar, title: title.trimmingCharacters(in: .whitespaces), start: start, end: max(end, start), allDay: allDay, location: location, description: notes, repeating: repeating, url: e.url ?? "", away: away, reminder: reminder)
                    model.undo = MailModel.Undo(text: String(localized: "Event saved"), restore: nil)
                    if let api = model.api { Task { await EventReminders.refresh(api) } }
                    dismiss()
                    return
                }
                let guests = people.filter { invited.contains($0.email) }
                let booked = rooms.first { $0.email == room }
                if let booked, location.trimmingCharacters(in: .whitespaces).isEmpty { location = booked.name }
                let name = title.trimmingCharacters(in: .whitespaces)
                let uid = UUID().uuidString.lowercased()
                var url = "", text = notes
                if videoCall, let api = model.api {
                    // The call first, so the event carries its link.
                    let m = try await api.meeting(calendar: calendar, uid: uid, title: name, start: start, end: max(end, start), attendees: guests.map(\.email))
                    url = m.callUrl
                    let line = String(localized: "Video call") + ": " + m.callUrl
                    text = text.isEmpty ? line : text + "\n\n" + line
                }
                try await model.api?.createEvent(calendar: calendar, title: name, start: start, end: max(end, start), allDay: allDay, location: location, description: text, attendees: guests, room: booked, repeating: repeating, url: url, away: away, uid: uid, reminder: reminder)
                model.setShared("lastCalendar", calendar) { $0.lastCalendar = calendar }
                model.undo = MailModel.Undo(text: guests.isEmpty ? String(localized: "Event added") : String(localized: "Event added, \(guests.count) invited"), restore: nil)
                if let api = model.api { Task { await EventReminders.refresh(api) } }
                dismiss()
            } catch {
                self.error = error.localizedDescription
                saving = false
            }
        }
    }

    /// "15 minutes before", "1 day before", "At start".
    static func reminderText(_ m: Int) -> String {
        if m == 0 { return String(localized: "At Start") }
        if m % 1440 == 0 { return String(localized: "\(m / 1440) days before") }
        if m % 60 == 0 { return String(localized: "\(m / 60) hours before") }
        return String(localized: "\(m) minutes before")
    }

    private func addGuest(_ a: Address) {
        let e = a.email.trimmingCharacters(in: .whitespaces)
        guest = ""
        guestSuggestions = []
        guard e.contains("@"), !model.isMine(e) else { return }
        if !people.contains(where: { $0.email.lowercased() == e.lowercased() }) { people.append(Address(name: a.name, email: e)) }
        invited.insert(people.first { $0.email.lowercased() == e.lowercased() }?.email ?? e)
    }

    private func suggestGuests(_ q: String) {
        let q = q.trimmingCharacters(in: .whitespaces)
        guard q.count >= 2 else { guestSuggestions = []; return }
        Task {
            let found = (try? await model.api?.suggest(q)) ?? []
            if guest.trimmingCharacters(in: .whitespaces) == q {
                guestSuggestions = Array(found.filter { s in s.members != nil || !people.contains { $0.email.lowercased() == s.email.lowercased() } }.prefix(5))
            }
        }
    }

    /// The message's text, without quotes, styles or markup.
    static func text(of m: Message) -> String {
        var html = m.body.html
        for pattern in ["(?is)<(style|script|blockquote)[^>]*>.*?</\\1>", "(?i)<br\\s*/?>", "(?i)</(p|div|li|tr|h[1-6])>"] {
            html = html.replacing(try! Regex(pattern), with: pattern.contains("style") ? "" : "\n")
        }
        let plain = html.replacing(try! Regex("<[^>]+>"), with: "")
        return Self.decode(plain).replacing(try! Regex("[ \\t]+"), with: " ").replacing(try! Regex("\\n{3,}"), with: "\n\n").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func decode(_ s: String) -> String {
        s.replacingOccurrences(of: "&nbsp;", with: " ").replacingOccurrences(of: "&amp;", with: "&")
            .replacingOccurrences(of: "&lt;", with: "<").replacingOccurrences(of: "&gt;", with: ">")
            .replacingOccurrences(of: "&quot;", with: "\"").replacingOccurrences(of: "&#39;", with: "'")
    }

    /// The first date in the text from now on, and whether it has no time.
    static func firstDate(in text: String) -> (date: Date, allDay: Bool)? {
        guard let detector = try? NSDataDetector(types: NSTextCheckingResult.CheckingType.date.rawValue) else { return nil }
        let range = NSRange(text.startIndex..., in: text)
        let soon = Date.now.addingTimeInterval(-86400)
        for m in detector.matches(in: text, range: range) {
            guard let d = m.date, d > soon else { continue }
            let piece = (text as NSString).substring(with: m.range)
            let timed = piece.range(of: "\\d{1,2}[:.]\\d{2}|\\d\\s?(am|pm|uhr)", options: [.regularExpression, .caseInsensitive]) != nil
            return (d, !timed)
        }
        return nil
    }
}

/// Free or busy while the event runs, as the calendar server says.
private struct Availability: View {
    let busy: Bool?

    var body: some View {
        if let busy {
            HStack(spacing: 4) {
                Image(systemName: busy ? "xmark.circle.fill" : "checkmark.circle.fill")
                Text(busy ? "Busy" : "Free")
            }
            .font(.caption)
            .foregroundStyle(busy ? .red : .green)
        }
    }
}
