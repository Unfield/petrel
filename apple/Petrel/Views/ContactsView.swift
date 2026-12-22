import SwiftUI

/// The address book, as the web app's Contacts page: people saved, and
/// people Petrel learned from mail, to write to, call, keep or change.
struct ContactsView: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State private var saved: [PetrelAPI.Contact] = []
    @State private var learned: [PetrelAPI.Contact] = []
    @State private var directory: [PetrelAPI.Contact] = []
    @State private var query = ""
    @State private var loading = true
    @State private var error: String?
    @State private var editing: PetrelAPI.Contact?
    @State private var writing: PetrelAPI.Contact?

    var body: some View {
        NavigationStack {
            List {
                if !saved.isEmpty {
                    Section("Contacts") { ForEach(saved) { row($0) } }
                }
                if !learned.isEmpty {
                    Section {
                        ForEach(learned) { row($0) }
                    } header: {
                        Text("From Your Mail")
                    } footer: {
                        Text("People you wrote with. Save one to keep their details.")
                    }
                }
                if !directory.isEmpty {
                    Section("From Your Address Books") { ForEach(directory) { row($0) } }
                }
            }
            .overlay {
                if loading && saved.isEmpty && learned.isEmpty && directory.isEmpty {
                    ProgressView()
                } else if let error {
                    ContentUnavailableView("Couldn’t Load Contacts", systemImage: "exclamationmark.triangle", description: Text(error))
                } else if saved.isEmpty && learned.isEmpty && directory.isEmpty {
                    if query.isEmpty {
                        ContentUnavailableView("No Contacts", systemImage: "person.2", description: Text("People you write with show here."))
                    } else {
                        ContentUnavailableView.search(text: query)
                    }
                }
            }
            .searchable(text: $query)
            .task(id: query) {
                if !query.isEmpty { try? await Task.sleep(for: .milliseconds(200)) }
                await load()
            }
            .refreshable { await load() }
            .navigationTitle("Contacts")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .navigationDestination(for: PetrelAPI.Contact.self) { c in
                ContactDetail(contact: c, edit: { editing = $0 }, write: { writing = $0 }, removed: { Task { await load() } })
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Done") { dismiss() } }
                ToolbarItem(placement: .primaryAction) {
                    Button("New Contact", systemImage: "plus") {
                        editing = PetrelAPI.Contact(email: "", name: "", phone: "", company: "", notes: "", groups: [], saved: false, uses: 0)
                    }
                }
            }
            .sheet(item: $editing) { c in
                ContactEditor(contact: c) { Task { await load() } }
            }
            .sheet(item: $writing) { c in
                ComposeView(initialTo: c.name.isEmpty ? c.email : "\(c.name.replacingOccurrences(of: #"[",<>]"#, with: "", options: .regularExpression)) <\(c.email)>")
            }
        }
    }

    private func row(_ c: PetrelAPI.Contact) -> some View {
        NavigationLink(value: c) {
            HStack(spacing: 12) {
                Avatar(name: c.name.isEmpty ? c.email : c.name)
                VStack(alignment: .leading, spacing: 1) {
                    Text(c.name.isEmpty ? c.email : c.name).lineLimit(1)
                    Text(c.company.isEmpty || c.name.isEmpty ? (c.name.isEmpty ? "" : c.email) : "\(c.company) · \(c.email)")
                        .font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
            }
        }
        .swipeActions(edge: .leading) {
            Button("New Email", systemImage: "square.and.pencil") { writing = c }.tint(.accentColor)
        }
    }

    private func load() async {
        guard let api = model.api else { return }
        loading = true
        do {
            (saved, learned, directory) = try await api.contacts(query)
            error = nil
        } catch is CancellationError {
        } catch {
            self.error = error.localizedDescription
        }
        loading = false
    }
}

/// A round with someone's initials.
private struct Avatar: View {
    let name: String
    var size: CGFloat = 36
    var body: some View {
        let letters = name.split(separator: " ").prefix(2).compactMap(\.first).map(String.init).joined().uppercased()
        Text(letters.isEmpty ? "?" : letters)
            .font(.system(size: size * 0.4, weight: .semibold))
            .foregroundStyle(.white)
            .frame(width: size, height: size)
            .background(Color.accentColor.gradient, in: .circle)
            .accessibilityHidden(true)
    }
}

struct ContactDetail: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    let contact: PetrelAPI.Contact
    let edit: (PetrelAPI.Contact) -> Void
    let write: (PetrelAPI.Contact) -> Void
    let removed: () -> Void
    @State private var confirm = false

    var body: some View {
        List {
            Section {
                VStack(spacing: 8) {
                    Avatar(name: contact.name.isEmpty ? contact.email : contact.name, size: 72)
                    Text(contact.name.isEmpty ? contact.email : contact.name).font(.title2.bold()).multilineTextAlignment(.center)
                    if !contact.company.isEmpty { Text(contact.company).foregroundStyle(.secondary) }
                }
                .frame(maxWidth: .infinity)
                .listRowBackground(Color.clear)
            }
            Section {
                Button { write(contact) } label: { LabeledContent("Email") { Text(contact.email) } }
                if !contact.phone.isEmpty, let url = URL(string: "tel:" + contact.phone.filter { $0.isNumber || $0 == "+" }) {
                    Link(destination: url) { LabeledContent("Phone") { Text(contact.phone) } }
                }
                if !contact.groups.isEmpty {
                    LabeledContent("Groups") { Text(contact.groups.joined(separator: ", ")) }
                }
            }
            if !contact.notes.isEmpty {
                Section("Notes") { Text(contact.notes) }
            }
            Section {
                Button("New Email", systemImage: "square.and.pencil") { write(contact) }
                Button(contact.saved ? "Edit" : "Save as Contact", systemImage: contact.saved ? "pencil" : "person.crop.circle.badge.plus") { edit(contact) }
                if contact.saved {
                    Button("Delete Contact", systemImage: "trash", role: .destructive) { confirm = true }
                }
            }
        }
        .navigationTitle(contact.name.isEmpty ? contact.email : contact.name)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .confirmationDialog("Delete this contact?", isPresented: $confirm, titleVisibility: .visible) {
            Button("Delete Contact", role: .destructive) {
                Task {
                    try? await model.api?.saveContact(contact, remove: true)
                    removed()
                    dismiss()
                }
            }
        } message: {
            Text("Mail from them stays. They may still be suggested while you write.")
        }
    }
}

struct ContactEditor: View {
    @Environment(MailModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @State var contact: PetrelAPI.Contact
    let saved: () -> Void
    @State private var groups = ""
    @State private var error: String?
    @State private var busy = false
    private let was: String

    init(contact: PetrelAPI.Contact, saved: @escaping () -> Void) {
        _contact = State(initialValue: contact)
        _groups = State(initialValue: contact.groups.joined(separator: ", "))
        was = contact.saved ? contact.email : ""
        self.saved = saved
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $contact.name).textContentType(.name)
                    TextField("Email", text: $contact.email)
                        .textContentType(.emailAddress)
                        #if os(iOS)
                        .keyboardType(.emailAddress)
                        .textInputAutocapitalization(.never)
                        #endif
                        .autocorrectionDisabled()
                    TextField("Phone", text: $contact.phone)
                        .textContentType(.telephoneNumber)
                        #if os(iOS)
                        .keyboardType(.phonePad)
                        #endif
                    TextField("Company", text: $contact.company).textContentType(.organizationName)
                }
                Section {
                    TextField("Groups", text: $groups)
                } footer: {
                    Text("Separate groups with commas. Typing a group’s name in To adds everyone in it.")
                }
                Section("Notes") {
                    TextField("Notes", text: $contact.notes, axis: .vertical).lineLimit(3...8)
                }
                if let error {
                    Text(error).foregroundStyle(.red)
                }
            }
            .navigationTitle(contact.saved ? "Edit Contact" : "New Contact")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save() }
                        .disabled(busy || !contact.email.contains("@"))
                }
            }
        }
    }

    private func save() {
        guard let api = model.api else { return }
        busy = true
        error = nil
        contact.email = contact.email.trimmingCharacters(in: .whitespaces)
        contact.groups = groups.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        Task {
            do {
                try await api.saveContact(contact, was: was)
                saved()
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
            busy = false
        }
    }
}
