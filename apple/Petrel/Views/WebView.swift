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
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = context.coordinator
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
          body { margin: 0; font: -apple-system-body; font-family: -apple-system, system-ui; word-wrap: break-word; }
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
        init(height: Binding<CGFloat>) { _height = height }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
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
                if let h = (value as? NSNumber).map({ CGFloat($0.doubleValue) }), h > 0 { Task { @MainActor in self.height = h } }
            }
        }

        /// Links open in the browser, never inside the message.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            if action.navigationType == .linkActivated, let url = action.request.url {
                #if os(iOS)
                await UIApplication.shared.open(url)
                #else
                NSWorkspace.shared.open(url)
                #endif
                return .cancel
            }
            return .allow
        }
    }
}
