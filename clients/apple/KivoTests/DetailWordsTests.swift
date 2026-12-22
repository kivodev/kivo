import KivoCore
import KivoUI
import XCTest
@testable import Kivo

/// Where a title's quality badges sit in its details line: after the year,
/// or after an episode's code and air date, before the runtime.
final class DetailWordsTests: XCTestCase {
    private func work(year: Int32? = nil, episode: EpisodeInfo? = nil) -> WorkSummary {
        WorkSummary(
            id: "w", kind: episode == nil ? .movie : .episode, title: "Heat", matchState: .matched, available: true,
            images: WorkImages(poster: nil, backdrop: nil, still: nil, logo: nil),
            year: year.map { KotlinInt(int: $0) }, durationMs: KotlinInt(int: 9_960_000), communityRating: nil, communityVotes: nil,
            contentRating: "R", addedAt: nil, userState: nil,
            movie: nil, series: nil, season: nil, episode: episode, extra: nil, book: nil, libraryId: nil, path: nil
        )
    }

    private func episode(airDate: Kotlinx_datetimeLocalDate?) -> EpisodeInfo {
        EpisodeInfo(seasonNumber: 1, number: 4, seriesId: "s", seriesTitle: "The Show", endNumber: nil, airDate: airDate, seasonId: nil, previousId: nil, nextId: nil, overview: nil)
    }

    func testEpisodeTargetIsSeparateFromPlayback() {
        let next = work(episode: episode(airDate: nil))
        XCTAssertEqual(DetailWords.play(nextUp: next), "Play")
        XCTAssertEqual(DetailWords.episodeTarget(next), "S1 E4 · Heat")
        XCTAssertEqual(DetailWords.episodeTarget(work()), "Heat")
        XCTAssertEqual(DetailWords.play(nextUp: work()), "Play")
    }

    func testMovieWithoutAnEditionHasNoShelfCaption() {
        let movie = work(year: 1995)
        XCTAssertNil(movie.movie)
        XCTAssertNil(movie.caption)
    }

    func testTheBadgesFollowAMoviesYear() {
        let heat = work(year: 1995)
        XCTAssertEqual(DetailWords.badgesFollow(heat), 1)
        XCTAssertEqual(DetailWords.details(heat, genres: ["Crime"]).first, "1995")
    }

    func testAWorkWithoutAYearHasTheBadgesFirst() {
        XCTAssertEqual(DetailWords.badgesFollow(work()), 0)
    }

    func testTheBadgesFollowAnEpisodesCodeAndAirDate() {
        let aired = work(episode: episode(airDate: Kotlinx_datetimeLocalDate(year: 2018, month: 1, day: 28)))
        XCTAssertEqual(DetailWords.badgesFollow(aired), 2)
        XCTAssertEqual(DetailWords.details(aired, genres: nil).first, "S1 · E4")
        XCTAssertEqual(DetailWords.badgesFollow(work(episode: episode(airDate: nil))), 1)
    }
}
