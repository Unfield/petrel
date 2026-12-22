import SwiftUI
import UIKit
import UniformTypeIdentifiers

/// Share › Petrel: writes a message with what was shared — files and
/// photos attached, a web page as its link — and sends it with the app's
/// session.
final class ShareViewController: UIViewController {
    override func viewDidLoad() {
        super.viewDidLoad()
        let items = (extensionContext?.inputItems as? [NSExtensionItem]) ?? []
        let view = ShareCompose(items: items) { [weak self] in
            self?.extensionContext?.completeRequest(returningItems: nil)
        } cancel: { [weak self] in
            self?.extensionContext?.cancelRequest(withError: CocoaError(.userCancelled))
        }
        let host = UIHostingController(rootView: view)
        addChild(host)
        host.view.frame = self.view.bounds
        host.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        self.view.addSubview(host.view)
        host.didMove(toParent: self)
    }
}

/// A file or photo taken from the share sheet, to upload.
struct SharedFile: Identifiable, Sendable {
    let id = UUID()
    let name: String
    let type: String
    let data: Data
}

/// What the share sheet handed over, read once.
struct SharedContent: Sendable {
    var subject = ""
    var text = ""
    var files: [SharedFile] = []

    @MainActor
    static func read(_ items: [NSExtensionItem]) async -> SharedContent {
        var c = SharedContent()
        for item in items {
            if c.subject.isEmpty, let t = item.attributedContentText?.string, !t.isEmpty, (item.attachments ?? []).contains(where: { $0.hasItemConformingToTypeIdentifier(UTType.url.identifier) && !$0.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) }) {
                c.subject = t // Safari: the page's title
            }
            for p in item.attachments ?? [] {
                if p.hasItemConformingToTypeIdentifier(UTType.url.identifier), !p.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier),
                   let url = try? await p.loadItem(forTypeIdentifier: UTType.url.identifier) as? URL, !url.isFileURL {
                    c.text += (c.text.isEmpty ? "" : "\n\n") + url.absoluteString
                } else if let f = await file(p) {
                    c.files.append(f)
                } else if p.hasItemConformingToTypeIdentifier(UTType.plainText.identifier),
                          let s = try? await p.loadItem(forTypeIdentifier: UTType.plainText.identifier) as? String {
                    c.text += (c.text.isEmpty ? "" : "\n\n") + s
                }
            }
        }
        if c.subject.isEmpty, c.files.count == 1 { c.subject = c.files[0].name }
        return c
    }

    /// A file, photo or movie as data, under its own name.
    @MainActor
    private static func file(_ p: NSItemProvider) async -> SharedFile? {
        let types = p.registeredTypeIdentifiers.compactMap(UTType.init)
        guard let type = types.first(where: { $0.conforms(to: .image) || $0.conforms(to: .movie) || $0.conforms(to: .pdf) })
            ?? types.first(where: { $0.conforms(to: .data) && !$0.conforms(to: .plainText) && !$0.conforms(to: .url) }) else { return nil }
        return await withCheckedContinuation { done in
            _ = p.loadFileRepresentation(forTypeIdentifier: type.identifier) { url, _ in
                guard let url, let data = try? Data(contentsOf: url) else { return done.resume(returning: nil) }
                let name = p.suggestedName.map { n in url.pathExtension.isEmpty || n.hasSuffix("." + url.pathExtension) ? n : n + "." + url.pathExtension } ?? url.lastPathComponent
                done.resume(returning: SharedFile(name: name, type: type.preferredMIMEType ?? "application/octet-stream", data: data))
            }
        }
    }
}

struct ShareCompose: View {
    let items: [NSExtensionItem]
    let done: () -> Void
    let cancel: () -> Void

    @State private var api: PetrelAPI?
    @State private var senders: [Identity] = []
    @State private var from = 0
    @State private var to = ""
    @State private var subject = ""
    @State private var text = ""
    @State private var files: [SharedFile] = []
    @State private var loading = true
    @State private var sending = false
    @State private var error: String?
    @FocusState private var toFocused: Bool

    private var sender: Identity? { senders.first { $0.id == from } }

    var body: some View {
        NavigationStack {
            Group {
                if api == nil && !loading {
                    ContentUnavailableView("Not Signed In", systemImage: "person.crop.circle.badge.questionmark", description: Text("Open Petrel and sign in, then share again."))
                } else {
                    form
                }
            }
            .navigationTitle("New Email")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel", action: cancel) }
                ToolbarItem(placement: .confirmationAction) {
                    if sending {
                        ProgressView()
                    } else {
                        Button("Send", systemImage: "arrow.up.circle.fill", action: send)
                            .disabled(api == nil || sender == nil || to.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                }
            }
        }
        .task { await load() }
    }

    private var form: some View {
        Form {
            Section {
                if senders.count > 1 {
                    Picker("From", selection: $from) {
                        ForEach(senders) { s in Text(s.display).tag(s.id) }
                    }
                } else if let sender {
                    LabeledContent("From", value: sender.email)
                }
                TextField("To", text: $to)
                    .keyboardType(.emailAddress)
                    .textContentType(.emailAddress)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .focused($toFocused)
                TextField("Subject", text: $subject)
            }
            Section {
                TextEditor(text: $text).frame(minHeight: 140)
            }
            if !files.isEmpty {
                Section("Attachments") {
                    ForEach(files) { f in
                        LabeledContent {
                            Text(ByteCountFormatter.string(fromByteCount: Int64(f.data.count), countStyle: .file))
                        } label: {
                            Label(f.name, systemImage: f.type.hasPrefix("image/") ? "photo" : "doc")
                        }
                    }
                    .onDelete { files.remove(atOffsets: $0) }
                }
            }
            if let error {
                Section { Text(error).foregroundStyle(.red) }
            }
        }
        .disabled(sending || loading)
        .overlay { if loading { ProgressView() } }
    }

    private func load() async {
        let content = await SharedContent.read(items)
        subject = content.subject
        text = content.text
        files = content.files
        guard let server = ShareSession.restore() else { loading = false; return }
        let api = PetrelAPI(server: server)
        do {
            let accounts = try await api.accounts()
            senders = accounts.flatMap { a in
                (a.identities ?? []).sorted { $0.default && !$1.default }.isEmpty
                    ? [Identity(id: 0, accountId: a.id, name: a.displayName, email: a.email, signature: "", default: true)]
                    : (a.identities ?? []).sorted { $0.default && !$1.default }
            }
            // The mailbox written from last, as in the app.
            let last = (try? await api.prefs())?["lastAccount"] as? Int
            from = (senders.first { $0.accountId == last && $0.default } ?? senders.first)?.id ?? 0
            self.api = api
        } catch PetrelAPI.Failure.signedOut {
            self.api = nil
        } catch {
            self.api = api
            self.error = error.localizedDescription
        }
        loading = false
        toFocused = true
    }

    private func send() {
        guard let api, let sender else { return }
        sending = true
        error = nil
        Task {
            do {
                var refs: [PetrelAPI.FileRef] = []
                for f in files {
                    let up = try await api.upload(name: f.name, type: f.type, data: f.data)
                    refs.append(PetrelAPI.FileRef(upload: up.id))
                }
                // As the app writes it: the text, then the signature.
                var html = "<div>\(escape(text).replacingOccurrences(of: "\n", with: "<br>"))</div>"
                if !sender.signature.isEmpty { html += "<br><div data-signature>\(sender.signature)</div>" }
                var out = PetrelAPI.Outgoing(accountId: sender.accountId, to: to, subject: subject, html: html, text: text)
                out.identityId = sender.id
                out.attachments = refs
                try await api.send(out)
                done()
            } catch {
                self.error = error.localizedDescription
                sending = false
            }
        }
    }

    private func escape(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;").replacingOccurrences(of: ">", with: "&gt;")
    }
}
