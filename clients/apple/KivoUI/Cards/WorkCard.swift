import KivoCore
import SwiftUI

/// A work's card: the artwork with its corner marks and
/// progress, then the title and a second line, or one line in a grid.
/// [mark] is a short mark at the artwork's bottom trailing corner, such as
/// a trailer's running time. With two lines, [overline] is a small muted
/// line over the title, such as a book's "Book 2" in its series ("" keeps
/// its space); [secondLine] says the second line in place of the work's
/// own ("" keeps it blank), and [showsSecondLine] false leaves it out.
public struct WorkCard: View {
    private let facts: Facts
    private let style: CardStyle
    private let width: CGFloat
    private let caption: CardCaption
    private let mark: String?
    private let overline: String?
    private let secondLineText: String?
    private let showsSecondLine: Bool
    @Environment(\.kivoPalette) private var palette

    public init(
        _ work: WorkSummary,
        style: CardStyle? = nil,
        width: CGFloat,
        caption: CardCaption = .twoLines,
        mark: String? = nil,
        overline: String? = nil,
        secondLine: String? = nil,
        showsSecondLine: Bool = true
    ) {
        let style = style ?? CardStyle.of(work)
        self.facts = Facts(work, style: style)
        self.style = style
        self.width = width
        self.caption = caption
        self.mark = mark
        self.overline = overline
        self.secondLineText = secondLine
        self.showsSecondLine = showsSecondLine
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing) {
            ZStack {
                ArtworkImage(facts.image, title: facts.title, pointWidth: width)
                marks
            }
            .frame(width: width, height: width / style.aspect)
            .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
            .cardShadowShape(palette)
            .cardLift()

            switch caption {
            case .twoLines:
                VStack(alignment: .leading, spacing: 0) {
                    if let overline {
                        Text(overline)
                            .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.medium)
                            .foregroundStyle(palette.textMuted)
                            .lineLimit(1, reservesSpace: true)
                    }
                    Text(heading)
                        .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
                        .foregroundStyle(palette.text)
                        .lineLimit(1)
                    if showsSecondLine {
                        // Kept when there's no second line, so cards in a row are one height.
                        Text(shownSecondLine ?? "")
                            .kivoStyle(KivoTokens.TextSize.xs)
                            .foregroundStyle(palette.textMuted)
                            .lineLimit(1, reservesSpace: true)
                    }
                }
                .frame(width: width, alignment: .leading)
            case .oneLine:
                oneLine
                    .frame(width: width, alignment: .leading)
            }
        }
        // One element with the card's own frame: artwork filling its clip can be wider than the card.
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(accessibilityText))
    }

    /// What VoiceOver reads: the title and the second line, and the marks on the artwork.
    private var accessibilityText: String {
        var parts = [overline, heading].compactMap { $0 }.filter { !$0.isEmpty }
        if let line = caption == .oneLine ? facts.gridDetail : (showsSecondLine ? shownSecondLine : nil), !line.isEmpty { parts.append(line) }
        if let code = facts.episodeCode { parts.append(code) }
        if let mark { parts.append(mark) }
        if let badge = facts.matchBadge { parts.append(badge) }
        if let unplayed = facts.seriesUnplayed {
            parts.append(unplayed > 0 ? String(localized: "\(unplayed) unwatched") : String(localized: "Watched"))
        } else if facts.played {
            parts.append(String(localized: "Watched"))
        }
        if let progress = facts.progress { parts.append(String(localized: "\(Int(progress * 100))% watched")) }
        return parts.joined(separator: ", ")
    }

    /// The title and, when it fits beside it, the year.
    private var oneLine: some View {
        let title = Text(facts.labelledTitle)
            .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.medium)
            .foregroundStyle(palette.text)
            .lineLimit(1)
        return ViewThatFits(in: .horizontal) {
            if let detail = facts.gridDetail {
                HStack(spacing: KivoTokens.spacing * 1.5) {
                    title.fixedSize()
                    Text(detail)
                        .kivoStyle(KivoTokens.TextSize.xs)
                        .foregroundStyle(palette.textMuted)
                        .lineLimit(1)
                        .fixedSize()
                }
            }
            title
        }
    }

    /// An episode's card is headed by its show, its code on the artwork.
    private var heading: String {
        facts.seriesTitle ?? facts.labelledTitle
    }

    /// The second line as the card says it: the one it was given, else the work's own.
    private var shownSecondLine: String? {
        secondLineText ?? secondLine
    }

    private var secondLine: String? {
        guard facts.episodeCode != nil else { return facts.caption }
        return [facts.title, facts.timeLeft].compactMap { $0 }.joined(separator: " · ")
    }

    private var marks: some View {
        ZStack {
            VStack {
                HStack {
                    Spacer()
                    if let corner = cornerMark { corner.padding(KivoTokens.spacing * 1.5) }
                }
                Spacer()
                HStack {
                    // The match badge moves right on a landscape card or beside an episode's code.
                    let right = style == .landscape || facts.episodeCode != nil
                    if let code = facts.episodeCode {
                        Badge(text: code)
                    }
                    if !right, let badge = facts.matchBadge { Badge(text: badge) }
                    Spacer()
                    if right, let badge = facts.matchBadge { Badge(text: badge) }
                    if let mark { Badge(text: mark) }
                }
                .padding(KivoTokens.spacing * 1.5)
            }
            if let progress = facts.progress {
                VStack {
                    Spacer()
                    ProgressBar(value: progress)
                }
            }
        }
    }

    /// Played shows a check; a series or season its unwatched count, a check once all are played.
    private var cornerMark: AnyView? {
        if let unplayed = facts.seriesUnplayed ?? facts.seasonUnplayed {
            if unplayed > 0 { return AnyView(Badge(text: "\(unplayed)")) }
            return AnyView(PlayedCheck())
        }
        return facts.played ? AnyView(PlayedCheck()) : nil
    }
}

/// What a card reads of its work, read once when the card is made: each
/// is a call across to the core, some of them several, and a card would
/// otherwise make them again every time it draws.
private struct Facts {
    let title: String
    let labelledTitle: String
    let image: ImageRef?
    let caption: String?
    let gridDetail: String?
    let timeLeft: String?
    let matchBadge: String?
    let progress: Double?
    let played: Bool
    let episodeCode: String?
    let seriesTitle: String?
    let seriesUnplayed: Int?
    let seasonUnplayed: Int?

    init(_ work: WorkSummary, style: CardStyle) {
        title = work.title
        labelledTitle = work.labelledTitle
        image = style.artwork(of: work)
        caption = work.caption
        gridDetail = work.gridDetail
        timeLeft = work.timeLeft
        matchBadge = work.matchBadge
        progress = work.progress
        played = work.userState?.played == true
        let episode = work.episode
        episodeCode = episode.map { Display.app.episodeCode(episode: $0) }
        seriesTitle = episode?.seriesTitle
        seriesUnplayed = work.series.map { Int($0.unplayedCount) }
        seasonUnplayed = work.season.map { Int($0.unplayedCount) }
    }
}
