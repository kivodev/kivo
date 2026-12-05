import KivoCore
import KivoUI
import SwiftUI

// The pieces a section of Settings is made of, as the web TV's settings
// build theirs: rounded cards of rows with a hairline between them, each
// row a label (and a line of help) on the left and its control or value on
// the right. A row is one stop for the remote, and lights up whole, white
// with dark text, rather than scaling.

private extension CGFloat {
    /// The room around a row's contents.
    static let rowInset: CGFloat = 36
}

/// Whether focus is in the right panel: the last row or control there to take focus
/// said so, and the list's entries say it's not once one of them takes it back.
private struct SettingsPaneFocusKey: EnvironmentKey {
    static var defaultValue: Binding<Bool> { .constant(false) }
}

extension EnvironmentValues {
    var settingsPaneFocused: Binding<Bool> {
        get { self[SettingsPaneFocusKey.self] }
        set { self[SettingsPaneFocusKey.self] = newValue }
    }
}

/// A rounded card of rows with a hairline between each, and a note under it about them all.
struct SettingsCard<Content: View>: View {
    var footer: String?
    @ViewBuilder let content: () -> Content
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 3) {
            VStack(spacing: 0) {
                Group(subviews: content()) { rows in
                    ForEach(Array(rows.enumerated()), id: \.element.id) { index, row in
                        if index > 0 {
                            Rectangle().fill(palette.border).frame(height: 1)
                        }
                        row
                    }
                }
            }
            .background(palette.surface)
            .clipShape(RoundedRectangle(cornerRadius: 24))
            .overlay(RoundedRectangle(cornerRadius: 24).stroke(palette.border, lineWidth: 1))
            if let footer {
                Text(footer)
                    .kivoStyle(KivoTokens.TextSize.sm)
                    .foregroundStyle(palette.textMuted)
                    .padding(.horizontal, KivoTokens.spacing * 2)
            }
        }
    }
}

/// A row's look while it has focus or not: the whole row lit, the way the web TV's rows are.
struct SettingsRowStyle: ButtonStyle {
    @Environment(\.isFocused) private var focused
    @Environment(\.kivoPalette) private var palette
    @Environment(\.settingsPaneFocused) private var paneFocused

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(focused ? palette.bg : palette.text)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(focused ? palette.text : Color.clear)
            .opacity(configuration.isPressed ? 0.8 : 1)
            .animation(.easeOut(duration: 0.12), value: focused)
            .onChange(of: focused) { _, now in
                if now { paneFocused.wrappedValue = true }
            }
    }
}

/// A small control inside a row, such as Move up: a rounded platter lights behind it while it has focus.
struct SettingsIconStyle: ButtonStyle {
    @Environment(\.isFocused) private var focused
    @Environment(\.isEnabled) private var enabled
    @Environment(\.kivoPalette) private var palette
    @Environment(\.settingsPaneFocused) private var paneFocused

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(focused ? palette.bg : palette.text)
            .padding(KivoTokens.spacing * 3)
            .background(focused ? palette.text : Color.clear, in: RoundedRectangle(cornerRadius: 16))
            .opacity(enabled ? (configuration.isPressed ? 0.8 : 1) : 0.3)
            .animation(.easeOut(duration: 0.12), value: focused)
            .onChange(of: focused) { _, now in
                if now { paneFocused.wrappedValue = true }
            }
    }
}

/// A row's label, with its line of help under it and, for a setting kept on this
/// Apple TV alone, "This Apple TV" beside it; then [value] and [accessory] at the right.
struct SettingRowLabel: View {
    let label: String
    var description: String?
    var device = false
    var danger = false
    var value: String?
    /// The name of a symbol that says what the row does: a chevron for a row that opens something.
    var accessory: String?
    @Environment(\.isFocused) private var focused
    @Environment(\.isEnabled) private var enabled
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let muted = focused ? palette.bg.opacity(0.7) : palette.textMuted
        HStack(spacing: KivoTokens.spacing * 6) {
            VStack(alignment: .leading, spacing: KivoTokens.spacing) {
                HStack(spacing: KivoTokens.spacing * 3) {
                    Text(label)
                        .kivoStyle(KivoTokens.TextSize.base, weight: KivoTokens.Weight.medium)
                        .foregroundStyle(danger && !focused ? palette.danger : (focused ? palette.bg : palette.text))
                    if device {
                        Text(ThisDevice.name)
                            .kivoStyle(KivoTokens.TextSize.xs)
                            .foregroundStyle(muted)
                            .padding(.horizontal, KivoTokens.spacing * 3)
                            .overlay(Capsule().stroke(focused ? palette.bg.opacity(0.4) : palette.border, lineWidth: 1))
                    }
                }
                if let description {
                    Text(description)
                        .kivoStyle(KivoTokens.TextSize.sm)
                        .foregroundStyle(muted)
                }
            }
            Spacer(minLength: 0)
            if let value {
                Text(value)
                    .kivoStyle(KivoTokens.TextSize.base)
                    .foregroundStyle(muted)
                    .lineLimit(1)
            }
            if let accessory {
                Image(systemName: accessory)
                    .font(.kivo(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.semibold))
                    .foregroundStyle(muted)
            }
        }
        .padding(.horizontal, .rowInset)
        .padding(.vertical, KivoTokens.spacing * 5)
        .opacity(enabled ? 1 : 0.4)
    }
}

/// A row and, under it, why its last change wasn't kept, with Retry.
private struct RowWithFailure<Row: View>: View {
    let id: String?
    @ViewBuilder let row: () -> Row
    @Environment(SettingsStore.self) private var store

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            row()
            if let id, let failure = store.failures[id] {
                FailureRow(message: String(localized: "Couldn't save. \(failure.message)"), retry: failure.retry)
                    .padding(.horizontal, .rowInset)
                    .padding(.bottom, KivoTokens.spacing * 4)
            }
        }
    }
}

/// The switch a toggle row shows at its right.
struct SwitchLook: View {
    let on: Bool
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Capsule()
            .fill(on ? palette.accent : palette.textSubtle.opacity(0.5))
            .frame(width: 84, height: 48)
            .overlay(alignment: on ? .trailing : .leading) {
                Circle().fill(.white).padding(4)
            }
            .animation(.easeOut(duration: 0.12), value: on)
            .accessibilityHidden(true)
    }
}

/// A toggle as a row: its label at the left, its switch at the right, and OK flips it.
private struct RowToggleStyle: ToggleStyle {
    func makeBody(configuration: Configuration) -> some View {
        Button { configuration.isOn.toggle() } label: {
            HStack(spacing: KivoTokens.spacing * 6) {
                configuration.label
                SwitchLook(on: configuration.isOn)
                    .padding(.trailing, .rowInset)
            }
        }
        .buttonStyle(SettingsRowStyle())
        .focusEffectDisabled()
    }
}

/// A setting that's on or off.
struct ToggleRow: View {
    /// The row's name, which a change's failure is kept under.
    let id: String
    let label: String
    var description: String?
    var device = false
    @Binding var isOn: Bool

    var body: some View {
        RowWithFailure(id: id) {
            Toggle(isOn: $isOn) {
                SettingRowLabel(label: label, description: description, device: device)
            }
            .toggleStyle(RowToggleStyle())
        }
    }
}

/// A setting with a few choices: its current choice at the right, and OK opens
/// the choices where they are, as a menu, with a check by the current one.
struct ChoiceRow<Value: Hashable, Options: View>: View {
    let id: String
    let label: String
    var description: String?
    var device = false
    /// The current choice, as the row shows it.
    let value: String
    @Binding var selection: Value
    @ViewBuilder let options: () -> Options

    var body: some View {
        RowWithFailure(id: id) {
            Menu {
                Picker(label, selection: $selection, content: options)
            } label: {
                SettingRowLabel(label: label, description: description, device: device, value: value, accessory: "chevron.up.chevron.down")
            }
            .menuStyle(.button)
            .buttonStyle(SettingsRowStyle())
            .focusEffectDisabled()
        }
    }
}

/// A row that does something when it's pressed.
struct ActionRow: View {
    let label: String
    var description: String?
    var danger = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            SettingRowLabel(label: label, description: description, danger: danger)
        }
        .buttonStyle(SettingsRowStyle())
        .focusEffectDisabled()
    }
}

/// A row that opens a page over Settings.
struct LinkRow<Destination: View>: View {
    let label: String
    var description: String?
    @ViewBuilder let destination: () -> Destination

    var body: some View {
        NavigationLink(destination: destination) {
            SettingRowLabel(label: label, description: description, accessory: "chevron.right")
        }
        .buttonStyle(SettingsRowStyle())
        .focusEffectDisabled()
    }
}

/// A row that only shows a value, which the remote passes over.
struct ValueRow: View {
    let label: String
    var description: String?
    var value: String?

    var body: some View {
        SettingRowLabel(label: label, description: description, value: value)
    }
}

/// A row of Home or Libraries: its name, Move up and Move down, and its switch.
struct OrderedRow<Title: View>: View {
    let on: Binding<Bool>
    let canMoveUp: Bool
    let canMoveDown: Bool
    let move: (Int) -> Void
    /// Set for the section's first row, whose switch takes focus when the remote enters the panel.
    var first: FocusState<Bool>.Binding?
    @ViewBuilder let title: () -> Title
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        HStack(spacing: KivoTokens.spacing * 3) {
            title()
                .font(.kivo(KivoTokens.TextSize.base, weight: KivoTokens.Weight.medium))
                .foregroundStyle(palette.text)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button { move(-1) } label: {
                Image(systemName: "chevron.up").accessibilityLabel(Text("Move up"))
            }
            .buttonStyle(SettingsIconStyle())
            .disabled(!canMoveUp)
            Button { move(1) } label: {
                Image(systemName: "chevron.down").accessibilityLabel(Text("Move down"))
            }
            .buttonStyle(SettingsIconStyle())
            .disabled(!canMoveDown)
            switchButton
        }
        .padding(.horizontal, CGFloat.rowInset - KivoTokens.spacing * 3)
        .padding(.vertical, KivoTokens.spacing * 2)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private var switchButton: some View {
        let button = Button { on.wrappedValue.toggle() } label: {
            SwitchLook(on: on.wrappedValue)
        }
        .buttonStyle(SettingsIconStyle())
        .accessibilityValue(Text(on.wrappedValue ? "On" : "Off"))
        if let first {
            button.focused(first)
        } else {
            button
        }
    }
}
