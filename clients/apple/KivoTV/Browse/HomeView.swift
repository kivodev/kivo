import KivoCore
import KivoUI
import SwiftUI

/// A Home row as the TV shows it: its row, the library that names it if
/// it's a library's, and the shape of its cards, nil where each work's own decides.
struct ShownRow {
    let row: HomeRow
    let library: Library?
    let style: CardStyle?
    /// The row's works the TV shows.
    let works: [WorkSummary]

    /// The [rows] the TV shows among the [libraries] it shows: books
    /// left out, and empty rows and the rows of libraries it doesn't show
    /// left out. Continue Watching and an other-videos library's rows are
    /// landscape cards, a list's each work's own, the rest posters.
    static func shown(_ rows: [HomeRow], libraries: [Library]) -> [ShownRow] {
        rows.compactMap { row in
            guard TVContent.showsRow(row.kind, library: row.library) else { return nil }
            let works = row.items.filter(TVContent.shows)
            let library = row.library.flatMap { ref in libraries.first { $0.id == ref.id } }
            guard !works.isEmpty, row.library == nil || library != nil else { return nil }
            let style: CardStyle? = switch row.kind {
            case .list: nil
            case .continueWatching: .landscape
            default: library?.kind == .videos ? .landscape : .poster
            }
            return ShownRow(row: row, library: library, style: style, works: works)
        }
    }
}

/// Home: the server's rows the TV shows, each a row of cards, refreshed in
/// place by the live events; empty rows don't come. A list's row ends in
/// See all. With nothing to show, it says why.
struct HomeView: View {
    @Environment(ServerModel.self) private var server
    @State private var page = PageRead<Home>()

    var body: some View {
        SkeletonGate(loaded: page.value != nil || page.problem != nil || server.unreachable) {
            if let problem = page.problem {
                PageFailure(title: String(localized: "Couldn't load Home."), problem: problem)
            } else if let home = page.value {
                let rows = ShownRow.shown(home.rows, libraries: server.tvLibraries)
                if rows.isEmpty {
                    empty(allHidden: home.allHidden?.boolValue == true)
                } else {
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: TVLayout.rowGap) {
                            ForEach(rows, id: \.row.id) { shown in
                                row(shown)
                            }
                        }
                    }
                }
            } else {
                UnreachableView()
            }
        } skeleton: {
            ShelfSkeleton(first: .landscape)
        }
        .task {
            for await load in server.session.home.feed() {
                page.receive(load.getOrNull(), problem: load.problemOrNull())
            }
        }
    }

    private func row(_ shown: ShownRow) -> some View {
        let row = shown.row
        let list = row.list
        return WorkRow(
            title: homeRowTitle(kind: row.kind, libraryName: shown.library?.name, listName: list?.name),
            works: shown.works,
            style: shown.style,
            seeAll: list.map { list in { server.navigation.push(.list(list)) } }
        )
        .environment(\.continueRow, row.kind == .continueWatching ? row.kind : nil)
        .environment(\.currentList, list)
    }

    @ViewBuilder private func empty(allHidden: Bool) -> some View {
        if server.tvLibraries.isEmpty, server.user?.admin == true {
            MessageView(String(localized: "No libraries"), sentence: String(localized: "Add libraries in the web app. They appear here as they're scanned."))
        } else if server.tvLibraries.isEmpty {
            MessageView(String(localized: "No libraries"), sentence: String(localized: "Ask an admin for access."))
        } else if allHidden {
            MessageView(String(localized: "Your Home is empty"), sentence: String(localized: "Choose its rows in Settings, under Home."))
        } else {
            MessageView(String(localized: "Nothing here yet"), sentence: String(localized: "Items appear here as libraries are scanned."))
        }
    }
}
