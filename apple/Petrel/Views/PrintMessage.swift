#if os(iOS)
import UIKit

/// Prints a message as Mail does: a header with subject, sender, people
/// and date over the body. Remote images stay out unless the user loaded
/// them in the reader.
enum PrintMessage {
    @MainActor
    static func run(_ m: Message, remote: Bool) {
        let info = UIPrintInfo.printInfo()
        info.outputType = .general
        info.jobName = m.subject.isEmpty ? String(localized: "(no subject)") : m.subject
        let ctl = UIPrintInteractionController.shared
        ctl.printInfo = info
        let f = UIMarkupTextPrintFormatter(markupText: page(m, remote: remote))
        f.perPageContentInsets = UIEdgeInsets(top: 48, left: 48, bottom: 48, right: 48)
        ctl.printFormatter = f
        ctl.present(animated: true)
    }

    static func page(_ m: Message, remote: Bool) -> String {
        func esc(_ s: String) -> String {
            s.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;").replacingOccurrences(of: ">", with: "&gt;")
        }
        func people(_ a: [Address]?) -> String {
            (a ?? []).map { x in
                if let n = x.name, !n.isEmpty { return "\(n) <\(x.email)>" }
                return x.email
            }.map(esc).joined(separator: ", ")
        }
        var rows = [(String(localized: "From"), people(m.from)), (String(localized: "To"), people(m.to))]
        if !(m.cc ?? []).isEmpty { rows.append((String(localized: "Cc"), people(m.cc))) }
        rows.append((String(localized: "Date"), esc(m.date.formatted(date: .complete, time: .shortened))))
        let head = rows.map { "<tr><th>\(esc($0.0)):</th><td>\($0.1)</td></tr>" }.joined()
        var body = m.body.html
        if !remote { // no requests to senders' servers from a printout
            body = body.replacingOccurrences(of: #"(<img\b[^>]*?)\ssrc\s*=\s*(["'])https?:"#, with: "$1 data-src=$2http:", options: [.regularExpression, .caseInsensitive])
        }
        let subject = esc(m.subject.isEmpty ? String(localized: "(no subject)") : m.subject)
        return """
        <html><head><meta charset="utf-8"><style>
        body { font: 11pt -apple-system, Helvetica, sans-serif; color: #000; }
        h1 { font-size: 15pt; margin: 0 0 8pt; }
        table.h { border-collapse: collapse; font-size: 9.5pt; margin-bottom: 10pt; }
        table.h th { text-align: left; color: #555; font-weight: normal; padding: 1pt 8pt 1pt 0; vertical-align: top; }
        hr { border: 0; border-top: 0.5pt solid #999; margin: 0 0 12pt; }
        img { max-width: 100%; }
        \(m.body.plain ? "div.b { white-space: pre-wrap; }" : "")
        </style></head><body><h1>\(subject)</h1><table class="h">\(head)</table><hr><div class="b">\(body)</div></body></html>
        """
    }
}
#endif
