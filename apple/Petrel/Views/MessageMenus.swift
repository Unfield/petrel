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
        if model.isMuted(summary) {
            Button("Unmute", systemImage: "bell") { model.unmute(summary) }
        } else {
            Button("Mute", systemImage: "bell.slash") { model.mute(summary) }
        }
        let folders = model.folders(for: summary)
        if !folders.isEmpty {
            Menu("Move to", systemImage: "folder") {
                ForEach(folders) { f in
                    Button(f.name, systemImage: Self.icon(f.role)) { model.move(summary.id, to: f) }
                }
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
