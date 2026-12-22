import QuickLook
import SwiftUI
import Translation

/// One message: its header, its body and its attachments.
struct ReaderView: View {
    @Environment(MailModel.self) private var model
    let summary: Summary
    /// The conversation's earlier messages, oldest first.
    var earlier: [Summary] = []
    /// The earlier messages shown in full.
    @State private var openEarlier: Set<Summary.ID> = []

    @State private var message: Message?
    /// What Reply answers when the message is an emoji reaction: the
    /// conversation's latest real message, as the web does.
    @State private var answer: Message?
    @State private var error: String?
    @State private var height: CGFloat = 200
    @State private var remote = false
    @Environment(\.colorScheme) private var scheme
    /// In dark mode: show HTML mail in its own colors after all.
    @State private var original = false
    @State private var composing: Composing?
    /// The attachment shown in Quick Look, once downloaded.
    @State private var preview: URL?
    /// An attached message (.eml), opened in Petrel as Gmail does.
    @State private var attachedFile: Attachment?
    @State private var fetching: String?
    @State private var fileError: String?
    /// What the last action on an attachment did, such as contacts added.
    @State private var fileNote: String?
    @State private var askUnsubscribe = false
    @State private var unsubscribed = false
    @State private var askBlock = false
    /// Why Block Sender or Save as File didn't work, as an alert.
    @State private var actionError: String?
    /// The message as an .eml file, being saved where the user picks.
    @State private var emlFile: URL?
    @State private var savingEml = false
    @State private var showSource = false
    /// Apple's on-device translation of the message text, as Gmail's Translate.
    @State private var translating = false
    /// The on-device summary: shown while true; its text once written.
    @State private var summarizing = false
    @State private var summaryText: String?
    @State private var summaryError: String?
    /// Short replies written on the device, as Gmail's Smart Reply; the
    /// one picked starts the reply.
    @State private var suggestions: [String] = []
    @State private var eventing = false
    /// The sender's card, to save or change them as a contact.
    @State private var contact: PetrelAPI.Contact?
    @State private var writingTo: String?
    @Environment(\.openURL) private var openURL

    /// suggested: a reply that starts with a suggested text.
    enum Composing: Identifiable, Hashable { case reply, replyAll, forward, forwardAttached, draft, suggested(String); var id: Self { self } }

    /// The row as the list has it now, for its star.
    private var current: Summary { model.messages.first { $0.id == summary.id } ?? summary }

    /// More than one other person on the message: Reply All is worth offering.
    private var many: Bool {
        guard let m = message else { return false }
        let me = Set(model.accounts.map { $0.email.lowercased() })
        let others = Set(((m.from ?? []) + (m.to ?? []) + (m.cc ?? [])).map { $0.email.lowercased() }).subtracting(me)
        return others.count > 1
    }

    /// Suggestions for mail from a person: not my own, a list's, spam or sent mail.
    private func suggestReplies(_ m: Message) async {
        suggestions = []
        guard MailSummary.available, m.unsubscribe == nil, m.reaction == nil,
              !["junk", "sent", "drafts", "trash"].contains(m.mailboxRole ?? summary.mailboxRole),
              let from = m.from?.first, !model.isMine(from.email),
              !from.email.lowercased().contains("noreply"), !from.email.lowercased().contains("no-reply") else { return }
        let me = model.accounts.first { $0.id == m.accountId }?.displayName ?? ""
        suggestions = (try? await MailSummary.replies(subject: m.subject, from: from.name ?? from.email, me: me, text: ComposeView.text(of: m.body.html))) ?? []
    }

    private func summarize() {
        guard let message else { return }
        summarizing = true
        guard summaryText == nil else { return }
        summaryError = nil
        Task {
            do {
                summaryText = try await MailSummary.summarize(subject: message.subject, from: message.from?.first.map { $0.name ?? $0.email } ?? summary.sender, text: ComposeView.text(of: message.body.html))
            } catch {
                summaryError = error.localizedDescription
            }
        }
    }

    /// The subject and the text of the message, without quoted HTML.
    private var translationText: String {
        guard let message else { return summary.subject }
        let body = ComposeView.text(of: message.body.html)
        return message.subject + "\n\n" + String(body.prefix(20_000))
    }

    var body: some View {
        // Read here, not only in the sheet: SwiftUI hands a sheet the
        // values its last body pass saw.
        let target = answer ?? message
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                // A reaction or receipt is titled by what it answers.
                let subject = answer?.subject ?? summary.subject
                Text(subject.isEmpty ? "(no subject)" : subject)
                    .font(.title2.bold())
                    .textSelection(.enabled)
                ForEach(earlier) { e in
                    EarlierMessage(summary: e, open: Binding(
                        get: { openEarlier.contains(e.id) },
                        set: { if $0 { openEarlier.insert(e.id) } else { openEarlier.remove(e.id) } }
                    ))
                    Divider()
                }
                header
                Divider()
                if let invite = message?.invite {
                    InviteCard(messageId: summary.id, invite: invite)
                }
                if summarizing {
                    SummaryCard(text: summaryText, failed: summaryError) { summarizing = false }
                }
                if let caution = message?.caution, message?.spoofed != true {
                    CautionBanner(caution: caution, email: summary.from?.first?.email ?? summary.sender, junk: summary.mailboxRole == "junk" ? nil : { model.junk(summary.id) })
                }
                if let message, let poll = message.poll {
                    PollCard(poll: poll)
                } else if let message, let choices = message.vote, !choices.isEmpty {
                    VoteBar(message: message, choices: choices)
                }
                if let g = message?.pgp {
                    PGPBanner(info: g) {
                        // Read again with the keys open.
                        if let api = model.api, let m = try? await api.message(summary.id) { message = m }
                    }
                }
                if message?.spoofed == true {
                    // Gmail's "Be careful with this message".
                    HStack(alignment: .top, spacing: 10) {
                        Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.red)
                        VStack(alignment: .leading, spacing: 6) {
                            Text("Be careful with this message.").bold()
                            Text("The sender couldn’t be verified, so it may not really be from \(summary.from?.first?.email ?? summary.sender). Don’t open its links or attachments, and don’t reply with personal details.")
                            if summary.mailboxRole != "junk" {
                                Button("Move to Spam", systemImage: "xmark.bin") { model.junk(summary.id) }
                                    .buttonStyle(.bordered)
                                    .tint(.red)
                            }
                        }
                    }
                    .font(.footnote)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(12)
                    .background(.red.opacity(0.1), in: .rect(cornerRadius: 10))
                    .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.red.opacity(0.35)))
                    .accessibilityElement(children: .contain)
                }
                if let message, let server = model.server {
                    if message.body.hasRemote && !remote {
                        HStack {
                            Image(systemName: "photo")
                            Text("Remote images are hidden.")
                            Spacer()
                            Button("Show") { remote = true }
                        }
                        .font(.footnote)
                        .padding(10)
                        .background(.quaternary, in: .rect(cornerRadius: 8))
                    }
                    if message.receipt != nil {
                        HStack {
                            Image(systemName: "checkmark.message")
                            Text("\(summary.sender) asks for a read receipt.")
                            Spacer()
                            Button("Ignore") { answerReceipt(send: false) }
                            Button("Send Receipt") { answerReceipt(send: true) }
                                .bold()
                        }
                        .font(.footnote)
                        .padding(10)
                        .background(.quaternary, in: .rect(cornerRadius: 8))
                    }
                    if message.readReceipt == true {
                        // A read receipt: who read it, not its form text.
                        Label(message.from?.contains { model.isMine($0.email) } == true ? String(localized: "You sent a read receipt") : String(localized: "Read by \(summary.sender)"), systemImage: "checkmark.circle")
                            .foregroundStyle(.secondary)
                    } else if let emoji = message.reaction {
                        // A reaction: the emoji, not its fallback text.
                        HStack(spacing: 12) {
                            Text(emoji).font(.system(size: 44))
                            Text(message.from?.contains { model.isMine($0.email) } == true ? String(localized: "You reacted") : String(localized: "\(summary.sender) reacted"))
                                .foregroundStyle(.secondary)
                        }
                        .accessibilityElement(children: .combine)
                    } else {
                        let darkable = scheme == .dark && !message.body.plain
                        if darkable {
                            Button(original ? "Show in Dark Mode" : "Show Original Colors", systemImage: original ? "moon" : "sun.max") { original.toggle() }
                                .font(.footnote)
                                .buttonStyle(.borderless)
                                .frame(maxWidth: .infinity, alignment: .trailing)
                        }
                        MessageBodyView(html: message.body.html, server: server, remote: remote, invert: darkable && !original, height: $height)
                            .frame(height: height)
                        attachments(message)
                        if !suggestions.isEmpty {
                            ScrollView(.horizontal, showsIndicators: false) {
                                HStack(spacing: 8) {
                                    ForEach(suggestions, id: \.self) { s in
                                        Button { composing = .suggested(s) } label: {
                                            Text(s).lineLimit(2).multilineTextAlignment(.leading).font(.subheadline)
                                                .frame(maxWidth: 240, alignment: .leading)
                                        }
                                        .buttonStyle(.bordered)
                                        .buttonBorderShape(.roundedRectangle(radius: 14))
                                    }
                                }
                            }
                            .accessibilityLabel(Text("Suggested Replies"))
                        }
                        if !(message.from ?? []).contains(where: { model.isMine($0.email) }) {
                            Menu {
                                // Side by side, as a palette of emoji.
                                ControlGroup {
                                    ForEach(MailModel.reactions, id: \.self) { e in
                                        Button(e) { model.react(to: message, with: e) }
                                    }
                                }
                                .controlGroupStyle(.palette)
                            } label: {
                                Label("React", systemImage: "face.smiling")
                                    .font(.subheadline)
                            }
                            .menuStyle(.borderlessButton)
                            .fixedSize()
                        }
                    }
                } else if let error {
                    ContentUnavailableView("Couldn’t open the message", systemImage: "exclamationmark.triangle", description: Text(error))
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
            .padding()
        }
        .toolbar {
            ToolbarItemGroup {
                if summary.mailboxRole == "drafts" {
                    Button("Edit Draft", systemImage: "square.and.pencil") { composing = .draft }
                        .disabled(message == nil)
                }
                Button("Reply", systemImage: "arrowshape.turn.up.left") { composing = .reply }
                    .disabled(message == nil)
                    .keyboardShortcut("r")
                if many {
                    Button("Reply All", systemImage: "arrowshape.turn.up.left.2") { composing = .replyAll }
                        .keyboardShortcut("r", modifiers: [.command, .shift])
                }
                Button("Forward", systemImage: "arrowshape.turn.up.right") { composing = .forward }
                    .disabled(message == nil)
                    .keyboardShortcut("f", modifiers: [.command, .shift])
                Button("Archive", systemImage: "archivebox") { model.archive(summary.id) }
                    .keyboardShortcut("a", modifiers: [.command, .control])
                Button("Trash", systemImage: "trash") { model.delete(summary.id) }
                    .keyboardShortcut(.delete, modifiers: .command)
                Menu("More", systemImage: "ellipsis.circle") {
                    Button(current.flagged ? "Unstar" : "Star", systemImage: current.flagged ? "star.slash" : "star") { model.toggleFlag(summary.id) }
                        .keyboardShortcut("l", modifiers: [.command, .shift])
                    Button("Mark as Unread", systemImage: "envelope.badge") { model.markSeen(summary.id, false) }
                        .keyboardShortcut("u", modifiers: [.command, .shift])
                    MessageMenus(summary: current)
                    if !earlier.isEmpty {
                        // As Gmail's Expand all and Collapse all.
                        if openEarlier.count < earlier.count {
                            Button("Expand All", systemImage: "rectangle.expand.vertical") {
                                withAnimation(.snappy) { openEarlier = Set(earlier.map(\.id)) }
                            }
                        }
                        if !openEarlier.isEmpty {
                            Button("Collapse All", systemImage: "rectangle.compress.vertical") {
                                withAnimation(.snappy) { openEarlier = [] }
                            }
                        }
                    }
                    Button("Add to Tasks", systemImage: "checklist") { model.addTask(current) }
                    Button("Create Event…", systemImage: "calendar.badge.plus") { eventing = true }
                        .disabled(message == nil)
                    if MailSummary.available {
                        Button("Summarize", systemImage: "apple.intelligence") { summarize() }
                            .disabled(message == nil)
                    }
                    Button("Translate", systemImage: "translate") { translating = true }
                        .disabled(message == nil)
                    if ReadAloud.shared.id == summary.id {
                        Button("Stop Reading", systemImage: "speaker.slash") { ReadAloud.shared.stop() }
                    } else {
                        Button("Read Aloud", systemImage: "speaker.wave.2") { readAloud() }
                            .disabled(message == nil)
                    }
                    Button("Forward as Attachment", systemImage: "paperclip") { composing = .forwardAttached }
                        .disabled(message == nil)
                    Button("Show Original", systemImage: "chevron.left.forwardslash.chevron.right") { showSource = true }
                    Button("Save as File…", systemImage: "square.and.arrow.down") { saveEml() }
                    if !model.picker.isEmpty {
                        // The whole message, as the web's "Save to …", through
                        // the browser where the user is signed in there.
                        Button(String(localized: "Save Message to \(model.picker)"), systemImage: "folder.badge.plus") { saveToPicker() }
                    }
                    Button("Print…", systemImage: "printer") { if let message { PrintMessage.run(message, remote: remote) } }
                        .disabled(message == nil)
                        .keyboardShortcut("p")
                    Divider()
                    Button("Move to Spam", systemImage: "xmark.bin") { model.junk(summary.id) }
                        .keyboardShortcut("j", modifiers: [.command, .shift])
                    Button("Block Sender", systemImage: "hand.raised", role: .destructive) { askBlock = true }
                }
            }
        }
        .sheet(item: $composing) { kind in
            if let message {
                switch kind {
                case .reply: ComposeView(mode: .reply(target ?? message))
                case .suggested(let s): ComposeView(mode: .reply(target ?? message), initialText: s)
                case .replyAll: ComposeView(mode: .replyAll(target ?? message))
                case .forward: ComposeView(mode: .forward(message))
                case .forwardAttached: ComposeView(mode: .forwardAttached(message))
                case .draft: ComposeView(mode: .draft(message))
                }
            }
        }
        // Handoff: the message goes on in Petrel, or in the browser, on
        // the user's other devices.
        .userActivity("dev.unfield.petrel.message", isActive: message != nil) { act in
            guard let message, let server = model.api?.server else { return }
            act.title = message.subject
            act.userInfo = ["id": message.id]
            var url = server.appending(path: "mail")
            url.append(queryItems: [URLQueryItem(name: "open", value: message.id)])
            act.webpageURL = url
            act.isEligibleForHandoff = true
        }
        .sheet(isPresented: $showSource) {
            SourceView(id: summary.id, subject: summary.subject)
        }
        .translationPresentation(isPresented: $translating, text: translationText)
        .task(id: message?.id) { if let message { await suggestReplies(message) } }
        .onChange(of: message?.id) { openWanted() }
        .onChange(of: model.wantFile) { openWanted() }
        .onDisappear { if ReadAloud.shared.id == summary.id { ReadAloud.shared.stop() } }
        .safeAreaInset(edge: .bottom) {
            if ReadAloud.shared.id == summary.id { readingBar }
        }
        .sheet(item: $contact) { c in
            ContactEditor(contact: c) {}
        }
        .sheet(item: Binding(get: { writingTo.map(Recipient.init) }, set: { writingTo = $0?.to })) { r in
            ComposeView(initialTo: r.to)
        }
        .sheet(isPresented: $eventing) {
            if let message { EventFromMailView(message: message) }
        }
        .quickLookPreview($preview)
        .sheet(item: $attachedFile) { AttachedMessageView(file: $0) }
        .fileMover(isPresented: $savingEml, file: emlFile) { result in
            if case .failure(let e) = result { actionError = e.localizedDescription }
        }
        .alert("Couldn’t Do That", isPresented: Binding(get: { actionError != nil }, set: { if !$0 { actionError = nil } })) {
            Button("OK") {}
        } message: {
            Text(actionError ?? "")
        }
        .confirmationDialog("Block \(summary.from?.first?.email ?? summary.sender)?", isPresented: $askBlock, titleVisibility: .visible) {
            Button("Block Sender", role: .destructive) { block() }
        } message: {
            Text("Their mail goes to the Trash from now on, this message too.")
        }
        .onAppear(perform: load)
    }

    /// Not a .task: SwiftUI cancels those when the sidebar's counts change
    /// under the open message on iPhone, and the message would never load.
    private func answerReceipt(send: Bool) {
        guard let api = model.api, let m = message else { return }
        message?.receipt = nil
        Task {
            do { try await api.answerReceipt(m.id, send: send) } catch {
                message?.receipt = m.receipt
                fileError = error.localizedDescription
            }
        }
    }

    private func block() {
        guard let api = model.api else { return }
        Task {
            do {
                _ = try await api.block(summary.id)
                model.delete(summary.id)
            } catch { actionError = error.localizedDescription }
        }
    }

    private func saveEml() {
        guard let api = model.api else { return }
        Task {
            do {
                emlFile = try await api.raw(summary.id, subject: summary.subject)
                savingEml = true
            } catch { actionError = error.localizedDescription }
        }
    }

    private func saveToPicker() {
        guard let api = model.api else { return }
        Task {
            do {
                openURL(try await api.handOff(message: summary.id, part: "raw", mode: "save", subject: summary.subject))
            } catch { actionError = error.localizedDescription }
        }
    }

    /// All attachments in one ZIP, to keep where the user picks.
    private func saveZip() {
        guard let api = model.api else { return }
        fetching = "zip"
        fileError = nil
        Task {
            defer { fetching = nil }
            do {
                emlFile = try await api.attachmentsZip(summary.id, subject: summary.subject)
                savingEml = true
            } catch { fileError = error.localizedDescription }
        }
    }

    private func load() {
        guard message == nil, let api = model.api else { return }
        let id = summary.id
        // As last opened, at once and without a connection; then fresh.
        message = api.savedMessage(id)
        Task {
            do { message = try await api.message(id) } catch {
                if (error as? URLError)?.code == .cancelled || error is CancellationError { return }
                if message != nil, MailModel.isOffline(error) { return }
                self.error = error.localizedDescription
            }
            if message?.reaction != nil || message?.readReceipt == true {
                for e in earlier.reversed() {
                    guard let m = try? await api.message(e.id) else { continue }
                            if m.reaction == nil && m.readReceipt != true { answer = m; break }
                }
            }
        }
    }

    private struct Recipient: Identifiable { let to: String; var id: String { to } }

    /// The sender's name, a menu as in Mail: write to them, keep them as a
    /// contact, find their mail, or copy the address.
    @ViewBuilder private var senderMenu: some View {
        if let from = summary.from?.first {
            Menu {
                Section(from.email) {
                    Button("New Email", systemImage: "square.and.pencil") {
                        let name = from.name ?? ""
                        writingTo = name.isEmpty ? from.email : "\(name.replacingOccurrences(of: #"[",<>]"#, with: "", options: .regularExpression)) <\(from.email)>"
                    }
                    Button("Contact…", systemImage: "person.crop.circle") { openContact(from) }
                    Button("Search Mail from Sender", systemImage: "magnifyingglass") {
                        model.search = "from:\(from.email)"
                    }
                    Button("Copy Address", systemImage: "doc.on.doc") {
                        #if os(iOS)
                        UIPasteboard.general.string = from.email
                        #else
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(from.email, forType: .string)
                        #endif
                    }
                }
            } label: {
                Text(summary.sender).font(.headline).foregroundStyle(.primary)
            }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .accessibilityHint(Text("Shows what you can do with the sender"))
        } else {
            Text(summary.sender).font(.headline)
        }
    }

    /// The saved contact for an address, or a new one with its name.
    private func openContact(_ a: Address) {
        Task {
            let found = try? await model.api?.contacts(a.email)
            let saved = found?.saved.first { $0.email.lowercased() == a.email.lowercased() }
            contact = saved ?? PetrelAPI.Contact(email: a.email, name: a.name ?? "", phone: "", company: "", notes: "", groups: [], saved: false, uses: 0)
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 10) {
            SenderAvatar(name: summary.sender, key: summary.from?.first?.email ?? summary.sender, size: 40)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    senderMenu
                    if message?.important == true || summary.important == true {
                        Label("Important", systemImage: "exclamationmark")
                            .labelStyle(.titleAndIcon)
                            .font(.caption2.bold())
                            .foregroundStyle(.red)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(.red.opacity(0.12), in: Capsule())
                    }
                }
                if let email = summary.from?.first?.email {
                    Text(email).font(.caption).foregroundStyle(.secondary)
                }
                if let to = message?.to, !to.isEmpty {
                    Text("To: \(to.map(\.display).joined(separator: ", "))")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
                if message?.unsubscribe != nil {
                    Button(unsubscribed ? "Unsubscribed" : "Unsubscribe") { askUnsubscribe = true }
                        .font(.caption.weight(.medium))
                        .buttonStyle(.borderless)
                        .disabled(unsubscribed)
                        .padding(.top, 2)
                        .confirmationDialog("Unsubscribe from \(summary.sender)?", isPresented: $askUnsubscribe, titleVisibility: .visible) {
                            Button("Unsubscribe", role: .destructive) { Task { await unsubscribe() } }
                        } message: {
                            Text("You won’t get messages from this list any more.")
                        }
                }
            }
            Spacer()
            Text(summary.date, format: .dateTime.day().month().year().hour().minute())
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }

    /// Leaves the list: with one click where it can, else on the list's page.
    private func unsubscribe() async {
        guard let api = model.api else { return }
        do {
            let r = try await api.unsubscribe(summary.id)
            if let url = r.url, !r.done { openURL(url) } else { unsubscribed = true }
        } catch {
            model.error = error.localizedDescription
        }
    }

    @ViewBuilder
    private func attachments(_ message: Message) -> some View {
        let files = (message.attachments ?? []).filter { !$0.inline && !(message.invite != nil && $0.type.hasPrefix("text/calendar")) }
        if !files.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
                Text("Attachments").font(.subheadline.bold())
                ForEach(files) { file in
                    HStack {
                        Button { open(file) } label: {
                            HStack {
                                Label("\(file.name) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file))", systemImage: "paperclip")
                                if fetching == file.id { ProgressView().controlSize(.small) }
                            }
                        }
                        .buttonStyle(.borderless)
                        .disabled(fetching != nil)
                        let card = Self.isCard(file)
                        let key = Self.isKey(file)
                        if !model.picker.isEmpty || card || key {
                            Spacer(minLength: 4)
                            // Into keel Office, through the browser where
                            // the user is signed in there.
                            Menu {
                                if card {
                                    Button("Add to Contacts", systemImage: "person.crop.circle.badge.plus") { addContacts(file, message: message) }
                                }
                                // Someone's OpenPGP key, as the web offers it.
                                if key {
                                    Button("Import Key", systemImage: "key") { importKey(file, message: message) }
                                }
                                if !model.picker.isEmpty {
                                    if Self.office.contains((file.name as NSString).pathExtension.lowercased()) {
                                        Button(String(localized: "Open a Copy in \(model.picker)"), systemImage: "square.and.pencil") { handOff(file, message: message, mode: "edit") }
                                    }
                                    Button(String(localized: "Save to \(model.picker)"), systemImage: "folder.badge.plus") { handOff(file, message: message, mode: "save") }
                                    if model.pickerInvoices, ["pdf", "xml"].contains((file.name as NSString).pathExtension.lowercased()), file.size <= 25 << 20 {
                                        Button("File as Invoice", systemImage: "doc.text") { handOff(file, message: message, mode: "invoice") }
                                    }
                                }
                            } label: {
                                Image(systemName: "ellipsis.circle").imageScale(.large)
                            }
                            .menuStyle(.borderlessButton)
                            .fixedSize()
                            .accessibilityLabel(String(localized: "More for \(file.name)"))
                        }
                    }
                }
                if files.count > 1 {
                    Button {
                        saveZip()
                    } label: {
                        HStack {
                            Label("Save All as ZIP…", systemImage: "doc.zipper")
                            if fetching == "zip" { ProgressView().controlSize(.small) }
                        }
                    }
                    .buttonStyle(.borderless)
                    .disabled(fetching != nil)
                }
                if let fileError {
                    Text(fileError).font(.footnote).foregroundStyle(.red)
                } else if let fileNote {
                    Label(fileNote, systemImage: "checkmark.circle").font(.footnote).foregroundStyle(.secondary)
                }
            }
        }
    }

    /// Office documents keel Office can open a copy of.
    static let office: Set<String> = ["doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp", "rtf", "csv"]

    /// A vCard: its people can go to the address book.
    static func isCard(_ file: Attachment) -> Bool {
        file.type.lowercased().hasPrefix("text/vcard") || file.type.lowercased().hasPrefix("text/x-vcard")
            || (file.name as NSString).pathExtension.lowercased() == "vcf"
    }

    /// Saves the people in an attached vCard to the address book.
    private func addContacts(_ file: Attachment, message: Message) {
        guard let api = model.api else { return }
        fileError = nil
        fileNote = nil
        Task {
            do {
                let n = try await api.addContacts(message: message.id, part: file.id)
                fileNote = n == 0 ? String(localized: "No contacts found in this card") : String(localized: "Added \(n) contacts")
            } catch {
                fileError = error.localizedDescription
            }
        }
    }

    /// Sends an attachment to the file picker in the browser.
    /// Someone's OpenPGP public key, by type or name.
    static func isKey(_ file: Attachment) -> Bool {
        let name = file.name.lowercased()
        return file.type == "application/pgp-keys" || (name.hasSuffix(".asc") && name.contains("key"))
    }

    private func importKey(_ file: Attachment, message: Message) {
        guard let api = model.api else { return }
        Task {
            do {
                let emails = try await api.importKey(message: message.id, part: file.id)
                model.undo = .init(text: String(localized: "Key imported for \(emails.joined(separator: ", "))."))
            } catch {
                fileError = error.localizedDescription
            }
        }
    }

    private func handOff(_ file: Attachment, message: Message, mode: String) {
        guard let api = model.api else { return }
        fileError = nil
        Task {
            do {
                openURL(try await api.handOff(message: message.id, part: file.id, mode: mode))
            } catch {
                fileError = error.localizedDescription
            }
        }
    }

    private func readAloud() {
        guard let m = answer ?? message else { return }
        let sender = m.from?.first.map { ($0.name ?? "").isEmpty ? $0.email : $0.name! } ?? ""
        ReadAloud.shared.speak(summary.id, ReadAloud.text(sender: sender, subject: m.subject, html: m.body.html))
    }

    private var readingBar: some View {
        let speaker = ReadAloud.shared
        return HStack(spacing: 14) {
            Label(speaker.paused ? "Paused" : "Reading Aloud…", systemImage: "speaker.wave.2")
                .foregroundStyle(.secondary)
            Button(speaker.paused ? "Resume" : "Pause", systemImage: speaker.paused ? "play.fill" : "pause.fill") { speaker.togglePause() }
                .labelStyle(.iconOnly)
            Button("Stop Reading", systemImage: "xmark") { speaker.stop() }
                .labelStyle(.iconOnly)
        }
        .font(.subheadline)
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(.regularMaterial, in: .capsule)
        .shadow(color: .black.opacity(0.12), radius: 12, y: 4)
        .padding(.bottom, 8)
    }

    /// The file whose chip was tapped in the list, once this message is in.
    private func openWanted() {
        guard let want = model.wantFile, let message, model.selection == summary.id else { return }
        model.wantFile = nil
        if let file = (message.attachments ?? []).first(where: { $0.name == want && !$0.inline }) { open(file) }
    }

    /// Downloads an attachment and shows it in Quick Look, which can also
    /// share it or save it to Files.
    private func open(_ file: Attachment) {
        if AttachedMessageView.opens(file) {
            attachedFile = file
            return
        }
        guard let api = model.api else { return }
        fetching = file.id
        fileError = nil
        Task {
            do {
                preview = try await api.download(file)
            } catch {
                fileError = error.localizedDescription
            }
            fetching = nil
        }
    }
}

/// Every attachment from the mail in one place, newest first, as Outlook's
/// Files and the web's: search, narrow by kind, open in Quick Look, save
/// to keel Office, or read the email it came with.
struct FilesView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    enum Kind: String, CaseIterable, Identifiable {
        case all, docs, sheets, slides, pdf, pictures, other
        var id: Self { self }
        var title: String {
            switch self {
            case .all: String(localized: "All")
            case .docs: String(localized: "Documents")
            case .sheets: String(localized: "Spreadsheets")
            case .slides: String(localized: "Presentations")
            case .pdf: String(localized: "PDFs")
            case .pictures: String(localized: "Pictures")
            case .other: String(localized: "Other")
            }
        }
        static func of(_ name: String) -> Kind {
            switch (name as NSString).pathExtension.lowercased() {
            case "doc", "docx", "odt", "rtf", "txt", "pages", "md": .docs
            case "xls", "xlsx", "ods", "csv", "numbers": .sheets
            case "ppt", "pptx", "odp", "key": .slides
            case "pdf": .pdf
            case "png", "jpg", "jpeg", "gif", "webp", "heic", "svg", "tif", "tiff": .pictures
            default: .other
            }
        }
        var icon: String {
            switch self {
            case .docs: "doc.text"
            case .sheets: "tablecells"
            case .slides: "rectangle.on.rectangle"
            case .pdf: "doc.richtext"
            case .pictures: "photo"
            default: "doc"
            }
        }
    }

    struct Entry: Identifiable, Hashable {
        let name: String
        let message: Summary
        var id: String { message.id + "\u{1}" + name }
    }

    @State private var messages: [Summary] = []
    @State private var more = false
    @State private var loading = false
    @State private var failed: String?
    @State private var kind = Kind.all
    @State private var query = ""
    @State private var fetching: String?
    @State private var preview: URL?
    @State private var reading: Summary?
    @State private var attachedFile: Attachment?

    private var entries: [Entry] {
        var seen = Set<String>()
        var out: [Entry] = []
        for m in messages where !["trash", "junk"].contains(m.mailboxRole) {
            for name in m.files ?? [] {
                let e = Entry(name: name, message: m)
                if seen.insert(e.id).inserted { out.append(e) }
            }
        }
        let words = query.trimmingCharacters(in: .whitespaces).lowercased()
        return out.filter { e in
            (kind == .all || Kind.of(e.name) == kind) &&
            (words.isEmpty || "\(e.name) \(e.message.sender) \(e.message.from?.first?.email ?? "") \(e.message.subject)".lowercased().contains(words))
        }
    }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Picker("Kind", selection: $kind) {
                        ForEach(Kind.allCases) { Text($0.title).tag($0) }
                    }
                    .pickerStyle(.menu)
                }
                ForEach(entries) { e in
                    Button { open(e) } label: { row(e) }
                        .buttonStyle(.plain)
                        .contextMenu {
                            Button("Show Email", systemImage: "envelope") { reading = e.message }
                            if !model.picker.isEmpty {
                                Button(String(localized: "Save to \(model.picker)"), systemImage: "folder.badge.plus") { saveToPicker(e) }
                            }
                        }
                        .swipeActions {
                            Button("Show Email", systemImage: "envelope") { reading = e.message }.tint(.accentColor)
                        }
                }
                if more && !loading {
                    Button("Load More") { Task { await load(next: true) } }
                }
            }
            .overlay {
                if loading && messages.isEmpty {
                    ProgressView()
                } else if let failed, messages.isEmpty {
                    ContentUnavailableView("Couldn’t Load Files", systemImage: "exclamationmark.triangle", description: Text(failed))
                } else if !loading && entries.isEmpty {
                    ContentUnavailableView("No Files", systemImage: "paperclip")
                }
            }
            .searchable(text: $query, prompt: Text("Search Files"))
            .navigationTitle("Files")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .task { await load() }
            .refreshable { await load() }
            .quickLookPreview($preview)
            .sheet(item: $attachedFile) { AttachedMessageView(file: $0) }
            .sheet(item: $reading) { s in
                NavigationStack {
                    ReaderView(summary: s)
                        .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Done") { reading = nil } } }
                }
            }
        }
    }

    private func row(_ e: Entry) -> some View {
        HStack(spacing: 12) {
            Image(systemName: Kind.of(e.name).icon)
                .font(.title3)
                .foregroundStyle(.tint)
                .frame(width: 32)
            VStack(alignment: .leading, spacing: 2) {
                Text(e.name).font(.subheadline.weight(.semibold)).lineLimit(1).truncationMode(.middle)
                Text("\(e.message.sender) · \(e.message.date.formatted(date: .abbreviated, time: .omitted))")
                    .font(.caption).foregroundStyle(.secondary).lineLimit(1)
                Text(e.message.subject.isEmpty ? String(localized: "(no subject)") : e.message.subject)
                    .font(.caption).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer(minLength: 0)
            if fetching == e.id { ProgressView().controlSize(.small) }
        }
        .contentShape(Rectangle())
    }

    private func load(next: Bool = false) async {
        guard let api = model.api else { return }
        loading = true
        defer { loading = false }
        do {
            let res = try await api.messages(in: .role("all"), offset: next ? messages.count : 0, filter: .attachments)
            let page = res.messages ?? []
            messages = next ? messages + page : page
            more = page.count >= 50
            failed = nil
        } catch {
            failed = error.localizedDescription
        }
    }

    /// The file itself, from its message.
    private func attachment(_ e: Entry) async throws -> Attachment {
        guard let api = model.api else { throw URLError(.notConnectedToInternet) }
        let m = try await api.message(e.message.id)
        let files = m.attachments ?? []
        guard let a = files.first(where: { $0.name == e.name && !($0.inline && !($0.cid ?? "").isEmpty) }) ?? files.first(where: { $0.name == e.name }) else {
            throw URLError(.fileDoesNotExist)
        }
        return a
    }

    private func open(_ e: Entry) {
        guard let api = model.api else { return }
        fetching = e.id
        Task {
            defer { fetching = nil }
            do {
                let a = try await attachment(e)
                if AttachedMessageView.opens(a) { attachedFile = a } else { preview = try await api.download(a) }
            } catch {
                failed = error.localizedDescription
            }
        }
    }

    private func saveToPicker(_ e: Entry) {
        guard let api = model.api else { return }
        Task {
            if let a = try? await attachment(e), let url = try? await api.handOff(message: e.message.id, part: a.id, mode: "save") {
                openURL(url)
            }
        }
    }
}

/// A message attached to another (an .eml file, as "forward as attachment"
/// sends it), read in Petrel instead of only in Quick Look, as Gmail does.
struct AttachedMessageView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var scheme
    let file: Attachment
    @State private var message: PetrelAPI.AttachedMessage?
    @State private var failed = false
    @State private var remote = false
    @State private var height: CGFloat = 60
    @State private var preview: URL?
    @State private var fetching: String?

    /// Whether the file is a message this view opens (not one inside an
    /// encrypted message, which the server reads another way).
    static func opens(_ file: Attachment) -> Bool {
        (file.type.lowercased() == "message/rfc822" || file.name.lowercased().hasSuffix(".eml")) && !file.url.contains("pgp=")
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    if let message {
                        Text(message.subject.isEmpty ? String(localized: "(no subject)") : message.subject)
                            .font(.title2.bold())
                            .textSelection(.enabled)
                        VStack(alignment: .leading, spacing: 4) {
                            row("From", message.from)
                            row("To", message.to)
                            row("Cc", message.cc)
                            if let date = message.date, date.timeIntervalSince1970 > 0 {
                                Text(date.formatted(date: .abbreviated, time: .shortened))
                                    .font(.subheadline).foregroundStyle(.secondary)
                            }
                        }
                        Divider()
                        if message.body.hasRemote && !remote {
                            Button("Load Remote Images", systemImage: "photo") { remote = true }
                                .font(.subheadline)
                        }
                        if let server = model.server {
                            MessageBodyView(html: message.body.html, server: server, remote: remote, invert: scheme == .dark && !message.body.plain, height: $height)
                                .frame(height: height)
                        }
                        let files = (message.attachments ?? []).filter { !$0.inline }
                        if !files.isEmpty {
                            Text("Attachments").font(.subheadline.bold())
                            ForEach(files) { f in
                                Button { open(f) } label: {
                                    HStack {
                                        Label("\(f.name) · \(ByteCountFormatter.string(fromByteCount: f.size, countStyle: .file))", systemImage: "paperclip")
                                        if fetching == f.id { ProgressView().controlSize(.small) }
                                    }
                                }
                                .buttonStyle(.borderless)
                                .disabled(fetching != nil)
                            }
                        }
                    } else if failed {
                        ContentUnavailableView("Can’t Open This Message", systemImage: "envelope.badge", description: Text("Open it with Quick Look or in another mail app instead."))
                        Button("Open with Quick Look", systemImage: "eye") { quickLook(file) }
                            .frame(maxWidth: .infinity)
                    } else {
                        ProgressView().frame(maxWidth: .infinity, minHeight: 200)
                    }
                }
                .padding()
            }
            .navigationTitle(file.name)
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Done") { dismiss() }
                }
                ToolbarItem(placement: .primaryAction) {
                    Button("Share", systemImage: "square.and.arrow.up") { quickLook(file) }
                }
            }
            .quickLookPreview($preview)
            .task {
                guard let api = model.api else { failed = true; return }
                do { message = try await api.attached(file) } catch { failed = true }
            }
        }
    }

    @ViewBuilder
    private func row(_ label: LocalizedStringKey, _ people: [Address]?) -> some View {
        if let people, !people.isEmpty {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(label).foregroundStyle(.secondary)
                Text(people.map { a in (a.name ?? "").isEmpty ? a.email : "\(a.name ?? "") <\(a.email)>" }.joined(separator: ", "))
                    .textSelection(.enabled)
            }
            .font(.subheadline)
        }
    }

    private func open(_ f: Attachment) {
        quickLook(f)
    }

    private func quickLook(_ f: Attachment) {
        guard let api = model.api else { return }
        fetching = f.id
        Task {
            preview = try? await api.download(f)
            fetching = nil
        }
    }
}

/// An earlier message of the conversation: a line with its sender, date
/// and start, which opens to the whole message.
struct EarlierMessage: View {
    @Environment(\.colorScheme) private var scheme
    @Environment(MailModel.self) private var model
    let summary: Summary
    @Binding var open: Bool
    @State private var message: Message?
    @State private var height: CGFloat = 40
    @State private var failed = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button {
                withAnimation(.snappy) { open.toggle() }
            } label: {
                HStack(alignment: .firstTextBaseline) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(summary.sender).font(.subheadline.weight(.semibold))
                        if !open {
                            Text(summary.preview).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                        }
                    }
                    Spacer()
                    Text(summary.date, format: .dateTime.day().month(.abbreviated).hour().minute())
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint(open ? "" : String(localized: "Shows the whole message"))
            if open {
                if let message, let server = model.server {
                    MessageBodyView(html: message.body.html, server: server, invert: scheme == .dark && !message.body.plain, height: $height)
                        .frame(height: height)
                } else if failed {
                    Text("Couldn’t open the message").font(.footnote).foregroundStyle(.secondary)
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
        }
        .task(id: open) {
            guard open, message == nil, let api = model.api else { return }
            message = api.savedMessage(summary.id)
            do { message = try await api.message(summary.id) } catch { failed = message == nil }
        }
    }
}

/// An invitation in a message: when and where, what clashes with it, and
/// the answer buttons, as the web reader shows it.
struct InviteCard: View {
    @Environment(MailModel.self) private var model
    let messageId: String
    let invite: Message.Invite
    @State private var status: String?
    @State private var busy = false

    private var ev: Message.Invite.Event { invite.event }
    private var cancelled: Bool { invite.method == "CANCEL" }

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            VStack(spacing: 0) {
                Text(ev.start, format: .dateTime.month(.abbreviated)).font(.caption2.weight(.semibold)).foregroundStyle(.red)
                Text(ev.start, format: .dateTime.day()).font(.title2.bold())
            }
            .frame(width: 48, height: 52)
            .background(.background, in: .rect(cornerRadius: 10))
            VStack(alignment: .leading, spacing: 3) {
                Text(cancelled ? "Event cancelled" : "Invitation").font(.caption.weight(.semibold)).foregroundStyle(.secondary)
                Text(ev.title).font(.headline).strikethrough(cancelled)
                Text(when).font(.subheadline)
                if let l = ev.location, !l.isEmpty { Label(l, systemImage: "mappin.and.ellipse").font(.subheadline) }
                if let o = ev.organizer { Text("Organizer: \(o.name ?? o.email)").font(.caption).foregroundStyle(.secondary) }
                if invite.method == "REQUEST", invite.checked == true {
                    if let c = invite.conflicts, !c.isEmpty {
                        Label("Clashes with \(c.joined(separator: ", "))", systemImage: "exclamationmark.triangle")
                            .font(.caption).foregroundStyle(.orange)
                    } else {
                        Label("You’re free then", systemImage: "checkmark.circle").font(.caption).foregroundStyle(.green)
                    }
                }
                if invite.method == "REQUEST" {
                    HStack {
                        answer("Accept", "accepted", "ACCEPTED")
                        answer("Maybe", "tentative", "TENTATIVE")
                        answer("Decline", "declined", "DECLINED")
                    }
                    .padding(.top, 6)
                    .disabled(busy)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(12)
        .background(.quaternary.opacity(0.5), in: .rect(cornerRadius: 14))
        .onAppear { status = invite.status }
    }

    private var when: String {
        if ev.allDay == true {
            // All-day dates come as midnight UTC.
            var style = Date.FormatStyle(date: .complete, time: .omitted)
            style.timeZone = TimeZone(identifier: "UTC")!
            return ev.start.formatted(style)
        }
        return "\(ev.start.formatted(date: .complete, time: .shortened)) – \(ev.end.formatted(date: .omitted, time: .shortened))"
    }

    @ViewBuilder private func answer(_ title: LocalizedStringKey, _ value: String, _ code: String) -> some View {
        if status == code {
            Button(title) { send(value, code) }.buttonStyle(.borderedProminent).controlSize(.small)
        } else {
            Button(title) { send(value, code) }.buttonStyle(.bordered).controlSize(.small)
        }
    }

    private func send(_ value: String, _ code: String) {
        guard let api = model.api else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                try await api.respond(messageId, part: invite.part, status: value)
                status = code
            } catch {
                model.error = error.localizedDescription
            }
        }
    }
}

/// A sender that looks like someone the user knows, or a new one: Gmail's
/// "Be careful with this message" and Outlook's first contact tip.
private struct CautionBanner: View {
    let caution: Message.Caution
    let email: String
    let junk: (() -> Void)?

    var body: some View {
        if caution.kind == "first" {
            Label("You don’t often get email from \(email).", systemImage: "person")
                .font(.caption)
                .foregroundStyle(.secondary)
        } else {
            let known = caution.known ?? ""
            let domain = email.split(separator: "@").last.map(String.init) ?? email
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.red)
                VStack(alignment: .leading, spacing: 6) {
                    Text("Be careful with this message.").bold()
                    switch caution.kind {
                    case "impersonation": Text("The name is that of your contact \(known), but this message comes from \(email).")
                    case "nameEmail": Text("The sender’s name shows \(known), but the message comes from \(email).")
                    default: Text("\(domain) looks like \(known), but it isn’t.")
                    }
                    if let junk {
                        Button("Move to Spam", systemImage: "xmark.bin", action: junk)
                            .buttonStyle(.bordered)
                            .tint(.red)
                    }
                }
            }
            .font(.footnote)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(.red.opacity(0.1), in: .rect(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.red.opacity(0.35)))
            .accessibilityElement(children: .contain)
        }
    }
}

/// Outlook's voting buttons: each sends a reply whose subject is the choice.
private struct VoteBar: View {
    @Environment(MailModel.self) private var model
    let message: Message
    let choices: [String]
    @State private var voted: String?
    @State private var sending = false
    @State private var failed: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(voted.map { String(localized: "You voted “\($0)”.") } ?? String(localized: "The sender asks you to vote."), systemImage: "checklist")
                .font(.footnote)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(choices, id: \.self) { c in
                        if voted == c {
                            Button(c) { vote(c) }.buttonStyle(.borderedProminent)
                        } else {
                            Button(c) { vote(c) }.buttonStyle(.bordered)
                        }
                    }
                }
            }
            .disabled(sending)
            if let failed { Text(failed).font(.caption).foregroundStyle(.red) }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.fill.tertiary, in: .rect(cornerRadius: 10))
    }

    private func vote(_ choice: String) {
        guard let api = model.api, let to = (message.replyTo?.first ?? message.from?.first)?.email else { return }
        sending = true
        failed = nil
        Task {
            defer { sending = false }
            do {
                let html = "<p>" + choice.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;") + "</p>"
                try await api.send(PetrelAPI.Outgoing(accountId: message.accountId, to: to, subject: choice + ": " + message.subject.trimmingCharacters(in: .whitespaces), html: html, text: choice, replyTo: message.id))
                voted = choice
            } catch {
                failed = error.localizedDescription
            }
        }
    }
}

/// How the recipients voted on a message I sent.
private struct PollCard: View {
    let poll: Message.Poll

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Label("Votes", systemImage: "checklist").font(.footnote.bold())
            ForEach(poll.choices, id: \.name) { c in
                let voters = c.voters ?? []
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(c.name).bold()
                    Text(voters.count, format: .number).monospacedDigit().foregroundStyle(.tint)
                    Text(voters.map(\.display).joined(separator: ", "))
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
                .font(.footnote)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.fill.tertiary, in: .rect(cornerRadius: 10))
    }
}

/// A message's OpenPGP, as the web shows it: read with the user's key,
/// waiting for the passphrase, or signed (and whether that holds).
struct PGPBanner: View {
    let info: PGPInfo
    let unlocked: () async -> Void
    @Environment(MailModel.self) private var model
    @State private var pass = ""
    @State private var error: String?
    @State private var busy = false

    private var bad: Bool { info.signature?.status == "bad" || (info.error != nil && !info.locked) }
    /// Red when something's wrong, green when read or signed as it should
    /// be, grey while it waits for the key or can't be checked.
    private var tint: Color {
        if bad { return .red }
        if info.locked || (!info.decrypted && info.signature?.status != "good") { return .gray }
        return .green
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if info.encrypted {
                Label {
                    Text(info.decrypted ? String(localized: "Encrypted message: read with your key.") : info.locked ? String(localized: "This message is encrypted. Unlock your key to read it.") : info.error ?? "")
                } icon: { Image(systemName: "lock.fill") }
            }
            if let sig = info.signature {
                Label {
                    switch sig.status {
                    case "good": Text("Signed by \(sig.email ?? "") and unchanged.")
                    case "unknown": Text("Signed with a key Petrel doesn’t have, so it can’t be checked.")
                    default: Text("The signature doesn’t match: the message was changed or forged.")
                    }
                } icon: {
                    Image(systemName: sig.status == "good" ? "checkmark.seal.fill" : sig.status == "unknown" ? "seal" : "xmark.seal.fill")
                }
            }
            if info.locked {
                HStack {
                    SecureField("Passphrase", text: $pass)
                        .textFieldStyle(.roundedBorder)
                        .onSubmit(unlock)
                    Button("Unlock", action: unlock)
                        .buttonStyle(.borderedProminent)
                        .disabled(pass.isEmpty || busy)
                }
                if let error {
                    Text(error).foregroundStyle(.red)
                }
            }
        }
        .font(.footnote)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(tint.opacity(0.1), in: .rect(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(tint.opacity(0.35)))
        .accessibilityElement(children: .contain)
    }

    private func unlock() {
        guard !pass.isEmpty else { return }
        busy = true
        Task {
            error = await model.unlockKeys(pass)
            if error == nil {
                pass = ""
                await unlocked()
            }
            busy = false
        }
    }
}
