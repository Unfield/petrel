import SwiftUI

/// Gmail's "Manage subscriptions": the newsletters in the inbox by sender,
/// those sending most first, to leave in one tap and clear out.
struct SubscriptionsView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @State private var subs: [PetrelAPI.Subscription]?
    @State private var error: String?
    @State private var busy: String?
    @State private var clearing: PetrelAPI.Subscription?

    var body: some View {
        NavigationStack {
            List {
                if let subs, !subs.isEmpty {
                    Section {
                        ForEach(subs) { row($0) }
                    } footer: {
                        Text("Unsubscribe leaves the list in one tap. Delete All puts what they sent in the trash.")
                    }
                }
            }
            .overlay {
                if let error {
                    ContentUnavailableView("Couldn’t Look Through the Inbox", systemImage: "exclamationmark.triangle", description: Text(error))
                } else if subs == nil {
                    ProgressView()
                } else if subs?.isEmpty == true {
                    ContentUnavailableView("No Newsletters", systemImage: "newspaper", description: Text("Newsletters in your inbox show here by sender."))
                }
            }
            .navigationTitle("Manage Subscriptions")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .confirmationDialog(clearing.map { String(localized: "Delete all \($0.count) from \($0.name.isEmpty ? $0.email : $0.name)?") } ?? "", isPresented: Binding(get: { clearing != nil }, set: { if !$0 { clearing = nil } }), titleVisibility: .visible) {
                Button("Delete All", role: .destructive) {
                    if let s = clearing { clear(s) }
                }
            }
            .task { await load() }
            .refreshable { await load() }
        }
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 480)
        #endif
    }

    private func row(_ s: PetrelAPI.Subscription) -> some View {
        let left = model.shared.unsubscribed.contains(s.email.lowercased())
        return HStack(spacing: 12) {
            Text(String((s.name.isEmpty ? s.email : s.name).prefix(1)).uppercased())
                .font(.headline)
                .frame(width: 36, height: 36)
                .background(Color.accentColor.opacity(0.15), in: Circle())
                .foregroundStyle(Color.accentColor)
            VStack(alignment: .leading, spacing: 2) {
                Text(s.name.isEmpty ? s.email : s.name).font(.headline).lineLimit(1)
                Text(s.count == 1 ? String(localized: "1 message") : String(localized: "\(s.count) messages"))
                    .font(.caption).foregroundStyle(.secondary)
                Text(s.subject).font(.caption).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer(minLength: 4)
            if busy == s.email {
                ProgressView()
            } else if left {
                Label("Unsubscribed", systemImage: "checkmark")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            } else {
                Button("Unsubscribe") { leave(s) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }
        }
        .swipeActions {
            Button("Delete All", systemImage: "trash", role: .destructive) { clearing = s }
        }
        .contextMenu {
            if !left { Button("Unsubscribe", systemImage: "bell.slash") { leave(s) } }
            Button("Delete All", systemImage: "trash", role: .destructive) { clearing = s }
        }
    }

    private func load() async {
        do {
            subs = try await model.api?.subscriptions() ?? []
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func leave(_ s: PetrelAPI.Subscription) {
        busy = s.email
        Task {
            defer { busy = nil }
            do {
                guard let res = try await model.api?.unsubscribe(s.message) else { return }
                if !res.done, let url = res.url { openURL(url) }
                guard res.done || res.url != nil else { return }
                let list = [s.email.lowercased()] + model.shared.unsubscribed.filter { $0 != s.email.lowercased() }
                model.setShared("unsubscribed", Array(list.prefix(500))) { $0.unsubscribed = Array(list.prefix(500)) }
            } catch {
                self.error = nil
                model.error = error.localizedDescription
            }
        }
    }

    private func clear(_ s: PetrelAPI.Subscription) {
        subs?.removeAll { $0.email == s.email }
        model.sweep(from: s.email, name: s.name.isEmpty ? s.email : s.name, action: "trash")
    }
}
