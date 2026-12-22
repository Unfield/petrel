import SwiftUI

/// A new message, a reply or a forward, written in plain text.
struct ComposeView: View {
    enum Mode {
        case new
        case reply(Message)
        case replyAll(Message)
        case forward(Message)
    }

    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    var mode: Mode = .new

    @State private var accountId = 0
    /// The mailbox last written from: new messages start there.
    @AppStorage("lastAccount") private var lastAccount = 0
    @State private var to = ""
    @State private var cc = ""
    @State private var showCc = false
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
                if showCc {
                    TextField("Cc", text: $cc)
                        .autocorrectionDisabled()
                        #if os(iOS)
                        .textInputAutocapitalization(.never)
                        .keyboardType(.emailAddress)
                        #endif
                }
                TextField("Subject", text: $subject)
                Section {
                    TextEditor(text: $text)
                        .frame(minHeight: 220)
                } footer: {
                    if case .forward(let m) = mode {
                        Text(forwardNote(m))
                    }
                }
                if let error {
                    Text(error).foregroundStyle(.red).font(.footnote)
                }
            }
            .formStyle(.grouped)
            .navigationTitle(title)
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                if !showCc {
                    ToolbarItem {
                        Button("Cc") { showCc = true }
                    }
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

    private var title: String {
        switch mode {
        case .new: "New Message"
        case .reply: "Reply"
        case .replyAll: "Reply All"
        case .forward: "Forward"
        }
    }

    /// The message answered or forwarded.
    private var original: Message? {
        switch mode {
        case .new: nil
        case .reply(let m), .replyAll(let m), .forward(let m): m
        }
    }

    /// What goes along, as the web app forwards: its files, not the images
    /// shown in its text.
    private func forwardedFiles(_ m: Message) -> [Attachment] {
        (m.attachments ?? []).filter { !$0.inline || ($0.cid ?? "").isEmpty }
    }

    private func forwardNote(_ m: Message) -> String {
        let n = forwardedFiles(m).count
        return n == 0 ? "The forwarded message goes below your text." : "The forwarded message goes below your text, with \(n) attachment\(n == 1 ? "" : "s")."
    }

    /// The subject without Re:, Fwd:, AW: or WG: in front.
    private static func bare(_ subject: String) -> String {
        subject.replacingOccurrences(of: #"^((re|fwd?|aw|wg)\s*:\s*)+"#, with: "", options: [.regularExpression, .caseInsensitive])
    }

    private func fill() {
        let last = model.accounts.contains { $0.id == lastAccount } ? lastAccount : nil
        accountId = original?.accountId ?? last ?? model.accounts.first?.id ?? 0
        switch mode {
        case .new:
            return
        case .reply(let m), .replyAll(let m):
            let target = (m.replyTo?.isEmpty == false ? m.replyTo : m.from) ?? []
            to = target.map(\.email).joined(separator: ", ")
            subject = "Re: " + Self.bare(m.subject)
            if case .replyAll = mode {
                // Everyone else on it, but not me, nor whom To has already.
                let me = Set(model.accounts.map { $0.email.lowercased() })
                var seen = Set(target.map { $0.email.lowercased() })
                if !target.isEmpty && seen.isSubset(of: me) { // my own message
                    to = ""
                    seen = []
                }
                var rest: [String] = []
                for a in (m.to ?? []) + (m.cc ?? []) {
                    let e = a.email.lowercased()
                    if me.contains(e) || seen.contains(e) { continue }
                    seen.insert(e)
                    rest.append(a.email)
                }
                if to.isEmpty, let first = rest.first {
                    to = first // answering my own message: To is who I wrote to
                    rest.removeFirst()
                }
                cc = rest.joined(separator: ", ")
                showCc = !cc.isEmpty
            }
        case .forward(let m):
            subject = "Fwd: " + Self.bare(m.subject)
        }
        text = "\n\n"
    }

    /// The forwarded message as plain text, for the plain part the web
    /// app also sends: line breaks for blocks, no tags, common entities.
    private static func text(of html: String) -> String {
        var s = html.replacingOccurrences(of: #"(?is)<(script|style|head)\b.*?</\1>"#, with: "", options: .regularExpression)
        s = s.replacingOccurrences(of: #"(?i)<br\s*/?>|</(p|div|li|tr|h[1-6]|blockquote)>"#, with: "\n", options: .regularExpression)
        s = s.replacingOccurrences(of: #"<[^>]+>"#, with: "", options: .regularExpression)
        for (entity, char) in [("&nbsp;", " "), ("&lt;", "<"), ("&gt;", ">"), ("&quot;", "\""), ("&#39;", "'"), ("&amp;", "&")] {
            s = s.replacingOccurrences(of: entity, with: char)
        }
        s = s.replacingOccurrences(of: #"\n{3,}"#, with: "\n\n", options: .regularExpression)
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func escape(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
    }

    private func send() {
        guard let api = model.api else { return }
        sending = true
        error = nil
        var html = "<div>\(Self.escape(text).replacingOccurrences(of: "\n", with: "<br>"))</div>"
        var plain = text
        var out = PetrelAPI.Outgoing(accountId: accountId, to: to, subject: subject, html: "", text: "")
        switch mode {
        case .new:
            break
        case .reply(let m), .replyAll(let m):
            out.replyTo = m.id
        case .forward(let m):
            let from = m.from?.first
            let head = ["---------- Forwarded message ----------", "From: \(from?.display ?? "") <\(from?.email ?? "")>", "Subject: \(m.subject)"]
            html += "<br><br><div>\(head.map(Self.escape).joined(separator: "<br>"))<br><br>\(m.body.html)</div>"
            plain += "\n\n" + head.joined(separator: "\n") + "\n\n" + Self.text(of: m.body.html)
            out.attachments = forwardedFiles(m).map { PetrelAPI.FileRef(message: m.id, part: $0.id) }
        }
        out.cc = cc
        out.html = html
        out.text = plain
        Task {
            do {
                try await api.send(out)
                lastAccount = out.accountId
                // The sent copy, or a message to oneself, shows without a pull.
                Task {
                    try? await Task.sleep(for: .seconds(1))
                    await model.reload()
                }
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            sending = false
        }
    }
}
