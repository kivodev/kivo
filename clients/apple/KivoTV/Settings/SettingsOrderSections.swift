import KivoCore
import KivoUI
import SwiftUI

/// [all] with the item [id] swapped with the next one up ([by] -1) or down
/// (1) among those [listed], the others staying where they are; [all]
/// itself when there's none.
func moved<Item>(_ all: [Item], id: String, by: Int, of key: (Item) -> String, listed: (Item) -> Bool) -> [Item] {
    let shown = all.filter(listed)
    guard let from = shown.firstIndex(where: { key($0) == id }), shown.indices.contains(from + by),
          let a = all.firstIndex(where: { key($0) == id }),
          let b = all.firstIndex(where: { key($0) == key(shown[from + by]) })
    else { return all }
    var result = all
    result.swapAt(a, b)
    return result
}

/// Home: the rows the TV shows in order, each shown or not and moved up or
/// down, and Reset Home, kept on the server. Each change shows at once and
/// goes back with why if the server refuses it.
struct HomeSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    /// Every row of Home, in order, though the TV lists only the rows it shows.
    @State private var rows: [HomeRowInfo] = []
    @State private var failure: SaveFailure?

    /// The rows the TV lists: the kinds Home shows here, and no audiobooks library's.
    private static func listed(_ row: HomeRowInfo) -> Bool {
        ShownRow.kinds.contains(row.kind) && row.library?.kind != .audiobooks
    }

    var body: some View {
        let listed = rows.filter(Self.listed)
        SettingsCard {
            ForEach(listed, id: \.id) { row in
                OrderedRow(
                    on: Binding(get: { row.shown }, set: { shown in
                        change { $0.map { $0.id == row.id ? HomeRowInfo(id: $0.id, kind: $0.kind, shown: shown, library: $0.library, list: $0.list, broken: $0.broken) : $0 } }
                    }),
                    canMoveUp: row.id != listed.first?.id,
                    canMoveDown: row.id != listed.last?.id,
                    move: { by in change { moved($0, id: row.id, by: by, of: \.id, listed: Self.listed) } },
                    first: row.id == listed.first?.id ? first : nil
                ) {
                    Text(homeRowTitle(kind: row.kind, libraryName: row.library?.name, listName: row.list?.name))
                }
            }
            ActionRow(label: String(localized: "Reset Home")) { reset() }
            if let failure {
                FailureRow(message: String(localized: "Couldn't save. \(failure.message)"), retry: failure.retry)
                    .padding(KivoTokens.spacing * 6)
            }
        }
        .task {
            for await load in server.session.library.homeRows() {
                if let read = load.getOrNull() as? [HomeRowInfo] { rows = read }
            }
        }
    }

    private func change(_ transform: ([HomeRowInfo]) -> [HomeRowInfo]) {
        let before = rows
        rows = transform(rows)
        let after = rows
        save { try await server.session.library.setHomeRows(rows: after.map { HomeRowChange(id: $0.id, shown: $0.shown) }) } undo: { rows = before }
    }

    private func reset() {
        save {
            let done = try await server.session.library.resetHomeRows()
            if let reset = done.getOrNull() as? [HomeRowInfo] { rows = reset }
            return done
        } undo: {}
    }

    private func save<T: AnyObject>(_ send: @escaping () async throws -> Done<T>, undo: @escaping () -> Void) {
        Task {
            guard let done = try? await send() else { return }
            if let problem = done.problemOrNull() {
                undo()
                failure = SaveFailure(message: problem.sentence) { save(send, undo: undo) }
            } else {
                failure = nil
            }
        }
    }
}

/// Libraries: the libraries the TV shows in the user's order, each pinned
/// to the tab bar or under More libraries, and moved up or down, kept on
/// the server with the rest, audiobooks too, where they were.
struct LibrariesSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @State private var order: [Library] = []
    @State private var pinned: Set<String> = []
    @State private var failure: SaveFailure?

    private static func listed(_ library: Library) -> Bool {
        library.kind != .audiobooks
    }

    var body: some View {
        let listed = order.filter(Self.listed)
        SettingsCard(footer: String(localized: "Libraries turned off are listed under More libraries.")) {
            ForEach(listed, id: \.id) { library in
                OrderedRow(
                    on: Binding(get: { pinned.contains(library.id) }, set: { pin in
                        if pin { pinned.insert(library.id) } else { pinned.remove(library.id) }
                        save()
                    }),
                    canMoveUp: library.id != listed.first?.id,
                    canMoveDown: library.id != listed.last?.id,
                    move: { by in
                        order = moved(order, id: library.id, by: by, of: \.id, listed: Self.listed)
                        save()
                    },
                    first: library.id == listed.first?.id ? first : nil
                ) {
                    Label(library.name, systemImage: library.symbol)
                }
            }
            if let failure {
                FailureRow(message: String(localized: "Couldn't save. \(failure.message)"), retry: failure.retry)
                    .padding(KivoTokens.spacing * 6)
            }
        }
        .onAppear {
            order = server.libraries
            pinned = Set(server.libraries.filter(\.pinned).map(\.id))
        }
    }

    private func save() {
        let choices = order.map { LibraryChoice(id: $0.id, pinned: pinned.contains($0.id)) }
        Task {
            guard let done = try? await server.session.account.setLibraries(choices: choices) else { return }
            if let problem = done.problemOrNull() {
                failure = SaveFailure(message: problem.sentence, retry: save)
            } else {
                failure = nil
                server.reloadLibraries()
            }
        }
    }
}
