import KivoCore
import KivoUI
import SwiftUI

/// The frame of every detail page. In one column the backdrop or still runs
/// full bleed to the top edge, under the status bar and the floating back,
/// Cast and ⋯ buttons (no Cast on a book's), darkening into the page below
/// it, with the title and the details line over its foot, then [actions],
/// [choices], the overview and [content]. The art follows the scroll and
/// stretches when pulled down, and the title comes into the top bar once the
/// hero has scrolled away.
///
/// In a wide window that's wider than tall, the title down to [choices] sit
/// at the leading side of the art, a phone's width across, and [content]'s
/// rows run the window's width under them, what's in tabs elsewhere too. A
/// book's page has two columns there instead, as a show's does with the
/// episodesBeside setting: the title down to [choices] stay in the leading
/// one, and [content] scrolls in the other, laid out as on a phone.
///
/// [header], a tabbed page's tabs, stays at the top while [content] scrolls
/// under it. Without a work, it's the page's skeleton. A read that failed
/// says why under the hero, over what's known.
struct DetailPage<Actions: View, Choices: View, Header: View, Content: View, MenuItems: View>: View {
    let work: WorkSummary?
    let art: ImageRef?
    /// A line above the title, such as an episode's series.
    var eyebrow: (label: String, open: () -> Void)?
    let details: [String]
    let overview: String?
    /// The tab open, on a page that has them.
    var tab: DetailTab?
    @ViewBuilder let actions: () -> Actions
    @ViewBuilder let choices: () -> Choices
    @ViewBuilder let header: () -> Header
    @ViewBuilder let content: () -> Content
    /// The ⋯ menu's contents.
    @ViewBuilder let menu: () -> MenuItems
    @Environment(\.kivoPalette) private var palette
    @Environment(\.wide) private var wide
    @Environment(ServerModel.self) private var server
    @Environment(\.detailLoad) private var load
    /// How far the page, or its content's column, has scrolled.
    @State private var scroll: CGFloat = 0
    @State private var headerPinned = false
    @AppStorage(AppSettingsKey.episodesBeside) private var episodesBeside = false

    /// At most a header's height.
    private static var headerHeight: CGFloat { 44 }
    private static var contentTop: String { "detail-content" }

    var body: some View {
        GeometryReader { geometry in
            let landscape = wide && geometry.size.width > geometry.size.height
            let split = landscape && (tab == nil ? work?.book != nil : episodesBeside)
            // The art shows at 16:9 below the top bar, and runs up under it.
            let artHeight = landscape ? geometry.size.height * 0.85 : wide
                ? min(geometry.size.width * 9 / 16, geometry.size.height * 0.55)
                : min(max(175, geometry.size.width * 9 / 16 - 16), geometry.size.height * 0.52)
            let titleInBar = !split && scroll > artHeight - 24
            Group {
                if split {
                    columns(geometry)
                } else {
                    column(geometry, artHeight: artHeight, landscape: landscape)
                }
            }
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(work?.labelledTitle ?? "")
                        .font(.headline)
                        .lineLimit(1)
                        .opacity(titleInBar ? 1 : 0)
                        .animation(.easeInOut(duration: 0.2), value: titleInBar)
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    if let work, work.book == nil {
                        CastButton(cast: server.cast)
                            .tint(palette.text)
                    }
                    Menu {
                        menu()
                    } label: {
                        Label(String(localized: "More"), systemImage: Symbols.more)
                    }
                    .tint(palette.text)
                    .disabled(work == nil)
                    .accessibilityIdentifier("more")
                }
            }
        }
        .environment(\.detailLine, wide)
        .navigationTitle(work?.labelledTitle ?? "")
        .toolbarTitleDisplayMode(.inline)
        .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
    }

    // MARK: One column

    private func column(_ geometry: GeometryProxy, artHeight: CGFloat, landscape: Bool) -> some View {
        ZStack(alignment: .top) {
            columnArt(width: geometry.size.width, height: artHeight + geometry.safeAreaInsets.top, overscroll: max(0, -scroll), landscape: landscape)
                .offset(y: -max(0, scroll))
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                .ignoresSafeArea()
            scrolling(geometry, tabbed: tab != nil && !landscape) {
                if landscape {
                    // Short of the window's height, so the first row shows under it.
                    beside
                        .frame(width: leadWidth(geometry.size))
                        .frame(maxWidth: .infinity, minHeight: geometry.size.height * (tab == nil ? 0.82 : 0.72), alignment: .bottomLeading)
                        .environment(\.wide, false)
                } else {
                    hero
                        .padding(.top, eyebrow == nil ? 0 : artHeight * 0.55)
                        .frame(maxWidth: .infinity, minHeight: artHeight, alignment: .bottomLeading)
                        .detailRow(EdgeInsets(top: 0, leading: 20, bottom: 16, trailing: 20))
                    failure
                    actions().actionRowInsets()
                    choices()
                    Overview(text: overview)
                }
            }
            .environment(\.detailRows, landscape)
        }
    }

    private func columnArt(width: CGFloat, height: CGFloat, overscroll: CGFloat, landscape: Bool) -> some View {
        artwork
            .frame(maxWidth: .infinity)
            .frame(height: height + overscroll)
            // In landscape it starts to the right of the words' leading edge, and comes in from the ground they're on.
            .overlay {
                if landscape {
                    LinearGradient(
                        stops: [
                            .init(color: palette.bg, location: 0),
                            .init(color: palette.bg.opacity(0.9), location: 0.25),
                            .init(color: palette.bg.opacity(0), location: 0.58),
                        ],
                        startPoint: .leading, endPoint: .trailing
                    )
                }
            }
            .padding(.leading, landscape ? width * 0.2 : 0)
            .overlay(alignment: .top) {
                // Keeps the status bar and the floating buttons readable on bright art.
                LinearGradient(colors: [.black.opacity(0.45), .clear], startPoint: .top, endPoint: .bottom)
                    .frame(height: 140)
            }
            .overlay(alignment: .bottom) { fade(to: .bottom).frame(height: height * (landscape ? 0.35 : 0.55)) }
            .clipped()
    }

    /// The title down to [choices], in the order they have beside content.
    private var beside: some View {
        VStack(alignment: .leading, spacing: 0) {
            hero.detailRow(EdgeInsets(top: 0, leading: 20, bottom: 8, trailing: 20))
            failure
            Overview(text: overview)
            actions().actionRowInsets().padding(.top, KivoTokens.spacing * 2)
            choices()
        }
    }

    // MARK: Two columns

    /// The leading column's width: a phone's, or a little over half a narrow window.
    private func leadWidth(_ size: CGSize) -> CGFloat { min(480, size.width * 0.55) }

    private func columns(_ geometry: GeometryProxy) -> some View {
        let size = geometry.size
        let lead = leadWidth(size)
        return HStack(spacing: 0) {
            ScrollView {
                beside
                    .padding(.bottom, KivoTokens.spacing * 3)
                    .frame(maxWidth: .infinity, minHeight: size.height, alignment: .bottomLeading)
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(width: lead)
            scrolling(geometry, tabbed: tab != nil) {}
            // Rows of cards run on under a side bar, but not over the leading column.
            .scrollClipDisabled()
            .clipShape(PastTrailingEdge())
        }
        // Each column is as wide as a phone, and so are its cards and lines.
        .environment(\.wide, false)
        .environment(\.detailSplit, true)
        .background(alignment: .topLeading) {
            splitArt
                .frame(width: lead + geometry.safeAreaInsets.leading)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                .ignoresSafeArea()
        }
    }

    private var splitArt: some View {
        artwork
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .overlay {
                HStack(spacing: 0) {
                    Spacer(minLength: 0)
                    fade(to: .trailing).containerRelativeFrame(.horizontal) { width, _ in width * 0.2 }
                }
            }
            .overlay(alignment: .bottom) {
                GeometryReader { art in
                    fade(to: .bottom)
                        .frame(height: art.size.height * 0.9)
                        .frame(maxHeight: .infinity, alignment: .bottom)
                }
            }
            .clipped()
    }

    // MARK: Parts

    /// [lead], then the page's content under its header, scrolling together.
    private func scrolling<Lead: View>(_ geometry: GeometryProxy, tabbed: Bool, @ViewBuilder lead: @escaping () -> Lead) -> some View {
        let top = geometry.safeAreaInsets.top
        return ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0, pinnedViews: .sectionHeaders) {
                    lead()
                    if tabbed {
                        Color.clear.frame(height: 1).padding(.bottom, -1).id(Self.contentTop)
                        Section {
                            LazyVStack(alignment: .leading, spacing: 0) {
                                content()
                                foot
                            }
                            // Tall enough that a short tab leaves the header where it is.
                            .frame(minHeight: max(0, geometry.size.height - Self.headerHeight), alignment: .top)
                        } header: {
                            header()
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background {
                                    // Pinned, it also covers what scrolls on under the top bar.
                                    if headerPinned { palette.bg.padding(.top, -top) }
                                }
                                .onGeometryChange(for: Bool.self) { $0.frame(in: .global).minY <= top + 2 } action: { headerPinned = $0 }
                        }
                    } else {
                        content()
                        foot
                    }
                }
            }
            .onScrollGeometryChange(for: CGFloat.self) { geometry in
                geometry.contentOffset.y + geometry.contentInsets.top
            } action: { _, offset in
                scroll = offset
            }
            .onChange(of: tab) {
                if headerPinned { proxy.scrollTo(Self.contentTop, anchor: .top) }
            }
            .environment(\.detailScroll, proxy)
            .plainTopEdge(tabbed)
        }
    }

    private var foot: some View {
        Color.clear.frame(height: KivoTokens.spacing * 10)
    }

    @ViewBuilder private var failure: some View {
        if let problem = load.problem {
            InlineFailure(title: String(localized: "Couldn't load this page."), problem: problem, retry: load.retry)
        }
    }

    @ViewBuilder private var artwork: some View {
        if work == nil {
            SkeletonBlock(radius: 0)
        } else {
            ArtworkImage(art, title: "", pointWidth: wide ? 1024 : 430, blur: true)
        }
    }

    /// The page's background coming in over the art towards [edge].
    private func fade(to edge: UnitPoint) -> LinearGradient {
        LinearGradient(
            stops: [
                .init(color: palette.bg.opacity(0), location: 0),
                .init(color: palette.bg.opacity(0.75), location: 0.55),
                .init(color: palette.bg, location: 1),
            ],
            startPoint: UnitPoint(x: 1 - edge.x, y: 1 - edge.y),
            endPoint: edge
        )
    }

    @ViewBuilder private var hero: some View {
        if let work {
            hero(work)
        } else {
            heroSkeleton
        }
    }

    /// The hero's lines in their styles: the eyebrow when there'll be one, the title and the details.
    private var heroSkeleton: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            if eyebrow != nil {
                Text(verbatim: " ").font(.subheadline.weight(.semibold)).skeletonLine(width: 120)
            }
            Text(verbatim: " ").font(.largeTitle.bold()).skeletonLine(width: 220)
            Text(verbatim: " ").font(.subheadline).skeletonLine(width: 200)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func hero(_ work: WorkSummary) -> some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            if let eyebrow {
                Button(action: eyebrow.open) {
                    HStack(spacing: KivoTokens.spacing) {
                        Text(eyebrow.label).lineLimit(1)
                        Image(systemName: "chevron.right").font(.caption2.bold())
                            .foregroundStyle(palette.textMuted)
                    }
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(palette.text)
                    .frame(minHeight: 44, alignment: .bottomLeading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
            Text(work.labelledTitle)
                .font(.largeTitle.bold())
                .foregroundStyle(palette.text)
                .accessibilityAddTraits(.isHeader)
            if !details.isEmpty {
                Text(details.joined(separator: " · "))
                    .font(.subheadline)
                    .foregroundStyle(palette.textMuted)
            }
        }
        .multilineTextAlignment(.leading)
        .frame(maxWidth: wide ? KivoTokens.Container.prose : .infinity, alignment: .leading)
    }
}

private extension View {
    /// Leaves the edge under the top bar to a pinned header's own ground.
    @ViewBuilder func plainTopEdge(_ plain: Bool) -> some View {
        if #available(iOS 26, *) {
            scrollEdgeEffectHidden(plain, for: .top)
        } else {
            self
        }
    }
}

/// A column's bounds, open past its top, bottom and trailing edges.
private struct PastTrailingEdge: Shape {
    func path(in rect: CGRect) -> Path {
        let past: CGFloat = 400
        return Path(CGRect(x: rect.minX, y: rect.minY - past, width: rect.width + past, height: rect.height + 2 * past))
    }

    var layoutDirectionBehavior: LayoutDirectionBehavior { .mirrors }
}

extension EnvironmentValues {
    /// Whether a detail page has its content in a column beside its title.
    @Entry var detailSplit = false
    /// Whether what a detail page's tabs hold is in rows, one under another.
    @Entry var detailRows = false
    /// Whether a detail page's actions go on one line, as they do in a wide
    /// window, whatever the width of the column they're in.
    @Entry var detailLine = false
    /// Scrolls a detail page's content.
    @Entry var detailScroll: ScrollViewProxy?
}

extension View {
    /// A detail page's row, with its own insets.
    func detailRow(_ insets: EdgeInsets = EdgeInsets(top: 8, leading: 20, bottom: 8, trailing: 20)) -> some View {
        padding(insets)
    }

    /// In a wide window, at most [width] wide on the leading edge; in a
    /// narrow one, as it is, with no frame for the stacks around it to
    /// measure through.
    @ViewBuilder func wideWidth(_ width: CGFloat, wide: Bool) -> some View {
        if wide {
            frame(maxWidth: width, alignment: .leading)
        } else {
            self
        }
    }
}

/// Loads a secondary detail page (book series, collection or person), sharing
/// the flow task, retry state, failure fallbacks, navigation title and library
/// environment while each page draws its own body and skeleton.
struct LoadedDetailView<Value: AnyObject, Content: View, Skeleton: View>: View {
    let id: String
    let knownTitle: String?
    let hasPreview: Bool
    let title: (Value) -> String
    let load: () -> SkieSwiftFlow<Load<Value>>
    @ViewBuilder let content: (Value?, RequestProblem?, @escaping () -> Void) -> Content
    @ViewBuilder let skeleton: () -> Skeleton

    @Environment(ServerModel.self) private var server
    @State private var value: Value?
    @State private var failure: RequestProblem?
    @State private var attempt = 0

    var body: some View {
        Group {
            if value != nil || hasPreview {
                content(value, failure) { attempt += 1 }
            } else if let failure {
                DetailFailed(failure: failure)
            } else if server.unreachable {
                UnreachableView()
            } else {
                skeleton()
            }
        }
        .navigationTitle(value.map(title) ?? knownTitle ?? "")
        .toolbarTitleDisplayMode(.inline)
        .environment(\.currentLibraryId, nil)
        .task(id: "\(id)/\(attempt)") {
            failure = nil
            for await next in load() {
                if let value = next.getOrNull() {
                    failure = nil
                    self.value = value
                } else if let problem = next.problemOrNull(), !problem.isUnreachable {
                    failure = problem
                }
            }
        }
    }
}
