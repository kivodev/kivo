import KivoCore
import KivoUI
import SwiftUI

/// Keep the system keyboard while the server orders the visible shelves.
struct SearchView: View {
    @Environment(ServerModel.self) private var server
    @Environment(\.openWork) private var openWork
    @State private var query = ""
    @State private var search: LibrarySearch?
    @State private var state: SearchState?

    private var actionTitle: LocalizedStringKey {
        if state?.answer?.problem != nil { return "Try again" }
        return state?.category == nil ? "See all" : "Load more"
    }

    var body: some View {
        ScrollView {
            let failed = state?.answer?.problem
            if query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                MessageView(String(localized: "Type to search every library."))
                    .frame(maxWidth: .infinity)
            } else if let answer = state?.answer, answer.results != nil {
                let rows = answer.rows.filter { TVContent.showsSearchCategory($0.category) }
                if rows.isEmpty {
                    MessageView(String(localized: "No results for “\(answer.query)”."))
                        .frame(maxWidth: .infinity)
                } else {
                    LazyVStack(alignment: .leading, spacing: TVLayout.rowGap) {
                        ForEach(rows, id: \.category) { group in
                            let more: (() -> Void)? = group.hasMore ? {
                                if failed != nil { search?.retry() } else { search?.showAll(category: group.category) }
                            } : nil
                            switch group.category {
                            case .people: people(group.people, more: more)
                            case .collections: collections(group.collections, more: more)
                            default:
                                WorkRow(title: SearchWords.title(group.category), works: group.works, style: group.works.first.map { CardStyle.of($0) }, showYear: true, seeAll: more, actionTitle: actionTitle)
                            }
                        }
                    }
                    .opacity(state?.searching == true ? 0.5 : 1)
                }
            } else if let failed {
                PageFailure(title: String(localized: "Search failed."), problem: failed) {
                    search?.retry()
                }
                .frame(maxWidth: .infinity)
            }
        }
        .onExitCommand(perform: state?.category == nil ? nil : { search?.showPreview() })
        .searchable(text: $query, prompt: String(localized: "Movies, shows and people"))
        .onChange(of: query) { _, text in search?.setQuery(text: text) }
        .task {
            let model = search ?? server.session.library.searchScreen(initial: query, limit: 6, immediate: false)
            search = model
            model.setQuery(text: query)
            for await next in model.states { state = next }
        }
    }

    /// Each person, round, with the role they have most and how many titles, opening their page.
    private func people(_ people: [PersonSummary], more: (() -> Void)?) -> some View {
        CardRow(title: String(localized: "People")) {
            ForEach(people, id: \.id) { person in
                Button {
                    openWork(WorkRoute(id: person.id, page: .person))
                } label: {
                    PersonLockup(name: person.name, photo: person.photo, detail: SearchWords.detail(person))
                }
                .buttonStyle(PersonLockup.Style())
            }
            if let more { SeeAllCard(style: .poster, title: actionTitle, action: more) }
        }
    }

    /// Each collection's poster, name and how many works, opening its page.
    private func collections(_ collections: [CollectionSummary], more: (() -> Void)?) -> some View {
        CardRow(title: String(localized: "Collections")) {
            ForEach(collections, id: \.id) { collection in
                Button {
                    openWork(WorkRoute(id: collection.id, page: .collection))
                } label: {
                    GroupCard(collection, width: TVLayout.rowWidth(.poster))
                }
                .buttonStyle(.borderless)
            }
            if let more { SeeAllCard(style: .poster, title: actionTitle, action: more) }
        }
    }
}

/// A person's round photo, lifting with focus, over their name and a line about them.
struct PersonLockup: View {
    let name: String
    let photo: ImageRef?
    let detail: String?
    @Environment(\.kivoPalette) private var palette
    @Environment(\.isFocused) private var focused

    var body: some View {
        VStack(spacing: KivoTokens.spacing) {
            // The round photo itself lifts, without the square platter of the system's highlight.
            PersonPhoto(photo, name: name, size: TVLayout.personWidth)
                .scaleEffect(focused ? 1.1 : 1)
                .shadow(color: .black.opacity(focused ? 0.45 : 0), radius: 18, y: 12)
                .animation(.easeOut(duration: 0.15), value: focused)
                .padding(.bottom, KivoTokens.spacing * 7)
            VStack(spacing: 2) {
                Text(name)
                    .kivoStyle(KivoTokens.TextSize.sm, weight: KivoTokens.Weight.medium)
                    .foregroundStyle(palette.text)
                Text(detail ?? " ")
                    .kivoStyle(KivoTokens.TextSize.xs)
                    .foregroundStyle(palette.textMuted)
            }
            .lineLimit(1)
        }
        .frame(width: TVLayout.personWidth)
    }

    /// A person's button, which leaves focus to the photo's lift, with no platter of its own.
    struct Style: ButtonStyle {
        func makeBody(configuration: Configuration) -> some View {
            configuration.label
                .scaleEffect(configuration.isPressed ? 0.97 : 1)
        }
    }
}
