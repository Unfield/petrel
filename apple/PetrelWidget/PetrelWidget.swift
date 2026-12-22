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
        ComposeControl()
    }
}
