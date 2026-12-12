import KivoCore
import KivoUI
import SwiftUI

/// Search, below the tab's field: the people who match in a
/// row, then a row of results for each kind, always in the same order, a
/// kind with no matches having no row, then the collections that match. It
/// runs once typing pauses for about 350 ms; meanwhile the last results
/// stay, dimmed. Coming back from a result finds them as they were, without
/// searching again.
struct SearchView: View {
    @Binding var query: String
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @Environment(\.openWork) private var openWork
    @Environment(\.wide) private var wide
    @State private var search: LibrarySearch?
    @State private var state: SearchState?

    private func title(_ category: SearchCategory) -> String {
        switch category {
        case .movies: String(localized: "Movies")
        case .shows: String(localized: "Shows")
        case .episodes: String(localized: "Episodes")
        case .videos: String(localized: "Other videos")
        case .books: String(localized: "Books")
        }
    }

    var body: some View {
        let failed = state?.answer?.problem
        ScrollView {
            if query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                VStack(spacing: KivoTokens.spacing * 3) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 44))
                        .accessibilityHidden(true)
                    Text(String(localized: "Search movies, shows, books and people"))
                        .kivoStyle(KivoTokens.TextSize.base)
                }
                .foregroundStyle(palette.textMuted)
                .multilineTextAlignment(.center)
                .padding(KivoTokens.spacing * 6)
                .containerRelativeFrame([.horizontal, .vertical])
            } else if let answer = state?.answer, let results = answer.results {
                if results.works.isEmpty && results.people.isEmpty && results.collections.isEmpty {
                    MessageView(
                        String(localized: "No results for “\(answer.query)”."),
                        action: (label: String(localized: "Clear search"), run: { query = "" })
                    )
                } else {
                    LazyVStack(alignment: .leading, spacing: KivoTokens.spacing * 6) {
                        if !results.people.isEmpty { peopleRow(results.people) }
                        ForEach(answer.rows, id: \.category) { group in
                            row(title(group.category), group.works)
                        }
                        if !results.collections.isEmpty { collectionsRow(results.collections) }
                    }
                    .padding(.vertical, KivoTokens.spacing * 4)
                    .opacity(state?.searching == true ? 0.5 : 1)
                }
            } else if failed?.isUnreachable == true {
                UnreachableView { search?.retry() }
                    .frame(maxWidth: .infinity)
                    .padding(.top, KivoTokens.spacing * 10)
            } else if let failed {
                MessageView(String(localized: "Search failed."), sentence: failed.sentence)
            }
        }
        .navigationTitle(String(localized: "Search"))
        .onChange(of: query) { _, text in search?.setQuery(text: text) }
        .task {
            let model = search ?? server.session.library.searchScreen(initial: query, limit: nil, immediate: false)
            search = model
            model.setQuery(text: query)
            for await next in model.states { state = next }
        }
    }

    private func row(_ title: String, _ works: [WorkSummary]) -> some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 3) {
            Text(title)
                .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.text)
                .padding(.horizontal, KivoTokens.spacing * 4)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                    ForEach(works, id: \.id) { work in
                        let style = CardStyle.of(work)
                        WorkLink(work: work) {
                            WorkCard(work, style: style, width: wide ? BrowseRow.cardWidth(style, wide: true) : style == .landscape ? 220 : 110)
                        }
                    }
                }
                .padding(.horizontal, KivoTokens.spacing * 4)
            }
        }
    }

    /// Each collection's poster, name and how many root works, opening its page.
    private func collectionsRow(_ collections: [CollectionSummary]) -> some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 3) {
            Text(String(localized: "Collections"))
                .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.text)
                .padding(.horizontal, KivoTokens.spacing * 4)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                    ForEach(collections, id: \.id) { collection in
                        Button {
                            openWork(WorkRoute(id: collection.id, page: .collection))
                        } label: {
                            GroupCard(collection, width: wide ? BrowseRow.cardWidth(.poster, wide: true) : 110)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, KivoTokens.spacing * 4)
            }
        }
    }

    /// Each person with the role they have most and how many root works, opening their page.
    private func peopleRow(_ people: [PersonSummary]) -> some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 3) {
            Text(String(localized: "People"))
                .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.text)
                .padding(.horizontal, KivoTokens.spacing * 4)
            ScrollView(.horizontal, showsIndicators: false) {
                LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                    ForEach(people, id: \.id) { person in
                        Button {
                            openWork(WorkRoute(id: person.id, page: .person))
                        } label: {
                            VStack(spacing: KivoTokens.spacing * 1.5) {
                                PersonPhoto(person.photo, name: person.name, size: 88)
                                VStack(spacing: 1) {
                                    Text(person.name)
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(palette.text)
                                    Text(personDetail(person))
                                        .font(.caption)
                                        .foregroundStyle(palette.textMuted)
                                }
                                .lineLimit(1)
                                .multilineTextAlignment(.center)
                            }
                            .frame(width: 96)
                            .accessibilityElement(children: .combine)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, KivoTokens.spacing * 4)
            }
        }
    }

    /// "Actor · 23 titles".
    private func personDetail(_ person: PersonSummary) -> String {
        let n = Int(person.workCount)
        let titles = n == 1 ? String(localized: "1 title") : String(localized: "\(n) titles")
        return "\(Words.role(person.knownRole, person.role)) · \(titles)"
    }
}
