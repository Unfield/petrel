import SwiftUI

/// The out-of-office reply of one mailbox: on or off, an optional time
/// span, a subject and the text. The mailbox's server sends it.
struct VacationView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    @State private var account = 0
    @State private var v = PetrelAPI.Vacation()
    @State private var supported = true
    @State private var loading = true
    @State private var saving = false
    @State private var error: String?
    @State private var span = false
    @State private var start = Date.now
    @State private var end = Calendar.current.date(byAdding: .day, value: 7, to: .now) ?? .now

    private static let day: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    var body: some View {
        NavigationStack {
            Form {
                if model.accounts.count > 1 {
                    Picker("Mailbox", selection: $account) {
                        ForEach(model.accounts) { Text($0.email).tag($0.id) }
                    }
                }
                if loading {
                    ProgressView().frame(maxWidth: .infinity)
                } else if !supported {
                    Text("This mailbox's server can't send automatic replies.")
                        .foregroundStyle(.secondary)
                } else {
                    Section {
                        Toggle("Send automatic replies", isOn: $v.enabled)
                    }
                    if v.enabled {
                        Section {
                            Toggle("Only during a time span", isOn: $span)
                            if span {
                                DatePicker("From", selection: $start, displayedComponents: .date)
                                DatePicker("Until", selection: $end, in: start..., displayedComponents: .date)
                            }
                        }
                        Section("Automatic Reply") {
                            TextField("Subject", text: $v.subject)
                            TextField("Reply Text", text: $v.text, axis: .vertical)
                                .lineLimit(5...12)
                        }
                    }
                }
                if let error {
                    Text(error).foregroundStyle(.red).font(.footnote)
                }
            }
            .formStyle(.grouped)
            .navigationTitle("Out of Office")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save() }
                        .disabled(loading || saving || !supported || (v.enabled && v.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
                }
            }
            .task(id: account) { await load() }
            .onAppear { if account == 0 {
                    let last = UserDefaults.standard.integer(forKey: "lastAccount")
                    account = model.accounts.contains { $0.id == last } ? last : (model.accounts.first?.id ?? 0)
                } }
        }
        #if os(macOS)
        .frame(minWidth: 440, minHeight: 420)
        #endif
    }

    private func load() async {
        guard account != 0, let api = model.api else { return }
        loading = true
        error = nil
        defer { loading = false }
        do {
            let s = try await api.vacation(account: account)
            v = s.vacation
            supported = s.supported
            span = !v.from.isEmpty || !v.until.isEmpty
            if let d = Self.day.date(from: v.from) { start = d }
            if let d = Self.day.date(from: v.until) { end = d }
        } catch { self.error = error.localizedDescription }
    }

    private func save() {
        guard let api = model.api else { return }
        var out = v
        out.from = v.enabled && span ? Self.day.string(from: start) : ""
        out.until = v.enabled && span ? Self.day.string(from: end) : ""
        saving = true
        Task {
            defer { saving = false }
            do {
                try await api.setVacation(account: account, out)
                dismiss()
            } catch { self.error = error.localizedDescription }
        }
    }
}
