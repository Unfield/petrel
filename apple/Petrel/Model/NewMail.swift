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
        guard let res = try? await api.messages(in: .role("inbox"), filter: .unread) else { return }
        let center = UNUserNotificationCenter.current()
        try? await center.setBadgeCount(res.total)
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
                c.userInfo = ["id": m.id]
                try? await center.add(UNNotificationRequest(identifier: m.id, content: c, trigger: nil))
            }
        }
        markSeen(fresh.last?.date)
    }
}
