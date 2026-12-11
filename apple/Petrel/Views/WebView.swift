import SwiftUI
import WebKit

#if os(iOS)
typealias PlatformViewRepresentable = UIViewRepresentable
#else
typealias PlatformViewRepresentable = NSViewRepresentable
#endif

/// Petrel's sign-in page. Any way in works: password, passkey, keel, GitHub
/// or Google. Once the page reaches /mail, the session is there.
struct SignInWebView: PlatformViewRepresentable {
    let url: URL
    let onSignedIn: () -> Void

    func makeCoordinator() -> Coordinator { Coordinator(onSignedIn: onSignedIn) }

    #if os(iOS)
    func makeUIView(context: Context) -> WKWebView { make(context) }
    func updateUIView(_ view: WKWebView, context: Context) {}
    #else
    func makeNSView(context: Context) -> WKWebView { make(context) }
    func updateNSView(_ view: WKWebView, context: Context) {}
    #endif

    private func make(_ context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        let view = WKWebView(frame: .zero, configuration: config)
        context.coordinator.watch(view)
        view.load(URLRequest(url: url))
        return view
    }

    /// Waits for the mail page. The sheet starts at /mail, which sends a
    /// signed-out visitor to the sign-in page, so /mail only counts once it
    /// has loaded for real, or once the address comes back to it after the
    /// sign-in page: the form moves on in the page itself, without a load.
    @MainActor final class Coordinator: NSObject, WKNavigationDelegate {
        let onSignedIn: () -> Void
        private var done = false
        private var leftMail = false
        private var observation: NSKeyValueObservation?
        init(onSignedIn: @escaping () -> Void) { self.onSignedIn = onSignedIn }

        func watch(_ view: WKWebView) {
            view.navigationDelegate = self
            observation = view.observe(\.url, options: [.new]) { [weak self] view, _ in
                MainActor.assumeIsolated {
                    guard let self else { return }
                    if Self.isMail(view.url) {
                        if self.leftMail { self.finish() }
                    } else if view.url != nil {
                        self.leftMail = true
                    }
                }
            }
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            if Self.isMail(webView.url) { finish() }
        }

        private static func isMail(_ url: URL?) -> Bool {
            let path = url?.path ?? ""
            return path == "/mail" || path.hasPrefix("/mail/")
        }

        private func finish() {
            guard !done else { return }
            done = true
            observation = nil
            onSignedIn()
        }
    }
}

/// A message's body: the server's cleaned HTML, shown without scripts and,
/// unless asked, without remote images, as Petrel's web reader does.
struct MessageBodyView: PlatformViewRepresentable {
    let html: String
    let server: URL
    var remote = false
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
        <meta name="color-scheme" content="light dark">
        <style>
          html { -webkit-text-size-adjust: 100%; }
          body { margin: 0; font: -apple-system-body; font-family: -apple-system, system-ui; word-wrap: break-word; }
          img { max-width: 100%; height: auto; }
          blockquote { margin: 0 0 0 .6em; padding-left: .8em; border-left: 3px solid rgba(128,128,128,.35); }
          a { color: #3b6cf6; }
        </style></head><body>\(html)</body></html>
        """
    }

    final class Coordinator: NSObject, WKNavigationDelegate {
        @Binding var height: CGFloat
        var loaded: String?
        init(height: Binding<CGFloat>) { _height = height }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            // Scripts are off for the mail, not for the app: measure the page.
            webView.evaluateJavaScript("document.documentElement.scrollHeight") { value, _ in
                if let h = value as? CGFloat { Task { @MainActor in self.height = h } }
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
