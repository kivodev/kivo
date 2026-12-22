import KivoCore
import KivoUI
import SwiftUI

/// A series: its title, details and overview; Play or Resume of Next Up;
/// Watchlist, Watched and ⋯; then the seasons as tabs, the open one lit,
/// over the open season's episodes, a row of cards that opens on Next Up;
/// then the rows of ``DetailRows``. It opens on the season the core's `WorkPage` opens it on.
struct SeriesDetail: View {
    let series: WorkSummary
    let page: WorkPageState
    let model: WorkPage
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    /// Whether Play has focus, which it takes as the page opens.
    @FocusState private var playFocused: Bool

    private var seasons: [WorkSummary] {
        page.seasons?.getOrNull() as? [WorkSummary] ?? []
    }

    var body: some View {
        DetailPage(art: series.images.backdrop ?? series.images.poster) {
            VStack(alignment: .leading, spacing: KivoTokens.spacing * 6) {
                HeroTitle(work: series, details: DetailWords.seriesDetails(series), overview: page.work.map { $0.overview } ?? " ")
                if let nextUp = series.series?.nextUp {
                    Text(DetailWords.episodeTarget(nextUp))
                        .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.semibold)
                        .lineLimit(1)
                        .frame(maxWidth: 1000, alignment: .leading)
                    PlayButton(label: DetailWords.play(nextUp: nextUp), left: nextUp.resumeMs == nil ? nil : nextUp.timeLeft) {
                        server.play(nextUp.id)
                    }
                    .focused($playFocused)
                }
                HStack(spacing: KivoTokens.spacing * 6) {
                    UserStateButtons(work: series, page: page)
                    MoreMenu(work: series, restart: restart)
                }
                .focusSection()
            }
        } rows: {
            VStack(alignment: .leading, spacing: TVLayout.titleGap) {
                HStack(spacing: KivoTokens.spacing * 8) {
                    if seasons.count > 1 {
                        seasonPills
                    } else {
                        SeasonTitle(page.displayedSeason?.title ?? " ")
                    }
                    if let count = DetailWords.episodeCount(page.displayedSeason) {
                        Text(count)
                            .kivoStyle(KivoTokens.TextSize.xs)
                            .foregroundStyle(palette.textMuted)
                            .fixedSize()
                    }
                }
                SeasonRow(episodes: page.episodes?.items, focus: series.series?.nextUp?.id)
                    .id(page.episodes?.seasonId)
            }
            if let read = page.work {
                DetailRows(work: read, collections: false)
            }
        }
        .defaultFocus($playFocused, true)
    }

    /// Plays Next Up from its beginning, once it's started.
    private var restart: (() -> Void)? {
        guard let nextUp = series.series?.nextUp, nextUp.resumeMs != nil else { return nil }
        return { server.play(nextUp.id, fromStart: true) }
    }

    /// The seasons as tabs, "Season 1" with a check once watched, the open one lit.
    private var seasonPills: some View {
        ScrollView(.horizontal) {
            HStack(spacing: KivoTokens.spacing * 6) {
                ForEach(seasons, id: \.id) { season in
                    Button {
                        model.chooseSeason(id: season.id)
                    } label: {
                        HStack(spacing: KivoTokens.spacing * 2) {
                            Text(Self.seasonName(season))
                            if season.userState?.played == true {
                                Image(systemName: "checkmark")
                            }
                        }
                    }
                    .buttonStyle(TabStyle(current: season.id == page.selectedSeason?.id))
                    .accessibilityLabel(Text(season.title))
                    .accessibilityValue(Text(DetailWords.seasonState(season)))
                }
            }
        }
        .scrollClipDisabled()
        // As wide as its tabs, so what follows them sits beside them.
        .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
        .fixedSize(horizontal: seasons.count <= 6, vertical: true)
        .focusSection()
    }

    /// "Season 3", or Specials for season 0, or the season's title without a number.
    private static func seasonName(_ season: WorkSummary) -> String {
        guard let number = season.season?.number else { return season.title }
        return number == 0 ? String(localized: "Specials") : String(localized: "Season \(number)")
    }
}

/// A season's name over its episodes.
struct SeasonTitle: View {
    let title: String
    @Environment(\.kivoPalette) private var palette

    init(_ title: String) {
        self.title = title
    }

    var body: some View {
        Text(title)
            .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
            .foregroundStyle(palette.text)
    }
}

/// A season's episodes as a row of cards, opening on the episode [focus],
/// such as Next Up or the episode whose page it's on. Placeholders hold
/// their place until they're read.
struct SeasonRow: View {
    let episodes: [WorkSummary]?
    let focus: String?

    var body: some View {
        ScrollViewReader { scroller in
            ScrollView(.horizontal) {
                LazyHStack(alignment: .top, spacing: TVLayout.cardGap) {
                    if let episodes {
                        // A row with no synopses keeps its cards a line shorter.
                        let lines = episodes.contains { $0.synopsis != nil } ? 2 : 1
                        ForEach(episodes, id: \.id) { episode in
                            EpisodeLockup(episode: episode, lines: lines)
                                .id(episode.id)
                        }
                    } else {
                        ForEach(0..<4, id: \.self) { _ in
                            SkeletonCard(style: .landscape, width: TVLayout.episodeWidth)
                        }
                    }
                }
            }
            .scrollClipDisabled()
            // Once the episodes and the one to open on are read, and laid out.
            .task(id: [episodes?.first?.id, focus]) {
                if let focus { scroller.scrollTo(focus, anchor: .leading) }
            }
        }
        .focusSection()
    }
}

/// An episode's card in its season's row: its still, with how far through
/// it the user is or a check once watched, then its number and title, and
/// Watched, the time left or its runtime, running into [lines] lines of its
/// synopsis.
struct EpisodeLockup: View {
    let episode: WorkSummary
    var lines = 1
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Button {
            openWork(WorkRoute(episode))
        } label: {
            VStack(alignment: .leading, spacing: KivoTokens.spacing) {
                ZStack(alignment: .bottom) {
                    ArtworkImage(episode.images.still ?? episode.images.backdrop, title: episode.title, pointWidth: TVLayout.episodeWidth)
                    if let progress = episode.progress {
                        ProgressBar(value: progress)
                    }
                }
                .frame(width: TVLayout.episodeWidth, height: TVLayout.episodeWidth / CardStyle.landscape.aspect)
                .overlay(alignment: .topTrailing) {
                    if episode.userState?.played == true {
                        PlayedCheck().padding(KivoTokens.spacing * 2)
                    }
                }
                .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
                .background(palette.placeholder, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
                .cardLift()
                VStack(alignment: .leading, spacing: 0) {
                    Text(episode.episode.map { "\($0.number). \(episode.title)" } ?? episode.title)
                        .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
                        .foregroundStyle(palette.text)
                        .lineLimit(1)
                    detail
                        .kivoStyle(KivoTokens.TextSize.xs)
                        .foregroundStyle(palette.textMuted)
                        .lineLimit(lines, reservesSpace: true)
                        .multilineTextAlignment(.leading)
                }
                .frame(width: TVLayout.episodeWidth, alignment: .leading)
            }
        }
        .buttonStyle(.borderless)
        .contextMenu { WorkMenu(work: episode) }
    }

    /// "Watched", "18 min left" or "49m".
    private var status: String? {
        if episode.userState?.played == true { return String(localized: "Watched") }
        if episode.resumeMs != nil, let left = episode.timeLeft { return left }
        return episode.durationMs.map { Display.app.runtime(ms: $0.int64Value) }
    }

    /// Where the user is in it, then the synopsis.
    private var detail: Text {
        let time = status.map {
            Text(verbatim: $0)
                .fontWeight(KivoTokens.Weight.medium)
                .foregroundStyle(palette.text)
        }
        switch (time, episode.synopsis) {
        case let (time?, synopsis?): return Text("\(time) · \(synopsis)")
        case let (time?, nil): return time
        case let (nil, synopsis?): return Text(verbatim: synopsis)
        case (nil, nil): return Text(verbatim: " ")
        }
    }
}
