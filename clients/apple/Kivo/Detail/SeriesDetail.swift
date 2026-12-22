import KivoCore
import KivoUI
import SwiftUI

/// A series: the episode Next Up is, with Play or Resume, then the overview,
/// and its seasons' episodes, cast and related titles in tabs. It opens on
/// the season the core's `WorkPage` opens it on; Specials are last, as the
/// server orders them. Download offers Next Up, the displayed season or the
/// whole series, and the ⋯ menu marks the season watched.
struct SeriesDetail: View {
    /// What shows of the series: its page's summary once read.
    let series: WorkSummary
    let page: WorkPageState
    /// Where a season chosen goes.
    let model: WorkPage
    @Environment(ServerModel.self) private var server
    @Environment(\.detailLoad) private var load
    @State private var tab = DetailTab.episodes
    @State private var confirmingPlayed = false
    @State private var downloading: EpisodesToDownload?

    /// What the download sheet is for.
    private enum EpisodesToDownload: Identifiable {
        case season(WorkSummary)
        case series

        var id: String {
            switch self {
            case let .season(season): season.id
            case .series: "series"
            }
        }
    }

    private var seasons: [WorkSummary] {
        page.seasons?.getOrNull() as? [WorkSummary] ?? []
    }

    /// The season whose episodes are on screen.
    private var season: WorkSummary? { page.displayedSeason }

    var body: some View {
        DetailPage(
            work: series,
            art: series.images.backdrop ?? series.images.poster,
            details: DetailWords.seriesDetails(series),
            overview: page.work?.overview,
            tab: tab
        ) {
            actions
        } choices: {
            EmptyView()
        } header: {
            DetailTabHeader(tab: $tab, page: page, model: model)
        } content: {
            DetailTabContent(tab: tab, page: page, model: model, current: series.series?.nextUp?.id)
        } menu: {
            if let next = series.series?.nextUp, next.available, next.resumeMs != nil {
                RestartItem { server.player.play(PlayChoice(workId: next.id), fromStart: true) }
            }
            UserStateMenuItems(work: series)
            if let season { seasonItem(season) }
            GoToLibraryItem(libraryId: series.libraryId)
        }
        .confirmationDialog(
            String(localized: "Mark \(unplayedInSeason) episodes as watched?"), isPresented: $confirmingPlayed, titleVisibility: .visible
        ) {
            Button(String(localized: "Mark as watched")) { setSeasonPlayed(true) }
        }
        // A pending confirmation belongs to the season that was on screen.
        .onChange(of: season?.id) { confirmingPlayed = false }
        .sheet(item: $downloading) { what in
            switch what {
            case let .season(season):
                DownloadEpisodesSheet(title: String(localized: "Download \(season.title)"), seasonIds: [season.id])
            case .series:
                DownloadEpisodesSheet(title: String(localized: "Download series"), seasonIds: seasons.map(\.id))
            }
        }
    }

    private var unplayedInSeason: Int {
        Int(season?.season?.unplayedCount ?? 0)
    }

    /// Marks the open season watched, asking first when that's more than one episode, or unwatched.
    private func seasonItem(_ season: WorkSummary) -> some View {
        let played = season.userState?.played == true
        return Button {
            if played {
                setSeasonPlayed(false)
            } else if unplayedInSeason > 1 {
                confirmingPlayed = true
            } else {
                setSeasonPlayed(true)
            }
        } label: {
            Label(
                played ? String(localized: "Mark \(season.title) as unwatched") : String(localized: "Mark \(season.title) as watched"),
                systemImage: played ? "eye.slash" : "checkmark.rectangle.stack"
            )
        }
        .accessibilityIdentifier("season-watched")
    }

    private func setSeasonPlayed(_ played: Bool) {
        guard let season else { return }
        Haptics.success()
        server.session.workActions.setPlayed(workId: season.id, played: played)
    }

    @ViewBuilder private var actions: some View {
        if !load.loaded, load.problem == nil {
            // Next Up comes with the series' page.
            ActionRowSkeleton()
        } else {
            let next = series.series?.nextUp
            ActionRow(work: series, page: page, target: next.map(DetailWords.episodeTarget)) {
                if let next {
                    PlayButton(label: DetailWords.play(nextUp: next), left: next.resumeMs == nil ? nil : next.timeLeft) {
                        server.player.play(PlayChoice(workId: next.id))
                    }
                }
            } extra: {
                downloadMenu
            }
        }
    }

    private var downloadMenu: some View {
        Menu {
            if let next = series.series?.nextUp, server.download(of: next.id) == nil {
                Button {
                    server.startDownload(next.id)
                } label: {
                    Label(String(localized: "Download \(DetailWords.episodeTarget(next))"), systemImage: "arrow.down.circle")
                }
            }
            if let season {
                Button {
                    downloading = .season(season)
                } label: {
                    Label(String(localized: "Download \(season.title)"), systemImage: "arrow.down.circle")
                }
            }
            Button {
                downloading = .series
            } label: {
                Label(String(localized: "Download series"), systemImage: "arrow.down.circle")
            }
            .disabled(seasons.isEmpty)
        } label: {
            DetailActionLabel(title: String(localized: "Download")) {
                Image(systemName: "arrow.down.circle").roundButtonSymbol()
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text("Download"))
        .accessibilityIdentifier("download")
    }
}
