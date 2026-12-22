import CoreSpotlight
import UniformTypeIdentifiers

/// Mail in Spotlight, as Apple Mail puts it there: each folder's messages
/// as the app last saw them, searchable from the Home Screen. Signing out
/// removes them.
enum Spotlight {
    static let domain = "dev.unfield.petrel.mail"

    static func index(_ messages: [Summary]) {
        guard CSSearchableIndex.isIndexingAvailable(), !messages.isEmpty else { return }
        let items = messages.map { m in
            let a = CSSearchableItemAttributeSet(contentType: .emailMessage)
            a.title = m.subject.isEmpty ? String(localized: "(no subject)") : m.subject
            a.contentDescription = "\(m.sender) — \(m.preview)"
            a.authorNames = (m.from ?? []).map(\.display)
            a.authorEmailAddresses = (m.from ?? []).map(\.email)
            a.recipientEmailAddresses = (m.to ?? []).map(\.email)
            a.contentCreationDate = m.date
            a.displayName = a.title
            // Opened again from Spotlight: its folder, then the message.
            return CSSearchableItem(uniqueIdentifier: m.mailboxRole + "|" + m.id, domainIdentifier: domain, attributeSet: a)
        }
        CSSearchableIndex.default().indexSearchableItems(items)
    }

    static func clear() {
        CSSearchableIndex.default().deleteSearchableItems(withDomainIdentifiers: [domain])
    }

    /// The folder role and message ID of a Spotlight item.
    static func target(_ identifier: String) -> (role: String, id: String)? {
        let parts = identifier.split(separator: "|", maxSplits: 1).map(String.init)
        guard parts.count == 2 else { return nil }
        return (parts[0].isEmpty ? "inbox" : parts[0], parts[1])
    }
}
