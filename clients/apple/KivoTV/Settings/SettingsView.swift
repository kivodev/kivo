import KivoCore
import KivoUI
import SwiftUI

/// A topic of Settings, in the order the list shows them.
private enum SettingsTopic: CaseIterable, Identifiable {
    case account, playback, audio, subtitles, quality, home, libraries, about

    var id: Self { self }

    var title: String {
        switch self {
        case .account: String(localized: "Account")
        case .playback: String(localized: "Playback")
        case .audio: String(localized: "Audio")
        case .subtitles: String(localized: "Subtitles")
        case .quality: String(localized: "Quality")
        case .home: String(localized: "Home")
        case .libraries: String(localized: "Libraries")
        case .about: String(localized: "About")
        }
    }
}

/// Settings, as the Samsung and LG TVs lay theirs out: the topics in a list
/// at the left, and the one focused there, at once, at the right: the
/// account's settings, kept on the server for every app the user signs in
/// on, and this Apple TV's own. Right or Select goes into a topic and Left
/// or Menu comes back to the entry it left; Menu on the list is the
/// app's. Each change applies at once and says nothing unless it fails.
struct SettingsView: View {
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @State private var store = SettingsStore()
    /// The topic whose settings the right panel shows.
    @State private var shown = SettingsTopic.account
    /// Focus is in the right panel. While it is, only the shown entry of the list takes it,
    /// so Left comes back to the entry it left, not whichever is nearest.
    @State private var inPane = false
    @FocusState private var entry: SettingsTopic?
    /// The right panel's first stop, for Select on an entry to move focus to.
    @FocusState private var paneFirst: Bool

    var body: some View {
        HStack(alignment: .top, spacing: 0) {
            list
            Rectangle()
                .fill(palette.border)
                .frame(width: 1)
                .frame(maxHeight: .infinity)
                .padding(.horizontal, KivoTokens.spacing * 12)
            pane
        }
        .padding(.horizontal, 80)
        .padding(.top, 40)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .environment(store)
        .environment(\.settingsPaneFocused, $inPane)
        .defaultFocus($entry, .account)
        .onChange(of: entry) { _, now in
            guard let now else { return }
            shown = now
            inPane = false
        }
        .task { await store.load(using: server) }
    }

    private var list: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            // The sidebar's pill names the tab, so the heading only keeps its room: the entries line up with the section's cards.
            Text("Settings")
                .kivoStyle(KivoTokens.TextSize.xl2, weight: KivoTokens.Weight.bold)
                .padding(.bottom, KivoTokens.spacing * 6)
                .hidden()
                .accessibilityHidden(true)
            ForEach(SettingsTopic.allCases) { topic in
                Button { paneFirst = true } label: {
                    Text(topic.title).kivoStyle(KivoTokens.TextSize.base, weight: KivoTokens.Weight.medium)
                }
                .buttonStyle(EntryStyle(shown: shown == topic))
                .focusEffectDisabled()
                .focused($entry, equals: topic)
                .disabled(inPane && shown != topic)
            }
        }
        .frame(width: 380, alignment: .leading)
        // Right goes to the section's first row, as Select does, not to whichever row is level with the entry.
        .onMoveCommand { direction in
            if direction == .right { paneFirst = true }
        }
        .focusSection()
    }

    private var pane: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: KivoTokens.spacing * 8) {
                Text(shown.title)
                    .kivoStyle(KivoTokens.TextSize.xl2, weight: KivoTokens.Weight.bold)
                    .foregroundStyle(palette.text)
                content
            }
            .frame(maxWidth: 1000, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.bottom, 60)
        }
        .id(shown)
        .focusSection()
        // Menu goes back to the list's entry, where Menu again is the app's.
        .onExitCommand { entry = shown }
    }

    @ViewBuilder private var content: some View {
        switch shown {
        case .account: AccountSection(first: $paneFirst)
        case .playback: PlaybackSection(first: $paneFirst)
        case .audio: AudioSection(first: $paneFirst)
        case .subtitles: SubtitlesSection(first: $paneFirst)
        case .quality: QualitySection(first: $paneFirst)
        case .home: HomeSection(first: $paneFirst)
        case .libraries: LibrariesSection(first: $paneFirst)
        case .about: AboutSection(first: $paneFirst)
        }
    }
}

/// A topic in the list: lit white with dark text while focused, on a
/// quiet fill while its settings are the ones showing, and bare and muted otherwise.
private struct EntryStyle: ButtonStyle {
    let shown: Bool
    @Environment(\.isFocused) private var focused
    @Environment(\.kivoPalette) private var palette

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(focused ? palette.bg : shown ? palette.text : palette.textMuted)
            .padding(.horizontal, KivoTokens.spacing * 7)
            .padding(.vertical, KivoTokens.spacing * 4)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(focused ? palette.text : shown ? palette.surfaceHover : Color.clear, in: RoundedRectangle(cornerRadius: 16))
            .opacity(configuration.isPressed ? 0.8 : 1)
            .animation(.easeOut(duration: 0.12), value: focused)
    }
}
