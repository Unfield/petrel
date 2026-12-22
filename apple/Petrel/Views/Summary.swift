import Foundation
import FoundationModels
import SwiftUI

/// A short summary of a message, written on the device by Apple's own
/// model (Apple Intelligence): the mail goes nowhere.
enum MailSummary {
    static var available: Bool {
        if #available(iOS 26, macOS 26, *) {
            return SystemLanguageModel.default.availability == .available
        }
        return false
    }

    static func summarize(subject: String, from: String, text: String) async throws -> String {
        guard #available(iOS 26, macOS 26, *) else { return "" }
        let lang = Locale.current.localizedString(forLanguageCode: Locale.current.language.languageCode?.identifier ?? "en") ?? "English"
        let session = LanguageModelSession(instructions: """
            You summarize one email for its reader. Write in \(lang). \
            Give two to four short bullet points, each starting with "• ": what it is about, \
            and any request, date, deadline or decision the reader needs to act on. \
            No greeting, no preamble, nothing that isn't in the email.
            """)
        // The model reads about 4,000 tokens; the start of a long mail is
        // what matters, quoted history is last.
        let prompt = "From: \(from)\nSubject: \(subject)\n\n\(text.prefix(6000))"
        return try await session.respond(to: prompt).content.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}

@available(iOS 26, macOS 26, *)
@Generable
struct SuggestedReplies {
    @Guide(description: "Three different short replies the reader could send, each one to two sentences, most likely first", .count(3))
    var replies: [String]
}

extension MailSummary {
    /// Gmail's Smart Reply: three short answers to a message, written on
    /// the device in the reader's language.
    static func replies(subject: String, from: String, me: String, text: String) async throws -> [String] {
        guard #available(iOS 26, macOS 26, *) else { return [] }
        let lang = Locale.current.localizedString(forLanguageCode: Locale.current.language.languageCode?.identifier ?? "en") ?? "English"
        let session = LanguageModelSession(instructions: """
            You suggest replies to an email for its reader\(me.isEmpty ? "" : ", " + me). Write in \(lang), \
            in the tone of the email (formal or casual, as it addresses the reader). Each reply is complete \
            and could be sent as is: a short answer such as agreeing, declining, thanking or asking a question. \
            No subject line, no signature, no placeholders in brackets.
            """)
        let prompt = "From: \(from)\nSubject: \(subject)\n\n\(text.prefix(4000))"
        return try await session.respond(to: prompt, generating: SuggestedReplies.self).content.replies
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    }
}

/// The summary above the message, as Gmail's "Summary" card.
struct SummaryCard: View {
    let text: String?
    let failed: String?
    let close: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Label("Summary", systemImage: "apple.intelligence").font(.subheadline.bold())
                Spacer()
                Button("Close", systemImage: "xmark", action: close).labelStyle(.iconOnly).buttonStyle(.borderless)
            }
            if let failed {
                Text(failed).foregroundStyle(.secondary)
            } else if let text {
                Text(text).textSelection(.enabled)
            } else {
                HStack(spacing: 8) { ProgressView(); Text("Summarizing on this device…").foregroundStyle(.secondary) }
            }
        }
        .font(.callout)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(.tint.opacity(0.08), in: .rect(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.tint.opacity(0.25)))
    }
}
