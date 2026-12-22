import Foundation
import UserNotifications
#if os(iOS)
import BackgroundTasks
#endif

/// New mail while the app is in the background: iOS wakes it now and then
/// (background app refresh), and it tells of each new unread message in
/// the inboxes with a notification, as Mail does, and sets the badge.
enum NewMail {
    static let task = "dev.unfield.petrel.refresh"
    static let category = "message"

    /// Reply, Archive and Mark as Read under a message's notification.
    static func registerActions() {
        let reply = UNTextInputNotificationAction(identifier: "reply", title: String(localized: "Reply"), options: [], icon: UNNotificationActionIcon(systemImageName: "arrowshape.turn.up.left"), textInputButtonTitle: String(localized: "Send"), textInputPlaceholder: String(localized: "Your reply"))
        let archive = UNNotificationAction(identifier: "archive", title: String(localized: "Archive"), options: [], icon: UNNotificationActionIcon(systemImageName: "archivebox"))
        let read = UNNotificationAction(identifier: "read", title: String(localized: "Mark as Read"), options: [], icon: UNNotificationActionIcon(systemImageName: "envelope.open"))
        UNUserNotificationCenter.current().setNotificationCategories([
            UNNotificationCategory(identifier: category, actions: [reply, archive, read], intentIdentifiers: []),
        ])
    }

    /// A short reply typed under a notification, sent from the mailbox the
    /// message came to, quoting it as the app does; the message is then read.
    static func reply(_ text: String, to id: String, account: Int, from: String, subject: String) async {
        guard let server = UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:)),
              !from.isEmpty, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        let subject = subject.replacing(try! Regex("(?i)^((re|aw)\\s*:\\s*)+"), with: "")
        let escaped = text.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;").replacingOccurrences(of: ">", with: "&gt;").replacingOccurrences(of: "\n", with: "<br>")
        var out = PetrelAPI.Outgoing(accountId: account, to: from, subject: "Re: " + subject, html: "<div>\(escaped)</div>", text: text)
        out.replyTo = id
        let api = PetrelAPI(server: server)
        do {
            try await api.send(out)
            _ = try? await api.act([id], "read")
        } catch {
            // Not sent: say so, so it isn't lost silently.
            let c = UNMutableNotificationContent()
            c.title = String(localized: "Reply not sent")
            c.body = text
            try? await UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: "reply-failed-\(id)", content: c, trigger: nil))
        }
    }

    /// An action from a notification, run without opening the app.
    static func act(_ action: String, on id: String) async {
        guard let server = UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:)) else { return }
        _ = try? await PetrelAPI(server: server).act([id], action)
        let center = UNUserNotificationCenter.current()
        let n = (try? await PetrelAPI(server: server).messages(in: .role("inbox"), filter: .unread).total) ?? 0
        try? await center.setBadgeCount(n)
    }
    private static let seenKey = "newMailSeen"

    /// Asks iOS to wake the app again in a while.
    static func schedule() {
        #if os(iOS)
        let req = BGAppRefreshTaskRequest(identifier: task)
        req.earliestBeginDate = Date(timeIntervalSinceNow: 15 * 60)
        try? BGTaskScheduler.shared.submit(req)
        #endif
    }

    /// The newest message the user has had in front of them: nothing older
    /// is news. Set while the app is open, so opening it clears the news.
    static func markSeen(_ newest: Date?) {
        guard let newest else { return }
        let d = UserDefaults.standard
        if newest.timeIntervalSince1970 > d.double(forKey: seenKey) {
            d.set(newest.timeIntervalSince1970, forKey: seenKey)
        }
    }

    /// Looks for unread inbox mail newer than what was seen, and tells.
    static func check() async {
        guard let server = UserDefaults.standard.string(forKey: "server").flatMap(URL.init(string:)) else { return }
        let api = PetrelAPI(server: server)
        await EventReminders.refresh(api)
        guard let res = try? await api.messages(in: .role("inbox"), filter: .unread) else { return }
        let center = UNUserNotificationCenter.current()
        try? await center.setBadgeCount(res.total)
        InboxSnapshot(unread: res.total, items: (res.messages ?? []).prefix(6).map(\.widgetItem), updated: .now).save()
        let d = UserDefaults.standard
        let since = d.double(forKey: seenKey)
        guard since > 0 else { // first run: only what comes from now on
            markSeen(res.messages?.map(\.date).max() ?? Date())
            return
        }
        let fresh = (res.messages ?? []).filter { $0.date.timeIntervalSince1970 > since }.sorted { $0.date < $1.date }
        guard !fresh.isEmpty, await center.notificationSettings().authorizationStatus == .authorized else {
            markSeen(fresh.last?.date)
            return
        }
        // A handful at most; a flood is one summary.
        if fresh.count > 4 {
            let c = UNMutableNotificationContent()
            c.title = String(localized: "\(fresh.count) new messages")
            c.body = fresh.suffix(3).map(\.sender).joined(separator: ", ")
            c.sound = .default
            try? await center.add(UNNotificationRequest(identifier: "new-\(fresh.last!.id)", content: c, trigger: nil))
        } else {
            for m in fresh {
                let c = UNMutableNotificationContent()
                c.title = m.sender
                c.subtitle = m.subject.isEmpty ? String(localized: "(no subject)") : m.subject
                c.body = m.preview
                c.threadIdentifier = m.threadId
                c.sound = .default
                c.userInfo = ["id": m.id, "account": m.accountId, "from": m.from?.first?.email ?? "", "subject": m.subject]
                c.categoryIdentifier = category
                // A Focus that shows some mailboxes only lets theirs through.
                c.filterCriteria = String(m.accountId)
                try? await center.add(UNNotificationRequest(identifier: m.id, content: c, trigger: nil))
            }
        }
        markSeen(fresh.last?.date)
    }
}

/// Taps on notifications: open the message, or run its action.
/// Event reminders as local notifications, so they come on time even with
/// the app closed: the next week's events with a reminder, refreshed when
/// the app comes to the front, wakes in the background or saves an event.
/// Open tasks remind at 9:00 on their due day, as Outlook's tasks do.
enum EventReminders {
    static let prefix = "event-reminder-"
    static let taskPrefix = "task-due-"

    static func refresh(_ api: PetrelAPI) async {
        let now = Date()
        guard let events = try? await api.events(from: now.addingTimeInterval(-3600), to: now.addingTimeInterval(8 * 86400)) else { return }
        // The Up Next widget: what's still to come this week.
        AgendaSnapshot(items: events.map {
            AgendaSnapshot.Item(id: $0.id, title: $0.title, start: $0.start, end: $0.end, allDay: $0.allDay, location: $0.location, color: $0.color)
        }.filter { $0.over > now }.sorted { ($0.allDay ? $0.day : $0.start) < ($1.allDay ? $1.day : $1.start) }.prefix(16).map { $0 }, updated: now).save()
        let center = UNUserNotificationCenter.current()
        let pending = await center.pendingNotificationRequests().map(\.identifier).filter { $0.hasPrefix(prefix) || $0.hasPrefix(taskPrefix) }
        center.removePendingNotificationRequests(withIdentifiers: pending)
        await tasksDue(api, center: center, now: now)
        // iOS keeps 64 at most, and new mail needs some too.
        let due = events.compactMap { e -> (EventItem, Date)? in
            guard let m = e.reminder else { return nil }
            let at = (e.allDay ? e.day : e.start).addingTimeInterval(-Double(m) * 60)
            return at > now ? (e, at) : nil
        }.sorted { $0.1 < $1.1 }.prefix(40)
        let time = Date.FormatStyle(date: .omitted, time: .shortened)
        for (e, at) in due {
            let c = UNMutableNotificationContent()
            c.title = e.title.isEmpty ? String(localized: "Event") : e.title
            let when = e.allDay ? String(localized: "Today") : e.start.formatted(time)
            c.body = [when, e.location ?? ""].filter { !$0.isEmpty }.joined(separator: " · ")
            c.sound = .default
            c.interruptionLevel = .timeSensitive
            let parts = Calendar.current.dateComponents([.year, .month, .day, .hour, .minute], from: at)
            let id = prefix + e.id + "@" + String(Int(e.start.timeIntervalSince1970))
            try? await center.add(UNNotificationRequest(identifier: id, content: c, trigger: UNCalendarNotificationTrigger(dateMatching: parts, repeats: false)))
        }
    }

    /// Open tasks due in the next week, at 9:00 on the day (ten at most).
    private static func tasksDue(_ api: PetrelAPI, center: UNUserNotificationCenter, now: Date) async {
        guard let tasks = try? await api.tasks() else { return }
        let cal = Calendar.current
        let due = tasks.compactMap { t -> (TaskItem, Date)? in
            guard !t.done, let day = t.dueDay, let at = cal.date(bySettingHour: 9, minute: 0, second: 0, of: day),
                  at > now, at < now.addingTimeInterval(8 * 86400) else { return nil }
            return (t, at)
        }.sorted { $0.1 < $1.1 }.prefix(10)
        for (t, at) in due {
            let c = UNMutableNotificationContent()
            c.title = t.title
            c.body = String(localized: "Task due today")
            c.sound = .default
            let parts = cal.dateComponents([.year, .month, .day, .hour, .minute], from: at)
            try? await center.add(UNNotificationRequest(identifier: taskPrefix + t.id, content: c, trigger: UNCalendarNotificationTrigger(dateMatching: parts, repeats: false)))
        }
    }
}

final class NotificationHandler: NSObject, UNUserNotificationCenterDelegate, @unchecked Sendable {
    static let shared = NotificationHandler()
    /// Set by the app: shows a message.
    @MainActor var open: ((String) -> Void)?
    /// A tap that came before the app was ready.
    @MainActor var waiting: String?

    // The completion handler, not async: UIKit wants it called on the
    // main thread, which the async form doesn't do (it crashed).
    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse, withCompletionHandler done: @escaping @Sendable () -> Void) {
        let action = response.actionIdentifier
        let info = response.notification.request.content.userInfo
        guard let id = info["id"] as? String else { return done() }
        let typed = (response as? UNTextInputNotificationResponse)?.userText
        let account = info["account"] as? Int, from = info["from"] as? String ?? "", subject = info["subject"] as? String ?? ""
        Task { @MainActor in
            switch action {
            case "archive", "read":
                await NewMail.act(action, on: id)
            case "reply":
                if let typed, let account {
                    await NewMail.reply(typed, to: id, account: account, from: from, subject: subject)
                }
            case UNNotificationDefaultActionIdentifier:
                if let open { open(id) } else { waiting = id }
            default: break
            }
            done()
        }
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        [.banner, .sound]
    }
}
