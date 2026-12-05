import KivoCore
import KivoUI
import SwiftUI

/// A series: its title, details and overview; Play or Resume of Next Up,
/// with Play from beginning beside it once it's started, My List, watched
/// and ⋯; then the seasons as tabs, the open one lit, and the open season's
/// episodes as a row of cards that opens on Next Up; then more like this, trailers, cast and
/// extras. It opens on the season the core's `WorkPage` opens it on.
struct SeriesDetail: View {
    let series: WorkSummary
    let page: WorkPageState
    let model: WorkPage
    @Environment(ServerModel.self) private var server
    /// Whether Play has focus, which it takes as the page opens.
    @FocusState private var playFocused: Bool

    private var seasons: [WorkSummary] {
        page.seasons?.getOrNull() as? [WorkSummary] ?? []
    }

    var body: some View {
        DetailPage(art: series.images.backdrop ?? series.images.poster) {
            VStack(alignment: .leading, spacing: KivoTokens.spacing * 6) {
                HeroTitle(work: series, details: DetailWords.seriesDetails(series), overview: page.work.map { $0.overview } ?? " ")
                HStack(spacing: KivoTokens.spacing * 6) {
                    if let nextUp = series.series?.nextUp {
                        Button {
                            server.play(nextUp.id)
                        } label: {
                            Label(DetailWords.play(nextUp: nextUp), systemImage: Symbols.play)
                        }
                        .focused($playFocused)
                        if nextUp.progress != nil {
                            Button {
                                server.play(nextUp.id, fromStart: true)
                            } label: {
                                Image(systemName: Symbols.playFromBeginning)
                                    .accessibilityLabel(Text("Play from beginning"))
                            }
                            .buttonBorderShape(.circle)
                        }
                    }
                    UserStateButtons(work: series, page: page)
                    MoreMenu(work: series)
                }
            }
        } rows: {
            if seasons.count > 1 {
                seasonPills
            }
            SeasonRow(
                title: page.season?.title ?? " ",
                detail: DetailWords.episodeCount(page.season),
                episodes: page.episodes?.getOrNull() as? [WorkSummary],
                focus: series.series?.nextUp?.id
            )
            .id(page.episodesOf)
            if let read = page.work {
                DetailRows(work: read, collections: false)
            }
        }
        .defaultFocus($playFocused, true)
    }

    /// The seasons as tabs, "Season 1" with how many of its episodes are unwatched, or a check once watched, the open one lit.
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
                            } else if let unwatched = season.season?.unplayedCount, unwatched > 0 {
                                Text(verbatim: "\(unwatched)")
                                    .monospacedDigit()
                                    .padding(.horizontal, KivoTokens.spacing * 2.5)
                                    .background(.primary.opacity(0.15), in: Capsule())
                            }
                        }
                    }
                    .buttonStyle(TabStyle(current: season.id == page.season?.id))
                    .accessibilityLabel(Text(season.title))
                    .accessibilityValue(Text(DetailWords.seasonState(season)))
                }
            }
        }
        .scrollClipDisabled()
        .focusSection()
    }

    /// "Season 3", or Specials for season 0, or the season's title without a number.
    private static func seasonName(_ season: WorkSummary) -> String {
        guard let number = season.season?.number else { return season.title }
        return number == 0 ? String(localized: "Specials") : String(localized: "Season \(number)")
    }
}

/// A season's episodes as a row of cards under its title, opening on the
/// episode [focus], such as Next Up or the episode whose page it's on, and
/// marking the episode [viewing], the one whose page it's on.
/// Placeholders hold their place until they're read.
struct SeasonRow: View {
    let title: String
    var detail: String?
    let episodes: [WorkSummary]?
    let focus: String?
    var viewing: String?
    @Environment(\.kivoPalette) private var palette
    /// The row's focus scope, in which the episode [focus] names is where focus lands.
    @Namespace private var scope

    var body: some View {
        VStack(alignment: .leading, spacing: TVLayout.titleGap) {
            HStack(alignment: .firstTextBaseline) {
                Text(title)
                    .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                    .foregroundStyle(palette.text)
                Spacer()
                if let detail {
                    Text(detail)
                        .kivoStyle(KivoTokens.TextSize.xs)
                        .foregroundStyle(palette.textMuted)
                }
            }
            // The count ends over the fourth card's right edge.
            .frame(width: TVLayout.episodeWidth * 4 + TVLayout.cardGap * 3)
            ScrollViewReader { scroller in
                ScrollView(.horizontal) {
                    LazyHStack(alignment: .top, spacing: TVLayout.cardGap) {
                        if let episodes {
                            // A row with no synopses keeps its cards a line shorter.
                            let lines = episodes.contains { $0.synopsis != nil } ? 2 : 1
                            ForEach(episodes, id: \.id) { episode in
                                EpisodeLockup(
                                    episode: episode,
                                    lines: lines,
                                    viewing: episode.id == viewing,
                                    entry: episode.id == focus,
                                    scope: scope
                                )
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
                .onAppear {
                    if let focus { scroller.scrollTo(focus, anchor: .leading) }
                }
            }
        }
        .focusSection()
        .focusScope(scope)
    }
}

/// An episode's card in its season's row, two stops one over the other. The
/// first is its still, with how far through it the user is or a check once
/// watched: focus lands there, a play mark shows over it, and Select plays
/// the episode, from where the user left off. The second is its number and
/// title, and its runtime, or the time left in the accent, running into
/// [lines] lines of its synopsis, which lights a platter under it while it
/// has focus, and Select opens the episode's page. Down moves from the still
/// to the text and Up back, while Left and Right stay on the same stop along
/// the row, so descriptions can be read side by side. The remote's Play plays
/// the episode from either stop. An episode that isn't there has no play
/// mark, and its still opens its page too.
///
/// [viewing] rings the episode whose page it's on and tags it. [entry]
/// has the still take focus when focus comes to the row, in its [scope].
struct EpisodeLockup: View {
    let episode: WorkSummary
    var lines = 1
    var viewing = false
    var entry = false
    let scope: Namespace.ID
    @Environment(ServerModel.self) private var server
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette
    @FocusState private var stop: Stop?

    private enum Stop: Hashable {
        case still, text
    }

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing) {
            Button {
                if episode.playable { play() } else { open() }
            } label: {
                still
            }
            .buttonStyle(.borderless)
            .focused($stop, equals: .still)
            .prefersDefaultFocus(entry, in: scope)
            .accessibilityLabel(episode.playable ? Text("Play \(episode.title)") : Text("\(episode.title), details"))
            .onPlayPauseCommand(perform: playIfPlayable)
            .contextMenu { WorkMenu(work: episode) }
            Button {
                open()
            } label: {
                text
            }
            .buttonStyle(EpisodeTextStyle(lit: stop == .text))
            .focused($stop, equals: .text)
            .accessibilityLabel(Text("\(episode.title), details"))
            .onPlayPauseCommand(perform: playIfPlayable)
            .contextMenu { WorkMenu(work: episode) }
        }
    }

    private func open() {
        openWork(WorkRoute(episode))
    }

    private func play() {
        server.play(episode.id)
    }

    private func playIfPlayable() {
        if episode.playable { play() }
    }

    /// The still, with its progress, its check once watched, its tag and ring
    /// when it's the episode being viewed, and the play mark while it has focus.
    private var still: some View {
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
        .overlay(alignment: .bottomLeading) {
            if viewing {
                Text("Viewing")
                    .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.semibold)
                    .foregroundStyle(palette.text)
                    .padding(.horizontal, KivoTokens.spacing * 2)
                    .background(palette.bg, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.sm))
                    .padding(KivoTokens.spacing * 2)
                    .padding(.bottom, episode.progress == nil ? 0 : 4)
            }
        }
        .overlay {
            if stop == .still && episode.playable {
                Image(systemName: Symbols.play)
                    .font(.title2)
                    .foregroundStyle(.white)
                    .frame(width: 60, height: 60)
                    .background(.black.opacity(0.45), in: Circle())
                    .accessibilityHidden(true)
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
        .overlay {
            if viewing {
                RoundedRectangle(cornerRadius: KivoTokens.Radius.md).strokeBorder(palette.accent, lineWidth: 4)
            }
        }
        .background(palette.placeholder, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
        .cardLift()
    }

    /// Its number and title, then its runtime and synopsis, in dark type
    /// while the platter is lit under them.
    private var text: some View {
        let lit = stop == .text
        return VStack(alignment: .leading, spacing: 0) {
            Text(episode.episode.map { "\($0.number). \(episode.title)" } ?? episode.title)
                .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
                .foregroundStyle(lit ? .black : viewing ? palette.accent : palette.text)
                .lineLimit(1)
            detail(lit: lit)
                .kivoStyle(KivoTokens.TextSize.xs)
                .foregroundStyle(lit ? .black.opacity(0.65) : palette.textMuted)
                .lineLimit(lines, reservesSpace: true)
                .multilineTextAlignment(.leading)
        }
        .frame(width: TVLayout.episodeWidth, alignment: .leading)
    }

    /// The runtime, or the time left in the accent, then the synopsis.
    private func detail(lit: Bool) -> Text {
        let time = (episode.timeLeft ?? episode.durationMs.map { Display.app.runtime(ms: $0.int64Value) }).map {
            Text(verbatim: $0)
                .fontWeight(KivoTokens.Weight.medium)
                .foregroundStyle(episode.timeLeft != nil ? palette.accent : lit ? .black : palette.text)
        }
        switch (time, episode.synopsis) {
        case let (time?, synopsis?): return Text("\(time) · \(synopsis)")
        case let (time?, nil): return time
        case let (nil, synopsis?): return Text(verbatim: synopsis)
        case (nil, nil): return Text(verbatim: " ")
        }
    }
}

/// An episode's text: a light platter lights behind it and it lifts while
/// it's [lit], as the system's focusable text does, with its room kept
/// so the card doesn't move.
private struct EpisodeTextStyle: ButtonStyle {
    let lit: Bool

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            .background(.white.opacity(lit ? 0.92 : 0), in: RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
            .scaleEffect(configuration.isPressed ? 0.98 : lit ? 1.03 : 1)
            .shadow(color: .black.opacity(lit ? 0.3 : 0), radius: 16, y: 8)
            .animation(.easeOut(duration: 0.15), value: lit)
            .padding(.horizontal, -16)
            .padding(.vertical, -12)
    }
}
