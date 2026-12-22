import KivoCore
import KivoUI
import SwiftUI

/// A movie, an episode or another video: Play or Resume, Watchlist, Watched
/// and Download, the overview, and Audio & Subtitles, whose choices carry
/// into playback. A movie's cast and what's related to it follow in rows; an
/// episode has its series above its title, and its series' seasons, cast and
/// related titles in tabs. Play uses the ready download by default. Stream
/// Instead and Remove Download are in the ⋯ menu.
struct PlayableDetail: View {
    /// What shows of the work: its page's summary once read.
    let work: WorkSummary
    let page: WorkPageState
    /// Where the version and track choices go.
    let model: WorkPage
    @Environment(ServerModel.self) private var server
    @Environment(\.openWork) private var openWork
    @State private var tab = DetailTab.episodes
    /// Subtitles downloaded here, by version, shown until the work is read again with them.
    @State private var downloaded: [(versionId: String, track: Track)] = []
    /// File info, open over the page.
    @State private var showingFileInfo = false

    /// The version chosen; nil selects the work's default one.
    private var versionId: String? { page.choice.versionId }

    /// The version selected: the one chosen, else the one the user last
    /// played while the work still has it, else the first.
    private var version: Version? {
        guard let read = page.work else { return nil }
        let shown = downloaded.reduce(read) { $0.withTrack(versionId: $1.versionId, track: $1.track) }
        return shown.selectedVersion(versionId: versionId)
    }

    var body: some View {
        DetailPage(
            work: work,
            art: work.images.still ?? work.images.backdrop ?? work.images.poster,
            eyebrow: work.episode.map { episode in
                (label: episode.seriesTitle, open: { openWork(WorkRoute(seriesOf: episode)) })
            },
            details: DetailWords.details(work, genres: page.work?.genres),
            overview: page.work?.overview,
            tab: work.episode == nil ? nil : tab
        ) {
            actions
        } choices: {
            if work.available {
                PlaybackChoices(work: page.work, version: version, choice: page.choice, model: model) { versionId, track in
                    downloaded.append((versionId, track))
                }
            }
        } header: {
            DetailTabHeader(tab: $tab, page: page, model: model)
        } content: {
            if work.episode != nil {
                DetailTabContent(tab: tab, page: page, model: model, current: work.id, opened: true)
            } else if let read = page.work {
                CastRow(credits: read.credits)
                RelatedRows(work: read)
            }
        } menu: {
            menu
        }
        .sheet(isPresented: $showingFileInfo) {
            if let version {
                NavigationStack {
                    FileInfoView(facts: FileFacts.companion.of(version: version))
                }
            }
        }
    }

    private var canResume: Bool {
        guard work.resumeMs != nil else { return false }
        guard let read = page.work else { return true }
        return read.resumeAt(versionId: versionId) != nil
    }

    /// The download Play plays, once it's ready.
    private var download: DownloadItem? {
        server.readyDownload(of: work.id)
    }

    private var actions: some View {
        ActionRow(work: work, page: page) {
            PlayButton(label: canResume ? String(localized: "Resume") : String(localized: "Play"), left: canResume ? work.timeLeft : nil) {
                play(fromStart: false)
            }
        } extra: {
            DownloadButton(work: work, choice: choice)
        }
    }

    @ViewBuilder private var menu: some View {
        if work.available, canResume {
            RestartItem { play(fromStart: true) }
        }
        if let item = server.download(of: work.id) {
            Section {
                if work.available, download != nil {
                    Button {
                        stream(fromStart: false)
                    } label: {
                        Label(String(localized: "Stream instead"), systemImage: "antenna.radiowaves.left.and.right")
                    }
                }
                Button(role: .destructive) {
                    // A download that can't be removed stays in the list, and the app says why.
                    Task { server.tell(try? await server.session.downloads?.delete(id: item.id)) }
                } label: {
                    Label(String(localized: "Remove download"), systemImage: "trash")
                }
            }
        }
        if let episode = work.episode {
            Section {
                if let previous = episode.previousId {
                    Button {
                        openWork(WorkRoute(id: previous, kind: .episode))
                    } label: {
                        Label(String(localized: "Previous episode"), systemImage: "backward.end")
                    }
                }
                if let next = episode.nextId {
                    Button {
                        openWork(WorkRoute(id: next, kind: .episode))
                    } label: {
                        Label(String(localized: "Next episode"), systemImage: "forward.end")
                    }
                }
                Button {
                    openWork(WorkRoute(seriesOf: episode))
                } label: {
                    Label(String(localized: "Go to series"), systemImage: "tv")
                }
            }
        }
        if version != nil {
            Section {
                Button {
                    showingFileInfo = true
                } label: {
                    Label(String(localized: "File info"), systemImage: "info.circle")
                }
                .accessibilityIdentifier("file-info")
            }
        }
        Section {
            UserStateMenuItems(work: work)
            GoToLibraryItem(libraryId: work.libraryId)
        }
    }

    /// Plays the download when there's one ready, with the subtitle chosen where it has it, else streams.
    private func play(fromStart: Bool) {
        if let download {
            server.player.play(PlayChoice(workId: work.id, subtitleTrackId: page.choice.subtitleTrackId), fromStart: fromStart, downloadId: download.id)
        } else {
            stream(fromStart: fromStart)
        }
    }

    /// The work with the version and tracks chosen here.
    private var choice: PlayChoice {
        PlayChoice(workId: work.id, versionId: version?.id, audioTrackId: page.choice.audioTrackId, subtitleTrackId: page.choice.subtitleTrackId)
    }

    /// Plays from the server, at this device's streaming quality.
    private func stream(fromStart: Bool) {
        server.player.play(choice, fromStart: fromStart)
    }
}
