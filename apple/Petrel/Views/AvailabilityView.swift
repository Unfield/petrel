import SwiftUI

/// Share availability, as Outlook: free times in working hours on the next
/// workdays, picked and put into the message.
struct AvailabilityView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    var insert: (String) -> Void

    @State private var events: [EventItem]?
    @State private var failed = false
    @State private var minutes = 30
    @State private var picked: Set<Date> = []
    /// When the sheet opened: the times stay put while picking.
    @State private var opened = Date.now

    private var hours: (Int, Int) { (model.shared.workStart, max(model.shared.workEnd, model.shared.workStart + 1)) }

    struct Free: Hashable { let start: Date; let end: Date }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Picker("Length", selection: $minutes) {
                        Text("30 min").tag(30)
                        Text("60 min").tag(60)
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: minutes) { picked = [] }
                } footer: {
                    Text("Your free times between \(model.shared.workStart):00 and \(model.shared.workEnd):00 on the next five workdays.")
                }
                if failed {
                    Text("Couldn’t load your calendar.").foregroundStyle(.secondary)
                } else if let events {
                    let days = Self.freeTimes(events, now: opened, minutes: minutes, hours: hours)
                    if days.isEmpty {
                        Text("No free time in your working hours on the next five workdays.").foregroundStyle(.secondary)
                    }
                    ForEach(days, id: \.first!.start) { day in
                        Section(day[0].start.formatted(.dateTime.weekday(.wide).day().month(.wide))) {
                            ForEach(day, id: \.self) { f in
                                Button {
                                    if picked.contains(f.start) { picked.remove(f.start) } else { picked.insert(f.start) }
                                } label: {
                                    HStack {
                                        Text(Self.range(f)).monospacedDigit().foregroundStyle(.primary)
                                        Spacer()
                                        if picked.contains(f.start) { Image(systemName: "checkmark").foregroundStyle(.tint) }
                                    }
                                }
                                .foregroundStyle(.primary)
                            }
                        }
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
            .navigationTitle("Share Availability")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Insert") { done() }.disabled(picked.isEmpty)
                }
            }
            .task {
                do { events = try await model.api?.events(from: .now, to: .now.addingTimeInterval(14 * 86400)) ?? [] } catch { failed = true }
            }
        }
    }

    private func done() {
        let days = Self.freeTimes(events ?? [], now: opened, minutes: minutes, hours: hours)
        let lines = days.compactMap { day -> String? in
            let times = day.filter { picked.contains($0.start) }
            guard !times.isEmpty else { return nil }
            return "• " + day[0].start.formatted(.dateTime.weekday(.abbreviated).day().month(.abbreviated)) + ": " + times.map(Self.range).joined(separator: ", ")
        }
        let head = String(localized: "I’m free at these times (\(TimeZone.current.identifier)):")
        insert(([head] + lines).joined(separator: "\n"))
        dismiss()
    }

    static func range(_ f: Free) -> String {
        f.start.formatted(date: .omitted, time: .shortened) + "–" + f.end.formatted(date: .omitted, time: .shortened)
    }

    /// Free stretches of at least the given minutes in working hours on
    /// the next five workdays, from now on, on quarter hours.
    static func freeTimes(_ events: [EventItem], now: Date, minutes: Int, hours: (Int, Int) = (9, 17), days: Int = 5) -> [[Free]] {
        let cal = Calendar.current
        let q: TimeInterval = 15 * 60
        let need = TimeInterval(minutes * 60)
        var out: [[Free]] = []
        var day = cal.startOfDay(for: now)
        var tries = 0
        while out.count < days && tries < days * 3 {
            tries += 1
            defer { day = cal.date(byAdding: .day, value: 1, to: day)! }
            if cal.isDateInWeekend(day) { continue }
            let open = cal.date(bySettingHour: hours.0, minute: 0, second: 0, of: day)!
            let close = cal.date(bySettingHour: hours.1, minute: 0, second: 0, of: day)!
            var at = max(open.timeIntervalSince1970, (now.timeIntervalSince1970 / q).rounded(.up) * q)
            let end = close.timeIntervalSince1970
            let busy = events
                .filter { !$0.allDay || $0.away == true }
                .map { ($0.start.timeIntervalSince1970, $0.end.timeIntervalSince1970) }
                .filter { $0.1 > at && $0.0 < end }
                .sorted { $0.0 < $1.0 }
            var free: [Free] = []
            for (s, e) in busy {
                let stop = (s / q).rounded(.down) * q
                if stop - at >= need { free.append(Free(start: Date(timeIntervalSince1970: at), end: Date(timeIntervalSince1970: stop))) }
                at = max(at, (e / q).rounded(.up) * q)
            }
            if end - at >= need { free.append(Free(start: Date(timeIntervalSince1970: at), end: Date(timeIntervalSince1970: end))) }
            if !free.isEmpty { out.append(free) }
        }
        return out
    }
}
