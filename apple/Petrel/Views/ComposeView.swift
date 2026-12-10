import SwiftUI

/// A new message or a reply, in plain text.
struct ComposeView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    var replyingTo: Message?

    @State private var accountId = 0
    @State private var to = ""
    @State private var subject = ""
    @State private var text = ""
    @State private var sending = false
    @State private var error: String?

    var body: some View {
        NavigationStack {
            Form {
                if model.accounts.count > 1 {
                    Picker("From", selection: $accountId) {
                        ForEach(model.accounts) { a in Text(a.email).tag(a.id) }
                    }
                }
                TextField("To", text: $to)
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    .keyboardType(.emailAddress)
                    #endif
                TextField("Subject", text: $subject)
                Section {
                    TextEditor(text: $text)
                        .frame(minHeight: 220)
                }
                if let error {
                    Text(error).foregroundStyle(.red).font(.footnote)
                }
            }
            .formStyle(.grouped)
            .navigationTitle(replyingTo == nil ? "New Message" : "Reply")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if sending {
                        ProgressView()
                    } else {
                        Button("Send", systemImage: "paperplane.fill", action: send)
                            .disabled(to.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 560, minHeight: 480)
        #endif
        .onAppear(perform: fill)
    }

    private func fill() {
        accountId = replyingTo?.accountId ?? model.accounts.first?.id ?? 0
        guard let m = replyingTo else { return }
        let target = (m.replyTo?.isEmpty == false ? m.replyTo : m.from) ?? []
        to = target.map(\.email).joined(separator: ", ")
        subject = m.subject.lowercased().hasPrefix("re:") ? m.subject : "Re: " + m.subject
        text = "\n\n"
    }

    private func send() {
        guard let api = model.api else { return }
        sending = true
        error = nil
        let escaped = text
            .replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
            .replacingOccurrences(of: "\n", with: "<br>")
        let out = PetrelAPI.Outgoing(accountId: accountId, to: to, subject: subject, html: "<div>\(escaped)</div>", text: text, replyTo: replyingTo?.id ?? "")
        Task {
            do {
                try await api.send(out)
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            sending = false
        }
    }
}
