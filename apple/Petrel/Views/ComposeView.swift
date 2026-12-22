import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// A new message, a reply or a forward, written in plain text.
struct ComposeView: View {
    enum Mode {
        case new
        case reply(Message)
        case replyAll(Message)
        case forward(Message)
        /// Forwarded whole, as an .eml attachment (Outlook's and Gmail's
        /// Forward as Attachment).
        case forwardAttached(Message)
        /// A saved draft, to finish.
        case draft(Message)
    }

    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    var mode: Mode = .new
    /// For a new message: who it goes to, such as a contact's address.
    var initialTo = ""
    /// For a reply: its text to start with, such as a suggested reply.
    var initialText = ""

    @State private var accountId = 0
    /// Who it's from in that mailbox: 0 for its default sender.
    @State private var identityId = 0
    /// The sender's signature goes below the text.
    @State private var signed = true
    /// Saved templates to insert, loaded on first showing.
    @State private var templates: [Template] = []
    /// The mailbox last written from: new messages start there.
    @State private var to = ""
    @State private var cc = ""
    @State private var bcc = ""
    @State private var showCc = false
    @State private var subject = ""
    @State private var text = ""
    @State private var sending = false
    @State private var error: String?
    /// OpenPGP: encrypted for everyone on it and me; signed with my key.
    @State private var encrypt = false
    @State private var sign = false
    /// Signing waits for the key's passphrase.
    @State private var askPass = false
    @State private var pass = ""
    /// Files to go along: uploading (upload nil), uploaded, or failed.
    @State private var files: [Pending] = []
    @State private var photos: [PhotosPickerItem] = []
    @State private var importing = false
    /// Picking in the file picker (keel Office) in the browser: the token
    /// the files come back with.
    @State private var pickToken: String?
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openURL) private var openPicker
    @State private var scanning = false
    @State private var sharingTimes = false
    @State private var helping = false
    /// Save as Template: the name being typed, while asked.
    @State private var templateName: String?
    /// The text mentions a file, but none is attached: asks first.
    @State private var forgot = false
    /// Send later: when, once picked; the custom time's sheet.
    @State private var sendAt: Date?
    /// Send & Archive: the conversation answered leaves the inbox once sent.
    @State private var archiveAfter = false
    @State private var picking = false
    @State private var pickedAt = Calendar.current.date(byAdding: .hour, value: 1, to: .now) ?? .now
    /// A reply quotes the message it answers below the text.
    @State private var quote = true
    /// Days to wait for a reply before a reminder; 0: none.
    @State private var followUp = 0
    /// Sent as high importance, as Outlook marks it.
    @State private var important = false
    /// Asks the recipient for a read receipt.
    @State private var receipt = false
    /// One copy to each recipient, with @firstname and the like filled in.
    @State private var separately = false
    /// Voting buttons: the choices, separated by ";", or "" for none.
    @State private var vote = ""
    /// Cancel with something written: keep it as a draft, or not.
    @State private var leaving = false
    /// The draft this message replaces when saved or sent.
    @State private var draftId = ""
    /// Autosave: the draft now in Drafts is one this window saved, and
    /// what it held then.
    @State private var autoSaved = false
    @State private var lastSaved = ""
    /// The message as it opened: a reply nobody typed in goes without asking.
    @State private var opened = ""
    /// A draft's own attachments, which go along again.
    @State private var kept: [Attachment] = []
    /// Address suggestions for the field being typed in.
    enum Field { case to, cc, bcc, body }
    @FocusState private var focus: Field?
    @State private var suggestions: [PetrelAPI.Suggestion] = []
    @State private var suggestTask: Task<Void, Never>?

    struct Pending: Identifiable {
        let id = UUID()
        let name: String
        let size: Int64
        var upload: PetrelAPI.Upload?
        var failed: String?
    }
    private static let maxUpload: Int64 = 25 << 20

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    // As Mail lays a message out: labelled lines, then the text.
                    line("To:") {
                        TextField("", text: $to)
                            .autocorrectionDisabled()
                            #if os(iOS)
                            .textInputAutocapitalization(.never)
                            .keyboardType(.emailAddress)
                            #endif
                            .focused($focus, equals: .to)
                    }
                    if focus == .to { suggestionList }
                    if showCc {
                        line("Cc:") {
                            TextField("", text: $cc)
                                .autocorrectionDisabled()
                                #if os(iOS)
                                .textInputAutocapitalization(.never)
                                .keyboardType(.emailAddress)
                                #endif
                                .focused($focus, equals: .cc)
                        }
                        if focus == .cc { suggestionList }
                        line("Bcc:") {
                            TextField("", text: $bcc)
                                .autocorrectionDisabled()
                                #if os(iOS)
                                .textInputAutocapitalization(.never)
                                .keyboardType(.emailAddress)
                                #endif
                                .focused($focus, equals: .bcc)
                        }
                        if focus == .bcc { suggestionList }
                        line("From:") {
                            if senders.count > 1 {
                                Picker("", selection: sender) {
                                    ForEach(senders, id: \.self) { s in Text(s.label).tag(s) }
                                }
                                .labelsHidden()
                                .pickerStyle(.menu)
                                .fixedSize()
                                Spacer(minLength: 0)
                            } else {
                                Text(sender.wrappedValue.label).foregroundStyle(.secondary).lineLimit(1)
                            }
                        }
                    } else {
                        Button {
                            showCc = true
                            focus = .cc
                        } label: {
                            line(senders.count > 1 ? "Cc/Bcc, From:" : "Cc/Bcc:") {
                                Text(senders.count > 1 ? sender.wrappedValue.label : "")
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .contentShape(.rect)
                        }
                        .buttonStyle(.plain)
                    }
                    if separately { SeparatelyNote(blocked: !(cc + bcc).trimmingCharacters(in: .whitespaces).isEmpty) { insertField($0) } }
                    line("Subject:") {
                        TextField("", text: $subject)
                    }
                    if !kept.isEmpty || !files.isEmpty {
                        attachmentList
                        Divider().padding(.leading)
                    }
                    TextEditor(text: $text)
                        .focused($focus, equals: .body)
                        .scrollDisabled(true)
                        .scrollContentBackground(.hidden)
                        .frame(minHeight: 240)
                        .padding(.horizontal, 11)
                    VStack(alignment: .leading, spacing: 8) {
                        if signed, let sig = signature, !sig.isEmpty {
                            Text(Self.text(of: sig))
                                .foregroundStyle(.secondary)
                                .lineLimit(6)
                        }
                        if case .forwardAttached(let m) = mode {
                            Label(String(localized: "“\(Self.bare(m.subject).isEmpty ? String(localized: "(no subject)") : Self.bare(m.subject))” goes along as an attachment."), systemImage: "paperclip")
                                .font(.footnote).foregroundStyle(.secondary)
                        }
                        if case .forward(let m) = mode {
                            Text(forwardNote(m)).font(.footnote).foregroundStyle(.secondary)
                        }
                        if let m = answered, quote {
                            Label("\(m.sender)’s message is quoted below", systemImage: "quote.opening")
                                .font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                    .padding(.horizontal)
                    .padding(.bottom, 24)
                }
            }
            .scrollDismissesKeyboard(.interactively)
            .background(Color.platformBackground)
            .toolbar {
                ToolbarItemGroup(placement: Self.barPlacement) { composeTools }
                #if os(iOS)
                // Over the keyboard too, where the bottom bar can't be seen.
                ToolbarItemGroup(placement: .keyboard) {
                    composeTools
                    Spacer()
                }
                #endif
            }
            .navigationTitle(title)
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { if written { leaving = true } else { dismiss() } }
                        .confirmationDialog("Save this message as a draft?", isPresented: $leaving, titleVisibility: .visible) {
                            Button("Save Draft") { saveDraft() }
                            if autoSaved {
                                Button("Delete Draft", role: .destructive) { deleteDraft() }
                            } else {
                                Button(draftId.isEmpty ? "Delete" : "Discard Changes", role: .destructive) { dismiss() }
                            }
                            Button("Keep Writing", role: .cancel) {}
                        }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if sending {
                        ProgressView()
                    } else {
                        Menu {
                            Section("Send Later") {
                                ForEach(Self.presets(), id: \.0) { name, at in
                                    Button { later(at) } label: {
                                        Text(name)
                                        Text(at.formatted(.dateTime.weekday().hour().minute()))
                                    }
                                }
                                Button("Pick Date & Time…", systemImage: "calendar") { picking = true }
                            }
                            if let m = answered, !inboxThread(m).isEmpty {
                                Button("Send & Archive", systemImage: "archivebox") {
                                    sendAt = nil
                                    archiveAfter = true
                                    trySend()
                                }
                            }
                            if !model.pgpKeys.isEmpty {
                                Toggle("Encrypt (OpenPGP)", systemImage: "lock", isOn: $encrypt)
                                Toggle("Sign (OpenPGP)", systemImage: "signature", isOn: $sign)
                            }
                            Toggle("High Importance", systemImage: "exclamationmark", isOn: $important)
                            Toggle("Request Read Receipt", systemImage: "checkmark.message", isOn: $receipt)
                            Toggle("Send Separately", systemImage: "person.2", isOn: $separately)
                            Picker("Voting Buttons", systemImage: "checklist", selection: $vote) {
                                Text("Off").tag("")
                                ForEach([String(localized: "Yes; No"), String(localized: "Yes; No; Maybe"), String(localized: "Approve; Reject")], id: \.self) { Text($0).tag($0) }
                            }
                            Picker("Remind If No Reply", systemImage: "bell", selection: $followUp) {
                                Text("Off").tag(0)
                                Text("After 1 Day").tag(1)
                                Text("After 3 Days").tag(3)
                                Text("After 7 Days").tag(7)
                            }
                        } label: {
                            Label("Send", systemImage: followUp > 0 || important ? "paperplane.circle.fill" : "paperplane.fill")
                        } primaryAction: {
                            sendAt = nil
                            trySend()
                        }
                        .disabled(to.trimmingCharacters(in: .whitespaces).isEmpty || files.contains { $0.upload == nil && $0.failed == nil })
                    }
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 560, minHeight: 480)
        #endif
        .sheet(isPresented: $helping) {
            HelpMeWriteView(me: model.accounts.first(where: { $0.id == accountId })?.displayName ?? "", reply: answered, draft: text) { subj, body in
                text = body + "\n"
                if subject.trimmingCharacters(in: .whitespaces).isEmpty, !subj.isEmpty { subject = subj }
            }
        }
        .sheet(isPresented: $sharingTimes) {
            AvailabilityView { block in
                // After what is written so far; signature and quote stay apart.
                let t = text.trimmingCharacters(in: .whitespacesAndNewlines)
                text = t.isEmpty ? block + "\n\n" : text.replacingOccurrences(of: "\\s+$", with: "", options: .regularExpression) + "\n\n" + block + "\n"
            }
        }
        .sheet(isPresented: $picking) {
            NavigationStack {
                Form {
                    DatePicker("Send at", selection: $pickedAt, in: Date.now..., displayedComponents: [.date, .hourAndMinute])
                        .datePickerStyle(.graphical)
                }
                .navigationTitle("Send Later")
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) { Button("Cancel") { picking = false } }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Schedule") {
                            picking = false
                            later(pickedAt)
                        }
                        .disabled(pickedAt <= .now)
                    }
                }
            }
            #if os(macOS)
            .frame(minWidth: 380, minHeight: 440)
            #endif
        }
        .onAppear {
            fill()
            lastSaved = fingerprint
            opened = fingerprint
        }
        // As Gmail and Outlook do: a pause in writing keeps it in Drafts.
        .task(id: fingerprint) { await autosave() }
        .task {
            // As in Mail: the cursor where typing starts, the body once the
            // recipients are known. A sheet takes focus only once it is up.
            try? await Task.sleep(for: .milliseconds(450))
            if focus == nil { focus = to.isEmpty ? .to : .body }
        }
        .task { templates = (try? await model.api?.templates()) ?? [] }
        // What went wrong, in front: text at the end of the message hid
        // behind the bar and the keyboard.
        .alert(error ?? "", isPresented: Binding(get: { error != nil }, set: { if !$0 { error = nil } })) {
            Button("OK", role: .cancel) { error = nil }
        }
        .alert("Unlock your key to sign.", isPresented: $askPass) {
            SecureField("Passphrase", text: $pass)
            Button("Cancel", role: .cancel) { pass = "" }
            Button("Unlock") {
                let p = pass
                pass = ""
                Task {
                    if let e = await model.unlockKeys(p) { error = e } else { trySend() }
                }
            }
        }
        .alert("Save as Template", isPresented: Binding(get: { templateName != nil }, set: { if !$0 { templateName = nil } })) {
            TextField("Name", text: Binding(get: { templateName ?? "" }, set: { templateName = $0 }))
            Button("Cancel", role: .cancel) { templateName = nil }
            Button("Save") { saveTemplate() }
        } message: {
            Text("The subject and text, to insert into other messages. A template of the same name is replaced.")
        }
        // Back from the browser, where the file picker was.
        .onChange(of: scenePhase) { _, phase in if phase == .active { takePicked() } }
        .onReceive(NotificationCenter.default.publisher(for: .petrelPicked)) { _ in takePicked() }
        .onChange(of: to) { if focus == .to { suggest(for: to) } }
        .onChange(of: cc) { if focus == .cc { suggest(for: cc) } }
        .onChange(of: bcc) { if focus == .bcc { suggest(for: bcc) } }
        .onChange(of: focus) { suggestions = [] }
        .onChange(of: text) { if focus == .body { mentionCheck() } }
        .safeAreaInset(edge: .bottom) {
            // @mentions, as in Outlook: people for the word after @.
            if focus == .body, !suggestions.isEmpty {
                VStack(alignment: .leading, spacing: 10) { suggestionRows }
                    .padding(.horizontal).padding(.vertical, 10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(.bar)
            }
        }
        #if os(iOS)
        .fullScreenCover(isPresented: $scanning) {
            DocumentScanner { pdf in
                scanning = false
                if let pdf { add(name: Self.scanName(), type: "application/pdf", data: pdf) }
            }
            .ignoresSafeArea()
        }
        #endif
        .fileImporter(isPresented: $importing, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            guard case .success(let urls) = result else { return }
            for url in urls {
                let scoped = url.startAccessingSecurityScopedResource()
                let data = try? Data(contentsOf: url)
                if scoped { url.stopAccessingSecurityScopedResource() }
                let type = UTType(filenameExtension: url.pathExtension)?.preferredMIMEType ?? "application/octet-stream"
                add(name: url.lastPathComponent, type: type, data: data)
            }
        }
        .onChange(of: photos) {
            let items = photos
            photos = []
            for (i, item) in items.enumerated() {
                Task {
                    let data = try? await item.loadTransferable(type: Data.self)
                    let kind = item.supportedContentTypes.first
                    let ext = kind?.preferredFilenameExtension ?? "jpg"
                    let stamp = Date.now.formatted(.iso8601.year().month().day())
                    add(name: "Photo \(stamp)\(items.count > 1 ? "-\(i + 1)" : "").\(ext)", type: kind?.preferredMIMEType ?? "image/jpeg", data: data)
                }
            }
        }
        .confirmationDialog("You mention an attachment, but nothing is attached.", isPresented: $forgot, titleVisibility: .visible) {
            Button("Attach a File") { importing = true }
            Button("Send Without") { send() }
            Button("Cancel", role: .cancel) {}
        }
    }

    /// Puts a merge field at the end of the text.
    private func insertField(_ field: String) {
        if !text.isEmpty, !text.hasSuffix(" "), !text.hasSuffix("\n") { text += " " }
        text += "@" + field
        focus = .body
    }

    @ViewBuilder
    /// One header line as Mail draws it: a grey label, the field, a rule.
    private func line<Content: View>(_ label: LocalizedStringKey, @ViewBuilder content: () -> Content) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 6) {
                Text(label).foregroundStyle(.secondary)
                content()
            }
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .padding(.horizontal)
            Divider().padding(.leading)
        }
    }

    private var suggestionList: some View {
        VStack(alignment: .leading, spacing: 0) {
            suggestionRows
                .padding(.horizontal)
                .padding(.vertical, 6)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.quaternary.opacity(0.4))
    }

    /// The files going along, as chips under the header.
    private var attachmentList: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(kept) { a in
                    chip(a.name, detail: ByteCountFormatter.string(fromByteCount: a.size, countStyle: .file), failed: false, busy: false) {
                        kept.removeAll { $0.id == a.id }
                    }
                }
                ForEach(files) { f in
                    chip(f.name, detail: f.failed ?? ByteCountFormatter.string(fromByteCount: f.size, countStyle: .file), failed: f.failed != nil, busy: f.upload == nil && f.failed == nil) {
                        files.removeAll { $0.id == f.id }
                    }
                }
            }
            .padding(.horizontal)
            .padding(.vertical, 8)
        }
    }

    private func chip(_ name: String, detail: String, failed: Bool, busy: Bool, remove: @escaping () -> Void) -> some View {
        HStack(spacing: 8) {
            if busy {
                ProgressView().controlSize(.small)
            } else {
                Image(systemName: failed ? "exclamationmark.triangle" : "doc")
                    .foregroundStyle(failed ? Color.red : Color.secondary)
            }
            VStack(alignment: .leading, spacing: 1) {
                Text(name).font(.subheadline).lineLimit(1).truncationMode(.middle)
                Text(detail).font(.caption2).foregroundStyle(failed ? Color.red : Color.secondary).lineLimit(1)
            }
            .frame(maxWidth: 180, alignment: .leading)
            Button("Remove", systemImage: "xmark.circle.fill", action: remove)
                .labelStyle(.iconOnly).foregroundStyle(.secondary).buttonStyle(.borderless)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(.quaternary.opacity(0.5), in: .rect(cornerRadius: 10))
    }

    /// Attach, insert a template, signature and quote: the bar under the
    /// message, and over the keyboard while typing.
    @ViewBuilder private var composeTools: some View {
        PhotosPicker(selection: $photos, matching: .any(of: [.images, .videos])) {
            Label("Photo or Video", systemImage: "photo")
        }
        Button("File", systemImage: "paperclip") { importing = true }
        if !model.picker.isEmpty {
            Button(String(localized: "Attach from \(model.picker)"), systemImage: "folder") { pickInFiles() }
        }
        #if os(iOS)
        if DocumentScanner.available {
            Button("Scan Document", systemImage: "doc.viewfinder") { scanning = true }
        }
        #endif
        if MailSummary.available {
            Button("Help Me Write", systemImage: "sparkles") { helping = true }
        }
        Button("Share Availability", systemImage: "calendar.badge.clock") { sharingTimes = true }
        Menu {
            ForEach(templates) { tpl in
                Button(tpl.name) { insert(tpl) }
            }
            if !templates.isEmpty { Divider() }
            Button("Save as Template…", systemImage: "square.and.arrow.down") { templateName = subject }
                .disabled(text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        } label: {
            Label("Templates", systemImage: "text.badge.plus")
        }
        if (signature?.isEmpty == false) || answered != nil {
            Menu {
                if let sig = signature, !sig.isEmpty {
                    Toggle("Signature", systemImage: "signature", isOn: $signed)
                }
                if let m = answered {
                    Toggle("Quote \(m.sender)’s Message", systemImage: "quote.opening", isOn: $quote)
                }
            } label: {
                Label("Options", systemImage: "ellipsis.circle")
            }
        }
    }

    private static var barPlacement: ToolbarItemPlacement {
        #if os(iOS)
        .bottomBar
        #else
        .automatic
        #endif
    }

    private var suggestionRows: some View {
        ForEach(suggestions) { s in
            Button {
                choose(s)
            } label: {
                HStack {
                    Image(systemName: s.members == nil ? "person.crop.circle" : "person.2.fill")
                        .foregroundStyle(Color.accentColor)
                    VStack(alignment: .leading) {
                        Text(s.members == nil ? (s.name?.isEmpty == false ? s.name! : s.email) : (s.name ?? ""))
                            .foregroundStyle(.primary)
                        Text(s.members.map { $0.count == 1 ? String(localized: "Group · 1 person") : String(localized: "Group · \($0.count) people") } ?? (s.name?.isEmpty == false ? s.email : ""))
                            .font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
            .buttonStyle(.plain)
        }
    }

    /// The word being typed: what follows the last comma.
    private static func term(_ field: String) -> String {
        (field.split(separator: ",", omittingEmptySubsequences: false).last.map(String.init) ?? "").trimmingCharacters(in: .whitespaces)
    }

    private func suggest(for field: String) {
        suggestTask?.cancel()
        let q = Self.term(field)
        guard !q.isEmpty, let api = model.api else { suggestions = []; return }
        suggestTask = Task {
            try? await Task.sleep(for: .milliseconds(150))
            guard !Task.isCancelled, let found = try? await api.suggest(q), !Task.isCancelled else { return }
            let have = field.lowercased()
            suggestions = Array(found.filter { $0.members != nil || !have.contains($0.email.lowercased() + ",") }.prefix(5))
        }
    }

    /// The name typed after an @ at the end of the text, if any.
    private static func mentionTerm(_ text: String) -> String? {
        guard let r = text.range(of: #"(?:^|\s)@([\p{L}\p{N}._-]{1,40})$"#, options: .regularExpression) else { return nil }
        return String(text[r].drop { $0 != "@" }.dropFirst())
    }

    private func mentionCheck() {
        suggestTask?.cancel()
        guard let q = Self.mentionTerm(text), let api = model.api else { suggestions = []; return }
        suggestTask = Task {
            try? await Task.sleep(for: .milliseconds(150))
            guard !Task.isCancelled, let found = try? await api.suggest(q), !Task.isCancelled else { return }
            suggestions = Array(found.filter { $0.members == nil }.prefix(4))
        }
    }

    /// Writes the person's name for the @word, and adds them to To
    /// unless they get the message already.
    private func mention(_ s: PetrelAPI.Suggestion) {
        guard let q = Self.mentionTerm(text) else { return }
        let name = s.name?.isEmpty == false ? s.name! : s.email
        text = String(text.dropLast(q.count)) + name + " "
        let on = [to, cc].joined(separator: ",").lowercased()
        if !on.contains(s.email.lowercased()) {
            let clean = name.replacingOccurrences(of: #"[",<>]"#, with: "", options: .regularExpression)
            let head = to.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: #"[,;]\s*$"#, with: "", options: .regularExpression)
            to = (head.isEmpty ? "" : head + ", ") + (clean == s.email ? s.email : "\(clean) <\(s.email)>") + ", "
        }
        suggestTask?.cancel()
        suggestions = []
    }

    /// Puts a person, or a group's members not yet there, in place of the word typed.
    private func choose(_ s: PetrelAPI.Suggestion) {
        if focus == .body { return mention(s) }
        let field = focus == .cc ? cc : focus == .bcc ? bcc : to
        var parts = field.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        if !parts.isEmpty { parts.removeLast() }
        let have = parts.joined(separator: ",").lowercased()
        let people = s.members ?? [Address(name: s.name, email: s.email)]
        for p in people where s.members == nil || !have.contains(p.email.lowercased()) {
            let name = (p.name ?? "").replacingOccurrences(of: #"[",<>]"#, with: "", options: .regularExpression)
            parts.append(name.isEmpty ? p.email : "\(name) <\(p.email)>")
        }
        let joined = parts.joined(separator: ", ") + ", "
        if focus == .cc { cc = joined } else if focus == .bcc { bcc = joined } else { to = joined }
        suggestTask?.cancel()
        suggestions = []
    }

    /// "Scan 22.12.2026 13:20.pdf", in the user's own date format.
    static func scanName() -> String {
        let f = Date.now.formatted(date: .numeric, time: .shortened).replacingOccurrences(of: "/", with: "-").replacingOccurrences(of: ":", with: ".")
        return String(localized: "Scan") + " " + f + ".pdf"
    }

    /// Opens the file picker (keel Office) in the browser, where the user
    /// is signed in there; what's picked comes back as uploads.
    private func pickInFiles() {
        guard let api = model.api else { return }
        Task {
            do {
                let (url, token) = try await api.pickFromFiles()
                pickToken = token
                openPicker(url)
            } catch {
                self.error = error.localizedDescription
            }
        }
    }

    /// Takes what the browser picked, if it has: files attach, links go
    /// into the text, as the web app puts them in.
    private func takePicked() {
        guard let token = pickToken, let api = model.api else { return }
        Task {
            // The browser may still be passing the last file on.
            for _ in 0..<4 {
                do {
                    let p = try await api.picked(token)
                    if p.done {
                        pickToken = nil
                        for f in p.files { files.append(Pending(name: f.name, size: f.size, upload: f)) }
                        if !p.links.isEmpty {
                            let lines = p.links.map { "\($0.name): \($0.url)" }.joined(separator: "\n")
                            text += (text.isEmpty || text.hasSuffix("\n") ? "" : "\n") + lines + "\n"
                        }
                        return
                    }
                } catch {
                    pickToken = nil // gone or expired
                    return
                }
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    /// Starts uploading a picked file; it shows in the list right away.
    private func add(name: String, type: String, data: Data?) {
        guard let data else {
            files.append(Pending(name: name, size: 0, failed: String(localized: "Couldn’t read the file")))
            return
        }
        var p = Pending(name: name, size: Int64(data.count))
        if p.size > Self.maxUpload {
            p.failed = String(localized: "Larger than 25 MB")
            files.append(p)
            return
        }
        files.append(p)
        let id = p.id
        Task {
            do {
                let up = try await model.api?.upload(name: name, type: type, data: data)
                if let i = files.firstIndex(where: { $0.id == id }) { files[i].upload = up; if up == nil { files[i].failed = String(localized: "Not signed in") } }
            } catch {
                if let i = files.firstIndex(where: { $0.id == id }) { files[i].failed = error.localizedDescription }
            }
        }
    }

    private static let fileWords = try! Regex(#"(?i)(^|[^\p{L}])(anbei|anhang|angehängt|beigefügt|beiliegend|attached|attachments?|enclosed)(?!\p{L})"#)

    /// Asks first when the text mentions a file but none goes along.
    private func trySend() {
        if sign && !model.pgpUnlocked {
            askPass = true
            return
        }
        if encrypt {
            // Everyone needs a key, or it can't be encrypted for them.
            let emails = [to, cc, bcc].joined(separator: ",").split(whereSeparator: { $0 == "," || $0 == ";" }).map {
                var e = $0.trimmingCharacters(in: .whitespaces).lowercased()
                if let open = e.lastIndex(of: "<"), let close = e.lastIndex(of: ">"), open < close { e = String(e[e.index(after: open)..<close]) }
                return e
            }.filter { $0.contains("@") }
            if !emails.isEmpty, let api = model.api {
                sending = true
                Task {
                    let has = (try? await api.recipientKeys(emails)) ?? [:]
                    sending = false
                    let missing = emails.filter { has[$0] != true }
                    if missing.isEmpty {
                        trySendChecked()
                    } else {
                        error = String(localized: "No OpenPGP key for \(missing.joined(separator: ", ")). Add one under Settings → Encryption on the web, or send without encryption.")
                    }
                }
                return
            }
        }
        trySendChecked()
    }

    private func trySendChecked() {
        let forwarding = {
            if case .forward(let m) = mode { return !forwardedFiles(m).isEmpty }
            if case .forwardAttached = mode { return true }
            return false
        }()
        if files.allSatisfy({ $0.upload == nil }) && kept.isEmpty && !forwarding && "\(subject)\n\(text)".contains(Self.fileWords) {
            forgot = true
        } else {
            send()
        }
    }

    /// Puts a template's text in, after what's written; its subject too
    /// when there is none yet.
    private func saveTemplate() {
        let name = (templateName ?? "").trimmingCharacters(in: .whitespaces)
        templateName = nil
        guard !name.isEmpty, let api = model.api else { return }
        let body = text.trimmingCharacters(in: .whitespacesAndNewlines)
        Task {
            do {
                let saved = try await api.saveTemplate(name: name, subject: subject, html: SignatureEditor.html(body))
                templates.removeAll { $0.id == saved.id || $0.name == saved.name }
                templates.append(saved)
                templates.sort { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
                model.undo = .init(text: String(localized: "Template “\(name)” saved"))
            } catch {
                self.error = error.localizedDescription
            }
        }
    }

    private func insert(_ tpl: Template) {
        let body = Self.text(of: tpl.html)
        text = text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? body : text + "\n\n" + body
        if subject.trimmingCharacters(in: .whitespaces).isEmpty, !tpl.subject.isEmpty { subject = tpl.subject }
    }

    /// A mailbox and one of its senders, for the From menu.
    struct Sender: Hashable {
        let account: Int
        let identity: Int
        let label: String
    }

    /// Every address one can send from: each mailbox's senders, or the
    /// mailbox itself when it has none.
    private var senders: [Sender] {
        model.accounts.filter(\.canSend).flatMap { a -> [Sender] in
            let ids = a.identities ?? []
            if ids.isEmpty { return [Sender(account: a.id, identity: 0, label: a.email)] }
            return ids.map { Sender(account: a.id, identity: $0.id, label: $0.display) }
        }
    }

    private var sender: Binding<Sender> {
        Binding(
            get: { senders.first { $0.account == accountId && ($0.identity == identityId || identityId == 0 && $0.identity == defaultIdentity(accountId)) } ?? senders.first ?? Sender(account: accountId, identity: 0, label: "") },
            set: { accountId = $0.account; identityId = $0.identity }
        )
    }

    private func defaultIdentity(_ account: Int) -> Int {
        let ids = model.accounts.first { $0.id == account }?.identities ?? []
        return (ids.first { $0.default } ?? ids.first)?.id ?? 0
    }

    /// The chosen sender's signature (HTML), if it has one.
    private var signature: String? {
        let ids = model.accounts.first { $0.id == accountId }?.identities ?? []
        return ids.first { $0.id == identityId }?.signature
    }

    private var title: String {
        switch mode {
        case .new: String(localized: "New Message")
        case .reply: String(localized: "Reply")
        case .replyAll: String(localized: "Reply All")
        case .forward, .forwardAttached: String(localized: "Forward")
        case .draft: String(localized: "Draft")
        }
    }

    /// The message replied to, for its quote.
    /// The answered message's conversation, as far as it is in the inbox.
    private func inboxThread(_ m: Message) -> Set<Summary.ID> {
        Set(model.thread(of: m.id).filter { $0.mailboxRole == "inbox" || (model.folder == .role("inbox") && $0.mailboxRole == nil) }.map(\.id))
    }

    private var answered: Message? {
        switch mode {
        case .reply(let m), .replyAll(let m): m
        default: nil
        }
    }

    /// The message answered or forwarded.
    private var original: Message? {
        switch mode {
        case .new: nil
        case .reply(let m), .replyAll(let m), .forward(let m), .forwardAttached(let m), .draft(let m): m
        }
    }

    /// What goes along, as the web app forwards: its files, not the images
    /// shown in its text.
    private func forwardedFiles(_ m: Message) -> [Attachment] {
        (m.attachments ?? []).filter { !$0.inline || ($0.cid ?? "").isEmpty }
    }

    private func forwardNote(_ m: Message) -> String {
        let n = forwardedFiles(m).count
        switch n {
        case 0: return String(localized: "The forwarded message goes below your text.")
        case 1: return String(localized: "The forwarded message goes below your text, with 1 attachment.")
        default: return String(localized: "The forwarded message goes below your text, with \(n) attachments.")
        }
    }

    /// The subject without Re:, Fwd:, AW: or WG: in front.
    private static func bare(_ subject: String) -> String {
        subject.replacingOccurrences(of: #"^((re|fwd?|aw|wg)\s*:\s*)+"#, with: "", options: [.regularExpression, .caseInsensitive])
    }

    private func fill() {
        defer { if !initialText.isEmpty && text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { text = initialText + "\n\n" } }
        // A shared mailbox I may only read: answer from my own.
        let from = original?.accountId
        accountId = from.flatMap { id in model.accounts.first { $0.id == id && $0.canSend }?.id } ?? model.defaultAccount
        identityId = defaultIdentity(accountId)
        // A draft's text has its signature already.
        if case .draft = mode { signed = false }
        // An answer to an encrypted message goes encrypted, as in Thunderbird.
        if case .draft = mode {} else if original?.pgp?.encrypted == true, !model.pgpKeys.isEmpty { encrypt = true }
        switch mode {
        case .new:
            if to.isEmpty { to = initialTo.isEmpty ? "" : initialTo + ", " }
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
        case .forward(let m), .forwardAttached(let m):
            subject = "Fwd: " + Self.bare(m.subject)
        case .draft(let m):
            draftId = m.id
            to = (m.to ?? []).map(\.email).joined(separator: ", ")
            cc = (m.cc ?? []).map(\.email).joined(separator: ", ")
            bcc = (m.bcc ?? []).map(\.email).joined(separator: ", ")
            showCc = !cc.isEmpty || !bcc.isEmpty
            subject = m.subject
            text = Self.text(of: m.body.html)
            kept = (m.attachments ?? []).filter { !$0.inline }
            important = m.important == true
            return
        }
        text = "\n\n"
    }

    /// The forwarded message as plain text, for the plain part the web
    /// app also sends: line breaks for blocks, no tags, common entities.
    static func text(of html: String) -> String {
        var s = html.replacingOccurrences(of: #"(?is)<(script|style|head)\b.*?</\1>"#, with: "", options: .regularExpression)
        s = s.replacingOccurrences(of: #"(?i)<br\s*/?>|</(p|div|li|tr|h[1-6]|blockquote)>"#, with: "\n", options: .regularExpression)
        s = s.replacingOccurrences(of: #"<[^>]+>"#, with: "", options: .regularExpression)
        for (entity, char) in [("&nbsp;", " "), ("&lt;", "<"), ("&gt;", ">"), ("&quot;", "\""), ("&#39;", "'"), ("&amp;", "&")] {
            s = s.replacingOccurrences(of: entity, with: char)
        }
        s = s.replacingOccurrences(of: #"\n{3,}"#, with: "\n\n", options: .regularExpression)
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    static func escape(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
    }

    /// Something worth keeping was written.
    private var written: Bool {
        // Untouched since it opened, as Gmail sees it: a reply or forward
        // with only its recipients and subject, or a draft as it was.
        if fingerprint == opened { return false }
        let blank = { (s: String) in s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        return !blank(to) || !blank(cc) || !blank(text) || !files.isEmpty || !kept.isEmpty || (!blank(subject) && { if case .new = mode { return true }; return false }())
    }

    /// The message as written, to send or to keep as a draft.
    private func outgoing() -> PetrelAPI.Outgoing {
        var html = "<div>\(Self.escape(text).replacingOccurrences(of: "\n", with: "<br>"))</div>"
        var plain = text
        // The signature below the text, above any quote, as the web app puts it.
        if signed, let sig = signature, !sig.isEmpty {
            html += "<br><div data-signature>\(sig)</div>"
            plain += "\n\n-- \n" + Self.text(of: sig)
        }
        var out = PetrelAPI.Outgoing(accountId: accountId, to: to, subject: subject, html: "", text: "")
        out.identityId = identityId
        switch mode {
        case .new, .draft:
            break
        case .reply(let m), .replyAll(let m):
            out.replyTo = m.id
            if quote {
                // As the web app quotes: a line saying who wrote it, then the message.
                let head = String(localized: "On \(m.date.formatted(date: .abbreviated, time: .shortened)), \(m.sender) wrote:")
                html += "<br><br><blockquote>\(Self.escape(head))<br>\(m.body.html)</blockquote>"
                plain += "\n\n" + head + "\n" + Self.text(of: m.body.html).split(separator: "\n", omittingEmptySubsequences: false).map { "> " + $0 }.joined(separator: "\n")
            }
        case .forward(let m):
            let from = m.from?.first
            let head = ["---------- Forwarded message ----------", "From: \(from?.display ?? "") <\(from?.email ?? "")>", "Subject: \(m.subject)"]
            html += "<br><br><div>\(head.map(Self.escape).joined(separator: "<br>"))<br><br>\(m.body.html)</div>"
            plain += "\n\n" + head.joined(separator: "\n") + "\n\n" + Self.text(of: m.body.html)
            out.attachments = forwardedFiles(m).map { PetrelAPI.FileRef(message: m.id, part: $0.id) }
        case .forwardAttached(let m):
            out.attachments = [PetrelAPI.FileRef(message: m.id, part: "raw")]
        }
        out.important = important
        out.encrypt = encrypt
        out.sign = sign
        out.receipt = receipt
        out.separately = separately
        out.vote = vote.split(separator: ";").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        if case .draft(let m) = mode {
            out.attachments = kept.map { PetrelAPI.FileRef(message: m.id, part: $0.id) }
        }
        out.attachments += files.compactMap { $0.upload.map { PetrelAPI.FileRef(upload: $0.id) } }
        // The quoted message's pictures go along, or the quote shows them broken.
        switch mode {
        case .reply(let m) where quote, .replyAll(let m) where quote, .forward(let m):
            out.attachments += (m.attachments ?? []).compactMap { a in
                guard let cid = a.cid, !cid.isEmpty, html.contains("cid:" + cid) else { return nil }
                return PetrelAPI.FileRef(message: m.id, part: a.id, cid: cid)
            }
        default:
            break
        }
        out.cc = cc
        out.bcc = bcc
        out.html = html
        out.text = plain
        // The draft goes once this is sent or saved, in its own mailbox only.
        if draftId.hasPrefix("\(accountId)~") { out.draftId = draftId }
        return out
    }

    /// What autosave compares: the message as written.
    private var fingerprint: String {
        [to, cc, subject, text, String(accountId), files.compactMap { $0.upload?.id }.joined(separator: ","), String(kept.count), String(files.count)].joined(separator: "\u{1}")
    }

    private func autosave() async {
        try? await Task.sleep(for: .seconds(4))
        guard !Task.isCancelled, !sending, written, fingerprint != lastSaved, let api = model.api,
              !files.contains(where: { $0.upload == nil && $0.failed == nil }) else { return }
        let now = fingerprint
        guard let id = try? await api.saveDraft(outgoing()), !sending else { return }
        if id.hasPrefix("\(accountId)~") { draftId = id }
        autoSaved = true
        lastSaved = now
    }

    /// Cancel after autosave: the saved draft goes too.
    private func deleteDraft() {
        let id = draftId
        dismiss()
        guard let api = model.api, !id.isEmpty else { return }
        Task {
            _ = try? await api.act([id], "delete")
            await model.reload()
        }
    }

    private func saveDraft() {
        guard let api = model.api else { return }
        sending = true
        error = nil
        let out = outgoing()
        Task {
            do {
                _ = try await api.saveDraft(out)
                Task { await model.reload() }
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            sending = false
        }
    }

    private func send() {
        guard let api = model.api else { return }
        sending = true
        error = nil
        var out = outgoing()
        out.followUp = followUp
        guard let at = sendAt else {
            // Undo Send: the model waits a few seconds before it goes.
            model.send(out, archive: archiveAfter ? answered.map(inboxThread) ?? [] : [])
            dismiss()
            return
        }
        Task {
            do {
                try await api.schedule(out, at: at)
                model.wroteFrom(out.accountId)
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

    private func later(_ at: Date) {
        sendAt = at
        trySend()
    }

    /// Tomorrow morning and afternoon, and Monday morning, as the web app offers.
    private static func presets() -> [(String, Date)] {
        let cal = Calendar.current
        let tomorrow = cal.startOfDay(for: cal.date(byAdding: .day, value: 1, to: .now)!)
        var list: [(String, Date)] = [
            (String(localized: "Tomorrow Morning"), cal.date(byAdding: .hour, value: 8, to: tomorrow)!),
            (String(localized: "Tomorrow Afternoon"), cal.date(byAdding: .hour, value: 13, to: tomorrow)!),
        ]
        if let monday = cal.nextDate(after: .now, matching: DateComponents(hour: 8, minute: 0, weekday: 2), matchingPolicy: .nextTime),
           !cal.isDate(monday, inSameDayAs: tomorrow) {
            list.append((String(localized: "Monday Morning"), monday))
        }
        return list
    }
}

extension Color {
    /// The plain page colour: white, or black in dark mode.
    static var platformBackground: Color {
        #if os(iOS)
        Color(uiColor: .systemBackground)
        #else
        Color(nsColor: .textBackgroundColor)
        #endif
    }
}

/// Sending separately: what it means, and the merge fields to insert.
private struct SeparatelyNote: View {
    let blocked: Bool
    let insert: (String) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(blocked ? "Sending separately goes to the To recipients only: move Cc and Bcc into To." : "Each recipient gets their own copy and sees only their address. Fields are filled in for each:", systemImage: "person.2")
                .font(.footnote)
                .foregroundStyle(blocked ? .orange : .secondary)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(["firstname", "lastname", "fullname", "email"], id: \.self) { f in
                        Button("@" + f) { insert(f) }
                            .font(.footnote.monospaced())
                            .buttonStyle(.bordered)
                            .buttonBorderShape(.capsule)
                            .controlSize(.small)
                    }
                }
            }
        }
        .padding(.horizontal)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.accentColor.opacity(0.08))
    }
}
