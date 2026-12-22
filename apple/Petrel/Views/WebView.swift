import SwiftUI
import WebKit

#if os(iOS)
typealias PlatformViewRepresentable = UIViewRepresentable
#else
typealias PlatformViewRepresentable = NSViewRepresentable
#endif

/// A message's body: the server's cleaned HTML, shown without scripts and,
/// unless asked, without remote images, as Petrel's web reader does.
struct MessageBodyView: PlatformViewRepresentable {
    let html: String
    let server: URL
    var remote = false
    /// Dark mode for HTML mail, as Outlook does it: colors inverted,
    /// pictures kept as they are.
    var invert = false
    @Binding var height: CGFloat

    func makeCoordinator() -> Coordinator { Coordinator(height: $height) }

    #if os(iOS)
    func makeUIView(context: Context) -> WKWebView {
        let view = make(context)
        view.scrollView.isScrollEnabled = false
        view.isOpaque = false
        view.backgroundColor = .clear
        return view
    }
    func updateUIView(_ view: WKWebView, context: Context) { load(view, context) }
    #else
    func makeNSView(context: Context) -> WKWebView {
        let view = make(context)
        view.setValue(false, forKey: "drawsBackground")
        return view
    }
    func updateNSView(_ view: WKWebView, context: Context) { load(view, context) }
    #endif

    private func make(_ context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.defaultWebpagePreferences.allowsContentJavaScript = false
        config.websiteDataStore = .default() // inline images load with the session
        let view = BodyWebView(frame: .zero, configuration: config)
        view.navigationDelegate = context.coordinator
        // Text wraps anew when the width changes (rotation, split view, the
        // first layout): measure again, or the end of the message is cut off.
        view.widthChanged = { [weak coordinator = context.coordinator, weak view] in
            guard let coordinator, let view, coordinator.loaded != nil, !view.isLoading else { return }
            coordinator.measure(view)
        }
        return view
    }

    private func load(_ view: WKWebView, _ context: Context) {
        let page = document()
        guard context.coordinator.loaded != page else { return }
        context.coordinator.loaded = page
        view.loadHTMLString(page, baseURL: server)
    }

    /// The body in a page of its own, with a policy that lets nothing run
    /// and, unless asked, nothing load from elsewhere.
    private func document() -> String {
        let origin = server.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let images = remote ? "img-src data: \(origin) https:" : "img-src data: \(origin)"
        return """
        <!doctype html><html><head><meta charset="utf-8">
        <meta name="viewport" content="width=device-width, initial-scale=1">
        <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; \(images); font-src data:">
        <meta name="color-scheme" content="\(invert ? "light" : "light dark")">
        <style>
          html { -webkit-text-size-adjust: 100%; }
          body { margin: 0; display: flow-root; font: -apple-system-body; font-family: -apple-system, system-ui; word-wrap: break-word; }
          img { max-width: 100%; height: auto; }
          blockquote { margin: 0 0 0 .6em; padding-left: .8em; border-left: 3px solid rgba(128,128,128,.35); }
          a { color: #3b6cf6; }
          \(invert ? "html { filter: invert(1) hue-rotate(180deg); } img, picture, video, svg, [style*=\"background-image\"], [background] { filter: invert(1) hue-rotate(180deg); }" : "")
        </style></head><body>\(html)</body></html>
        """
    }

    final class Coordinator: NSObject, WKNavigationDelegate {
        @Binding var height: CGFloat
        var loaded: String?
        /// Each link's text, by where it goes, to catch one that shows
        /// another site than it opens.
        var linkTexts: [String: String] = [:]
        init(height: Binding<CGFloat>) { _height = height }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            measure(webView)
            // Late web fonts and images change the height once more.
            for delay in [0.4, 1.5] {
                DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self, weak webView] in
                    if let self, let webView { self.measure(webView) }
                }
            }
            webView.evaluateJavaScript("[...document.querySelectorAll('a[href]')].slice(0, 500).map(a => [a.href, (a.textContent || '').trim().slice(0, 200)])") { value, _ in
                var texts: [String: String] = [:]
                for pair in value as? [[String]] ?? [] where pair.count == 2 && !pair[1].isEmpty { texts[pair[0]] = pair[1] }
                Task { @MainActor in self.linkTexts = texts }
            }
        }

        func measure(_ webView: WKWebView) {
            // Scripts are off for the mail, not for the app: measure the page.
            // The body's own height with its margins: scrollHeight never goes
            // below the view's height, so a short message would keep a gap.
            // A newsletter laid out wider than the screen is scaled to fit,
            // as Mail does, instead of being cut off at the right.
            let js = """
            (() => {
              const b = document.body, w = document.documentElement.clientWidth;
              b.style.zoom = '';
              const wide = Math.max(b.scrollWidth, document.documentElement.scrollWidth);
              if (w > 0 && wide > w + 1) b.style.zoom = String(Math.max(w / wide, 0.3));
              const s = getComputedStyle(b);
              return Math.ceil(b.getBoundingClientRect().height + parseFloat(s.marginTop) + parseFloat(s.marginBottom));
            })()
            """
            webView.evaluateJavaScript(js) { value, _ in
                if let h = (value as? NSNumber).map({ CGFloat($0.doubleValue) }), h > 0, abs(h - self.height) > 0.5 { Task { @MainActor in self.height = h } }
            }
        }

        /// Links open in the browser, never inside the message.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            if action.navigationType == .linkActivated, let url = action.request.url {
                if let text = linkTexts[url.absoluteString], let shown = LinkCheck.deceptive(text: text, url: url),
                   !(await Self.ask(String(localized: "This link shows “\(shown)” but goes to “\(url.host() ?? "")”."))) {
                    return .cancel
                }
                #if os(iOS)
                await UIApplication.shared.open(url)
                #else
                NSWorkspace.shared.open(url)
                #endif
                return .cancel
            }
            return .allow
        }

        /// Whether to open a link that names another site, as Thunderbird asks.
        @MainActor private static func ask(_ message: String) async -> Bool {
            #if os(iOS)
            guard let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }).first(where: { $0.activationState == .foregroundActive }),
                  var top = scene.keyWindow?.rootViewController else { return false }
            while let next = top.presentedViewController { top = next }
            return await withCheckedContinuation { done in
                let alert = UIAlertController(title: String(localized: "Open this link?"), message: message, preferredStyle: .alert)
                alert.addAction(UIAlertAction(title: String(localized: "Cancel"), style: .cancel) { _ in done.resume(returning: false) })
                alert.addAction(UIAlertAction(title: String(localized: "Open Anyway"), style: .destructive) { _ in done.resume(returning: true) })
                top.present(alert, animated: true)
            }
            #else
            let alert = NSAlert()
            alert.alertStyle = .warning
            alert.messageText = String(localized: "Open this link?")
            alert.informativeText = message
            alert.addButton(withTitle: String(localized: "Cancel"))
            alert.addButton(withTitle: String(localized: "Open Anyway"))
            return alert.runModal() == .alertSecondButtonReturn
            #endif
        }
    }
}

/// A web view that says when its width changes.
final class BodyWebView: WKWebView {
    var widthChanged: (() -> Void)?
    private var lastWidth: CGFloat = 0
    #if os(iOS)
    override func layoutSubviews() {
        super.layoutSubviews()
        noteWidth()
    }
    #else
    override func layout() {
        super.layout()
        noteWidth()
    }
    #endif
    private func noteWidth() {
        guard abs(bounds.width - lastWidth) > 0.5 else { return }
        lastWidth = bounds.width
        widthChanged?()
    }
}

/// Links whose text shows a web address of another site than they open
/// (text "paypal.com", target evil.example), as the web reader checks.
enum LinkCheck {
    /// Endings the text must have to count as an address, so a file name
    /// such as report.docx is not taken for one.
    private static let webTLDs: Set<String> = Set("com net org de io run at ch uk eu fr it nl es be pl dk se no fi cz info biz app dev co me us online shop store email cloud ai tv xyz".split(separator: " ").map(String.init))
    private static let secondLevel: Set<String> = ["co", "com", "net", "org", "gov", "ac", "edu", "ne", "or"]
    private static let address = try! NSRegularExpression(pattern: #"^(https?://)?((?:[\p{L}\p{N}-]+\.)+(\p{L}{2,}))(?::\d+)?(?:[/?#]\S*)?$"#, options: [.caseInsensitive])

    /// A host's registrable part: example.co.uk for www.example.co.uk.
    static func site(_ host: String) -> String {
        let labels = host.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: ".")).split(separator: ".").map(String.init)
        let n = labels.count >= 3 && secondLevel.contains(labels[labels.count - 2]) && labels[labels.count - 1].count == 2 ? 3 : 2
        return labels.suffix(n).joined(separator: ".")
    }

    /// The address the text shows when the link goes elsewhere; nil if none.
    static func deceptive(text: String, url: URL) -> String? {
        var shown = text.trimmingCharacters(in: .whitespacesAndNewlines)
        while let last = shown.last, ".,;:!)]".contains(last) { shown.removeLast() }
        guard !shown.isEmpty, shown.count <= 200, ["http", "https"].contains(url.scheme?.lowercased() ?? ""), let host = url.host(),
              let m = address.firstMatch(in: shown, range: NSRange(shown.startIndex..., in: shown)),
              let domainRange = Range(m.range(at: 2), in: shown), let tldRange = Range(m.range(at: 3), in: shown) else { return nil }
        let domain = shown[domainRange].lowercased()
        if m.range(at: 1).location == NSNotFound && !domain.hasPrefix("www.") && !webTLDs.contains(shown[tldRange].lowercased()) { return nil }
        let shownHost = URL(string: "http://" + domain)?.host() ?? domain
        return site(shownHost) == site(host) ? nil : (domain.hasPrefix("www.") ? String(domain.dropFirst(4)) : domain)
    }
}
