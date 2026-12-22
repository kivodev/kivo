import KivoCore
import KivoUI
import SwiftUI

/// The tabs of a page with a season's episodes, a series' or an episode's:
/// a season can be long, so what else the page has sits beside it.
enum DetailTab: CaseIterable {
    case episodes, cast, related

    var title: String {
        switch self {
        case .episodes: String(localized: "Episodes")
        case .cast: String(localized: "Cast & Crew")
        case .related: String(localized: "Related")
        }
    }

    /// The tabs with something in them; every one until the page is read.
    static func shown(for work: WorkDetail?) -> [DetailTab] {
        guard let work else { return allCases }
        return allCases.filter { tab in
            switch tab {
            case .episodes: true
            case .cast: !work.credits.isEmpty
            case .related: RelatedRows.has(work)
            }
        }
    }
}

/// A tabbed page's header: the tabs, and under Episodes the season's picker.
struct DetailTabHeader: View {
    @Binding var tab: DetailTab
    let page: WorkPageState
    let model: WorkPage
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            let tabs = DetailTab.shown(for: page.work)
            if tabs.count > 1 {
                HStack(spacing: KivoTokens.spacing * 5) {
                    ForEach(tabs, id: \.self, content: button)
                }
                .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                .frame(maxWidth: .infinity, alignment: .leading)
                .overlay(alignment: .bottom) { Divider() }
                .padding(.horizontal, CardRow.inset)
            }
            if tab == .episodes {
                SeasonPicker(page: page, model: model)
            }
        }
        .padding(.top, KivoTokens.spacing)
    }

    private func button(_ tab: DetailTab) -> some View {
        let open = tab == self.tab
        return Button {
            self.tab = tab
        } label: {
            Text(tab.title)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(open ? palette.text : palette.textMuted)
                .lineLimit(1)
                .tapTarget()
                .overlay(alignment: .bottom) {
                    if open { palette.accent.frame(height: 2) }
                }
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(open ? .isSelected : [])
        .accessibilityIdentifier("tab-\(tab)")
    }
}

/// The open tab's rows, or in a wide window without tabs, every tab's.
struct DetailTabContent: View {
    let tab: DetailTab
    let page: WorkPageState
    let model: WorkPage
    /// The episode Play plays, on its series' page, or the one whose page it is.
    let current: String?
    /// Whether the current episode's page is the one open.
    var opened = false
    @Environment(\.detailRows) private var rows

    var body: some View {
        if rows {
            EpisodeCards(page: page, model: model, current: current, opened: opened)
            if let work = page.work {
                CastRow(credits: work.credits)
                RelatedRows(work: work)
            }
        } else {
            switch tab {
            case .episodes: EpisodeList(page: page, model: model, current: current, opened: opened)
            case .cast: CreditList(credits: page.work?.credits ?? [])
            case .related: if let work = page.work { RelatedRows(work: work) }
            }
        }
    }
}

private struct CreditRow: Identifiable {
    let id: String
    let credit: Credit
}

/// Everyone in it, a row each: the cast with their characters, then the crew.
private struct CreditList: View {
    let credits: [Credit]
    @Environment(\.kivoPalette) private var palette
    @Environment(\.openWork) private var openWork

    var body: some View {
        group(String(localized: "Cast"), credits.filter { $0.knownRole == .actor })
        group(String(localized: "Crew"), credits.filter { $0.knownRole != .actor })
    }

    @ViewBuilder private func group(_ title: String, _ credits: [Credit]) -> some View {
        if !credits.isEmpty {
            Text(title)
                .font(.footnote.weight(.semibold))
                .foregroundStyle(palette.textMuted)
                .accessibilityAddTraits(.isHeader)
                .detailRow(EdgeInsets(top: 16, leading: 20, bottom: 4, trailing: 20))
            // One lazy stack holds every row, so an id is the only one of its kind there.
            ForEach(credits.indices.map { CreditRow(id: "\(title)-\($0)", credit: credits[$0]) }) { row in
                let credit = row.credit
                Button {
                    openWork(WorkRoute(id: credit.personId, page: .person))
                } label: {
                    HStack(spacing: KivoTokens.spacing * 3) {
                        PersonPhoto(credit.photo, name: credit.name, size: 48)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(credit.name)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(palette.text)
                            Text(credit.line)
                                .font(.footnote)
                                .foregroundStyle(palette.textMuted)
                        }
                        .multilineTextAlignment(.leading)
                        Spacer(minLength: 0)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("credit")
                .detailRow(EdgeInsets(top: 6, leading: 20, bottom: 6, trailing: 20))
            }
        }
    }
}

/// What goes with a movie, show or episode: its trailers and extras, its collections, then titles like it.
struct RelatedRows: View {
    let work: WorkDetail

    static func has(_ work: WorkDetail) -> Bool {
        work.similar?.isEmpty == false || !work.localTrailers().isEmpty || !work.youTubeTrailers().isEmpty
            || !work.otherExtras().isEmpty || !work.collections.isEmpty
    }

    var body: some View {
        TrailersRow(work: work)
        CardRow(title: String(localized: "Extras"), works: work.otherExtras())
        ForEach(work.collections, id: \.id) { collection in
            CollectionRow(collection: collection)
        }
        CardRow(title: String(localized: "More like this"), works: work.similar ?? [])
    }
}
