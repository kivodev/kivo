import KivoCore
import KivoUI
import SwiftUI

/// Audio & Subtitles over the page: the versions, with more than one, and
/// the version's audio and subtitles, side by side, the ones that play
/// checked. A choice applies at once, and Back closes it. Another version's
/// tracks start at the server's choice. Tracks remembered for a show can go
/// back to automatic, and subtitles be searched for.
struct PlaybackChoices: View {
    let tracks: ChosenTracks
    let model: WorkPage
    let downloaded: (_ versionId: String, _ track: Track) -> Void
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @State private var searching = false

    var body: some View {
        let version = tracks.version
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 6) {
            Text("Audio & Subtitles")
                .kivoStyle(KivoTokens.TextSize.xl, weight: KivoTokens.Weight.bold)
                .foregroundStyle(palette.text)
                .padding(.leading, ChoiceStyle.inset)
            HStack(alignment: .top, spacing: KivoTokens.spacing * 8) {
                if tracks.work.versions.count > 1 {
                    ChoiceColumn(title: String(localized: "Version")) {
                        ForEach(tracks.work.versions, id: \.id) { item in
                            choice(DetailWords.versionLabel(item), detail: Display.app.size(bytes: item.sizeBytes), chosen: item.id == version.id) {
                                model.chooseVersion(id: item.id)
                            }
                        }
                    }
                }
                if !tracks.audio.isEmpty {
                    ChoiceColumn(title: String(localized: "Audio"), remembered: tracks.remembers("audio")) {
                        ForEach(tracks.audio, id: \.id) { track in
                            choice(track.pickerName.name, detail: track.pickerName.note, chosen: track.id == tracks.audioId) { model.chooseAudio(id: track.id) }
                        }
                        if tracks.remembers("audio") {
                            choice(String(localized: "Use automatic")) { model.chooseAudio(id: nil) }
                        }
                    }
                }
                ChoiceColumn(title: String(localized: "Subtitles"), remembered: tracks.remembers("subtitle")) {
                    choice(String(localized: "Off"), chosen: tracks.subtitleId == SUBTITLES_OFF) { model.chooseSubtitle(id: SUBTITLES_OFF) }
                    ForEach(tracks.subtitles, id: \.id) { track in
                        choice(track.pickerName.name, detail: track.pickerName.note, chosen: track.id == tracks.subtitleId) { model.chooseSubtitle(id: track.id) }
                    }
                    if tracks.remembers("subtitle") {
                        choice(String(localized: "Use automatic")) { model.chooseSubtitle(id: nil) }
                    }
                    if SubtitleSearch.shared.offered(version: version) {
                        choice(String(localized: "Search subtitles…")) { searching = true }
                    }
                }
            }
            .frame(maxHeight: 520)
        }
        .padding(KivoTokens.spacing * 10)
        .background(palette.surfaceRaised, in: RoundedRectangle(cornerRadius: 48))
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
        .presentationBackground(.black.opacity(0.6))
        .sheet(isPresented: $searching) {
            SubtitleSearchList(
                display: server.display,
                search: { try await server.session.playback.subtitleResults(version: version) },
                download: { result in
                    let track = try await server.session.playback.addSubtitle(version: version, resultId: result.id)
                    downloaded(version.id, track)
                    model.chooseSubtitle(id: track.id)
                }
            )
        }
    }

    private func choice(_ title: String, detail: String? = nil, chosen: Bool = false, choose: @escaping () -> Void) -> some View {
        Button(action: choose) {
            HStack(spacing: KivoTokens.spacing * 4) {
                Image(systemName: "checkmark")
                    .fontWeight(.semibold)
                    .opacity(chosen ? 1 : 0)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 0) {
                    Text(title)
                    if let detail {
                        Text(detail)
                            .kivoStyle(KivoTokens.TextSize.xs)
                            .opacity(0.7)
                    }
                }
                .lineLimit(1)
                Spacer(minLength: 0)
            }
        }
        .buttonStyle(ChoiceStyle())
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

/// One list of choices under its name.
private struct ChoiceColumn<Choices: View>: View {
    let title: String
    /// Whether the show remembers the choice.
    var remembered = false
    @ViewBuilder let choices: () -> Choices
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            Text(remembered ? "\(title) · \(String(localized: "Remembered for this show"))" : title)
                .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.textMuted)
                .lineLimit(1)
                .padding(.leading, ChoiceStyle.inset)
            ScrollView {
                VStack(spacing: KivoTokens.spacing) { choices() }
            }
            .scrollClipDisabled()
            .fixedSize(horizontal: false, vertical: false)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .focusSection()
    }
}

/// A choice, white while it has focus.
private struct ChoiceStyle: ButtonStyle {
    static let inset = KivoTokens.spacing * 5
    @Environment(\.isFocused) private var focused
    @Environment(\.kivoPalette) private var palette

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
            .foregroundStyle(focused ? .black : palette.text)
            .padding(.horizontal, Self.inset)
            .padding(.vertical, KivoTokens.spacing * 3)
            .background(focused ? .white : .clear, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.lg))
            .scaleEffect(configuration.isPressed ? 0.98 : 1)
    }
}
