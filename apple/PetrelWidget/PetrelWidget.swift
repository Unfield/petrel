import AppIntents
import SwiftUI
import WidgetKit

struct InboxEntry: TimelineEntry {
    let date: Date
    let snapshot: InboxSnapshot?
}

struct InboxProvider: TimelineProvider {
    func placeholder(in context: Context) -> InboxEntry { InboxEntry(date: .now, snapshot: .placeholder) }
    func getSnapshot(in context: Context, completion: @escaping (InboxEntry) -> Void) {
        completion(InboxEntry(date: .now, snapshot: context.isPreview ? (InboxSnapshot.load() ?? .placeholder) : InboxSnapshot.load()))
    }
    func getTimeline(in context: Context, completion: @escaping (Timeline<InboxEntry>) -> Void) {
        // The app reloads it when the inbox changes.
        completion(Timeline(entries: [InboxEntry(date: .now, snapshot: InboxSnapshot.load())], policy: .never))
    }
}

struct InboxWidgetView: View {
    @Environment(\.widgetFamily) private var family
    let entry: InboxEntry

    private var rows: Int { family == .systemLarge ? 6 : family == .systemMedium ? 2 : 0 }

    var body: some View {
        switch family {
        case .accessoryCircular, .accessoryRectangular, .accessoryInline:
            lockScreen
        default:
            home
        }
    }

    /// On the Lock Screen: the unread count, and who wrote last.
    @ViewBuilder private var lockScreen: some View {
        let unread = entry.snapshot?.unread ?? 0
        switch family {
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                VStack(spacing: 0) {
                    Image(systemName: unread > 0 ? "envelope.badge" : "envelope").font(.caption)
                    Text(unread, format: .number).font(.headline).minimumScaleFactor(0.6)
                }
            }
            .widgetURL(entry.snapshot?.items.first.map { InboxSnapshot.link($0.id) })
            .containerBackground(.clear, for: .widget)
            .accessibilityLabel(Text("\(unread) unread"))
        case .accessoryInline:
            Label(unread > 0 ? String(localized: "\(unread) unread") : String(localized: "No unread mail"), systemImage: "envelope")
                .containerBackground(.clear, for: .widget)
        default:
            VStack(alignment: .leading, spacing: 1) {
                Label(unread > 0 ? String(localized: "\(unread) unread") : String(localized: "No unread mail"), systemImage: unread > 0 ? "envelope.badge" : "envelope")
                    .font(.headline).widgetAccentable()
                if let first = entry.snapshot?.items.first {
                    Text(first.sender).font(.caption.weight(.semibold)).lineLimit(1)
                    Text(first.subject).font(.caption).lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .widgetURL(entry.snapshot?.items.first.map { InboxSnapshot.link($0.id) })
            .containerBackground(.clear, for: .widget)
        }
    }

    private var home: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Image(systemName: "tray")
                    .foregroundStyle(.tint)
                Text("Inbox").font(.headline)
                Spacer()
                if let s = entry.snapshot, s.unread > 0 {
                    Text(s.unread, format: .number).font(.headline).foregroundStyle(.tint)
                }
            }
            if let s = entry.snapshot {
                if s.items.isEmpty {
                    Spacer()
                    Label("No unread mail", systemImage: "checkmark.circle")
                        .font(.subheadline).foregroundStyle(.secondary)
                    Spacer()
                } else if rows == 0 {
                    Spacer()
                    Text(s.unread, format: .number).font(.system(size: 44, weight: .semibold, design: .rounded))
                    Text("Unread").font(.subheadline).foregroundStyle(.secondary)
                    if let first = s.items.first {
                        Text(first.sender).font(.caption.weight(.semibold)).lineLimit(1)
                    }
                } else {
                    ForEach(s.items.prefix(rows)) { item in
                        Link(destination: InboxSnapshot.link(item.id)) {
                            VStack(alignment: .leading, spacing: 1) {
                                HStack {
                                    Text(item.sender).font(.subheadline.weight(.semibold)).lineLimit(1)
                                    Spacer()
                                    Text(item.date, format: Calendar.current.isDateInToday(item.date) ? .dateTime.hour().minute() : .dateTime.day().month()).font(.caption2).foregroundStyle(.secondary)
                                }
                                Text(item.subject).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                            }
                        }
                        Divider()
                    }
                    Spacer(minLength: 0)
                }
            } else {
                Spacer()
                Text("Open Petrel to show your inbox here.").font(.caption).foregroundStyle(.secondary)
                Spacer()
            }
        }
        .widgetURL(entry.snapshot?.items.first.map { rows == 0 ? InboxSnapshot.link($0.id) : nil } ?? nil)
        .containerBackground(.background, for: .widget)
    }
}

struct InboxWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "inbox", provider: InboxProvider()) { entry in
            InboxWidgetView(entry: entry)
        }
        .configurationDisplayName("Inbox")
        .description("Your unread mail.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

// MARK: Up Next

struct AgendaEntry: TimelineEntry {
    let date: Date
    let snapshot: AgendaSnapshot?
}

struct AgendaProvider: TimelineProvider {
    func placeholder(in context: Context) -> AgendaEntry { AgendaEntry(date: .now, snapshot: .placeholder) }
    func getSnapshot(in context: Context, completion: @escaping (AgendaEntry) -> Void) {
        completion(AgendaEntry(date: .now, snapshot: context.isPreview ? (AgendaSnapshot.load() ?? .placeholder) : AgendaSnapshot.load()))
    }
    /// A new entry whenever an event starts or ends and at midnight, so
    /// the widget moves on by itself; the app reloads it when events change.
    func getTimeline(in context: Context, completion: @escaping (Timeline<AgendaEntry>) -> Void) {
        let s = AgendaSnapshot.load()
        let now = Date.now
        var times = Set<Date>([now])
        for e in s?.items ?? [] {
            for t in [e.allDay ? e.day : e.start, e.over] where t > now { times.insert(t) }
        }
        if let midnight = Calendar.current.date(byAdding: .day, value: 1, to: Calendar.current.startOfDay(for: now)) { times.insert(midnight) }
        let entries = times.sorted().prefix(30).map { AgendaEntry(date: $0, snapshot: s) }
        completion(Timeline(entries: entries, policy: .atEnd))
    }
}

struct AgendaWidgetView: View {
    @Environment(\.widgetFamily) private var family
    let entry: AgendaEntry

    private var items: [AgendaSnapshot.Item] { entry.snapshot?.upcoming(at: entry.date) ?? [] }

    var body: some View {
        Group {
            switch family {
            case .accessoryInline:
                if let e = items.first {
                    Label("\(when(e, short: true)) \(title(e))", systemImage: "calendar")
                } else {
                    Label("No events", systemImage: "calendar")
                }
            case .accessoryRectangular:
                VStack(alignment: .leading, spacing: 1) {
                    if let e = items.first {
                        Text(title(e)).font(.headline).widgetAccentable().lineLimit(1)
                        Text(when(e, short: false)).font(.caption).lineLimit(1)
                        if let l = e.location, !l.isEmpty { Text(l).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
                    } else {
                        Label("No events", systemImage: "calendar").font(.headline)
                        Text("Nothing in the next week").font(.caption).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            default:
                home
            }
        }
        .widgetURL(AgendaSnapshot.calendarURL)
        .containerBackground(family.isAccessory ? AnyShapeStyle(.clear) : AnyShapeStyle(.background), for: .widget)
    }

    private var rows: Int { family == .systemLarge ? 6 : family == .systemMedium ? 3 : 2 }

    /// Small and large: the date on top. Medium: the date on the left and
    /// the events beside it, as the Calendar widget.
    @ViewBuilder private var home: some View {
        if family == .systemMedium {
            HStack(alignment: .top, spacing: 14) {
                dateBlock.frame(width: 64, alignment: .leading)
                list
            }
        } else {
            VStack(alignment: .leading, spacing: 6) {
                HStack(alignment: .firstTextBaseline) {
                    Text(entry.date, format: .dateTime.weekday(.wide)).font(.caption.weight(.semibold)).foregroundStyle(.tint).textCase(.uppercase)
                    Spacer()
                    Text(entry.date, format: .dateTime.day()).font(.title3.weight(.semibold))
                }
                list
            }
        }
    }

    private var dateBlock: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(entry.date, format: .dateTime.weekday(.abbreviated)).font(.caption.weight(.semibold)).foregroundStyle(.tint).textCase(.uppercase)
            Text(entry.date, format: .dateTime.day()).font(.system(size: 34, weight: .semibold, design: .rounded))
            Spacer(minLength: 0)
        }
    }

    /// Day headings only in the large size, where there's room; elsewhere
    /// the time says the day.
    private var headings: Bool { family == .systemLarge }

    @ViewBuilder private var list: some View {
        VStack(alignment: .leading, spacing: 5) {
            if entry.snapshot == nil {
                Spacer(minLength: 0)
                Text("Open Petrel to show your calendar here.").font(.caption).foregroundStyle(.secondary)
                Spacer(minLength: 0)
            } else if items.isEmpty {
                Spacer(minLength: 0)
                Label("No events in the next week", systemImage: "checkmark.circle").font(.subheadline).foregroundStyle(.secondary)
                Spacer(minLength: 0)
            } else {
                let shown = Array(items.prefix(rows))
                ForEach(Array(shown.enumerated()), id: \.element.id) { i, e in
                    if headings, i == 0 || shown[i - 1].day != e.day, !Calendar.current.isDate(e.day, inSameDayAs: entry.date) {
                        Text(dayName(e.day)).font(.caption2.weight(.semibold)).foregroundStyle(.secondary).textCase(.uppercase)
                    }
                    HStack(alignment: .top, spacing: 6) {
                        RoundedRectangle(cornerRadius: 2).fill(color(e.color)).frame(width: 4)
                        VStack(alignment: .leading, spacing: 0) {
                            Text(title(e)).font(.subheadline.weight(.semibold)).lineLimit(1)
                            Text(family == .systemSmall ? when(e, short: false) : [when(e, short: false), e.location ?? ""].filter { !$0.isEmpty }.joined(separator: " · "))
                                .font(.caption).foregroundStyle(.secondary).lineLimit(1)
                        }
                    }
                    .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 0)
                if family == .systemLarge, items.count > rows {
                    Text("\(items.count - rows) more").font(.caption2).foregroundStyle(.secondary)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func title(_ e: AgendaSnapshot.Item) -> String { e.title.isEmpty ? String(localized: "Event") : e.title }

    /// "Now", "14:30", "Tomorrow 9:00" or "All day".
    private func when(_ e: AgendaSnapshot.Item, short: Bool) -> String {
        let cal = Calendar.current
        let today = cal.isDate(e.day, inSameDayAs: entry.date)
        if e.allDay { return today || headings ? String(localized: "All day") : dayName(e.day) }
        if e.start <= entry.date { return String(localized: "Now, until \(e.end.formatted(date: .omitted, time: .shortened))") }
        let time = e.start.formatted(date: .omitted, time: .shortened)
        if today || headings { return short ? time : "\(time) – \(e.end.formatted(date: .omitted, time: .shortened))" }
        return "\(dayName(e.day)) \(time)"
    }

    private func dayName(_ day: Date) -> String {
        let cal = Calendar.current
        if cal.isDate(day, inSameDayAs: entry.date) { return String(localized: "Today") }
        if let t = cal.date(byAdding: .day, value: 1, to: entry.date), cal.isDate(day, inSameDayAs: t) { return String(localized: "Tomorrow") }
        return day.formatted(.dateTime.weekday(.abbreviated).day().month(.abbreviated))
    }

    private func color(_ hex: String?) -> Color {
        guard let hex, hex.hasPrefix("#"), hex.count == 7, let v = Int(hex.dropFirst(), radix: 16) else { return .accentColor }
        return Color(red: Double((v >> 16) & 0xff) / 255, green: Double((v >> 8) & 0xff) / 255, blue: Double(v & 0xff) / 255)
    }
}

private extension WidgetFamily {
    var isAccessory: Bool { self == .accessoryInline || self == .accessoryRectangular || self == .accessoryCircular }
}

struct AgendaWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "agenda", provider: AgendaProvider()) { entry in
            AgendaWidgetView(entry: entry)
        }
        .configurationDisplayName("Up Next")
        .description("Your next events from your keel calendars.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge, .accessoryRectangular, .accessoryInline])
    }
}

/// A button for Control Center, the Lock Screen and the Action button
/// that starts a new email, as Mail's.
struct ComposeControl: ControlWidget {
    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: "dev.unfield.petrel.compose") {
            ControlWidgetButton(action: OpenURLIntent(InboxSnapshot.composeURL)) {
                Label("New Email", systemImage: "square.and.pencil")
            }
        }
        .displayName("New Email")
        .description("Starts a new email in Petrel.")
    }
}

@main
struct PetrelWidgets: WidgetBundle {
    var body: some Widget {
        InboxWidget()
        AgendaWidget()
        ComposeControl()
    }
}
