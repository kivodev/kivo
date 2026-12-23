import KivoCore
import KivoUI
import SwiftUI

/// A movie, an episode or another video: its title, details and overview;
/// Play or Resume, Watchlist, Watched and ⋯ on one line; and Audio &
/// Subtitles under it, whose choices carry into playback. An episode has its series above its title,
/// which opens the series, and its season's episodes below, opening on it.
/// Then the rows of ``DetailRows``.
struct PlayableDetail: View {
    let work: WorkSummary
    let page: WorkPageState
    let model: WorkPage
    @Environment(ServerModel.self) private var server
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette
    /// Subtitles downloaded here, by version, shown until the work is read again with them.
    @State private var downloaded: [(versionId: String, track: Track)] = []
    /// Audio & Subtitles, open over the page.
    @State private var choosing = false
    /// File info, open over the page.
    @State private var showingFileInfo = false
    /// Whether Play has focus, which it takes as the page opens.
    @FocusState private var playFocused: Bool

    /// The version selected: the one chosen, else the one the user last
    /// played while the work still has it, else the first.
    private var version: Version? {
        guard let read = page.work else { return nil }
        let shown = downloaded.reduce(read) { $0.withTrack(versionId: $1.versionId, track: $1.track) }
        return shown.selectedVersion(versionId: page.choice.versionId)
    }

    var body: some View {
        DetailPage(art: work.images.still ?? work.images.backdrop ?? work.images.poster) {
            VStack(alignment: .leading, spacing: KivoTokens.spacing * 6) {
                if let episode = work.episode {
                    Button(episode.seriesTitle) { openWork(WorkRoute(seriesOf: episode)) }
                        .buttonStyle(.borderless)
                        .font(.headline)
                }
                HeroTitle(work: work, details: DetailWords.details(work, genres: page.work?.genres) + quality(version), overview: page.work.map { $0.overview } ?? " ")
                actions
            }
        } rows: {
            if let episode = work.episode {
                VStack(alignment: .leading, spacing: TVLayout.titleGap) {
                    SeasonTitle(String(localized: "Season \(episode.seasonNumber)"))
                    SeasonRow(episodes: page.episodes?.items, focus: work.id)
                }
            }
            if let read = page.work {
                DetailRows(work: read)
            }
        }
        .defaultFocus($playFocused, true)
        .fullScreenCover(isPresented: $choosing) {
            if let tracks {
                PlaybackChoices(tracks: tracks, model: model) { versionId, track in
                    downloaded.append((versionId, track))
                }
            }
        }
        .sheet(isPresented: $showingFileInfo) {
            if let version {
                FileInfoPanel(facts: FileFacts.companion.of(version: version))
            }
        }
    }

    /// The picture of the version that plays, "4K HDR", for the end of the details line.
    private func quality(_ version: Version?) -> [String] {
        let words = Display.app.qualityBadges(version: version)
        return words.isEmpty ? [] : [words.joined(separator: " ")]
    }

    /// Opens File info while there's a version to describe.
    private var fileInfo: (() -> Void)? {
        version == nil ? nil : { showingFileInfo = true }
    }

    private var actions: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 4) {
            HStack(spacing: KivoTokens.spacing * 6) {
                if work.available {
                    PlayButton(label: canResume ? String(localized: "Resume") : String(localized: "Play"), left: canResume ? work.timeLeft : nil) {
                        play(fromStart: false)
                    }
                    .focused($playFocused)
                } else {
                    Text("This file is missing")
                        .kivoStyle(KivoTokens.TextSize.base, weight: KivoTokens.Weight.semibold)
                        .foregroundStyle(palette.danger)
                }
                UserStateButtons(work: work, page: page)
                MoreMenu(work: work, restart: work.available && canResume ? { play(fromStart: true) } : nil, fileInfo: fileInfo)
            }
            .focusSection()
            if work.available {
                ChoicesLine(tracks: tracks) { choosing = true }
            }
        }
    }

    /// What the next play uses, once the page is read.
    private var tracks: ChosenTracks? {
        guard let read = page.work, let version else { return nil }
        return ChosenTracks(work: read, version: version, choice: page.choice)
    }

    private var canResume: Bool {
        DetailWords.resume(work, read: page.work, versionId: page.choice.versionId) != nil
    }

    /// Plays from the server with the version and tracks chosen here.
    private func play(fromStart: Bool) {
        let choice = PlayChoice(workId: work.id, versionId: version?.id, audioTrackId: page.choice.audioTrackId, subtitleTrackId: page.choice.subtitleTrackId)
        server.player.play(choice, fromStart: fromStart)
    }
}
