import KivoCore
import KivoUI
import SwiftUI

/// A book's page: its primary series and place in it over the title,
/// opening the series' page; Play, or Resume under the time left, which starts the
/// book player where the user left off in any app or browser, and Restart
/// beside it; My List, Mark as Finished and Download; the
/// overview, the books like it, its authors and narrators, and its
/// chapters, each starting the book there. It streams, or plays its download when one is ready.
struct BookDetail: View {
    /// What shows of the book: its page's summary once read.
    let work: WorkSummary
    let page: WorkPageState
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @Environment(\.openWork) private var openWork

    private var chapters: BookChapters? {
        page.work?.versions.first.map { BookChapters(version: $0) }
    }

    var body: some View {
        DetailPage(work: work, art: work.images.backdrop ?? work.images.poster, eyebrow: eyebrow, details: details, overview: page.work?.overview) {
            actions
        } choices: {
            EmptyView()
        } header: {
            EmptyView()
        } content: {
            CardRow(title: String(localized: "More like this"), works: page.work?.similar ?? [])
            CastRow(credits: page.work?.credits ?? [])
            if work.available, let chapters, chapters.count > 1 {
                SectionHeading(title: String(localized: "Chapters"))
                    .detailRow(EdgeInsets(top: 20, leading: 20, bottom: 4, trailing: 20))
                ForEach(Array(chapters.list.enumerated()), id: \.offset) { index, chapter in
                    chapterRow(index: index, chapter: chapter)
                }
            }
        } menu: {
            if work.available, work.resumeMs != nil {
                RestartItem { server.listen(work.id, at: 0) }
            }
            Section {
                UserStateMenuItems(work: work)
                GoToLibraryItem(libraryId: work.libraryId)
            }
        }
    }

    /// "The First Law · Book 2" over the title, opening the series' page.
    private var eyebrow: (label: String, open: () -> Void)? {
        (work.book ?? page.work?.book)?.primarySeries.map { series in
            (label: series.eyebrow, open: { openWork(WorkRoute(id: series.id, page: .bookSeries)) })
        }
    }

    /// "2021 · 16h 10m · Science Fiction".
    private var details: [String] {
        var parts: [String] = []
        if let year = work.year { parts.append(String(year.intValue)) }
        if let ms = work.durationMs?.int64Value { parts.append(Display.app.runtime(ms: ms)) }
        if let genres = page.work?.genres, !genres.isEmpty { parts.append(genres.prefix(2).joined(separator: ", ")) }
        return parts
    }

    private var actions: some View {
        ActionRow(work: work, page: page) {
            if server.book.work?.id == work.id {
                let playing = server.book.playing
                PlayButton(label: playing ? String(localized: "Pause") : String(localized: "Resume"),
                           left: work.timeLeft,
                           symbol: playing ? "pause.fill" : "play.fill", action: server.book.togglePlay)
            } else {
                PlayButton(label: work.resumeMs != nil ? String(localized: "Resume") : String(localized: "Play"), left: work.resumeMs != nil ? work.timeLeft : nil) {
                    server.listen(work.id)
                }
            }
        } extra: {
            DownloadButton(work: work, choice: PlayChoice(workId: work.id))
        }
    }

    private func chapterRow(index: Int, chapter: Chapter) -> some View {
        let current = server.book.work?.id == work.id && server.book.chapterIndex.map(Int.init) == index
        return Button {
            server.listen(work.id, at: Int64(chapter.startMs))
        } label: {
            HStack(spacing: KivoTokens.spacing * 3) {
                Text(BookWords.chapter(title: chapter.title, index: index))
                    .font(.subheadline.weight(current ? .semibold : .regular))
                    .foregroundStyle(current ? palette.accent : palette.text)
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: KivoTokens.spacing * 2)
                Text(Display.app.clock(ms: Int64(chapter.startMs)))
                    .font(.subheadline.monospacedDigit())
                    .foregroundStyle(palette.textMuted)
            }
            .padding(.vertical, KivoTokens.spacing * 1.5)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("bookChapter")
        .detailRow(EdgeInsets(top: 0, leading: 20, bottom: 0, trailing: 20))
    }
}
