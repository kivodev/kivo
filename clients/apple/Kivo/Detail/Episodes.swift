import KivoCore
import KivoUI
import SwiftUI

/// The season whose episodes show, and how many it has: a "Season 1 ▾" menu
/// in one column; beside the page's title, the seasons as pills, "S1" with a
/// check once watched, the open one by its full name.
struct SeasonPicker: View {
    let page: WorkPageState
    let model: WorkPage
    @Environment(\.kivoPalette) private var palette
    @Environment(\.detailSplit) private var split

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
                    if split, seasons.count > 1 { pills } else { menu }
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

    private var pills: some View {
        ScrollViewReader { proxy in
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: KivoTokens.spacing * 2) {
                    ForEach(seasons, id: \.id, content: pill)
                }
                .padding(.leading, CardRow.inset)
            }
            .onAppear {
                if let openId { proxy.scrollTo(openId, anchor: .center) }
            }
        }
    }

    private func pill(_ season: WorkSummary) -> some View {
        let open = season.id == openId
        return Button {
            model.chooseSeason(id: season.id)
        } label: {
            HStack(spacing: KivoTokens.spacing * 1.5) {
                Text(open ? season.title : DetailWords.seasonLabel(season))
                if season.userState?.played == true {
                    Image(systemName: "checkmark").font(.caption2.weight(.bold))
                }
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(open ? palette.bg : palette.text)
            .padding(.horizontal, KivoTokens.spacing * 4)
            .frame(minHeight: 36)
            .background(open ? palette.text : palette.surfaceRaised, in: Capsule())
            .tapTarget()
        }
        .buttonStyle(.plain)
        .id(season.id)
        .accessibilityLabel(Text(season.title))
        .accessibilityValue(Text(DetailWords.seasonState(season)))
        .accessibilityAddTraits(open ? .isSelected : [])
        .accessibilityIdentifier("season-pill")
    }
}

/// The open season's episodes, a row each, or why they or the seasons
/// couldn't be read. Beside the page's title it opens with [current] in view.
struct EpisodeList: View {
    let page: WorkPageState
    let model: WorkPage
    let current: String?
    let opened: Bool
    @Environment(\.detailSplit) private var split
    @Environment(\.detailScroll) private var scroll
    @Environment(ServerModel.self) private var server

    var body: some View {
        if let problem = refusal(page.seasons?.problemOrNull()) {
            InlineFailure(title: String(localized: "Couldn't load the seasons."), problem: problem, retry: model.retry)
        } else if let problem = refusal(page.episodes?.problem) {
            InlineFailure(title: String(localized: "Couldn't load this season."), problem: problem, retry: model.retry)
        } else if let episodes = page.episodes?.items {
            ForEach(episodes, id: \.id) { episode in
                EpisodeRow(episode: episode, current: episode.id == current, opened: opened && episode.id == current)
            }
            .task(id: page.episodes?.seasonId) {
                guard split, let current, episodes.dropFirst(2).contains(where: { $0.id == current }) else { return }
                scroll?.scrollTo(current, anchor: .center)
            }
        } else if page.seasons?.getOrNull()?.count != 0 {
            let season = page.displayedSeason ?? (page.episodes?.seasonId).flatMap { server.session.library.known(id: $0) }
            ForEach((0..<min(season?.season?.episodeCount?.intValue ?? 3, 12)).map { "skeleton-\($0)" }, id: \.self) { _ in
                EpisodeRowSkeleton()
            }
        }
    }

    /// Why a read failed, when the server refused it; an unreachable server retries itself.
    private func refusal(_ problem: RequestProblem?) -> RequestProblem? {
        problem.flatMap { $0.isUnreachable ? nil : $0 }
    }
}

/// An episode in a season's list: its still, "1. Title", and its runtime,
/// the time left in it or Watched. A watched one is dimmed with a check;
/// [current] is in the accent, and beside the page's title has two lines of
/// its synopsis; [opened], the one whose page this is, is on a raised
/// ground. Tapping opens its page, and a long press has Play, Mark as
/// Watched and the rest.
private struct EpisodeRow: View {
    let episode: WorkSummary
    let current: Bool
    let opened: Bool
    @Environment(\.openWork) private var openWork
    @Environment(\.kivoPalette) private var palette
    @Environment(\.detailSplit) private var split

    static let still = CGSize(width: 128, height: 72)

    private var played: Bool { episode.userState?.played == true }

    var body: some View {
        Button {
            if !opened { openWork(WorkRoute(episode)) }
        } label: {
            HStack(spacing: KivoTokens.spacing * 3) {
                still
                VStack(alignment: .leading, spacing: 3) {
                    Text(episode.episodeHeading)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(current ? palette.accent : played ? palette.textMuted : palette.text)
                        .lineLimit(2)
                    if !line.isEmpty {
                        Text(line)
                            .font(.footnote)
                            .foregroundStyle(palette.textMuted)
                    }
                    if split, current, let synopsis = episode.synopsis {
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
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(opened ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("episode")
        .contextMenu { WorkActions(work: episode, showsSeries: false) }
        .detailRow(EdgeInsets(top: 0, leading: 12, bottom: 0, trailing: 12))
    }

    private var still: some View {
        ArtworkImage(episode.images.still ?? episode.images.backdrop, title: episode.title, pointWidth: Self.still.width)
            .frame(width: Self.still.width, height: Self.still.height)
            .opacity(played ? 0.45 : 1)
            .overlay(alignment: .bottom) {
                if let progress = episode.progress { ProgressBar(value: progress) }
            }
            .overlay(alignment: .topTrailing) {
                // The line beside it says Watched.
                if played { PlayedCheck().accessibilityHidden(true).padding(KivoTokens.spacing * 1.5) }
            }
            .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md, style: .continuous))
    }

    /// "Watched", "18 min left" or "49m", then a provisional match's badge.
    private var line: String {
        let state = played ? String(localized: "Watched") : episode.timeLeft ?? episode.durationMs.map { Display.app.runtime(ms: $0.int64Value) }
        return [state, episode.matchBadge].compactMap { $0 }.joined(separator: " · ")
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
