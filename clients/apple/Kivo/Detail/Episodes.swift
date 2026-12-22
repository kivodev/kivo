import KivoCore
import KivoUI
import SwiftUI

/// The season whose episodes show, in a "Season 1 ▾" menu, and how many it has.
struct SeasonPicker: View {
    let page: WorkPageState
    let model: WorkPage
    @Environment(\.kivoPalette) private var palette

    private var seasons: [WorkSummary] { page.seasons?.getOrNull() as? [WorkSummary] ?? [] }
    private var openId: String? { page.selectedSeason?.id }

    var body: some View {
        Group {
            if seasons.isEmpty {
                if page.seasons?.getOrNull() == nil, page.seasons?.problemOrNull() == nil {
                    Text(verbatim: " ").font(.title3.weight(.bold)).skeletonLine(width: 120)
                        .padding(.horizontal, CardRow.inset)
                }
            } else {
                HStack(spacing: KivoTokens.spacing * 3) {
                    menu
                    if let count = DetailWords.episodeCount(page.displayedSeason) {
                        Text(count)
                            .font(.footnote)
                            .foregroundStyle(palette.textMuted)
                            .fixedSize()
                            .padding(.trailing, CardRow.inset)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
        // Not for the season the page opens on.
        .sensoryFeedback(.selection, trigger: openId) { old, _ in old != nil }
    }

    private var menu: some View {
        Menu {
            Picker(String(localized: "Season"), selection: Binding(get: { openId }, set: { id in if let id { model.chooseSeason(id: id) } })) {
                ForEach(seasons, id: \.id) { season in
                    Button {} label: {
                        Text(season.title)
                        Text(DetailWords.seasonState(season))
                    }
                    .tag(String?.some(season.id))
                }
            }
            .pickerStyle(.inline)
        } label: {
            HStack(spacing: KivoTokens.spacing * 1.5) {
                Text(page.displayedSeason?.title ?? "")
                    .font(.title3.weight(.bold))
                    .lineLimit(1)
                if seasons.count > 1 {
                    Image(systemName: "chevron.down").font(.footnote.weight(.bold))
                }
            }
            .foregroundStyle(palette.text)
            .tapTarget()
        }
        .disabled(seasons.count < 2)
        .accessibilityIdentifier("season")
        .padding(.leading, CardRow.inset)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// The open season's episodes, or why they or the seasons couldn't be read.
private struct SeasonEpisodes<Content: View, Skeleton: View>: View {
    let page: WorkPageState
    let model: WorkPage
    @ViewBuilder let content: ([WorkSummary]) -> Content
    /// Stands for that many episodes while they load.
    @ViewBuilder let skeleton: (Int) -> Skeleton
    @Environment(ServerModel.self) private var server

    var body: some View {
        if let problem = refusal(page.seasons?.problemOrNull()) {
            InlineFailure(title: String(localized: "Couldn't load the seasons."), problem: problem, retry: model.retry)
        } else if let problem = refusal(page.episodes?.problem) {
            InlineFailure(title: String(localized: "Couldn't load this season."), problem: problem, retry: model.retry)
        } else if let episodes = page.episodes?.items {
            content(episodes)
        } else if page.seasons?.getOrNull()?.count != 0 {
            let season = page.displayedSeason ?? (page.episodes?.seasonId).flatMap { server.session.library.known(id: $0) }
            skeleton(min(season?.season?.episodeCount?.intValue ?? 3, 12))
        }
    }

    /// Why a read failed, when the server refused it; an unreachable server retries itself.
    private func refusal(_ problem: RequestProblem?) -> RequestProblem? {
        problem.flatMap { $0.isUnreachable ? nil : $0 }
    }
}

/// The open season's episodes, a row each. Beside the page's title it opens
/// with [current] in view.
struct EpisodeList: View {
    let page: WorkPageState
    let model: WorkPage
    let current: String?
    let opened: Bool
    /// Whether every row has its synopsis, not only the current one beside the title.
    var synopses = false
    @Environment(\.detailSplit) private var split
    @Environment(\.detailScroll) private var scroll

    var body: some View {
        SeasonEpisodes(page: page, model: model) { episodes in
            ForEach(episodes, id: \.id) { episode in
                let isCurrent = episode.id == current
                EpisodeRow(episode: episode, current: isCurrent, opened: opened && isCurrent, showsSynopsis: synopses || split && isCurrent)
            }
            .task(id: page.episodes?.seasonId) {
                guard split || synopses, let current, episodes.dropFirst(2).contains(where: { $0.id == current }) else { return }
                scroll?.scrollTo(current, anchor: .center)
            }
        } skeleton: { count in
            ForEach((0..<count).map { "skeleton-\($0)" }, id: \.self) { _ in
                EpisodeRowSkeleton()
            }
        }
    }
}

/// The open season's episodes in a row of cards, starting at the one before
/// [current], under the season's picker and See All.
struct EpisodeCards: View {
    let page: WorkPageState
    let model: WorkPage
    let current: String?
    let opened: Bool
    @Environment(\.openWork) private var openWork
    @State private var showingAll = false

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            HStack(spacing: 0) {
                SeasonPicker(page: page, model: model)
                if page.episodes?.items?.isEmpty == false {
                    Button(String(localized: "See all")) { showingAll = true }
                        .font(.subheadline.weight(.semibold))
                        .tapTarget()
                        .padding(.trailing, CardRow.inset)
                        .accessibilityIdentifier("all-episodes")
                }
            }
            SeasonEpisodes(page: page, model: model) { episodes in
                ScrollViewReader { proxy in
                    row {
                        ForEach(episodes, id: \.id) { episode in
                            EpisodeCard(episode: episode, current: episode.id == current, opened: opened && episode.id == current)
                        }
                    }
                    // A show can learn its next episode after its season.
                    .task(id: [page.episodes?.seasonId, current]) {
                        guard let index = episodes.firstIndex(where: { $0.id == current }), index > 1 else { return }
                        proxy.scrollTo(episodes[index - 1].id, anchor: .leading)
                    }
                }
            } skeleton: { count in
                row {
                    ForEach(0..<count, id: \.self) { _ in EpisodeCardSkeleton() }
                }
            }
        }
        .cardRowInsets()
        .sheet(isPresented: $showingAll) {
            AllEpisodes(page: page, model: model, current: current, opened: opened)
                .environment(\.openWork, OpenWork { route in
                    showingAll = false
                    openWork(route)
                })
        }
    }

    private func row(@ViewBuilder _ cards: () -> some View) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3, content: cards)
        }
        .contentMargins(.horizontal, CardRow.inset, for: .scrollContent)
        .scrollClipDisabled()
    }
}

/// A season's every episode with its synopsis, one under another.
private struct AllEpisodes: View {
    let page: WorkPageState
    let model: WorkPage
    let current: String?
    let opened: Bool
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        SeasonPicker(page: page, model: model)
                        EpisodeList(page: page, model: model, current: current, opened: opened, synopses: true)
                    }
                    .padding(.bottom, KivoTokens.spacing * 6)
                }
                .environment(\.detailScroll, proxy)
            }
            .navigationTitle(String(localized: "Episodes"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button(String(localized: "Done")) { dismiss() }
                }
            }
        }
    }
}

/// An episode in a row of cards: its still over its number and title, then how much is left.
private struct EpisodeCard: View {
    let episode: WorkSummary
    let current: Bool
    let opened: Bool
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette

    static let still = CGSize(width: 236, height: 133)

    var body: some View {
        Button {
            if !opened { openWork(WorkRoute(episode)) }
        } label: {
            VStack(alignment: .leading, spacing: 3) {
                EpisodeStill(episode: episode, size: Self.still)
                    .overlay {
                        if opened {
                            RoundedRectangle(cornerRadius: KivoTokens.Radius.md, style: .continuous).strokeBorder(palette.accent, lineWidth: 2)
                        }
                    }
                    .padding(.bottom, KivoTokens.spacing)
                EpisodeWords(episode: episode, current: current)
            }
            .frame(width: Self.still.width, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .hoverEffect(.highlight)
        .episodeButton(episode, opened: opened)
    }
}

private struct EpisodeCardSkeleton: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            SkeletonBlock(width: EpisodeCard.still.width, height: EpisodeCard.still.height)
                .padding(.bottom, KivoTokens.spacing)
            Text(verbatim: " ").font(.subheadline.weight(.semibold)).skeletonLine(width: 160)
            Text(verbatim: " ").font(.footnote).skeletonLine(width: 60)
        }
        .accessibilityHidden(true)
    }
}

/// An episode in a season's list: its still, "1. Title", and its runtime,
/// the time left in it or Watched. A watched one is dimmed with a check;
/// [current] is in the accent, and [showsSynopsis] adds two lines of
/// synopsis; [opened], the one whose page this is, is on a raised
/// ground. Tapping opens its page, and a long press has Play, Mark as
/// Watched and the rest.
private struct EpisodeRow: View {
    let episode: WorkSummary
    let current: Bool
    let opened: Bool
    let showsSynopsis: Bool
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette

    static let still = CGSize(width: 128, height: 72)

    var body: some View {
        Button {
            if !opened { openWork(WorkRoute(episode)) }
        } label: {
            HStack(spacing: KivoTokens.spacing * 3) {
                EpisodeStill(episode: episode, size: Self.still)
                VStack(alignment: .leading, spacing: 3) {
                    EpisodeWords(episode: episode, current: current)
                    if showsSynopsis, let synopsis = episode.synopsis {
                        Text(verbatim: synopsis)
                            .font(.footnote)
                            .foregroundStyle(palette.textMuted)
                            .lineLimit(2)
                    }
                }
                .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
            }
            .padding(KivoTokens.spacing * 2)
            .background {
                if opened { RoundedRectangle(cornerRadius: KivoTokens.Radius.lg).fill(palette.surfaceRaised) }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .hoverEffect(.highlight)
        .episodeButton(episode, opened: opened)
        .detailRow(EdgeInsets(top: 0, leading: 12, bottom: 0, trailing: 12))
    }
}

/// An episode's still, with its progress, dimmed under a check once watched.
private struct EpisodeStill: View {
    let episode: WorkSummary
    let size: CGSize

    var body: some View {
        let played = episode.userState?.played == true
        ArtworkImage(episode.images.still ?? episode.images.backdrop, title: episode.title, pointWidth: size.width)
            .frame(width: size.width, height: size.height)
            .opacity(played ? 0.45 : 1)
            .overlay(alignment: .bottom) {
                if let progress = episode.progress { ProgressBar(value: progress) }
            }
            .overlay(alignment: .topTrailing) {
                // The words with it say Watched.
                if played { PlayedCheck().accessibilityHidden(true).padding(KivoTokens.spacing * 1.5) }
            }
            .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md, style: .continuous))
    }
}

/// An episode's number and title, then "Watched", "18 min left" or "49m" and a provisional match's badge.
private struct EpisodeWords: View {
    let episode: WorkSummary
    let current: Bool
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let played = episode.userState?.played == true
        let state = played ? String(localized: "Watched") : episode.timeLeft ?? episode.durationMs.map { Display.app.runtime(ms: $0.int64Value) }
        let line = [state, episode.matchBadge].compactMap { $0 }.joined(separator: " · ")
        Text(episode.episodeHeading)
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(current ? palette.accent : played ? palette.textMuted : palette.text)
            .lineLimit(2)
            .multilineTextAlignment(.leading)
        if !line.isEmpty {
            Text(line)
                .font(.footnote)
                .foregroundStyle(palette.textMuted)
        }
    }
}

private extension View {
    /// What an episode's button is to accessibility, and its long press's menu.
    func episodeButton(_ episode: WorkSummary, opened: Bool) -> some View {
        accessibilityElement(children: .combine)
            .accessibilityAddTraits(opened ? [.isButton, .isSelected] : .isButton)
            .accessibilityIdentifier("episode")
            .contextMenu { WorkActions(work: episode, showsSeries: false) }
    }
}

private struct EpisodeRowSkeleton: View {
    var body: some View {
        HStack(spacing: KivoTokens.spacing * 3) {
            SkeletonBlock(width: EpisodeRow.still.width, height: EpisodeRow.still.height)
            VStack(alignment: .leading, spacing: 3) {
                Text(verbatim: " ").font(.subheadline.weight(.semibold)).skeletonLine(width: 160)
                Text(verbatim: " ").font(.footnote).skeletonLine(width: 60)
            }
            Spacer(minLength: 0)
        }
        .detailRow()
        .accessibilityHidden(true)
    }
}

private extension WorkSummary {
    /// "4. Reload", or "1–2. Pilot / The Big Empty" for a multi-episode file.
    var episodeHeading: String {
        guard let info = episode else { return title }
        let end = info.endNumber.map { "–\($0.intValue)" } ?? ""
        return "\(info.number)\(end). \(title)"
    }
}
