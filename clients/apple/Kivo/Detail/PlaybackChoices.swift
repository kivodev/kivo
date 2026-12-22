import KivoCore
import KivoUI
import SwiftUI

/// What the next play uses, "4K HDR · English · Subtitles off", in one row
/// that opens a sheet of the versions and tracks to choose from.
struct PlaybackChoices: View {
    /// Nil until the page is read.
    let work: WorkDetail?
    let version: Version?
    let choice: PlayChoice
    let model: WorkPage
    let downloaded: (_ versionId: String, _ track: Track) -> Void
    @Environment(\.kivoPalette) private var palette
    @Environment(\.wide) private var wide
    @Environment(\.detailLoad) private var load
    @State private var choosing = false

    var body: some View {
        if let work, let version {
            let tracks = ChosenTracks(version: version, choice: choice)
            Button {
                choosing = true
            } label: {
                HStack(spacing: KivoTokens.spacing * 3) {
                    Image(systemName: "slider.horizontal.3")
                        .foregroundStyle(palette.textMuted)
                        .frame(width: 24)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Audio & Subtitles")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(palette.text)
                        Text(([version.name] + tracks.words).joined(separator: " · "))
                            .font(.footnote)
                            .foregroundStyle(palette.textMuted)
                    }
                    .multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.down")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(palette.textMuted)
                }
                .padding(.horizontal, KivoTokens.spacing * 4)
                .padding(.vertical, KivoTokens.spacing * 2)
                .frame(minHeight: Self.height)
                .background(palette.surfaceRaised, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.lg))
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isButton)
            .accessibilityIdentifier("playback-choices")
            .sheet(isPresented: $choosing) {
                NavigationStack {
                    PlaybackChoicesList(work: work, version: version, tracks: tracks, model: model, downloaded: downloaded) { choosing = false }
                }
                .presentationDetents([.medium, .large])
            }
            .wideWidth(KivoTokens.Container.form, wide: wide)
            .detailRow()
        } else if !load.loaded, load.problem == nil {
            SkeletonBlock(height: Self.height, radius: KivoTokens.Radius.lg)
                .detailRow()
        }
    }

    private static let height: CGFloat = 60
}

/// The tracks the next play uses: the ones chosen, else the server's.
private struct ChosenTracks {
    let audio: [Track]
    let subtitles: [Track]
    let audioId: String?
    let subtitleId: String

    init(version: Version, choice: PlayChoice) {
        audio = version.tracks.filter { $0.type == .audio }
        subtitles = version.tracks.filter { $0.type == .subtitle }
        audioId = choice.audioTrackId ?? version.audioTrackId
        subtitleId = choice.subtitleTrackId ?? version.subtitleTrackId ?? SUBTITLES_OFF
    }

    var words: [String] {
        let subtitle = subtitles.first { $0.id == subtitleId }?.name
        return [
            (audio.first { $0.id == audioId } ?? audio.first)?.name,
            subtitle.map { String(localized: "\($0) subtitles") } ?? String(localized: "Subtitles off"),
        ].compactMap { $0 }
    }
}

/// Audio & Subtitles: the versions, with more than one, and the version's
/// tracks, the ones that play checked. Another version's tracks start at the
/// server's choice. Tracks remembered for a show can go back to automatic,
/// and subtitles be searched for. A choice applies at once.
private struct PlaybackChoicesList: View {
    let work: WorkDetail
    let version: Version
    let tracks: ChosenTracks
    let model: WorkPage
    let downloaded: (_ versionId: String, _ track: Track) -> Void
    let close: () -> Void
    @Environment(ServerModel.self) private var server
    @State private var searching = false

    var body: some View {
        List {
            if work.versions.count > 1 {
                Section(String(localized: "Version")) {
                    ForEach(work.versions, id: \.id) { version in
                        ChoiceRow(title: DetailWords.versionLabel(version), detail: Display.app.size(bytes: version.sizeBytes), chosen: version.id == self.version.id) {
                            model.chooseVersion(id: version.id)
                        }
                    }
                }
            }
            if !tracks.audio.isEmpty {
                Section {
                    ForEach(tracks.audio, id: \.id) { track in
                        row(track, chosen: track.id == tracks.audioId) { model.chooseAudio(id: track.id) }
                    }
                    if remembers("audio") { automatic { model.chooseAudio(id: nil) } }
                } header: {
                    Text("Audio")
                } footer: {
                    if remembers("audio") { Text("Remembered for this show") }
                }
            }
            Section {
                ChoiceRow(title: String(localized: "Off"), detail: nil, chosen: tracks.subtitleId == SUBTITLES_OFF) { model.chooseSubtitle(id: SUBTITLES_OFF) }
                ForEach(tracks.subtitles, id: \.id) { track in
                    row(track, chosen: track.id == tracks.subtitleId) { model.chooseSubtitle(id: track.id) }
                }
                if remembers("subtitle") { automatic { model.chooseSubtitle(id: nil) } }
                if SubtitleSearch.shared.offered(version: version) {
                    Button(String(localized: "Search subtitles…")) { searching = true }
                        .accessibilityIdentifier("search-subtitles")
                }
            } header: {
                Text("Subtitles")
            } footer: {
                if remembers("subtitle") { Text("Remembered for this show") }
            }
        }
        .navigationTitle(String(localized: "Audio & Subtitles"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(String(localized: "Done"), action: close)
            }
        }
        .navigationDestination(isPresented: $searching) {
            SubtitleSearchView(
                search: { try await server.session.playback.subtitleResults(version: version) },
                download: { result in
                    let track = try await server.session.playback.addSubtitle(version: version, resultId: result.id)
                    downloaded(version.id, track)
                    model.chooseSubtitle(id: track.id)
                }
            )
        }
    }

    private func row(_ track: Track, chosen: Bool, choose: @escaping () -> Void) -> some View {
        ChoiceRow(title: track.pickerName.name, detail: track.pickerName.note, chosen: chosen, choose: choose)
    }

    private func automatic(_ choose: @escaping () -> Void) -> some View {
        Button(String(localized: "Use automatic"), action: choose)
    }

    /// Whether the show remembers a choice of this [kind], "audio" or "subtitle".
    private func remembers(_ kind: String) -> Bool {
        work.savedSeriesTracks?.contains(kind) == true
    }
}
