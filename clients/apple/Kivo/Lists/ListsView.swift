import KivoCore
import KivoUI
import SwiftUI

/// The Lists tab: a shelf for each list, My List first and the others by
/// name, its name and count over a row of its first titles; the name opens
/// its works in a grid. My List has no shelf while it's empty. The + makes
/// a list, or opens the smart list builder.
struct ListsView: View {
    @Environment(ServerModel.self) private var server
    @Environment(\.wide) private var wide

    @State private var namePrompt = ListNamePrompt()
    @State private var problem: String?
    @State private var buildingSmart = false
    /// The lists with their counts and first works, read only while this tab shows.
    @State private var counted: [WorkList]?

    private static let rowSpacing = KivoTokens.spacing * 7

    var body: some View {
        SkeletonGate(loaded: counted != nil || server.listsFailure != nil || server.unreachable) {
            if let counted {
                let shelves = counted.filter { $0.hasShelf }
                if shelves.isEmpty {
                    MessageView(
                        String(localized: "Nothing in your lists yet."),
                        sentence: String(localized: "Add something to Watchlist from a title's page.")
                    )
                    .frame(maxHeight: .infinity)
                } else {
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: Self.rowSpacing) {
                            ForEach(shelves, id: \.id) { list in
                                BrowseRow(
                                    title: list.name,
                                    items: list.items ?? [],
                                    smart: list.isSmart,
                                    detail: (list.workCount?.intValue ?? 0) == 0 ? String(localized: "Empty") : list.titleCount,
                                    placeholder: String(localized: "Nothing in this list yet")
                                ) {
                                    server.navigation.push(list.route)
                                }
                                .environment(\.currentList, ListRef(id: list.id, name: list.name, kind: list.kind))
                            }
                        }
                        .padding(.top, KivoTokens.spacing * 2)
                        .padding(.bottom, KivoTokens.spacing * 6)
                    }
                }
            } else if let failure = server.listsFailure {
                MessageView(String(localized: "Couldn't load your lists."), sentence: failure.sentence)
                    .frame(maxHeight: .infinity)
            } else {
                UnreachableView()
            }
        } skeleton: {
            ScrollView {
                VStack(alignment: .leading, spacing: Self.rowSpacing) {
                    BrowseRow.skeleton(.poster, wide: wide)
                    BrowseRow.skeleton(.poster, wide: wide)
                }
                .padding(.top, KivoTokens.spacing * 2)
            }
            .scrollDisabled(true)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text("Loading lists…"))
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .navigationTitle(String(localized: "Lists"))
        .toolbarTitleDisplayMode(.large)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Button(String(localized: "New List"), systemImage: "list.bullet") {
                        namePrompt.present()
                    }
                    Button(String(localized: "New Smart List"), systemImage: "sparkles") { buildingSmart = true }
                } label: {
                    SwiftUI.Label(String(localized: "New"), systemImage: "plus")
                }
                .accessibilityIdentifier("new-list-menu")
            }
        }
        .listNamePrompt(String(localized: "New List"), prompt: $namePrompt, problem: $problem, confirm: String(localized: "Create"), save: create)
        .sheet(isPresented: $buildingSmart) { SmartListBuilder() }
        .task {
            for await load in server.session.library.lists(previews: true) {
                if let lists = load.getOrNull() as? [WorkList] { counted = lists }
            }
        }
    }

    private func create(_ name: String) {
        Task {
            guard let failed = try? await server.session.library.createList(name: name).problemOrNull() else { return }
            problem = namePrompt.fail(failed)
        }
    }
}

extension WorkList {
    /// How many titles the list has, as its rows say it.
    var titleCount: String {
        let count = workCount?.intValue ?? 0
        return count == 1 ? String(localized: "1 title") : String(localized: "\(count) titles")
    }

    var isSmart: Bool { kind == .smart }

    /// The page a link to the list opens.
    var route: Route {
        .list(ListRef(id: id, name: name, kind: kind))
    }
}

/// State for a list create or rename alert that reopens with the typed name
/// when the server rejects it as already taken.
struct ListNamePrompt {
    var open = false
    var name = ""
    var reopenAfterProblem = false

    mutating func present(initial: String = "") {
        name = initial
        open = true
    }

    mutating func fail(_ problem: RequestProblem) -> String {
        reopenAfterProblem = problem.knownCode == .nameTaken
        return problem.listNameSentence
    }
}

extension View {
    /// An alert asking for a list's name, paired with its problem alert so a
    /// taken name reopens the prompt with what was typed.
    func listNamePrompt(
        _ title: String,
        prompt: Binding<ListNamePrompt>,
        problem: Binding<String?>,
        confirm: String,
        save: @escaping (String) -> Void
    ) -> some View {
        alert(title, isPresented: prompt.open) {
            TextField(String(localized: "Name"), text: prompt.name)
            // Read at the tap: an alert can keep actions built from an earlier name.
            Button(confirm) { save(prompt.wrappedValue.name.trimmingCharacters(in: .whitespacesAndNewlines)) }
                .disabled(prompt.wrappedValue.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            Button(String(localized: "Cancel"), role: .cancel) {}
        }
        .problemAlert(problem) {
            if prompt.wrappedValue.reopenAfterProblem {
                prompt.wrappedValue.reopenAfterProblem = false
                prompt.wrappedValue.open = true
            }
        }
    }
}
