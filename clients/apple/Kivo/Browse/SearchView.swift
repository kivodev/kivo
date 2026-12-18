import KivoCore
import KivoUI
import SwiftUI

/// Keep the same query and destinations as the available width changes.
struct SearchView: View {
    @Binding var query: String
    var openingResult: () -> Void = {}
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
            } else if let answer = state?.answer, answer.results != nil {
                if answer.rows.isEmpty {
                    MessageView(
                        String(localized: "No results for “\(answer.query)”."),
                        action: (label: String(localized: "Clear search"), run: { query = "" })
                    )
                } else {
                    LazyVStack(alignment: .leading, spacing: 24) {
                        ForEach(answer.rows, id: \.category) { group in
                            resultsSection(group, query: answer.query) {
                                ForEach(group.people, id: \.id) { person in
                                    Button {
                                        selected(answer.query)
                                        openWork(WorkRoute(id: person.id, page: .person))
                                    } label: {
                                        result(person.name, detail: SearchWords.detail(person)) {
                                            PersonPhoto(person.photo, name: person.name, size: 54)
                                        }
                                    }
                                }
                                ForEach(group.works, id: \.id) { work in
                                    WorkLink(work: work, onOpen: { selected(answer.query) }) {
                                        result(work.labelledTitle, detail: detail(for: work)) {
                                            cover(CardStyle.listed(work).artwork(of: work), title: work.title, progress: work.progress)
                                        }
                                    }
                                }
                                ForEach(group.collections, id: \.id) { collection in
                                    Button {
                                        selected(answer.query)
                                        openWork(WorkRoute(id: collection.id, page: .collection))
                                    } label: {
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
        .onSubmit(of: .search) { remember(query) }
        .onChange(of: query) { _, text in search?.setQuery(text: text) }
        .task {
            let model = search ?? server.session.library.searchScreen(initial: query, limit: 3, immediate: false)
            search = model
            model.setQuery(text: query)
            for await next in model.states { state = next }
        }
    }

    private func selected(_ text: String) {
        openingResult()
        remember(text)
    }

    private func remember(_ text: String) {
        let term = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty else { return }
        recent = Array(([term] + recent.filter { $0 != term }).prefix(6))
    }

    private func resultsSection<Rows: View>(_ group: SearchRow, query: String, @ViewBuilder rows: () -> Rows) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                SectionHeading(title: SearchWords.title(group.category))
                Spacer()
                if state?.category != nil {
                    Button("All results") { search?.showPreview() }
                        .frame(minHeight: 44)
                } else if group.hasMore {
                    Button("See all") {
                        remember(query)
                        search?.showAll(category: group.category)
                    }
                    .frame(minHeight: 44)
                    .disabled(state?.searching == true)
                }
            }
            .foregroundStyle(palette.accent)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 300), spacing: 24)], alignment: .leading, spacing: 12) {
                rows()
            }
            if group.hasMore && state?.category != nil {
                if state?.answer?.problem != nil {
                    Button("Try again") { search?.retry() }
                } else if state?.searching == true {
                    ProgressView()
                } else {
                    Button("Load more") { search?.showAll(category: group.category) }
                        .frame(minHeight: 44)
                }
            }
        }
    }

    private func detail(for work: WorkSummary) -> String {
        if let episode = work.episode {
            return [episode.seriesTitle, work.gridDetail].compactMap { $0 }.joined(separator: " · ")
        }
        return work.gridDetail ?? ""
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
