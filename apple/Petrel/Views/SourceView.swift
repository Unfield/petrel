import SwiftUI

/// A message as it came, as Gmail's Show Original: what the servers said
/// about it (SPF, DKIM, DMARC) on top, then its headers and source.
struct SourceView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let id: String
    let subject: String
    @State private var raw: String?
    @State private var file: URL?
    @State private var error: String?

    var body: some View {
        NavigationStack {
            Group {
                if let raw {
                    let info = Self.summary(raw)
                    List {
                        Section {
                            ForEach(info.fields, id: \.0) { k, v in
                                LabeledContent(k) { Text(v).textSelection(.enabled).multilineTextAlignment(.trailing) }
                            }
                            ForEach(info.checks, id: \.0) { k, v in
                                LabeledContent(k) {
                                    HStack(spacing: 6) {
                                        Image(systemName: v == "pass" ? "checkmark.seal.fill" : "exclamationmark.triangle.fill")
                                        Text(v.uppercased())
                                    }
                                    .foregroundStyle(v == "pass" ? .green : (v == "none" ? .secondary : .orange))
                                }
                            }
                        }
                        Section("Source") {
                            Text(raw.count > 200_000 ? String(raw.prefix(200_000)) + "\n…" : raw)
                                .font(.system(.caption, design: .monospaced))
                                .textSelection(.enabled)
                        }
                    }
                } else if let error {
                    ContentUnavailableView("Couldn’t Load the Original", systemImage: "exclamationmark.triangle", description: Text(error))
                } else {
                    ProgressView()
                }
            }
            .navigationTitle("Original")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Done") { dismiss() } }
                if let raw {
                    ToolbarItem(placement: .primaryAction) {
                        Menu {
                            Button("Copy to Clipboard", systemImage: "doc.on.doc") {
                                #if os(iOS)
                                UIPasteboard.general.string = raw
                                #else
                                NSPasteboard.general.clearContents()
                                NSPasteboard.general.setString(raw, forType: .string)
                                #endif
                            }
                            if let file {
                                ShareLink(item: file) { Label("Share", systemImage: "square.and.arrow.up") }
                            }
                        } label: {
                            Label("More", systemImage: "ellipsis.circle")
                        }
                    }
                }
            }
        }
        .task {
            guard raw == nil, let api = model.api else { return }
            do {
                let url = try await api.raw(id, subject: subject)
                let data = try Data(contentsOf: url)
                raw = String(decoding: data, as: UTF8.self)
                file = url
            } catch {
                self.error = error.localizedDescription
            }
        }
    }

    /// The header block, with folded lines joined.
    static func headers(_ raw: String) -> [(String, String)] {
        let head = raw.components(separatedBy: "\r\n\r\n").first.map { $0.count < raw.count ? $0 : (raw.components(separatedBy: "\n\n").first ?? raw) } ?? raw
        var out: [(String, String)] = []
        for line in head.replacingOccurrences(of: "\r\n", with: "\n").split(separator: "\n", omittingEmptySubsequences: false) {
            if let f = line.first, f == " " || f == "\t", !out.isEmpty {
                out[out.count - 1].1 += " " + line.trimmingCharacters(in: .whitespaces)
            } else if let c = line.firstIndex(of: ":") {
                out.append((String(line[..<c]), line[line.index(after: c)...].trimmingCharacters(in: .whitespaces)))
            }
        }
        return out
    }

    /// The fields Gmail shows on top, and the SPF, DKIM and DMARC results
    /// from the receiving server's Authentication-Results.
    static func summary(_ raw: String) -> (fields: [(String, String)], checks: [(String, String)]) {
        let hs = headers(raw)
        func first(_ k: String) -> String? { hs.first { $0.0.caseInsensitiveCompare(k) == .orderedSame }?.1 }
        var fields: [(String, String)] = []
        for (label, key) in [(String(localized: "Message ID"), "Message-ID"), (String(localized: "Date"), "Date"), (String(localized: "From"), "From"), (String(localized: "To"), "To"), (String(localized: "Subject"), "Subject")] {
            if let v = first(key), !v.isEmpty { fields.append((label, v)) }
        }
        var checks: [(String, String)] = []
        if let auth = first("Authentication-Results")?.lowercased() {
            for k in ["spf", "dkim", "dmarc"] {
                if let r = auth.range(of: k + "=") {
                    let v = auth[r.upperBound...].prefix { $0.isLetter }
                    if !v.isEmpty { checks.append((k.uppercased(), String(v))) }
                }
            }
        }
        return (fields, checks)
    }
}
