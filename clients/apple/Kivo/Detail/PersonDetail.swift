import KivoCore
import KivoUI
import SwiftUI

/// A person's page: their photo or initials, their name and
/// biography, then their movies, shows and other videos, newest first,
/// their series, each a row of its books in order, their other books, and
/// the books they narrated. Their photo and name show at once where a
/// list read lately showed them.
struct PersonDetail: View {
    let id: String
    /// Opened from an author's card, so the page's rows are of books.
    var author = false
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette

    @Environment(\.wide) private var wide

    var body: some View {
        let known = server.session.library.knownPerson(id: id)
        LoadedDetailView(
            id: id,
            knownTitle: nil,
            hasPreview: known != nil,
            title: { _ in "" },
            load: { server.session.library.person(id: id) }
        ) { person, failure, retry in
            if let heading = person.map({ Heading(id: $0.id, name: $0.name, image: $0.photo) }) ?? known {
                GeometryReader { geometry in
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 0) {
                            header(heading, person: person, failure: failure)
                                .detailRow(Self.headerInsets)
                            if let failure {
                                InlineFailure(title: String(localized: "Couldn't load this page."), problem: failure, retry: retry)
                            }
                            if let person {
                                if person.canLoadBiography?.boolValue == true && person.overview == nil {
                                    VStack(alignment: .leading, spacing: 8) {
                                        SkeletonBlock(height: 14)
                                        SkeletonBlock(width: 175, height: 14)
                                    }
                                    .detailRow(Self.headerInsets)
                                    .accessibilityHidden(true)
                                } else {
                                    Overview(text: person.overview)
                                }
                                let grid = GridLayout(width: geometry.size.width, style: .poster, scrubber: false, wide: wide)
                                filmography(String(localized: "Movies"), works: person.works.filter { $0.kind == .movie }, grid: grid)
                                filmography(String(localized: "Shows"), works: person.works.filter { $0.kind == .series }, grid: grid)
                                filmography(String(localized: "Other videos"), works: person.works.filter { $0.kind == .video }, grid: grid)
                                ForEach(person.bookSeries, id: \.id) { series in
                                    CardRow(title: series.name, works: series.items)
                                }
                                CardRow(title: person.bookSeries.isEmpty ? String(localized: "Books") : String(localized: "Other books"), works: person.standalone)
                                CardRow(title: String(localized: "Narrated"), works: person.narrated)
                            } else if failure == nil {
                                CardRowSkeleton(style: author ? .square : .poster)
                            }
                            Color.clear.frame(height: KivoTokens.spacing * 6).detailRow()
                        }
                    }
                }
                .background(alignment: .top) {
                    if let art = person?.works.lazy.compactMap({ $0.images.backdrop }).first {
                        ArtworkImage(art, title: "", pointWidth: 800, blur: true)
                            .frame(height: 300)
                            .opacity(0.42)
                            .mask(LinearGradient(colors: [.black, .clear], startPoint: .top, endPoint: .bottom))
                            .ignoresSafeArea(edges: .top)
                    }
                }
                .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
            }
        } skeleton: {
            skeleton
        }
    }

    @ViewBuilder private func filmography(_ title: String, works: [WorkSummary], grid: GridLayout) -> some View {
        if !works.isEmpty {
            SectionHeading(title: title)
                .detailRow(EdgeInsets(top: 20, leading: 20, bottom: 16, trailing: 20))
            LazyVGrid(columns: grid.columns, spacing: grid.rowSpacing) {
                ForEach(works, id: \.id) { work in
                    WorkLink(work: work) {
                        WorkCard(work, width: grid.cardWidth, caption: grid.caption)
                    }
                }
            }
            .padding(grid.insets)
        }
    }

    private static let headerInsets = EdgeInsets(top: 12, leading: 20, bottom: 8, trailing: 20)
    private static let headerSpacing = KivoTokens.spacing * 3
    private static let photoSize: CGFloat = 96
    private static let nameFont = Font.title.weight(.bold)

    /// The page's skeleton: the photo, name and count, and a row of posters
    /// or covers.
    private var skeleton: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                VStack(spacing: Self.headerSpacing) {
                    SkeletonBlock(width: Self.photoSize, height: Self.photoSize, radius: Self.photoSize / 2)
                    Text(verbatim: " ").font(Self.nameFont).skeletonLine(width: 180, alignment: .center)
                    Text(verbatim: " ").font(.footnote).skeletonLine(width: 90, alignment: .center)
                }
                .frame(maxWidth: .infinity)
                .detailRow(Self.headerInsets)
                CardRowSkeleton(style: author ? .square : .poster)
            }
        }
        .scrollDisabled(true)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("Loading…"))
    }

    /// The photo and name, and how many root works and books, its line held until the page is read.
    private func header(_ heading: Heading, person: Person?, failure: RequestProblem?) -> some View {
        HStack(spacing: 18) {
            PersonPhoto(heading.image, name: heading.name, size: Self.photoSize)
            VStack(alignment: .leading, spacing: 6) {
                Text(heading.name)
                    .font(Self.nameFont)
                    .foregroundStyle(palette.text)
                    .accessibilityAddTraits(.isHeader)
                if let person {
                    Text(counts(person).joined(separator: " · "))
                        .font(.subheadline)
                        .foregroundStyle(palette.textMuted)
                } else if failure == nil {
                    Text(verbatim: " ").font(.footnote).skeletonLine(width: 90)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// "12 titles · 3 books · 2 narrated".
    private func counts(_ person: Person) -> [String] {
        let books = Set(person.bookSeries.flatMap { $0.items.map(\.id) } + person.standalone.map(\.id)).count
        let titles = person.works.count
        return [
            titles > 0 ? (titles == 1 ? String(localized: "1 title") : String(localized: "\(titles) titles")) : nil,
            books > 0 ? (books == 1 ? String(localized: "1 book") : String(localized: "\(books) books")) : nil,
            person.narrated.isEmpty ? nil : String(localized: "\(person.narrated.count) narrated"),
        ].compactMap { $0 }
    }
}
