import KivoCore
import KivoUI
import SwiftUI

/// Keep the same query and destinations as the available width changes.
struct SearchView: View {
    @Binding var query: String
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @Environment(\.openWork) private var openWork
    @State private var recent: [String] = []
    @State private var search: LibrarySearch?
    @State private var state: SearchState?

    var body: some View {
        let failed = state?.answer?.problem
        ScrollView {
            if query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                if recent.isEmpty {
                    ContentUnavailableView("Search", systemImage: "magnifyingglass", description: Text("Search movies, shows, books and people"))
                } else {
                    VStack(alignment: .leading, spacing: 18) {
                        HStack {
                            Text("Recent searches").font(.headline)
                            Spacer()
                            Button("Clear") { recent.removeAll() }
                        }
                        ForEach(recent, id: \.self) { term in
                            Button { query = term } label: {
                                Label(term, systemImage: "clock").frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding()
                }
            } else if let answer = state?.answer, let results = answer.results {
                if results.works.isEmpty && results.people.isEmpty && results.collections.isEmpty {
                    MessageView(
                        String(localized: "No results for “\(answer.query)”."),
                        action: (label: String(localized: "Clear search"), run: { query = "" })
                    )
                } else {
                    LazyVStack(alignment: .leading, spacing: 24) {
                        if !results.people.isEmpty {
                            SectionHeading(title: String(localized: "People"))
                            ScrollView(.horizontal, showsIndicators: false) {
                                LazyHStack(alignment: .top, spacing: 12) {
                                    ForEach(results.people, id: \.id) { person in
                                        Button { openWork(WorkRoute(id: person.id, page: .person)) } label: {
                                            VStack(spacing: 6) {
                                                PersonPhoto(person.photo, name: person.name, size: 64)
                                                Text(person.name).font(.subheadline.weight(.medium)).lineLimit(2)
                                                Text(SearchWords.detail(person)).font(.caption).foregroundStyle(palette.textMuted)
                                            }
                                            .frame(width: 102)
                                            .accessibilityElement(children: .combine)
                                        }
                                    }
                                }
                            }
                        }
                        ForEach(answer.rows, id: \.category) { group in
                            resultsSection(SearchWords.title(group.category)) {
                                ForEach(group.works, id: \.id) { work in
                                    WorkLink(work: work) {
                                        result(work.labelledTitle, detail: detail(for: work)) {
                                            cover(CardStyle.listed(work).artwork(of: work), title: work.title, progress: work.progress)
                                        }
                                    }
                                }
                            }
                        }
                        if !results.collections.isEmpty {
                            resultsSection(String(localized: "Collections")) {
                                ForEach(results.collections, id: \.id) { collection in
                                    Button { openWork(WorkRoute(id: collection.id, page: .collection)) } label: {
                                        result(collection.name, detail: String(localized: "Collection")) {
                                            cover(collection.images.poster, title: collection.name)
                                        }
                                    }
                                }
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    .padding()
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
        .onSubmit(of: .search) {
            let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !term.isEmpty else { return }
            recent = Array(([term] + recent.filter { $0 != term }).prefix(6))
        }
        .onChange(of: query) { _, text in search?.setQuery(text: text) }
        .task {
            let model = search ?? server.session.library.searchScreen(initial: query, limit: nil, immediate: false)
            search = model
            model.setQuery(text: query)
            for await next in model.states { state = next }
        }
    }

    private func resultsSection<Rows: View>(_ title: String, @ViewBuilder rows: () -> Rows) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeading(title: title)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 300), spacing: 24)], alignment: .leading, spacing: 12) {
                rows()
            }
        }
    }

    private func detail(for work: WorkSummary) -> String {
        let kind: String = switch work.kind {
        case .movie: String(localized: "Movie")
        case .series: String(localized: "Show")
        case .episode: work.episode?.seriesTitle ?? String(localized: "Episode")
        case .book: String(localized: "Book")
        case .season: String(localized: "Season")
        default: String(localized: "Video")
        }
        return [kind, work.gridDetail].compactMap { $0 }.joined(separator: " · ")
    }

    private func cover(_ image: ImageRef?, title: String, progress: Double? = nil) -> some View {
        ArtworkImage(image, title: title, pointWidth: 48)
            .frame(width: 48, height: 72)
            .overlay(alignment: .bottom) {
                if let progress { ProgressBar(value: progress) }
            }
            .clipShape(RoundedRectangle(cornerRadius: 6))
    }

    private func result<Art: View>(_ name: String, detail: String, @ViewBuilder art: () -> Art) -> some View {
        HStack(spacing: 14) {
            art()
            VStack(alignment: .leading, spacing: 4) {
                Text(name).font(.body.weight(.medium)).lineLimit(2)
                if !detail.isEmpty {
                    Text(detail).font(.subheadline).foregroundStyle(palette.textMuted).lineLimit(2)
                }
            }
            Spacer()
            Image(systemName: "chevron.right").font(.caption).foregroundStyle(.secondary)
        }
        .frame(minHeight: 72)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}
