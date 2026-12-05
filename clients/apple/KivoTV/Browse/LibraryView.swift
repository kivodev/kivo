import KivoCore
import KivoUI
import SwiftUI

/// A library's grid under one row: its name, unless its tab names it, its
/// sections when it has collections, the count, "237 movies · A–Z", which
/// opens Sort, and Filter at the right, which gets a dot while any filter
/// is on. Then posters, or landscape cards for other videos, focus coming
/// in on the first, and at the right the letters of the title sort, which
/// jump the grid. The grid's pages load where it rests (GridModel),
/// a new section, sort or filter showing from the top at once. The grid
/// holds only the rows about where it is (GridWindow).
struct LibraryView: View {
    let library: Library
    /// Whether it heads itself with its name: not in its own tab, which the sidebar names.
    var titled = true
    @Environment(ServerModel.self) private var server

    var body: some View {
        LibraryGrid(library: library, titled: titled, server: server)
            .id(library.id)
    }
}

/// A library's grid as this device last left it.
private struct LibraryGrid: View {
    let titled: Bool
    @State private var model: GridModel
    @Environment(\.kivoPalette) private var palette
    @Environment(\.artworkSource) private var artworkSource
    @State private var prefetcher = CardPrefetcher()
    /// Where focus has been, kept off this view's own state: a move of
    /// focus must not run the grid's body again, only the views it moves between.
    @State private var entry = GridEntry()
    /// The rows the grid holds, the rows over them being room alone.
    @State private var window = GridWindow.first
    /// How tall a row is, once one has been laid out; every row is as tall.
    @State private var rowHeight: CGFloat = 0

    init(library: Library, titled: Bool, server: ServerModel) {
        self.titled = titled
        _model = State(initialValue: GridModel(library: library, session: server.session))
    }

    /// Posters and squares across the grid, and landscape cards.
    private var columns: Int { TVLayout.gridColumns(model.style) }

    private var cardWidth: CGFloat { TVLayout.gridWidth(model.style) }

    /// Whether the grid is by name, which the letters go with.
    private var lettered: Bool {
        (model.state.tab != .titles || model.state.sort == .title) && model.paged.letters.count > 1
    }

    var body: some View {
        ScrollViewReader { scroller in
            HStack(alignment: .top, spacing: TVLayout.cardGap) {
                ScrollView {
                    VStack(alignment: .leading, spacing: TVLayout.rowGap) {
                        LibraryHeader(model: model, titled: titled, entry: entry)
                        content
                    }
                    .id("top")
                }
                .scrollClipDisabled()
                .onScrollTargetVisibilityChange(idType: Int.self) { shown($0) }
                .onChange(of: model.generation) {
                    prefetcher.stop()
                    window = GridWindow.first
                    rowHeight = 0
                    scroller.scrollTo("top", anchor: .top)
                }
                if lettered {
                    LetterColumn(letters: model.paged.letters) { start in
                        guard start.offset > 0 else {
                            window = GridWindow.first
                            return scroller.scrollTo("top", anchor: .top)
                        }
                        // Its row comes into the grid first, and is scrolled to once it has.
                        let row = Int(start.offset) / columns
                        window = GridWindow.about(row...row)
                        Task { scroller.scrollTo(row, anchor: .top) }
                    }
                }
            }
        }
        .task { await model.run() }
        .environment(\.currentLibraryId, model.library.id)
    }

    // MARK: Grid

    @ViewBuilder private var content: some View {
        let grid = Array(repeating: GridItem(.fixed(cardWidth), spacing: TVLayout.cardGap, alignment: .top), count: columns)
        if let total = model.paged.total {
            if total == 0 {
                emptyMessage
                    .frame(maxWidth: .infinity)
            } else {
                let rows = (total + columns - 1) / columns
                let held = min(window.lowerBound, rows)..<min(window.upperBound, rows)
                VStack(alignment: .leading, spacing: 0) {
                    Color.clear
                        .frame(height: CGFloat(held.lowerBound) * (rowHeight + TVLayout.lineGap))
                    LazyVStack(alignment: .leading, spacing: TVLayout.lineGap) {
                        ForEach(held, id: \.self) { row in
                            HStack(alignment: .top, spacing: TVLayout.cardGap) {
                                ForEach(row * columns..<min(total, (row + 1) * columns), id: \.self) { index in
                                    GridCell(page: model.paged.page(containing: index), index: index, style: model.style, width: cardWidth, entry: entry)
                                }
                            }
                            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height in
                                if rowHeight == 0 { rowHeight = height }
                            }
                            .id(row)
                        }
                    }
                    .scrollTargetLayout()
                    // Down from anywhere in the header, Filter too, comes into the grid.
                    .focusSection()
                }
                .id(model.generation)
            }
        } else if model.paged.failed?.isUnreachable == true {
            UnreachableView()
        } else if let failed = model.paged.failed {
            MessageView(String(localized: "Couldn't load this library."), sentence: failed.sentence)
                .frame(maxWidth: .infinity)
        } else {
            LazyVGrid(columns: grid, alignment: .leading, spacing: TVLayout.lineGap) {
                ForEach(0..<columns * 2, id: \.self) { _ in
                    SkeletonCard(style: model.style, width: cardWidth)
                }
            }
        }
    }

    /// "No unwatched movies" with Clear filters, or nothing in the section at all.
    @ViewBuilder private var emptyMessage: some View {
        let clear: () -> Void = { model.clearFilters() }
        let plural = model.noun(2).split(separator: " ").dropFirst().joined(separator: " ")
        switch model.state.emptyCase {
        case .watchStatus:
            let played = model.state.filters.played.map { GridModel.emptyName(played: $0, books: false) } ?? ""
            MessageView(String(localized: "No \(played) \(plural)"), action: (label: String(localized: "Clear filters"), run: clear))
        case .filtered:
            MessageView(String(localized: "No \(plural) match these filters"), action: (label: String(localized: "Clear filters"), run: clear))
        case .unfiltered:
            MessageView(String(localized: "Nothing in this library yet."))
        }
    }

    /// The [rows] are on screen: the grid holds the rows about them, their
    /// cards' pages load, and the artwork ahead is fetched.
    private func shown(_ rows: [Int]) {
        guard let top = rows.min(), let bottom = rows.max(), let total = model.paged.total else { return }
        let first = top * columns
        let last = min(total, (bottom + 1) * columns) - 1
        guard first <= last else { return }
        if GridWindow.isNearEdge(top...bottom, of: window) {
            let about = GridWindow.about(top...bottom)
            if about != window { window = about }
        }
        model.paged.show(first...last)
        let cards = CardPrefetcher.Cards(pixelWidth: cardWidth, source: artworkSource)
        let style = model.style
        prefetcher.show(first...last, of: total, cards: cards) { model.paged.item(at: $0)?.artwork(style) }
    }
}

/// The rows a library's grid holds: those on screen and some either side.
/// Each card the grid holds but doesn't show is one more place the system
/// weighs against every other each time a swipe moves focus, so a grid that
/// held a whole library would stall under a fast one.
private enum GridWindow {
    /// The rows held either side of those on screen.
    static let reach = 12
    /// How near the rows on screen come to the window's end before it moves.
    static let margin = 6
    /// The window a grid opens with.
    static let first = 0..<reach * 2

    static func about(_ shown: ClosedRange<Int>) -> Range<Int> {
        max(0, shown.lowerBound - reach)..<shown.upperBound + 1 + reach
    }

    static func isNearEdge(_ shown: ClosedRange<Int>, of window: Range<Int>) -> Bool {
        (window.lowerBound > 0 && shown.lowerBound - window.lowerBound < margin) || window.upperBound - shown.upperBound <= margin
    }
}

/// A library's header, which owns the focus state of its own controls so a
/// move of focus in or out of it runs this view's body and no other's.
private struct LibraryHeader: View {
    let model: GridModel
    let titled: Bool
    let entry: GridEntry
    @Environment(\.kivoPalette) private var palette
    @FocusState private var focused: Bool

    var body: some View {
        HStack(alignment: .center, spacing: KivoTokens.spacing * 6) {
            if titled {
                Text(model.library.name)
                    .kivoStyle(KivoTokens.TextSize.xl2, weight: KivoTokens.Weight.bold)
                    .foregroundStyle(palette.text)
                    .lineLimit(1)
            }
            if model.state.tabsKnown, model.sections.count > 1 {
                HStack(spacing: KivoTokens.spacing * 2) {
                    ForEach(model.sections) { section in
                        Button(section.label) { model.choose(tab: section.tab) }
                            .buttonStyle(TabStyle(current: section.id == model.state.tab.value))
                            .focused($focused)
                    }
                }
            }
            countLine
                .focused($focused)
            Spacer(minLength: 0)
            // Once the grid is in, so that focus doesn't settle here before it can go to the first card.
            if model.state.tab == .titles, model.paged.total != nil {
                LibraryFilterMenu(model: model)
                    .focused($focused)
            }
        }
        .focusSection()
        .onChange(of: focused) { _, inHeader in
            // Until a card has had focus, focus coming here goes on to the first
            // card, once this move of focus has settled.
            if inHeader, !entry.entered, (model.paged.total ?? 0) > 0 { entry.focusFirstCard() }
        }
    }

    /// "237 movies · A–Z", which opens the sorts; a section with no sort just says how many.
    @ViewBuilder private var countLine: some View {
        if let total = model.paged.total {
            if model.state.tab == .titles {
                Menu {
                    Picker(String(localized: "Sort by"), selection: Binding(get: { model.state.sort }, set: { model.choose(sort: $0) })) {
                        ForEach(model.sorts) { sort in
                            Button {} label: {
                                Text(sort.label)
                                Text(sort.direction)
                            }
                            .tag(sort.value)
                        }
                    }
                    .pickerStyle(.inline)
                } label: {
                    HStack(spacing: KivoTokens.spacing * 2) {
                        Text("\(model.noun(total)) · \(model.sort.short)")
                        Image(systemName: "chevron.down")
                            .font(.caption.weight(.semibold))
                    }
                    .font(.kivo(KivoTokens.TextSize.sm))
                }
            } else {
                Text(model.noun(total))
                    .kivoStyle(KivoTokens.TextSize.sm)
                    .foregroundStyle(palette.textMuted)
            }
        } else {
            Text(verbatim: " ").kivoStyle(KivoTokens.TextSize.sm).skeletonLine(width: 240)
        }
    }
}

/// Where focus has been in a library's screen, which its header and cards
/// tell and ask of each other. Nothing here is observed but the request
/// for the first card, which only that card reads.
@MainActor
@Observable
private final class GridEntry {
    /// Whether a card has had focus since the grid showed; until one has,
    /// focus coming to the header goes on to the first card.
    @ObservationIgnored var entered = false
    /// Counts the header's asks for focus on the first card.
    private(set) var firstCardAsks = 0

    func focusFirstCard() { firstCardAsks += 1 }
}

/// A card of the grid, or its skeleton until its page arrives. It reads its
/// own page alone, so a page arriving updates only that page's cards. It's
/// one button either way: focus passes over a skeleton rather than stopping
/// at it, as a fast swipe gets ahead of the pages, and stays where it is as
/// the card arrives under it.
private struct GridCell: View {
    let page: PagedGrid.Page
    let index: Int
    let style: CardStyle
    let width: CGFloat
    let entry: GridEntry
    @Environment(\.openWork) private var openWork

    var body: some View {
        let item = page.item(at: index).map { onEnum(of: $0) }
        Button {
            switch item {
            case .work(let item): openWork(WorkRoute(item.work))
            case .collection(let item): openWork(WorkRoute(id: item.collection.id, page: .collection))
            case .author, .bookSeries, nil: break
            }
        } label: {
            switch item {
            case .work(let item): WorkCard(item.work, style: style, width: width)
            case .collection(let item): GroupCard(item.collection, width: width)
            case .author, .bookSeries, nil: SkeletonCard(style: style, width: width)
            }
        }
        .buttonStyle(.borderless)
        .contextMenu {
            if case .work(let item) = item { WorkMenu(work: item.work) }
        }
        .modifier(CardFocus(index: index, entry: entry))
    }
}

/// A card's focus, which it keeps for itself: a move of focus runs the body
/// of the two cards it moves between and not the grid's. The first card also
/// takes focus when the header asks for it.
private struct CardFocus: ViewModifier {
    let index: Int
    let entry: GridEntry
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .focused($focused)
            .onChange(of: focused) { _, now in
                if now { entry.entered = true }
            }
            .onChange(of: index == 0 ? entry.firstCardAsks : 0) {
                // Once the move of focus to the header has settled.
                Task { focused = true }
            }
    }
}

/// The letters the grid's titles start with, top to bottom, sharing the
/// screen's height from under Filter down to its bottom margin; Select
/// jumps the grid to one.
private struct LetterColumn: View {
    let letters: [LetterStart]
    let jump: (LetterStart) -> Void

    /// Where the letters start and end, from the screen's top and bottom.
    private static let top: CGFloat = 220
    private static let bottom: CGFloat = 54
    /// The most a letter takes.
    private static let tallest: CGFloat = 34

    var body: some View {
        GeometryReader { geometry in
            let frame = geometry.frame(in: .global)
            let screen = frame.maxY + geometry.safeAreaInsets.bottom
            let above = max(0, Self.top - frame.minY)
            let room = min(frame.maxY, screen - Self.bottom) - frame.minY - above
            let slot = min(Self.tallest, room / CGFloat(max(letters.count, 1)))
            VStack(spacing: 0) {
                ForEach(letters, id: \.letter) { start in
                    Button(start.letter) { jump(start) }
                        .buttonStyle(LetterStyle(height: slot))
                }
            }
            .focusSection()
            .padding(.top, above)
        }
        .frame(width: 84)
    }
}

/// A letter [height] tall: muted, lit in a pill while focused.
private struct LetterStyle: ButtonStyle {
    let height: CGFloat
    @Environment(\.isFocused) private var focused
    @Environment(\.kivoPalette) private var palette

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.kivo(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.semibold))
            .foregroundStyle(focused ? palette.bg : palette.textMuted)
            .frame(width: 70, height: height)
            .background(focused ? palette.text : .clear, in: Capsule())
            .frame(width: 84)
            .scaleEffect(configuration.isPressed ? 0.95 : 1)
            .animation(.easeOut(duration: 0.15), value: focused)
    }
}

/// Filter, at the top right of a library's titles, with a dot while any
/// filter is on: the watch status, then each group the library offers,
/// each naming what's chosen in it, and Clear filters while any is on.
private struct LibraryFilterMenu: View {
    let model: GridModel
    @Environment(\.kivoPalette) private var palette

    /// All, then each watch status.
    private static let statuses: [WorkPlayState?] = [nil, .unplayed, .inProgress, .played]

    private var chosen: GridFilters { model.state.filters }

    var body: some View {
        Menu {
            Picker(selection: one(of: .watchStatus)) {
                ForEach(Self.statuses, id: \.self) { status in
                    Text(model.label(played: status)).tag(status.map { GridFilter.Played(state: $0).key })
                }
            } label: {
                Text("Watch status")
            }
            .pickerStyle(.inline)
            Section {
                let quality = values(of: .quality)
                one(String(localized: "Decade"), .decade)
                several(String(localized: "Genre"), values(of: .genre))
                several(String(localized: "Content rating"), values(of: .contentRating))
                several(String(localized: "Resolution"), quality.filter { $0 is GridFilter.Resolution })
                several(String(localized: "Dynamic range"), quality.filter { $0 is GridFilter.DynamicRange })
            }
            if !chosen.isEmpty {
                Section {
                    Button(String(localized: "Clear filters"), systemImage: "xmark.circle") { model.clearFilters() }
                }
            }
        } label: {
            HStack(spacing: KivoTokens.spacing * 2) {
                Image(systemName: "line.3.horizontal.decrease")
                Text("Filter")
                if !chosen.isEmpty {
                    Circle().fill(palette.accent).frame(width: 12, height: 12)
                }
            }
        }
    }

    /// The values [group] offers; none when the library has none of it.
    private func values(of group: FilterGroupKind) -> [GridFilter] {
        model.state.offer.first { $0.kind == group }?.values ?? []
    }

    /// The one value on in [group], by its key; nil turns the group off.
    private func one(of group: FilterGroupKind) -> Binding<String?> {
        Binding(
            get: { chosen.chosen.first { $0.group == group }?.key },
            set: { key in
                let picked = values(of: group).first { $0.key == key }
                model.choose(picked.map { chosen.choosing(filter: $0) } ?? chosen.clearing(group: group))
            }
        )
    }

    /// A submenu of [group]'s values to take one of, or Any, named with what's chosen.
    @ViewBuilder private func one(_ title: String, _ group: FilterGroupKind) -> some View {
        let values = values(of: group)
        if !values.isEmpty {
            Picker(selection: one(of: group)) {
                Text("Any").tag(String?.none)
                ForEach(values, id: \.key) { Text(model.label($0)).tag(String?.some($0.key)) }
            } label: {
                Text(title)
                if let on = chosen.chosen.first(where: { $0.group == group }) { Text(model.label(on)) }
            }
            .pickerStyle(.menu)
        }
    }

    /// A submenu of [values] to take any of, named with those chosen.
    @ViewBuilder private func several(_ title: String, _ values: [GridFilter]) -> some View {
        if !values.isEmpty {
            let on = values.filter { chosen.has(filter: $0) }.map { model.label($0) }
            Menu {
                ForEach(values, id: \.key) { value in
                    Toggle(model.label(value), isOn: Binding(get: { chosen.has(filter: value) }, set: { _ in model.toggle(value) }))
                        .menuActionDismissBehavior(.disabled)
                }
            } label: {
                Text(title)
                if !on.isEmpty {
                    Text(on.joined(separator: ", "))
                }
            }
        }
    }
}
