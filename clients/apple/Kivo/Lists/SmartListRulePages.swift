import KivoCore
import KivoUI
import SwiftUI

/// The fields a new rule can start from, in the catalog's order.
struct FieldsPage: View {
    let fields: [WorkField]
    let choose: (WorkField) -> Void

    var body: some View {
        List {
            ForEach(fields, id: \.field) { field in
                ChoiceRow(title: SmartListWords.field(field), detail: nil, chosen: false) { choose(field) }
                    .accessibilityIdentifier("field:\(field.field)")
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle(String(localized: "Field"))
        .toolbarTitleDisplayMode(.inline)
        .kivoPageBackground()
    }
}

/// Show: the kinds the catalog offers, in its order, any number of them.
struct KindsPage: View {
    @Binding var draft: SmartListDraft
    let offered: [WorkKind]

    var body: some View {
        List {
            ForEach(offered, id: \.self) { kind in
                ChoiceRow(title: SmartListWords.kind(kind), detail: nil, chosen: draft.kinds.contains(kind)) {
                    let others = draft.kinds.contains(kind) ? draft.kinds.filter { $0 != kind } : draft.kinds + [kind]
                    draft = draft.showing(kinds: offered.filter(others.contains))
                }
                .accessibilityIdentifier("kind:\(kind.value)")
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle(String(localized: "Show"))
        .toolbarTitleDisplayMode(.inline)
        .kivoPageBackground()
    }
}

/// Libraries: All, or any of the libraries the user sees.
struct LibrariesPage: View {
    @Binding var draft: SmartListDraft
    @Environment(ServerModel.self) private var server

    var body: some View {
        List {
            ChoiceRow(title: String(localized: "All"), detail: nil, chosen: draft.libraries.isEmpty) {
                draft = draft.inLibraries(libraries: [])
            }
            ForEach(server.libraries, id: \.id) { library in
                ChoiceRow(title: library.name, detail: nil, chosen: draft.libraries.contains(library.id)) {
                    draft = draft.inLibraries(libraries: draft.libraries.symmetricDifference([library.id]))
                }
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle(String(localized: "Libraries"))
        .toolbarTitleDisplayMode(.inline)
        .kivoPageBackground()
    }
}

/// A rule's page: its field, its operator, then values by the operator's
/// arity, chosen from the field's values or typed.
struct RulePage: View {
    @Binding var rule: RuleDraft
    let fields: [WorkField]
    @Binding var names: [String: String]
    let session: KivoSession
    /// The unit of a period, one of [units].
    @State private var unit = "D"
    @State private var search = ""
    /// The field's values, as the search found them.
    @State private var found: [WorkFieldValue] = []

    private static let units: [(code: String, label: String)] = [
        ("D", String(localized: "Days")),
        ("W", String(localized: "Weeks")),
        ("M", String(localized: "Months")),
        ("Y", String(localized: "Years")),
    ]

    private var field: WorkField? { fields.first { $0.field == rule.field } }

    var body: some View {
        Form {
            Section {
                Picker(String(localized: "Field"), selection: Binding(get: { rule.field }, set: choose)) {
                    ForEach(fields, id: \.field) { Text(SmartListWords.field($0)).tag($0.field) }
                }
                .accessibilityIdentifier("rule-field")
                if let field {
                    Picker(String(localized: "Condition"), selection: Binding(get: { rule.op }, set: chooseOp)) {
                        ForEach(field.ops, id: \.op) { Text(SmartListWords.op($0.op, type: field.type)).tag($0.op) }
                    }
                    .accessibilityIdentifier("rule-op")
                }
            }
            if let field, rule.arity != 0 {
                values(field)
            }
        }
        .pickerStyle(.navigationLink)
        .scrollContentBackground(.hidden)
        .scrollDismissesKeyboard(.interactively)
        .navigationTitle(field.map(SmartListWords.field) ?? "")
        .toolbarTitleDisplayMode(.inline)
        .kivoPageBackground()
        // On the form: a section with no rows yet never appears, so it couldn't start its own read.
        .task(id: "\(rule.field)/\(search)") { await readValues() }
    }

    /// Reads the field's values, a moment after a search stops changing.
    private func readValues() async {
        guard let field, field.valueSource != nil else { return }
        if !search.isEmpty {
            do {
                try await Task.sleep(for: .milliseconds(350))
            } catch {
                return
            }
        }
        let trimmed = search.trimmingCharacters(in: .whitespaces)
        if let values = try? await session.library.workFieldValues(field: field.field, search: trimmed.isEmpty ? nil : trimmed, ids: nil) {
            found = values
        }
    }

    /// A new field keeps the rule's operator if it has it, its first if not; the values start over.
    private func choose(_ newField: String) {
        guard newField != rule.field, let field = fields.first(where: { $0.field == newField }) else { return }
        search = ""
        found = []
        rule = rule.withField(field: field)
    }

    /// A new operator keeps values it reads the same way.
    private func chooseOp(_ newOp: String) {
        guard let field, let op = field.ops.first(where: { $0.op == newOp }) else { return }
        rule = rule.withOp(op: op)
    }

    @ViewBuilder private func values(_ field: WorkField) -> some View {
        if SmartLists.shared.isPeriod(op: rule.op) {
            periodSection
        } else if field.valueSource != nil {
            ValueChooser(rule: $rule, field: field, names: $names, search: $search, found: found)
        } else {
            Section {
                ForEach(rule.values.indices, id: \.self) { index in
                    TextField(placeholder(field, index), text: text(field, at: index))
                        .keyboardType(field.type == .number ? .decimalPad : .default)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("rule-value-\(index)")
                }
            } footer: {
                if field.type == .date {
                    Text("Dates are YYYY-MM-DD.")
                } else if field.unit == "ms" {
                    Text("In minutes.")
                }
            }
        }
    }

    private func placeholder(_ field: WorkField, _ index: Int) -> String {
        if rule.arity == 2 { return index == 0 ? String(localized: "From") : String(localized: "To") }
        return field.type == .date ? "YYYY-MM-DD" : String(localized: "Value")
    }

    /// The value at [index] as typed; a duration is typed in minutes and held in milliseconds.
    private func text(_ field: WorkField, at index: Int) -> Binding<String> {
        Binding(
            get: { field.unit == "ms" && !rule.values[index].isEmpty ? SmartListWords.minutes(rule.values[index]) : rule.values[index] },
            set: { typed in
                let value = typed.trimmingCharacters(in: .whitespaces)
                var values = rule.values
                values[index] = field.unit == "ms" ? Double(value).map { String(Int($0 * 60000)) } ?? "" : value
                rule = rule.withValues(values: values)
            }
        )
    }

    /// A period: a number of days, weeks, months or years, held as P30D.
    private var periodSection: some View {
        let amount = Binding(
            get: { SmartLists.shared.periodAmount(value: rule.values.first ?? "") },
            set: { (typed: String) in
                rule = rule.withValues(values: [SmartLists.shared.period(amount: typed.filter(\.isNumber), unit: unit)])
            }
        )
        return Section {
            TextField(String(localized: "Number"), text: amount)
                .keyboardType(.numberPad)
                .accessibilityIdentifier("rule-value-0")
            Picker(String(localized: "Unit"), selection: Binding(get: { unit }, set: { newUnit in
                unit = newUnit
                if let value = rule.values.first, !value.isEmpty {
                    rule = rule.withValues(values: [SmartLists.shared.period(amount: SmartLists.shared.periodAmount(value: value), unit: newUnit)])
                }
            })) {
                ForEach(Self.units, id: \.code) { Text($0.label).tag($0.code) }
            }
        }
        .onAppear {
            if rule.values.first?.isEmpty == false { unit = SmartLists.shared.periodUnit(value: rule.values.first) }
        }
    }
}

/// A rule's values chosen from the field's: its inline choices, or for a
/// field with many, the ones chosen and what a search finds.
private struct ValueChooser: View {
    @Binding var rule: RuleDraft
    let field: WorkField
    @Binding var names: [String: String]
    @Binding var search: String
    let found: [WorkFieldValue]

    private var searches: Bool { field.valueSource == .search }

    var body: some View {
        if searches {
            Section {
                TextField(String(localized: "Search"), text: $search)
                    .autocorrectionDisabled()
                    .accessibilityIdentifier("value-search")
            }
            if !rule.values.isEmpty {
                Section(String(localized: "Chosen")) {
                    ForEach(rule.values, id: \.self) { value in
                        ChoiceRow(title: names[SmartLists.shared.nameKey(field: field.field, value: value)] ?? value, detail: nil, chosen: true) {
                            rule = rule.withValues(values: rule.values.filter { $0 != value })
                        }
                    }
                }
            }
        }
        Section {
            ForEach(found.filter { !searches || !rule.values.contains($0.value) }, id: \.value) { value in
                ChoiceRow(title: value.name, detail: nil, chosen: rule.values.contains(value.value)) { toggle(value) }
                    .accessibilityIdentifier("value:\(value.name)")
            }
        }
    }

    private func toggle(_ value: WorkFieldValue) {
        names[SmartLists.shared.nameKey(field: field.field, value: value.value)] = value.name
        rule = rule.withValues(values: rule.values.contains(value.value) ? rule.values.filter { $0 != value.value } : rule.values + [value.value])
    }
}
