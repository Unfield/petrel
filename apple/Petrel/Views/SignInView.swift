import AuthenticationServices
import SwiftUI

/// Which Petrel to use, then its own sign-in page in the system's sign-in
/// window. That window shares Safari's cookies, so a sign-in link opened in
/// Safari, a keel session there or a passkey all work (RFC 8252).
struct SignInView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.webAuthenticationSession) private var webAuth
    @State private var address = ""
    @State private var busy = false

    var body: some View {
        VStack(spacing: 20) {
            Spacer()
            Image(systemName: "envelope.fill")
                .font(.system(size: 44))
                .foregroundStyle(.white)
                .frame(width: 88, height: 88)
                .background(Color.accentColor, in: .rect(cornerRadius: 22))
            Text("Petrel")
                .font(.largeTitle.bold())
            Text("Sign in to your Petrel server.")
                .foregroundStyle(.secondary)
            TextField("mail.example.com", text: $address)
                .textFieldStyle(.roundedBorder)
                .frame(maxWidth: 340)
                .autocorrectionDisabled()
                #if os(iOS)
                .textInputAutocapitalization(.never)
                .keyboardType(.URL)
                #endif
                .onSubmit(go)
            Button("Continue", action: go)
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .disabled(url == nil || busy)
            if let error = model.error {
                Text(error).font(.footnote).foregroundStyle(.red)
            }
            Spacer()
        }
        .padding()
        .onAppear { address = model.server?.absoluteString ?? "" }
    }

    /// The address typed, with https:// unless it says otherwise.
    private var url: URL? {
        var s = address.trimmingCharacters(in: .whitespaces)
        guard !s.isEmpty else { return nil }
        if !s.contains("://") { s = (s.hasPrefix("localhost") || s.hasPrefix("127.") ? "http://" : "https://") + s }
        guard let u = URL(string: s), u.host() != nil, u.scheme == "https" || u.scheme == "http" else { return nil }
        var c = URLComponents(url: u, resolvingAgainstBaseURL: false)
        c?.path = ""
        c?.query = nil
        return c?.url
    }

    private func go() {
        guard let url, !busy else { return }
        model.error = nil
        model.server = url
        let pkce = PKCE()
        let start = PetrelAPI(server: url).signInURL(challenge: pkce.challenge)
        busy = true
        Task {
            defer { busy = false }
            do {
                let back = try await webAuth.authenticate(using: start, callbackURLScheme: "petrel", preferredBrowserSession: .shared)
                let code = URLComponents(url: back, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "code" }?.value
                guard let code else { model.error = String(localized: "The server sent no sign-in code."); return }
                await model.signedIn(code: code, verifier: pkce.verifier)
            } catch ASWebAuthenticationSessionError.canceledLogin {
                // closed by the user: nothing to say
            } catch {
                model.error = error.localizedDescription
            }
        }
    }
}
