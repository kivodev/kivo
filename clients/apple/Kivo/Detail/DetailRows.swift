import KivoCore
import KivoUI
import SwiftUI

/// A heading for a section of a detail page.
struct SectionHeading: View {
    let title: String
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Text(title)
            .font(.title3.weight(.bold))
            .foregroundStyle(palette.text)
            .accessibilityAddTraits(.isHeader)
    }
}

/// A horizontal row of cards under a heading, for extras.
struct CardRow: View {
    let title: String
    let works: [WorkSummary]
    @Environment(\.wide) private var wide

    static let headingSpacing = KivoTokens.spacing * 4
    static let inset: CGFloat = 20

    static func cardWidth(_ style: CardStyle, wide: Bool = false) -> CGFloat {
        wide ? BrowseRow.cardWidth(style, wide: true) : style == .landscape ? 220 : 116
    }

    var body: some View {
        if !works.isEmpty {
            VStack(alignment: .leading, spacing: Self.headingSpacing) {
                SectionHeading(title: title)
                    .padding(.horizontal, Self.inset)
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                        ForEach(works, id: \.id) { work in
                            let style = CardStyle.of(work)
                            WorkLink(work: work) {
                                WorkCard(work, style: style, width: Self.cardWidth(style, wide: wide))
                            }
                        }
                    }
                    .padding(.horizontal, Self.inset)
                }
                .scrollClipDisabled()
            }
            .cardRowInsets()
        }
    }
}

/// Trailers: the trailer files in the work's folder, each opening its page,
/// then a movie's or series' trailers on YouTube, which the system opens in the
/// YouTube app if it's installed, else the browser.
struct TrailersRow: View {
    let work: WorkDetail
    @Environment(\.wide) private var wide

    var body: some View {
        let local = work.localTrailers()
        let online = work.youTubeTrailers()
        if !local.isEmpty || !online.isEmpty {
            let width = CardRow.cardWidth(.landscape, wide: wide)
            VStack(alignment: .leading, spacing: CardRow.headingSpacing) {
                SectionHeading(title: String(localized: "Trailers"))
                    .padding(.horizontal, CardRow.inset)
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                        ForEach(local, id: \.id) { trailer in
                            WorkLink(work: trailer) {
                                WorkCard(
                                    trailer,
                                    style: .landscape,
                                    width: width,
                                    mark: trailer.durationMs.map { Display.app.clock(ms: $0.int64Value) }
                                )
                            }
                        }
                        ForEach(online, id: \.id) { trailer in
                            if let url = URL(string: trailer.url) {
                                Link(destination: url) {
                                    TrailerCard(trailer, width: width)
                                }
                                .buttonStyle(.plain)
                                .hoverEffect(.highlight)
                                .accessibilityIdentifier("trailer")
                            }
                        }
                    }
                    .padding(.horizontal, CardRow.inset)
                }
                .scrollClipDisabled()
            }
            .cardRowInsets()
            .accessibilityIdentifier("trailers")
        }
    }
}

/// A collection the work is part of, its card opening the collection's page.
struct CollectionRow: View {
    let collection: CollectionSummary
    @Environment(\.openWork) private var openWork
    @Environment(\.wide) private var wide

    var body: some View {
        VStack(alignment: .leading, spacing: CardRow.headingSpacing) {
            SectionHeading(title: String(localized: "Part of \(collection.name)"))
                .padding(.horizontal, CardRow.inset)
            Button {
                openWork(WorkRoute(id: collection.id, page: .collection))
            } label: {
                GroupCard(collection, width: CardRow.cardWidth(.poster, wide: wide))
            }
            .buttonStyle(.plain)
            .hoverEffect(.highlight)
            .accessibilityIdentifier("work")
            .padding(.horizontal, CardRow.inset)
        }
        .cardRowInsets()
    }
}

/// Cast & Crew: faces and names, with the character, each opening the
/// person's page.
struct CastRow: View {
    let credits: [Credit]
    @Environment(\.kivoPalette) private var palette
    @Environment(\.openWork) private var openWork
    /// Each person's column, wider as the text grows.
    @ScaledMetric(relativeTo: .caption) private var faceWidth = 88.0

    var body: some View {
        if !credits.isEmpty {
            VStack(alignment: .leading, spacing: CardRow.headingSpacing) {
                SectionHeading(title: String(localized: "Cast & Crew"))
                    .padding(.horizontal, 20)
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: KivoTokens.spacing * 3) {
                        ForEach(Array(credits.enumerated()), id: \.offset) { _, credit in
                            Button {
                                openWork(WorkRoute(id: credit.personId, page: .person))
                            } label: {
                                face(credit)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 20)
                }
                .scrollClipDisabled()
            }
            .cardRowInsets()
        }
    }

    private func face(_ credit: Credit) -> some View {
        VStack(spacing: KivoTokens.spacing * 1.5) {
            PersonPhoto(credit.photo, name: credit.name, size: 80)
            VStack(spacing: 1) {
                Text(credit.name)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(palette.text)
                    .lineLimit(2, reservesSpace: true)
                Text(credit.character ?? Words.role(credit.knownRole, credit.role))
                    .font(.caption)
                    .foregroundStyle(palette.textMuted)
            }
            .lineLimit(1)
            .multilineTextAlignment(.center)
        }
        .frame(width: faceWidth)
        .accessibilityElement(children: .combine)
    }
}

/// The overview, three lines until More; its skeleton until the page is read.
struct Overview: View {
    let text: String?
    @State private var expanded = false
    @State private var collapsedHeight: CGFloat = 0
    @State private var fullHeight: CGFloat = 0
    @Environment(\.kivoPalette) private var palette
    @Environment(\.wide) private var wide
    @Environment(\.detailLoad) private var load

    var body: some View {
        if !load.loaded, load.problem == nil {
            OverviewSkeleton()
        } else if let text, !text.isEmpty {
            VStack(alignment: .leading, spacing: KivoTokens.spacing) {
                let description = Text(text).font(.subheadline).lineSpacing(3)
                let body = description
                    .foregroundStyle(palette.text.opacity(0.9))
                    .lineLimit(expanded ? nil : 3)
                if !expanded && collapsedHeight > 0 && fullHeight > collapsedHeight {
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) { expanded = true }
                    } label: {
                        VStack(alignment: .leading, spacing: KivoTokens.spacing) {
                            body
                            Text("More").font(.footnote.weight(.semibold)).foregroundStyle(palette.accent).tapTarget()
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                } else {
                    body
                    if expanded {
                        Button {
                            withAnimation(.easeInOut(duration: 0.2)) { expanded = false }
                        } label: {
                            Text("Less").font(.footnote.weight(.semibold)).foregroundStyle(palette.accent).tapTarget()
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
            .background {
                let copy = Text(text).font(.subheadline).lineSpacing(3)
                ZStack {
                    copy.lineLimit(3).fixedSize(horizontal: false, vertical: true)
                        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { collapsedHeight = $0 }
                    copy.fixedSize(horizontal: false, vertical: true)
                        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { fullHeight = $0 }
                }
                .hidden()
            }
            .wideWidth(KivoTokens.Container.prose, wide: wide)
            .frame(maxWidth: .infinity, alignment: .leading)
            .detailRow()
        }
    }
}

/// An ``Overview``'s skeleton: its three lines and More.
struct OverviewSkeleton: View {
    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing) {
            VStack(alignment: .leading, spacing: 0) {
                Text(verbatim: " ").font(.subheadline).skeletonLine()
                Text(verbatim: " ").font(.subheadline).skeletonLine()
                Text(verbatim: " ").font(.subheadline).skeletonLine().padding(.trailing, 80)
            }
            Text(verbatim: " ").font(.footnote.weight(.semibold)).skeletonLine(width: 36)
        }
        .detailRow()
    }
}

/// A ``CardRow``'s skeleton, its heading and the cards it starts with.
struct CardRowSkeleton: View {
    let style: CardStyle

    var body: some View {
        SkeletonRow(style: style, width: CardRow.cardWidth(style), spacing: CardRow.headingSpacing, inset: CardRow.inset) {
            SectionHeading(title: " ")
        }
        .cardRowInsets()
    }
}

extension View {
    /// The page row of a row of cards or faces.
    func cardRowInsets() -> some View {
        detailRow(EdgeInsets(top: 20, leading: 0, bottom: 12, trailing: 0))
    }
}
