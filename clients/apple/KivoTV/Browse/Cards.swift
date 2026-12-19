import KivoCore
import KivoUI
import SwiftUI

/// The TV's card sizes and gaps, in points on the 1080p canvas: the Android
/// TV app's, at two points to its dp.
enum TVLayout {
    /// The gap between cards, which leaves a focused card's lift clear of its neighbours.
    static let cardGap: CGFloat = 56
    /// The gap between rows.
    static let rowGap: CGFloat = 42
    /// A row's title's gap to its cards.
    static let titleGap: CGFloat = 20
    /// The gap between a grid's lines.
    static let lineGap: CGFloat = 40
    /// An episode card's width in a season's row.
    static let episodeWidth: CGFloat = 362
    /// A person's card's width, their round photo's too.
    static let personWidth: CGFloat = 224

    /// A card's width in a row: posters and squares, or landscape cards.
    static func rowWidth(_ style: CardStyle) -> CGFloat {
        style == .landscape ? 500 : 220
    }

    /// A card's width in a grid, six posters or three landscape cards
    /// across, which leaves room for the letters beside a library's.
    static func gridWidth(_ style: CardStyle) -> CGFloat {
        style == .landscape ? 472 : 208
    }

    /// Cards across a grid.
    static func gridColumns(_ style: CardStyle) -> Int {
        style == .landscape ? 3 : 6
    }
}

/// A work's card as a focusable lockup: its artwork lifts with focus as the
/// system's do, and Select opens its page. Holding Select opens its menu
/// (WorkMenu).
struct WorkLockup: View {
    let work: WorkSummary
    let style: CardStyle
    let width: CGFloat
    var caption: CardCaption = .twoLines
    var secondLine: String?
    @Environment(\.openWork) private var openWork

    var body: some View {
        Button {
            openWork(WorkRoute(work))
        } label: {
            WorkCard(work, style: style, width: width, caption: caption, secondLine: secondLine)
        }
        .buttonStyle(.borderless)
        .contextMenu { WorkMenu(work: work) }
    }
}

/// A titled row of cards that scrolls sideways under focus. A list's row
/// ends in See all, which opens the list.
struct CardRow<Cards: View>: View {
    let title: String
    @ViewBuilder let cards: () -> Cards
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: TVLayout.titleGap) {
            Text(title)
                .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.text)
            ScrollView(.horizontal) {
                LazyHStack(alignment: .top, spacing: TVLayout.cardGap) {
                    cards()
                }
            }
            .scrollClipDisabled()
        }
        .focusSection()
    }
}

/// A row of works' cards: each work's own shape, or [style] for every one.
struct WorkRow: View {
    let title: String
    let works: [WorkSummary]
    var style: CardStyle?
    var showYear = false
    /// Opens all of what the row starts, as a list's See all.
    var seeAll: (() -> Void)?
    var actionTitle: LocalizedStringKey = "See all"

    var body: some View {
        if !works.isEmpty {
            CardRow(title: title) {
                ForEach(works, id: \.id) { work in
                    let style = style ?? CardStyle.of(work)
                    WorkLockup(work: work, style: style, width: TVLayout.rowWidth(style), secondLine: showYear && work.episode == nil ? work.gridDetail : nil)
                }
                if let seeAll {
                    SeeAllCard(style: style ?? .poster, title: actionTitle, action: seeAll)
                }
            }
        }
    }
}

/// See all, at a row's end: a card of the row's shape that opens what the row starts.
struct SeeAllCard: View {
    let style: CardStyle
    var title: LocalizedStringKey = "See all"
    let action: () -> Void
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let width = TVLayout.rowWidth(style)
        Button(action: action) {
            VStack(spacing: KivoTokens.spacing * 2) {
                Image(systemName: "chevron.right")
                    .font(.title3.weight(.semibold))
                Text(title)
                    .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
            }
            .foregroundStyle(palette.textMuted)
            .frame(width: width, height: width / style.aspect)
            .background(palette.surfaceRaised, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
            .cardLift()
        }
        .buttonStyle(.borderless)
    }
}

struct ShelfSkeleton: View {
    let first: CardStyle

    var body: some View {
        VStack(alignment: .leading, spacing: TVLayout.rowGap) {
            SkeletonCardRow(style: first)
            SkeletonCardRow(style: .poster)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// A row's skeleton, laid out as the row is, while a screen first loads.
struct SkeletonCardRow: View {
    let style: CardStyle

    var body: some View {
        SkeletonRow(style: style, width: TVLayout.rowWidth(style), spacing: TVLayout.titleGap, inset: 0, gap: TVLayout.cardGap) {
            Text(verbatim: " ").kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
        }
    }
}

/// One of a row of tabs, such as a series' seasons: white and lifted while
/// focused, as the system's buttons are, the [current] one on a lit platter
/// while focus is elsewhere, the rest bare and muted.
struct TabStyle: ButtonStyle {
    let current: Bool
    @Environment(\.isFocused) private var focused
    @Environment(\.kivoPalette) private var palette

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.kivo(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.semibold))
            .foregroundStyle(focused ? .black : current ? palette.text : palette.textMuted)
            .padding(.horizontal, KivoTokens.spacing * 8)
            .padding(.vertical, KivoTokens.spacing * 4)
            .background(focused ? .white : .white.opacity(current ? 0.2 : 0), in: Capsule())
            .scaleEffect(configuration.isPressed ? 0.97 : focused ? 1.06 : 1)
            .shadow(color: .black.opacity(focused ? 0.35 : 0), radius: 14, y: 8)
            .animation(.easeOut(duration: 0.15), value: focused)
    }
}

/// Keep one focus target per position while the remote moves faster than
/// the server. A library fixes the shape, a list takes it from the work.
struct GridCard: View {
    let grid: PagedGrid
    let index: Int
    var style: CardStyle?
    @Environment(ServerModel.self) private var server
    @Environment(\.openWork) private var openWork

    var body: some View {
        let page = grid.page(containing: index)
        let item = onEnum(of: page.item(at: index))
        let width = TVLayout.gridWidth(style ?? .poster)
        Button {
            switch item {
            case .work(let entry): openWork(WorkRoute(entry.work))
            case .collection(let entry): openWork(WorkRoute(id: entry.collection.id, page: .collection))
            default:
                guard page.failed else { return }
                // Wake a pending retry or request the page again if retries ended.
                server.session.retryNow()
                grid.show(index...index)
            }
        } label: {
            switch item {
            case .work(let entry):
                WorkCard(entry.work, style: style ?? CardStyle.listed(entry.work), width: width)
            case .collection(let entry):
                GroupCard(entry.collection, width: width)
            default:
                SkeletonCard(style: style ?? .poster, width: width)
                    .overlay {
                        if page.failed { Label("Retry", systemImage: "arrow.clockwise") }
                    }
                    .hoverEffect(.highlight)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(page.failed ? Text("Retry") : Text("Loading"))
            }
        }
        .buttonStyle(.borderless)
        .contextMenu {
            if case let .work(entry) = item { WorkMenu(work: entry.work) }
        }
    }
}
