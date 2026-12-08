import KivoCore
import KivoUI
import SwiftUI

/// A book series' page: its first cover on a stack, its name
/// and how many books, then the books in series order, each with its
/// "Book 2" over its title and its author only when it isn't the one most
/// of the books share. The cover and name show at once where a list read
/// lately showed them.
struct BookSeriesDetail: View {
    let id: String
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let known = server.session.library.knownBookSeries(id: id)
        LoadedDetailView(
            id: id,
            knownTitle: known?.name,
            hasPreview: known != nil,
            title: \.name,
            load: { server.session.library.bookSeries(id: id) }
        ) { series, failure, retry in
            if let heading = series.map({ Heading(id: $0.id, name: $0.name, image: Self.cover(of: $0)) }) ?? known {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        header(heading, series: series, failure: failure)
                            .detailRow(Self.headerInsets)
                        if let failure {
                            InlineFailure(title: String(localized: "Couldn't load this page."), problem: failure, retry: retry)
                        }
                        if let series {
                            LazyVGrid(columns: Self.columns, spacing: Self.rowSpacing) {
                                let namesAuthors = series.namesAuthors
                                ForEach(series.items, id: \.id) { book in
                                    WorkLink(work: book) {
                                        WorkCard(
                                            book,
                                            style: .square,
                                            width: Self.cardWidth,
                                            overline: series.overline(of: book),
                                            secondLine: series.authorLine(of: book),
                                            showsSecondLine: namesAuthors
                                        )
                                    }
                                }
                            }
                            .detailRow()
                        } else if failure == nil {
                            LazyVGrid(columns: Self.columns, spacing: Self.rowSpacing) {
                                ForEach(0..<3, id: \.self) { _ in SkeletonCard(style: .square, width: Self.cardWidth) }
                            }
                            .detailRow()
                        }
                    }
                }
            }
        } skeleton: {
            skeleton
        }
    }

    private static let headerInsets = EdgeInsets(top: 20, leading: 20, bottom: 12, trailing: 20)
    private static let headerSpacing = KivoTokens.spacing * 3
    private static let coverSize: CGFloat = 160
    private static let nameFont = Font.title2.weight(.bold)
    private static let cardWidth: CGFloat = 104
    private static let columns = [GridItem(.adaptive(minimum: cardWidth), spacing: KivoTokens.spacing * 2.5, alignment: .top)]
    private static let rowSpacing = KivoTokens.spacing * 4

    /// The page's skeleton: the cover with the room its stack takes above
    /// it, the name and count, and a row of covers.
    private var skeleton: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                VStack(spacing: Self.headerSpacing) {
                    SkeletonBlock(width: Self.coverSize, height: Self.coverSize)
                        .padding(.top, 10)
                    Text(verbatim: " ").font(Self.nameFont).skeletonLine(width: 200, alignment: .center)
                    Text(verbatim: " ").font(.footnote).skeletonLine(width: 60, alignment: .center)
                }
                .frame(maxWidth: .infinity)
                .detailRow(Self.headerInsets)
                LazyVGrid(columns: Self.columns, spacing: Self.rowSpacing) {
                    ForEach(0..<3, id: \.self) { _ in SkeletonCard(style: .square, width: Self.cardWidth) }
                }
                .detailRow()
            }
        }
        .scrollDisabled(true)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("Loading…"))
    }

    /// The first book's cover that there is.
    private static func cover(of series: BookSeries) -> ImageRef? {
        series.items.first { $0.images.poster != nil }?.images.poster
    }

    /// The cover on its stack, the name, and how many books, held until the page is read.
    private func header(_ heading: Heading, series: BookSeries?, failure: RequestProblem?) -> some View {
        VStack(spacing: Self.headerSpacing) {
            if series?.items.isEmpty != true {
                ArtworkImage(heading.image, title: heading.name, pointWidth: Self.coverSize)
                    .frame(width: Self.coverSize, height: Self.coverSize)
                    .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
                    .background(alignment: .top) {
                        ZStack(alignment: .top) {
                            RoundedRectangle(cornerRadius: KivoTokens.Radius.md).fill(palette.surfaceHover)
                                .frame(width: 136, height: 160).offset(y: -10)
                            RoundedRectangle(cornerRadius: KivoTokens.Radius.md).fill(palette.border)
                                .frame(width: 148, height: 160).offset(y: -5)
                        }
                    }
                    .kivoShadow(palette.cardShadow)
                    .padding(.top, 10)
            }
            Text(heading.name)
                .font(Self.nameFont)
                .foregroundStyle(palette.text)
                .multilineTextAlignment(.center)
                .accessibilityAddTraits(.isHeader)
            if let series {
                Text(series.items.count == 1 ? String(localized: "1 book") : String(localized: "\(series.items.count) books"))
                    .font(.footnote)
                    .foregroundStyle(palette.textMuted)
            } else if failure == nil {
                Text(verbatim: " ").font(.footnote).skeletonLine(width: 60, alignment: .center)
            }
        }
        .frame(maxWidth: .infinity)
    }
}
