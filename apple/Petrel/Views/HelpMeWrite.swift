import FoundationModels
import SwiftUI

@available(iOS 26, macOS 26, *)
@Generable
struct WrittenMail {
    @Guide(description: "A short subject line for a new email; empty when replying")
    var subject: String
    @Guide(description: "The email's text: greeting, body and closing, without a signature")
    var body: String
}

extension MailSummary {
    /// Gmail's "Help me write": an email from what the user asks for,
    /// written on the device, as an answer to a message if there is one.
    @MainActor static func write(ask: String, me: String, reply: Message?, draft: String) async throws -> (subject: String, body: String) {
        guard #available(iOS 26, macOS 26, *) else { return ("", "") }
        let lang = Locale.current.localizedString(forLanguageCode: Locale.current.language.languageCode?.identifier ?? "en") ?? "English"
        let session = LanguageModelSession(instructions: """
            You write emails for \(me.isEmpty ? "the user" : me). Follow what they ask for. \
            Write in \(lang) unless they ask for another language, or the email being answered is in another language. \
            Be clear and natural, as long as needed and no longer. \
            No signature, no placeholders in brackets: leave out what you don't know.
            """)
        var prompt = "What to write: \(ask)"
        if let m = reply {
            let from = m.from?.first.map { $0.name ?? $0.email } ?? ""
            prompt += "\n\nIt answers this email from \(from), subject \"\(m.subject)\":\n\(ComposeView.text(of: m.body.html).prefix(3000))"
        }
        if !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            prompt += "\n\nWhat the user has written so far, to build on:\n\(draft.prefix(2000))"
        }
        let r = try await session.respond(to: prompt, generating: WrittenMail.self).content
        return (r.subject.trimmingCharacters(in: .whitespacesAndNewlines), r.body.trimmingCharacters(in: .whitespacesAndNewlines))
    }
}

/// Asks what to write, then puts the email into the message.
struct HelpMeWriteView: View {
    @Environment(\.dismiss) private var dismiss
    let me: String
    let reply: Message?
    let draft: String
    var done: (_ subject: String, _ body: String) -> Void

    @State private var ask = ""
    @State private var writing = false
    @State private var error: String?
    @FocusState private var focused: Bool

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(reply == nil ? "For example: invite the team to a planning meeting on Friday" : "For example: say yes and ask when to arrive", text: $ask, axis: .vertical)
                        .lineLimit(3...8)
                        .focused($focused)
                        .disabled(writing)
                } footer: {
                    Text("Written on this device by Apple Intelligence. Read it before sending.")
                }
                if let error {
                    Text(error).foregroundStyle(.red)
                }
            }
            .navigationTitle("Help Me Write")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if writing {
                        ProgressView()
                    } else {
                        Button("Write") { write() }.disabled(ask.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }
            }
            .onAppear { focused = true }
        }
    }

    private func write() {
        writing = true
        error = nil
        Task {
            do {
                let r = try await MailSummary.write(ask: ask, me: me, reply: reply, draft: draft)
                writing = false
                if r.body.isEmpty { error = String(localized: "Nothing came back. Try saying it another way."); return }
                done(r.subject, r.body)
                dismiss()
            } catch {
                writing = false
                self.error = String(localized: "Couldn’t write it. Try saying it another way.")
            }
        }
    }
}
