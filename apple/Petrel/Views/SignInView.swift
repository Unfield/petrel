import SwiftUI

/// Which Petrel to use, then its own sign-in page.
struct SignInView: View {
    @Environment(MailModel.self) private var model
    @State private var address = ""
    @State private var signingIn: URL?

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
                .disabled(url == nil)
            if let error = model.error {
                Text(error).font(.footnote).foregroundStyle(.red)
            }
            Spacer()
        }
        .padding()
        .onAppear { address = model.server?.absoluteString ?? "" }
        .sheet(item: $signingIn) { url in
            NavigationStack {
                SignInWebView(url: url.appending(path: "mail")) {
                    signingIn = nil
                    Task { await model.signedIn() }
                }
                .navigationTitle(url.host() ?? "Petrel")
                #if os(iOS)
                .navigationBarTitleDisplayMode(.inline)
                #endif
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { signingIn = nil }
                    }
                }
            }
            #if os(macOS)
            .frame(minWidth: 520, minHeight: 640)
            #endif
        }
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
        guard let url else { return }
        model.error = nil
        model.server = url
        signingIn = url
    }
}

extension URL: @retroactive Identifiable {
    public var id: String { absoluteString }
}
