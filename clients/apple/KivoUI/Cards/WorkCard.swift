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
    private let work: WorkSummary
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
        self.work = work
        self.style = style ?? CardStyle.of(work)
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
                ArtworkImage(image, title: work.title, pointWidth: width)
                marks
            }
            .frame(width: width, height: width / style.aspect)
            .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
            // The shadow is the shape's behind the artwork, which draws
            // once, rather than one worked out from the artwork itself.
            .background {
                RoundedRectangle(cornerRadius: KivoTokens.Radius.md)
                    .fill(palette.placeholder)
                    .kivoShadow(palette.cardShadow)
            }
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
                    if showsSecondLine && shownSecondLine != nil {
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
        if let line = caption == .oneLine ? work.gridDetail : (showsSecondLine ? shownSecondLine : nil), !line.isEmpty { parts.append(line) }
        if let episode = work.episode { parts.append(Display.app.episodeCode(episode: episode)) }
        if let mark { parts.append(mark) }
        if let badge = work.matchBadge { parts.append(badge) }
        if let series = work.series {
            parts.append(series.unplayedCount > 0 ? String(localized: "\(series.unplayedCount) unwatched") : String(localized: "Watched"))
        } else if work.userState?.played == true {
            parts.append(String(localized: "Watched"))
        }
        if let progress = work.progress { parts.append(String(localized: "\(Int(progress * 100))% watched")) }
        return parts.joined(separator: ", ")
    }

    /// The title and, when it fits beside it, the year.
    private var oneLine: some View {
        let title = Text(work.labelledTitle)
            .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.medium)
            .foregroundStyle(palette.text)
            .lineLimit(1)
        #if os(iOS)
        return Text(work.labelledTitle).font(.footnote.weight(.medium)).foregroundStyle(palette.text).lineLimit(2)
        #else
        return ViewThatFits(in: .horizontal) {
            if let detail = work.gridDetail {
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
        #endif
    }

    private var image: ImageRef? { style.artwork(of: work) }

    /// An episode's card is headed by its show, its code on the artwork.
    private var heading: String {
        work.episode?.seriesTitle ?? work.labelledTitle
    }

    /// The second line as the card says it: the one it was given, else the work's own.
    private var shownSecondLine: String? {
        secondLineText ?? secondLine
    }

    private var secondLine: String? {
        #if os(iOS)
        if work.episode != nil { return work.title }
        if work.movie != nil || work.series != nil { return nil }
        if let book = work.book { return book.authors.map(\.name).joined(separator: ", ") }
        #endif
        guard work.episode != nil else { return work.caption }
        return [work.title, work.timeLeft].compactMap { $0 }.joined(separator: " · ")
    }

    private var marks: some View {
        ZStack {
            VStack {
                HStack {
                    Spacer()
                    if let corner = cornerMark {
                        Group {
                            switch corner {
                            case .count(let n): Badge(text: "\(n)")
                            case .played: PlayedCheck()
                            }
                        }
                        .padding(KivoTokens.spacing * 1.5)
                    }
                }
                Spacer()
                HStack {
                    // The match badge moves right on a landscape card or beside an episode's code.
                    let right = style == .landscape || work.episode != nil
                    if let episode = work.episode {
                        Badge(text: Display.app.episodeCode(episode: episode))
                    }
                    if !right, let badge = work.matchBadge { Badge(text: badge) }
                    Spacer()
                    if right, let badge = work.matchBadge { Badge(text: badge) }
                    if let mark { Badge(text: mark) }
                }
                .padding(KivoTokens.spacing * 1.5)
            }
            if let progress = work.progress {
                VStack {
                    Spacer()
                    ProgressBar(value: progress)
                }
            }
        }
    }

    private enum CornerMark { case count(Int32), played }

    /// Played shows a check; a series its unwatched count, a check once all are played.
    private var cornerMark: CornerMark? {
        if let series = work.series {
            return series.unplayedCount > 0 ? .count(series.unplayedCount) : .played
        }
        if let season = work.season {
            return season.unplayedCount > 0 ? .count(season.unplayedCount) : .played
        }
        return work.userState?.played == true ? .played : nil
    }
}
