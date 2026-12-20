import KivoCore
import KivoUI
import Observation
import SwiftUI

/// A list's works in a grid, each card in its own work's shape, over a
/// paged grid (``PagedGrid``): the pages around the cards on screen are
/// read once the grid holds still, and read again in place as the list changes. A manual list has
/// its count and its sort at the top, and Reorder in its menu, which shows
/// its works as rows to drag until Done. A list other than My List can be
/// renamed and deleted from its menu. A smart list also has its count and a
/// line of its rules at the top and Edit, which opens the builder on its
/// query.
struct ListGrid: View {
    private let list: ListRef
    @StateObject private var model: PagedGrid
    @State private var prefetcher = CardPrefetcher()
    @State private var namePrompt = ListNamePrompt()
    @State private var confirmingDelete = false
    @State private var problem: String?
    @State private var editingRules = false
    /// A smart list's rules in a line, once its fields and values are read.
    @State private var rulesLine: String?
    /// The works as rows to drag, while reordering.
    @State private var order: ListOrderModel?
    /// The sort just chosen, until the list is read with it.
    @State private var chosenSort: SortOption<ListSort>?
    @Environment(ServerModel.self) private var server
    @Environment(\.wide) private var wide
    @Environment(\.kivoPalette) private var palette
    @Environment(\.artworkSource) private var artworkSource
    @Environment(\.displayScale) private var displayScale
    @Environment(\.dismiss) private var dismiss

    init(list: ListRef, session: KivoSession) {
        self.list = list
        _model = StateObject(wrappedValue: PagedGrid(session.lists.grid(listId: list.id, kinds: nil, settleMs: PagedGrid.settleMs)))
    }

    /// The list as last read: its name changes, and a heading on Home only knows its first.
    private var current: WorkList? { server.lists.first { $0.id == list.id } }
    private var title: String { current?.name ?? list.name }
    private var smart: SmartListRules? { current?.smart }
    /// Why the first page couldn't be read, when the server refused it.
    private var failure: RequestProblem? { model.failed.flatMap { $0.isUnreachable ? nil : $0 } }

    /// The sorts of a manual list.
    static let sorts = [
        SortOption(value: ListSort.custom, label: String(localized: "Custom order"), direction: ""),
        SortOption(value: ListSort.title, label: String(localized: "Title"), direction: String(localized: "A to Z")),
        SortOption(value: ListSort.releaseDate, label: String(localized: "Release date"), direction: String(localized: "Newest first")),
        SortOption(value: ListSort.rating, label: String(localized: "Rating"), direction: String(localized: "Highest first")),
        SortOption(value: ListSort.dateAdded, label: String(localized: "Date added to list"), direction: String(localized: "Newest first")),
    ]

    /// A manual list's sort as chosen or as last read, nil for a smart list.
    private var sort: SortOption<ListSort>? {
        guard let current, let saved = ListSorts.shared.of(list: current) else { return nil }
        return chosenSort ?? Self.sorts.first { $0.value == saved }
    }

    var body: some View {
        Group {
            if let order {
                ListOrder(model: order, title: title)
            } else {
                grid
            }
        }
        .navigationTitle(title)
        // A list just made isn't read yet, and the mode can't grow once the page is up.
        .toolbarTitleDisplayMode(current != nil && smart == nil ? .inline : .large)
        .toolbar {
            if order != nil {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(String(localized: "Done")) { finishReordering() }
                        .fontWeight(.semibold)
                        .accessibilityIdentifier("list-order-done")
                }
            } else {
                menus
            }
        }
        .listNamePrompt(String(localized: "Rename List"), prompt: $namePrompt, problem: $problem, confirm: String(localized: "Rename"), save: rename)
        .alert(String(localized: "Delete \(title)?"), isPresented: $confirmingDelete) {
            Button(String(localized: "Delete"), role: .destructive) { delete() }
            Button(String(localized: "Cancel"), role: .cancel) {}
        } message: {
            Text("The titles stay in your libraries.")
        }
        .sheet(isPresented: $editingRules) {
            if let current { SmartListBuilder(editing: current) }
        }
        .task { await model.run() }
        .task(id: smart?.query.description) {
            prefetcher.stop()
            await readRules()
        }
        .onChange(of: current?.sort) {
            chosenSort = nil
            prefetcher.stop()
        }
        .onDisappear { prefetcher.stop() }
    }

    private var grid: some View {
        GeometryReader { geometry in
            let layout = GridLayout(width: geometry.size.width, style: .poster, scrubber: false, wide: wide)
            ScrollView {
                if let line = smartLine {
                    HStack(alignment: .firstTextBaseline, spacing: KivoTokens.spacing * 1.5) {
                        Image(systemName: "sparkles")
                            .foregroundStyle(palette.accent)
                            .accessibilityHidden(true)
                        Text(line)
                            .foregroundStyle(palette.textMuted)
                            .accessibilityIdentifier("smart-list-summary")
                    }
                    .font(.subheadline)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, layout.insets.leading)
                }
                SkeletonGate(loaded: model.total != nil || failure != nil || server.unreachable) {
                    if let failure {
                        MessageView(String(localized: "Couldn't load \(title)."), sentence: failure.sentence)
                            .frame(maxWidth: .infinity)
                            .padding(.top, KivoTokens.spacing * 10)
                    } else if let total = model.total {
                        if total == 0 {
                            emptyMessage
                            .frame(maxWidth: .infinity)
                            .padding(.top, KivoTokens.spacing * 10)
                        } else {
                            VStack(alignment: .leading, spacing: 0) {
                                if let sort {
                                    countLine(total, sort: sort)
                                        .padding(.bottom, KivoTokens.spacing)
                                }
                                LazyVGrid(columns: layout.columns, alignment: .leading, spacing: layout.rowSpacing) {
                                    ForEach(0..<total, id: \.self) { index in
                                        ListCell(page: model.page(containing: index), index: index, width: layout.cardWidth, caption: layout.caption)
                                            .id(index)
                                    }
                                }
                                .scrollTargetLayout()
                                .padding(layout.insets)
                                .environment(\.currentList, ListRef(id: list.id, name: title, kind: list.kind))
                            }
                        }
                    } else {
                        UnreachableView()
                            .padding(.top, KivoTokens.spacing * 10)
                    }
                } skeleton: {
                    skeleton(layout, height: geometry.size.height)
                }
                .padding(.top, KivoTokens.spacing * 2)
                .padding(.bottom, KivoTokens.spacing * 6)
            }
            .refreshable {
                prefetcher.stop()
                await model.refresh()
            }
            .onScrollTargetVisibilityChange(idType: Int.self) { indices in
                shown(indices, layout: layout)
            }
        }
    }

    /// The cards at [indices] are on screen: their pages load and artwork ahead is prefetched.
    private func shown(_ indices: [Int], layout: GridLayout) {
        guard let first = indices.min(), let last = indices.max(), let total = model.total else { return }
        model.show(first...last)
        let cards = CardPrefetcher.Cards(pixelWidth: layout.cardWidth * displayScale, source: artworkSource)
        prefetcher.show(first...last, of: total, cards: cards) { index in
            guard case .work(let card) = onEnum(of: model.item(at: index)) else { return nil }
            return CardStyle.listed(card.work).artwork(of: card.work)
        }
    }

    private func countLine(_ total: Int, sort: SortOption<ListSort>) -> some View {
        CountAndSort(
            count: total == 1 ? String(localized: "1 title") : String(localized: "\(total.formatted()) titles"),
            sorts: Self.sorts,
            selection: Binding(get: { sort }, set: choose)
        )
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, KivoTokens.spacing * 4)
    }

    /// Edit for a smart list, then the menu: Reorder for a manual list, Rename and Delete for one the user made.
    @ToolbarContentBuilder private var menus: some ToolbarContent {
        if let current, current.isSmart {
            ToolbarItem(placement: .topBarTrailing) {
                Button(String(localized: "Edit")) { editingRules = true }
                    .accessibilityIdentifier("smart-list-edit")
            }
        }
        if let current, !current.builtIn || !current.isSmart {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    if !current.isSmart {
                        Button {
                            prefetcher.stop()
                            order = ListOrderModel(listId: list.id, session: server.session)
                        } label: {
                            Label(String(localized: "Reorder"), systemImage: "arrow.up.arrow.down")
                        }
                        .disabled((model.total ?? 0) < 2)
                    }
                    if !current.builtIn {
                        Button {
                            namePrompt.present(initial: current.name)
                        } label: {
                            Label(String(localized: "Rename"), systemImage: "pencil")
                        }
                        Button(role: .destructive) {
                            confirmingDelete = true
                        } label: {
                            Label(String(localized: "Delete"), systemImage: "trash")
                        }
                    }
                } label: {
                    Label(String(localized: "More"), systemImage: "ellipsis")
                }
                .accessibilityIdentifier("list-menu")
            }
        }
    }

    private func choose(_ sort: SortOption<ListSort>) {
        chosenSort = sort
        Task {
            guard let failed = try? await server.session.lists.setSort(id: list.id, sort: sort.value).problemOrNull() else { return }
            chosenSort = nil
            problem = failed.sentence
        }
    }

    /// Leaves the rows for the grid, read again once the moves are sent.
    private func finishReordering() {
        guard let done = order else { return }
        order = nil
        Task {
            await done.settle()
            await model.refresh()
        }
    }

    /// A smart list's count and rules: "42 movies. Comedy, no Animation".
    private var smartLine: String? {
        guard let smart, let total = model.total else { return nil }
        let count = SmartListWords.count(total, kinds: smart.query.kinds)
        guard let rulesLine, !rulesLine.isEmpty else { return count }
        return "\(count). \(rulesLine)"
    }

    /// Reads what naming a smart list's rules takes.
    private func readRules() async {
        guard let query = smart?.query else { return }
        do {
            let fields = try await server.session.lists.editor.fields()
            let names = try await server.session.lists.editor.names(query: query, fields: fields)
            rulesLine = SmartListWords.summary(of: query, fields: fields, names: names)
        } catch {
            guard !Task.isCancelled else { return }
            problem = error.problemSentence
        }
    }

    /// Why a list shows nothing: rules that no longer run, rules matching nothing, or nothing added.
    @ViewBuilder private var emptyMessage: some View {
        if let smart {
            if smart.errors?.isEmpty == false {
                MessageView(String(localized: "These rules no longer work."))
            } else {
                MessageView(String(localized: "Nothing matches these rules yet."))
            }
        } else {
            MessageView(String(localized: "Nothing in this list yet."))
        }
    }

    private func rename(_ name: String) {
        Task {
            guard let failed = try? await server.session.lists.rename(id: list.id, name: name).problemOrNull() else { return }
            problem = namePrompt.fail(failed)
        }
    }

    private func delete() {
        Task {
            guard let done = try? await server.session.lists.delete(id: list.id) else { return }
            if let failed = done.problemOrNull() {
                problem = failed.sentence
            } else {
                dismiss()
            }
        }
    }

    /// A screenful of posters in the grid's columns.
    private func skeleton(_ layout: GridLayout, height: CGFloat) -> some View {
        let rows = Int((height / (layout.cardWidth / CardStyle.poster.aspect + layout.rowSpacing)).rounded(.up))
        return LazyVGrid(columns: layout.columns, alignment: .leading, spacing: layout.rowSpacing) {
            ForEach(0..<(layout.columns.count * max(rows, 1)), id: \.self) { _ in
                SkeletonCard(style: .poster, width: layout.cardWidth)
            }
        }
        .padding(layout.insets)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("Loading \(title)…"))
    }
}

extension ListSort: SortMenuKey {
    var short: String? {
        switch self {
        case .title: String(localized: "A–Z")
        case .dateAdded: String(localized: "Recently added")
        case .releaseDate: String(localized: "Newest")
        case .rating: String(localized: "Top rated")
        case .custom, .unknown: nil
        }
    }
}

/// A list's card, or its skeleton until its page arrives. It reads its own
/// page alone, so a page arriving updates only that page's cards.
private struct ListCell: View {
    let page: PagedGrid.Page
    let index: Int
    let width: CGFloat
    let caption: CardCaption
    var preview = false

    var body: some View {
        if case .work(let card) = onEnum(of: page.item(at: index)) {
            let tile = WorkCard(card.work, style: CardStyle.listed(card.work), width: width, caption: caption)
            if preview { tile } else { WorkLink(work: card.work) { tile } }
        } else {
            SkeletonCard(style: .poster, width: width)
        }
    }
}

/// A read-only view of the draft. Going back keeps the editor's unsaved changes.
struct SmartListPreview: View {
    @StateObject private var model: PagedGrid
    @Environment(\.wide) private var wide

    init(query: WorkQuery, session: KivoSession) {
        _model = StateObject(wrappedValue: PagedGrid(session.lists.preview(query: query, settleMs: PagedGrid.settleMs)))
    }

    var body: some View {
        GeometryReader { geometry in
            let layout = GridLayout(width: geometry.size.width, style: .poster, scrubber: false, wide: wide)
            if let total = model.total {
                ScrollView {
                    LazyVGrid(columns: layout.columns, alignment: .leading, spacing: layout.rowSpacing) {
                        ForEach(0..<total, id: \.self) { index in
                            ListCell(page: model.page(containing: index), index: index, width: layout.cardWidth, caption: layout.caption, preview: true)
                                .id(index)
                        }
                    }
                    .scrollTargetLayout()
                    .padding(layout.insets)
                }
                .onScrollTargetVisibilityChange(idType: Int.self) { indices in
                    if let first = indices.min(), let last = indices.max() { model.show(first...last) }
                }
            } else if let failure = model.failed {
                MessageView(String(localized: "Couldn’t load preview"), sentence: failure.sentence)
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .task { await model.run() }
        .navigationTitle(String(localized: "Preview"))
    }
}
