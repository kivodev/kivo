import KivoCore
import KivoUI
import SwiftUI

/// What the next play uses, "English · Subtitles off", in one row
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
            let tracks = ChosenTracks(work: work, version: version, choice: choice)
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
                        Text(tracks.words)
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
                    PlaybackChoicesList(tracks: tracks, model: model, downloaded: downloaded) { choosing = false }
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

/// Audio & Subtitles: the versions, with more than one, and the version's
/// tracks, the ones that play checked. Another version's tracks start at the
/// server's choice. Tracks remembered for a show can go back to automatic,
/// and subtitles be searched for. A choice applies at once.
private struct PlaybackChoicesList: View {
    let tracks: ChosenTracks
    let model: WorkPage
    let downloaded: (_ versionId: String, _ track: Track) -> Void
    let close: () -> Void
    @Environment(ServerModel.self) private var server
    @State private var searching = false

    var body: some View {
        let work = tracks.work
        let version = tracks.version
        List {
            if work.versions.count > 1 {
                Section(String(localized: "Version")) {
                    ForEach(work.versions, id: \.id) { item in
                        ChoiceRow(title: DetailWords.versionLabel(item), detail: Display.app.size(bytes: item.sizeBytes), chosen: item.id == version.id) {
                            model.chooseVersion(id: item.id)
                        }
                    }
                }
            }
            if !tracks.audio.isEmpty {
                Section {
                    ForEach(tracks.audio, id: \.id) { track in
                        row(track, chosen: track.id == tracks.audioId) { model.chooseAudio(id: track.id) }
                    }
                    if tracks.remembers("audio") { automatic { model.chooseAudio(id: nil) } }
                } header: {
                    Text("Audio")
                } footer: {
                    if tracks.remembers("audio") { Text("Remembered for this show") }
                }
            }
            Section {
                ChoiceRow(title: String(localized: "Off"), detail: nil, chosen: tracks.subtitleId == SUBTITLES_OFF) { model.chooseSubtitle(id: SUBTITLES_OFF) }
                ForEach(tracks.subtitles, id: \.id) { track in
                    row(track, chosen: track.id == tracks.subtitleId) { model.chooseSubtitle(id: track.id) }
                }
                if tracks.remembers("subtitle") { automatic { model.chooseSubtitle(id: nil) } }
                if SubtitleSearch.shared.offered(version: version) {
                    Button(String(localized: "Search subtitles…")) { searching = true }
                        .accessibilityIdentifier("search-subtitles")
                }
            } header: {
                Text("Subtitles")
            } footer: {
                if tracks.remembers("subtitle") { Text("Remembered for this show") }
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
}
