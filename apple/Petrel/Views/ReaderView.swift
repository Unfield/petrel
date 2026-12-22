import QuickLook
import SwiftUI

/// One message: its header, its body and its attachments.
struct ReaderView: View {
    @Environment(MailModel.self) private var model
    let summary: Summary
    /// The conversation's earlier messages, oldest first.
    var earlier: [Summary] = []

    @State private var message: Message?
    @State private var error: String?
    @State private var height: CGFloat = 200
    @State private var remote = false
    @State private var composing: Composing?
    /// The attachment shown in Quick Look, once downloaded.
    @State private var preview: URL?
    @State private var fetching: String?
    @State private var fileError: String?
    @State private var askUnsubscribe = false
    @State private var unsubscribed = false
    @Environment(\.openURL) private var openURL

    enum Composing: Identifiable { case reply, replyAll, forward, draft; var id: Self { self } }

    /// The row as the list has it now, for its star.
    private var current: Summary { model.messages.first { $0.id == summary.id } ?? summary }

    /// More than one other person on the message: Reply All is worth offering.
    private var many: Bool {
        guard let m = message else { return false }
        let me = Set(model.accounts.map { $0.email.lowercased() })
        let others = Set(((m.from ?? []) + (m.to ?? []) + (m.cc ?? [])).map { $0.email.lowercased() }).subtracting(me)
        return others.count > 1
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Text(summary.subject.isEmpty ? "(no subject)" : summary.subject)
                    .font(.title2.bold())
                    .textSelection(.enabled)
                ForEach(earlier) { e in
                    EarlierMessage(summary: e)
                    Divider()
                }
                header
                Divider()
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
                    MessageBodyView(html: message.body.html, server: server, remote: remote, height: $height)
                        .frame(height: height)
                    attachments(message)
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
                if many {
                    Button("Reply All", systemImage: "arrowshape.turn.up.left.2") { composing = .replyAll }
                }
                Button("Forward", systemImage: "arrowshape.turn.up.right") { composing = .forward }
                    .disabled(message == nil)
                Button("Archive", systemImage: "archivebox") { model.archive(summary.id) }
                Button("Trash", systemImage: "trash") { model.delete(summary.id) }
                Menu("More", systemImage: "ellipsis.circle") {
                    Button(current.flagged ? "Unstar" : "Star", systemImage: current.flagged ? "star.slash" : "star") { model.toggleFlag(summary.id) }
                    Button("Mark as Unread", systemImage: "envelope.badge") { model.markSeen(summary.id, false) }
                    MessageMenus(summary: current)
                    Divider()
                    Button("Move to Spam", systemImage: "xmark.bin") { model.junk(summary.id) }
                }
            }
        }
        .sheet(item: $composing) { kind in
            if let message {
                switch kind {
                case .reply: ComposeView(mode: .reply(message))
                case .replyAll: ComposeView(mode: .replyAll(message))
                case .forward: ComposeView(mode: .forward(message))
                case .draft: ComposeView(mode: .draft(message))
                }
            }
        }
        .quickLookPreview($preview)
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

    private func load() {
        guard message == nil, let api = model.api else { return }
        let id = summary.id
        Task {
            do { message = try await api.message(id) } catch {
                if (error as? URLError)?.code == .cancelled || error is CancellationError { return }
                self.error = error.localizedDescription
            }
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 10) {
            Text(String(summary.sender.prefix(1)).uppercased())
                .font(.headline)
                .foregroundStyle(.white)
                .frame(width: 36, height: 36)
                .background(Color.accentColor.gradient, in: .circle)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(summary.sender).font(.headline)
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
        let files = (message.attachments ?? []).filter { !$0.inline }
        if !files.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
                Text("Attachments").font(.subheadline.bold())
                ForEach(files) { file in
                    Button { open(file) } label: {
                        HStack {
                            Label("\(file.name) · \(ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file))", systemImage: "paperclip")
                            if fetching == file.id { ProgressView().controlSize(.small) }
                        }
                    }
                    .buttonStyle(.borderless)
                    .disabled(fetching != nil)
                }
                if let fileError {
                    Text(fileError).font(.footnote).foregroundStyle(.red)
                }
            }
        }
    }

    /// Downloads an attachment and shows it in Quick Look, which can also
    /// share it or save it to Files.
    private func open(_ file: Attachment) {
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

/// An earlier message of the conversation: a line with its sender, date
/// and start, which opens to the whole message.
struct EarlierMessage: View {
    @Environment(MailModel.self) private var model
    let summary: Summary
    @State private var open = false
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
                    MessageBodyView(html: message.body.html, server: server, height: $height)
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
            do { message = try await api.message(summary.id) } catch { failed = true }
        }
    }
}
