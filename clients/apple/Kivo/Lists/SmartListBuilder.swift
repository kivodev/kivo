import KivoCore
import KivoUI
import SwiftUI

/// The smart list builder, a sheet over the Lists tab, a smart list's page
/// or a filtered grid: the name, what to show, which libraries, the rules
/// and groups, the sort, and how many works match, driven by the server's
/// field catalog. A saved query this app can't edit whole is left alone,
/// and says so.
struct SmartListBuilder: View {
    private let list: WorkList?
    private let name: String
    private let query: WorkQuery?
    @Environment(ServerModel.self) private var server
    @Environment(\.dismiss) private var dismiss
    /// The catalog's fields of the types this app can edit.
    @State private var fields: [WorkField]?
    @State private var draft: SmartListDraft?
    @State private var refusal: SmartListRefusal?
    @State private var failure: String?
    @State private var problem: String?

    /// Opens the builder on [list]'s query.
    init(editing list: WorkList) {
        self.list = list
        name = list.name
        query = list.smart?.query
    }

    /// Opens the builder for a new list, starting from [query] and [name] when given.
    init(name: String = "", query: WorkQuery? = nil) {
        list = nil
        self.name = name
        self.query = query
    }

    var body: some View {
        NavigationStack {
            content
                .scrollContentBackground(.hidden)
                .navigationTitle(list == nil ? String(localized: "New Smart List") : String(localized: "Edit Smart List"))
                .toolbarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button(String(localized: "Cancel")) { dismiss() }
                    }
                    if let draft {
                        ToolbarItem(placement: .confirmationAction) {
                            Button(String(localized: "Save"), action: save)
                                .disabled(!draft.isReady)
                                .accessibilityIdentifier("smart-list-save")
                        }
                    }
                }
                .kivoPageBackground()
        }
        .problemAlert($problem)
        .task { await load() }
    }

    @ViewBuilder private var content: some View {
        if let refusal {
            MessageView(
                String(localized: "This list can't be edited here."),
                sentence: refusal == .newerVersion
                    ? String(localized: "It was made by a newer version of Kivo. It stays as it is.")
                    : String(localized: "It uses a rule this version of Kivo doesn't know. It stays as it is.")
            )
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let fields, let draft = Binding($draft) {
            SmartListForm(draft: draft, fields: fields, startingQuery: query)
        } else if let failure {
            Form {
                Section { FailureRow(message: failure) { Task { await load() } } }
            }
        } else {
            LoadingView(String(localized: "Loading…"))
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    private func load() async {
        do {
            let start = try await server.session.lists.editor.load(name: name, query: query)
            fields = start.fields
            failure = nil
            refusal = start.refusal
            draft = start.draft
        } catch {
            failure = error.problemSentence
        }
    }

    private func save() {
        guard let draft else { return }
        Task {
            guard let saved = try? await server.session.lists.editor.save(listId: list?.id, draft: draft) else { return }
            if let failed = saved.problemOrNull() {
                problem = failed.listNameSentence
                return
            }
            if list == nil, let made = saved.getOrNull() { server.navigation.push(made.route) }
            dismiss()
        }
    }
}

/// The builder's form: Name, Show and Libraries, the rules, the groups,
/// Sort and the live count; each rule is a row opening its own page.
private struct SmartListForm: View {
    @Binding var draft: SmartListDraft
    let fields: [WorkField]
    let startingQuery: WorkQuery?
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    /// The page the form has open.
    @State private var opened: RulesPage?
    /// Chosen values' names, by `SmartLists.nameKey`.
    @State private var names: [String: String] = [:]
    /// The live count as a line, nil before the first answer or with no kinds.
    @State private var matching: String?
    @State private var canPreview = false

    var body: some View {
        Form {
            Section {
                TextField(String(localized: "Name"), text: Binding(get: { draft.name }, set: { draft = draft.named(name: $0) }))
                    .accessibilityIdentifier("smart-list-name")
            }
            Section {
                NavigationLink {
                    KindsPage(draft: $draft, offered: offeredKinds)
                } label: {
                    LabeledContent(String(localized: "Show"), value: draft.kinds.map(SmartListWords.kind).joined(separator: ", "))
                }
                .accessibilityIdentifier("smart-list-show")
                NavigationLink {
                    LibrariesPage(draft: $draft)
                } label: {
                    LabeledContent(String(localized: "Libraries"), value: librariesLabel)
                }
                .accessibilityIdentifier("smart-list-libraries")
            }
            Section {
                matchPicker(Binding(get: { draft.match }, set: { draft = draft.withMatch(match: $0) }))
                ForEach(draft.rules, id: \.id) { rule in row(rule) }
                    .onDelete { remove(draft.rules, at: $0) }
                ForEach(draft.groups, id: \.id) { group in
                    VStack(alignment: .leading, spacing: 0) {
                        HStack {
                            matchPicker(Binding(get: { group.match }, set: { draft = draft.withGroupMatch(id: group.id, match: $0) }), grouped: true)
                            Menu {
                                Button(String(localized: "Remove Group"), role: .destructive) {
                                    draft = draft.removingGroup(id: group.id)
                                }
                            } label: {
                                Image(systemName: "ellipsis").frame(width: 44, height: 44)
                            }
                            .accessibilityLabel(Text("Group actions"))
                        }
                        ForEach(group.rules, id: \.id) { rule in
                            Divider()
                            row(rule)
                        }
                        Divider()
                        addRule(toGroup: group.id)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 4)
                    .background(palette.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 12))
                    .overlay(alignment: .leading) { Capsule().fill(palette.accent).frame(width: 3) }
                }
                HStack {
                    addRule(toGroup: nil)
                    Spacer()
                    Button(String(localized: "Add Group"), systemImage: "plus") { chooseField(.newGroup) }
                        .accessibilityIdentifier("add-group")
                }
                .buttonStyle(.borderless)
            }
            Section { sortPicker }
        }
        .safeAreaInset(edge: .bottom) {
            if let matching {
                NavigationLink {
                    SmartListPreview(query: draft.query, session: server.session)
                } label: {
                    HStack {
                        Text(matching).monospacedDigit().accessibilityIdentifier("smart-list-count")
                        Spacer()
                        Text("Preview")
                        Image(systemName: "chevron.right").font(.caption.bold())
                    }
                    .padding()
                    .background(palette.accent.opacity(0.12), in: RoundedRectangle(cornerRadius: 16))
                    .padding(.horizontal)
                }
                .disabled(!canPreview)
                .padding(.vertical, 8)
                .background(.bar)
            }
        }
        // Each choice pushes its own list with a checkmark, as in the Settings app.
        .pickerStyle(.navigationLink)
        .scrollDismissesKeyboard(.interactively)
        .navigationDestination(item: $opened) { page in
            switch page {
            case .newRule(let groupId):
                FieldsPage(fields: offeredFields(keeping: nil)) { add($0, toGroup: groupId) }
            case .newGroup:
                FieldsPage(fields: offeredFields(keeping: nil), choose: addGroup)
            case .rule(let id):
                if let current = draft.rule(id: id) {
                    RulePage(
                        rule: Binding(get: { draft.rule(id: id) ?? current }, set: { new in draft = draft.changingRule(id: id) { _ in new } }),
                        fields: offeredFields(keeping: current.field),
                        names: $names,
                        kinds: draft.kinds,
                        session: server.session
                    )
                }
            }
        }
        .task {
            if let startingQuery {
                names = (try? await server.session.lists.editor.names(query: startingQuery, fields: fields)) ?? [:]
            }
        }
        .task(id: draft.previewQuery?.description) { await count() }
    }

    private var offeredKinds: [WorkKind] {
        SmartLists.shared.offeredKinds(fields: fields)
    }

    /// The fields a rule can use for the kinds showing, and the one a rule already has.
    private func offeredFields(keeping kept: String?) -> [WorkField] {
        SmartLists.shared.offeredFields(fields: fields, kinds: draft.kinds, kept: kept)
    }

    /// Removes the rules at [offsets] of [rules], the root's or a group's.
    private func remove(_ rules: [RuleDraft], at offsets: IndexSet) {
        offsets.map { rules[$0].id }.forEach { draft = draft.removingRule(id: $0) }
    }

    private var librariesLabel: String {
        if draft.libraries.isEmpty { return String(localized: "All") }
        return server.libraries.filter { draft.libraries.contains($0.id) }.map(\.name).joined(separator: ", ")
    }

    /// A rule's row, opening its page: "Genre is Comedy".
    private func row(_ rule: RuleDraft) -> some View {
        HStack(spacing: 0) {
            Button(role: .destructive) {
                draft = draft.removingRule(id: rule.id)
            } label: {
                Image(systemName: "minus.circle.fill").frame(width: 44, height: 44)
            }
            .accessibilityLabel(Text("Remove rule"))
            Button {
                opened = .rule(rule.id)
            } label: {
                HStack {
                    if let field = fields.first(where: { $0.field == rule.field }) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("\(SmartListWords.field(field)) \(SmartListWords.op(rule.op, type: field.type))")
                                .font(.subheadline).foregroundStyle(palette.textMuted)
                            Text(rule.isComplete ? SmartListWords.values(rule, of: field, names: names) : String(localized: "Choose"))
                                .foregroundStyle(palette.text).lineLimit(2)
                        }
                    }
                    Spacer()
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(palette.textMuted)
                }
                .frame(minHeight: 52)
                .contentShape(Rectangle())
            }
            .accessibilityIdentifier("rule:\(rule.field)")
        }
        .buttonStyle(.borderless)
    }

    /// Add Rule, in [groupId] or the root's: its field comes first.
    private func addRule(toGroup groupId: String?) -> some View {
        Button(String(localized: "Add Rule"), systemImage: "plus") { chooseField(.newRule(groupId: groupId)) }
            .frame(minHeight: 44)
            .buttonStyle(.borderless)
            .accessibilityIdentifier("add-rule")
    }

    /// Opens the fields [page] starts from, when the kinds offer any.
    private func chooseField(_ page: RulesPage) {
        if !offeredFields(keeping: nil).isEmpty { opened = page }
    }

    /// A new rule on [field], opened at once.
    private func add(_ field: WorkField, toGroup groupId: String?) {
        guard let rule = SmartLists.shared.blankRule(field: field) else { return }
        draft = draft.addingRule(rule: rule, groupId: groupId)
        opened = .rule(rule.id)
    }

    /// A new group with a new rule on [field], opened at once.
    private func addGroup(_ field: WorkField) {
        let group = SmartLists.shared.blankGroup(field: field)
        draft = draft.addingGroup(group: group)
        opened = group.rules.first.map { .rule($0.id) }
    }

    private func matchPicker(_ selection: Binding<RuleGroupMatch>, grouped: Bool = false) -> some View {
        let label = grouped ? String(localized: "Match in group") : String(localized: "Match")
        return HStack {
            Text(label).font(.subheadline.weight(.semibold))
            Spacer()
            Picker(label, selection: selection) {
                Text("All").tag(RuleGroupMatch.all)
                Text("Any").tag(RuleGroupMatch.any)
            }
            .pickerStyle(.segmented)
            .frame(maxWidth: 134)
            .accessibilityIdentifier(grouped ? "group-match" : "list-match")
        }
    }

    /// The sorts: each sortable field the kinds offer, and the one saved,
    /// in either direction, its own first, and Random.
    private var sortPicker: some View {
        let choices = draft.sortChoices(fields: fields)
        return Picker(String(localized: "Sort"), selection: Binding(
            get: { draft.sortTag(fields: fields) },
            set: { tag in
                if let choice = choices.first(where: { $0.tag == tag }) {
                    draft = draft.sorted(sort: [choice.key])
                }
            }
        )) {
            ForEach(choices, id: \.tag) { choice in
                let label = choice.field.map { SmartListWords.sort($0, direction: choice.direction) } ?? String(localized: "Random")
                Text(label).tag(choice.tag)
            }
        }
        .accessibilityIdentifier("smart-list-sort")
    }

    /// Reads the count a moment after the rules stop changing.
    private func count() async {
        canPreview = false
        matching = nil
        guard let query = draft.previewQuery else { return }
        do {
            let total = Int(try await server.session.lists.editor.count(query: query))
            guard !Task.isCancelled else { return }
            let line = SmartListWords.count(total, kinds: query.kinds)
            canPreview = total > 0
            matching = total == 1 ? String(localized: "\(line) matches") : String(localized: "\(line) match")
        } catch {
            guard !Task.isCancelled else { return }
            matching = error.problemSentence
        }
    }
}

/// What the form opens for a rule: the fields a new one starts from, or its page.
private enum RulesPage: Hashable {
    case newRule(groupId: String?)
    case newGroup
    case rule(String)
}
