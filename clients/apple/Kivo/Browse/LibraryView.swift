import KivoCore
import KivoUI
import SwiftUI

struct LibraryView: View {
    @StateObject private var model: GridModel
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @Environment(\.artworkSource) private var artworkSource
    @Environment(\.displayScale) private var displayScale
    @Environment(\.wide) private var wide
    /// The letter of the top card on screen, for the scrubber, set only when it changes.
    @State private var topLetter: String?
    /// The letter last scrubbed to, marked until the grid is scrolled by hand:
    /// the row above it can still show under the top bar.
    @State private var jumped: String?
    @State private var gridTop: CGFloat = 0
    @State private var prefetcher = CardPrefetcher()
    @State private var savingAsSmartList = false

    /// Opens [library] as this device last left it, or with its works in [sort] for once.
    init(library: Library, server: ServerModel, sort: GridSort? = nil) {
        _model = StateObject(wrappedValue: GridModel(library: library, session: server.session, sort: sort))
    }

    /// Whether the grid showing is one the scrubber goes with: the works by
    /// title, or the Collections, Authors or Series tab, which are by name.
    private var takesScrubber: Bool {
        switch model.state.tab {
        case .titles: model.state.sort == .title
        case .collections, .authors, .bookSeries: true
        }
    }

    private var showsScrubber: Bool {
        takesScrubber && model.paged.letters.count > 1
    }

    var body: some View {
        content
            .navigationTitle(model.library.name)
            .toolbarTitleDisplayMode(.inline)
            .toolbar(removing: .title)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) { libraryMenu }
                    .bareToolbarItem()
            }
            .onAppear { SwitchSignposts.titleShown() }
    }

    @ViewBuilder private var libraryMenu: some View {
        let label = Text(model.library.name).font(.title2.bold()).lineLimit(1)
        if server.navigation.sidebar {
            label
        } else {
            Menu {
                Picker("Libraries", selection: Binding(get: { model.library.id }, set: { id in
                    if let library = server.pinnedLibraries.first(where: { $0.id == id }) {
                        server.navigation.show(library)
                    }
                })) {
                    ForEach(server.pinnedLibraries, id: \.id) { library in
                        Text(library.name).tag(library.id)
                    }
                }
                .pickerStyle(.inline)
                Divider()
                Button("All Libraries", systemImage: "square.grid.2x2") {
                    server.navigation.paths[.libraries] = []
                    server.navigation.choose(.libraries)
                }
            } label: {
                HStack(spacing: KivoTokens.spacing) {
                    label
                    Image(systemName: "chevron.down").font(.caption.bold()).foregroundStyle(palette.textMuted)
                }
                .foregroundStyle(palette.text)
                .tapTarget()
            }
            .accessibilityIdentifier("library-switch")
        }
    }

    private var content: some View {
        GeometryReader { geometry in
            let stacked = model.state.tab == .bookSeries
            let layout = GridLayout(width: geometry.size.width, style: model.style, scrubber: showsScrubber, stacked: stacked, wide: wide)
            ScrollViewReader { scroller in
                ScrollView {
                    VStack(alignment: .leading, spacing: KivoTokens.spacing * 2.5) {
                        header
                        // The skeleton shows at once, so a library chosen has its shape on the next frame.
                        ZStack(alignment: .top) {
                            if model.paged.total != nil || model.paged.failed != nil {
                                VStack(alignment: .leading, spacing: 0) {
                                    if wide || model.state.tab != .titles {
                                        countLine
                                            .padding(.horizontal, KivoTokens.spacing * 4)
                                            .padding(.bottom, KivoTokens.spacing)
                                    }
                                    grid(layout)
                                        .onGeometryChange(for: CGFloat.self) { proxy in
                                            proxy.frame(in: .named("libraryContent")).minY + layout.insets.top
                                        } action: { gridTop = $0 }
                                }
                                .onAppear { SwitchSignposts.cardsShown() }
                            } else {
                                skeleton(
                                    GridLayout(width: geometry.size.width, style: model.style, scrubber: takesScrubber, stacked: stacked, wide: wide),
                                    height: geometry.size.height
                                )
                            }
                        }
                        .fades(with: model.paged.total != nil || model.paged.failed != nil)
                    }
                    .id("top")
                    .padding(.top, KivoTokens.spacing)
                    .padding(.bottom, KivoTokens.spacing * 4)
                    .coordinateSpace(name: "libraryContent")
                }
                .refreshable { await model.paged.refresh() }
                // A new tab, sort or filter's grid starts from the top.
                .onChange(of: model.generation) {
                    prefetcher.stop()
                    scroller.scrollTo("top", anchor: .top)
                }
                .onScrollPhaseChange { _, phase in
                    if phase == .interacting { jumped = nil }
                }
                // Called as rows come and go, not on every frame or for every card.
                .onScrollTargetVisibilityChange(idType: Int.self) { indices in
                    shown(indices, layout: layout)
                }
                .overlay(alignment: .trailing) {
                    ZStack {
                        if showsScrubber {
                            LetterScrubber(letters: model.paged.letters, current: jumped ?? topLetter, gridTop: gridTop) { start in
                                jumped = start.letter
                                withAnimation(nil) {
                                    if start.offset == 0 {
                                        scroller.scrollTo("top", anchor: .top)
                                    } else {
                                        scroller.scrollTo(Int(start.offset), anchor: .top)
                                    }
                                }
                            }
                        }
                    }
                    .fades(with: showsScrubber)
                    .id(geometry.size.width)
                }
            }
        }
        .toolbar { toolbar }
        .task { await model.run() }
        .environment(\.currentLibraryId, model.library.id)
        .sheet(isPresented: $savingAsSmartList) {
            SmartListBuilder(name: model.library.name, query: model.state.smartListQuery)
        }
    }

    // MARK: Header

    /// The section chips and the filters that are on, under the title. They
    /// come from what the device knows of the library, so they're there
    /// from the first frame, before the grid.
    @ViewBuilder private var header: some View {
        if model.state.tabsKnown, model.sections.count > 1 {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 22) {
                    ForEach(model.sections) { section in
                        let selected = section.tab == model.state.tab
                        Button {
                            model.choose(tab: section.tab)
                        } label: {
                            Text(section.tab == .titles && !model.isBooks ? String(localized: "Titles") : section.label)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(selected ? palette.text : palette.textMuted)
                                .frame(minHeight: 44)
                                .overlay(alignment: .bottom) {
                                    if selected { Capsule().fill(palette.accent).frame(height: 3) }
                                }
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(selected ? .isSelected : [])
                    }
                }
                .padding(.horizontal, 16)
            }
        }
        if model.state.tab == .titles {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    FilterSheetButton(model: model, savingAsSmartList: $savingAsSmartList)
                    SortMenu(sorts: model.sorts, selection: Binding(get: { model.sort }, set: { model.choose(sort: $0.value) }))
                }
                .browseControls(tint: palette.text)
                .padding(.horizontal, 16)
            }
        }
        let filters = model.state.activeFilters
        if !filters.isEmpty {
            ActiveFilterBar(filters: filters, label: model.chipLabel) { model.toggle($0) }
        }
    }

    // MARK: Count

    private var countLine: some View {
        Group {
            if let total = model.paged.total {
                Text(model.noun(total))
            }
        }
        // As tall with the sort menu as without, before the count arrives or on a tab.
        .frame(minHeight: 32)
        .font(.footnote)
        .foregroundStyle(palette.textMuted)
        .tint(palette.textMuted)
    }

    /// The plural the empty state names: "movies", "shows".
    private var plural: String {
        switch model.library.kind {
        case .movies: String(localized: "movies")
        case .shows: String(localized: "shows")
        case .audiobooks: String(localized: "books")
        case .videos, .unknown: String(localized: "videos")
        }
    }

    // MARK: Grid

    @ViewBuilder private func grid(_ layout: GridLayout) -> some View {
        if let total = model.paged.total {
            if total == 0 {
                emptyMessage
                    .frame(maxWidth: .infinity)
                    .padding(.top, KivoTokens.spacing * 10)
            } else {
                LazyVGrid(columns: layout.columns, alignment: .leading, spacing: layout.rowSpacing) {
                    ForEach(0..<total, id: \.self) { index in
                        GridCell(page: model.paged.page(containing: index), index: index, style: model.style, width: layout.cardWidth, caption: layout.caption)
                            .id(index)
                    }
                }
                .scrollTargetLayout()
                .padding(layout.insets)
                .id(model.generation)
                .fades(with: model.generation)
            }
        } else if model.paged.failed?.isUnreachable == true {
            UnreachableView { Task { await model.paged.refresh() } }
                .padding(.top, KivoTokens.spacing * 10)
        } else if let failed = model.paged.failed {
            MessageView(String(localized: "Couldn't load this library."), sentence: failed.sentence)
                .frame(maxWidth: .infinity)
        }
    }

    /// The grid's skeleton, in its layout: the chips while it isn't known
    /// whether the library has collections, the count line, and a screenful
    /// of cards in the grid's columns.
    private func skeleton(_ layout: GridLayout, height: CGFloat) -> some View {
        let rows = Int((height / (layout.cardWidth / model.style.aspect + layout.rowSpacing)).rounded(.up))
        return VStack(alignment: .leading, spacing: 0) {
            if model.library.kind == .audiobooks, !model.state.tabsKnown {
                SkeletonChipBar(labels: model.sections.map(\.label) + [String(localized: "Collections")])
                    .padding(.bottom, KivoTokens.spacing * 2.5)
            }
            ZStack(alignment: .leading) {
                countLine
                Text(verbatim: " ").font(.footnote).skeletonLine(width: 110)
            }
            .padding(.horizontal, KivoTokens.spacing * 4)
                .padding(.bottom, KivoTokens.spacing)
            LazyVGrid(columns: layout.columns, alignment: .leading, spacing: layout.rowSpacing) {
                ForEach(0..<(layout.columns.count * max(rows, 1)), id: \.self) { _ in
                    SkeletonCard(style: model.style, width: layout.cardWidth, caption: layout.caption, person: model.state.tab == .authors)
                }
            }
            .padding(layout.insets)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("Loading \(model.library.name)…"))
    }

    /// "No unwatched movies" with Clear Filters, or nothing in the section at all.
    @ViewBuilder private var emptyMessage: some View {
        let clear: () -> Void = { model.clearFilters() }
        switch model.state.emptyCase {
        case .watchStatus:
            let played = model.state.filters.played.map { GridModel.emptyName(played: $0, books: model.isBooks) } ?? ""
            MessageView(String(localized: "No \(played) \(plural)"), action: (label: String(localized: "Clear filters"), run: clear))
        case .filtered:
            MessageView(String(localized: "No \(plural) match these filters"), action: (label: String(localized: "Clear filters"), run: clear))
        case .unfiltered:
            MessageView(String(localized: "Nothing in this library yet."))
        }
    }

    /// The cards at [indices] are on screen: their pages load, the scrubber
    /// marks the top one's letter, and the artwork ahead is fetched.
    private func shown(_ indices: [Int], layout: GridLayout) {
        guard let first = indices.min(), let last = indices.max(), let total = model.paged.total else { return }
        model.paged.show(first...last)
        let letter = model.paged.letter(at: first)
        if letter != topLetter { topLetter = letter }
        let cards = CardPrefetcher.Cards(pixelWidth: layout.cardWidth * displayScale, source: artworkSource)
        let style = model.style
        prefetcher.show(first...last, of: total, cards: cards) { model.paged.item(at: $0)?.artwork(style) }
    }

    // MARK: Sort and filter

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        if server.cast.buttonShown && model.library.kind != .audiobooks {
            ToolbarItem(placement: .topBarTrailing) {
                CastButton(cast: server.cast).tint(palette.text)
            }
        }
    }
}

/// A card of the grid, or its skeleton until its page arrives, when the card
/// fades in. It reads its own page alone, so a page arriving updates only
/// that page's cards.
private struct GridCell: View {
    let page: PagedGrid.Page
    let index: Int
    let style: CardStyle
    let width: CGFloat
    let caption: CardCaption
    @Environment(\.openWork) private var openWork

    var body: some View {
        let item = page.item(at: index)
        ZStack {
            switch onEnum(of: item) {
            case .work(let item):
                WorkLink(work: item.work) {
                    WorkCard(item.work, style: style, width: width, caption: caption)
                }
            case .collection(let item):
                link(WorkRoute(id: item.collection.id, page: .collection)) {
                    GroupCard(item.collection, width: width, caption: caption)
                }
            case .author(let item):
                link(WorkRoute(id: item.author.id, page: .author)) {
                    GroupCard(author: item.author, width: width, caption: caption)
                }
            case .bookSeries(let item):
                link(WorkRoute(id: item.series.id, page: .bookSeries)) {
                    GroupCard(item.series, width: width, caption: caption)
                }
            case nil:
                SkeletonCard(style: style, width: width, caption: caption)
            }
        }
        .fades(with: item == nil)
    }

    /// A card that opens [route]'s page.
    private func link(_ route: WorkRoute, @ViewBuilder label: () -> some View) -> some View {
        Button {
            openWork(route)
        } label: {
            label()
        }
        .buttonStyle(.plain)
        .hoverEffect(.highlight)
        .accessibilityIdentifier("work")
    }
}

/// The Filter button's icon, with a dot while any filter is on.
struct FilterLabel: View {
    let on: Bool
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Image(systemName: "line.3.horizontal.decrease")
            .overlay(alignment: .topTrailing) {
                if on {
                    Circle()
                        .fill(palette.accent)
                        .frame(width: 8, height: 8)
                        .offset(x: 4, y: -3)
                }
            }
            .accessibilityLabel(on ? Text("Filter, on") : Text("Filter"))
    }
}

/// The filters that are on, as small outlined chips with ✕ that turn them
/// off: secondary to the section chips above them.
private struct ActiveFilterBar: View {
    let filters: [GridFilter]
    let label: (GridFilter) -> String
    let remove: (GridFilter) -> Void
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: KivoTokens.spacing * 2) {
                ForEach(filters, id: \.key) { filter in
                    Button {
                        remove(filter)
                    } label: {
                        HStack(spacing: KivoTokens.spacing * 1.5) {
                            Text(label(filter))
                            Image(systemName: "xmark")
                                .font(.caption2.weight(.bold))
                                .foregroundStyle(palette.textMuted)
                        }
                        .font(.footnote.weight(.medium))
                        .foregroundStyle(palette.text)
                        .padding(.horizontal, KivoTokens.spacing * 3)
                        .frame(minHeight: 28)
                        .overlay(Capsule().strokeBorder(palette.border))
                        .padding(.vertical, 8)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(Text("Remove filter \(label(filter))"))
                    .accessibilityIdentifier("filter-\(Self.name(filter))")
                }
            }
            .padding(.horizontal, KivoTokens.spacing * 4)
        }
        .scrollClipDisabled()
        .padding(.vertical, -8)
    }

    /// What names a chip to a test: its group where the group takes one value, else its value.
    private static func name(_ filter: GridFilter) -> String {
        switch onEnum(of: filter) {
        case .played: "played"
        case .decade: "decade"
        case .narrator: "narrator"
        case .genre, .contentRating: filter.key
        case .resolution(let filter): filter.resolution.value
        case .dynamicRange(let filter): filter.range.value
        }
    }
}
