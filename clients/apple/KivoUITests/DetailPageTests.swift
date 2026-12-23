import XCTest

/// A movie's, a show's and an episode's pages against a real server, with
/// the same environment as SignInAndPlayTests. `KIVO_MOVIE` has two versions
/// and `KIVO_SERIES` three seasons, both part watched. It walks what each page has,
/// keeping a screenshot of each step. It chooses a movie's tracks, which only
/// its open page keeps, and changes nothing on the server.
final class DetailPageTests: XCTestCase {
    private let app = XCUIApplication()
    private let environment = ProcessInfo.processInfo.environment

    override func setUpWithError() throws {
        continueAfterFailure = false
        try signIn(app, home: app.homeTab, allowingLocalNetwork: true)
    }

    func testMovie() throws {
        try open(environment["KIVO_MOVIE"] ?? "The Last Keeper")
        XCTAssertEqual(app.buttons["play"].label, "Resume")
        XCTAssert((app.buttons["play"].value as? String)?.isEmpty == false, "Resume doesn't say how much is left")
        XCTAssertFalse(app.buttons["tab-episodes"].exists, "a movie has tabs")
        keep("movie")

        let choices = app.buttons["playback-choices"]
        if !choices.isHittable { scrollDown() }
        XCTAssert(choices.label.contains("Subtitles Off"), "the row says \(choices.label)")
        choices.tap()
        let spanish = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Spanish")).firstMatch
        let english = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "English")).firstMatch
        XCTAssert(english.waitForExistence(timeout: 5), "Audio & Subtitles has no English audio")
        sleep(1)
        keep("movie-choices")
        for _ in 0..<4 where !(spanish.exists && spanish.isHittable) {
            // The first drag makes the sheet taller, the next ones scroll it.
            let start = english.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -180)))
        }
        XCTAssert(spanish.exists, "Audio & Subtitles has no Spanish audio")
        spanish.tap()
        app.buttons["Done"].tap()
        XCTAssert(choices.waitForExistence(timeout: 5))
        XCTAssert(choices.label.contains("Spanish"), "the row doesn't say the audio chosen")

        scrollDown()
        sleep(1)
        keep("movie-below")
    }

    func testShowAndEpisode() throws {
        try open(environment["KIVO_SERIES"] ?? "Saltmarsh")
        XCTAssert(app.buttons["play"].label.hasPrefix("Resume S"), "the show doesn't say what Resume plays")
        XCTAssert(app.buttons.matching(identifier: "episode").firstMatch.waitForExistence(timeout: 10), "the show has no episodes")
        keep("show")
        scrollDown()
        sleep(1)
        keep("show-episodes")
        // A wide landscape window has rows in place of tabs.
        let tabbed = app.buttons["tab-episodes"].exists
        if !tabbed {
            app.buttons["all-episodes"].tap()
            XCTAssert(app.navigationBars["Episodes"].waitForExistence(timeout: 5), "See all didn't open the season")
            sleep(1)
            keep("show-all")
            app.buttons["Done"].tap()
        }
        for tab in tabbed ? ["cast", "related"] : [] {
            app.buttons["tab-\(tab)"].tap()
            sleep(1)
            XCTAssert(app.buttons["tab-\(tab)"].isSelected, "\(tab) isn't open")
            keep("show-\(tab)")
        }
        if tabbed { app.buttons["tab-episodes"].tap() }

        let episode = app.buttons.matching(NSPredicate(format: "identifier == %@ AND label CONTAINS %@", "episode", "left")).firstMatch
        XCTAssert(episode.waitForExistence(timeout: 5), "no episode is part watched")
        episode.tap()
        XCTAssert(app.buttons["playback-choices"].waitForExistence(timeout: 10), "the episode has no Audio & Subtitles")
        sleep(1)
        keep("episode")
        let opened = app.buttons.matching(NSPredicate(format: "identifier == %@ AND selected == true", "episode")).firstMatch
        if !opened.exists { scrollDown() }
        XCTAssert(opened.waitForExistence(timeout: 5), "the open episode isn't marked in its season")
        sleep(1)
        keep("episode-list")
    }

    /// Scrolls the page, or beside a title its content's column.
    private func scrollDown() {
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.75, dy: 0.75))
        start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.75, dy: 0.2)))
    }

    /// Opens [title]'s page from Search.
    private func open(_ title: String) throws {
        let search = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "Search")).firstMatch
        search.tap()
        let field = app.searchFields.firstMatch
        // A tap while Home is still loading can miss.
        if !field.waitForExistence(timeout: 4) { search.tap() }
        // An upright iPad's field is a button until it's tapped.
        let folded = app.navigationBars["Search"].buttons["Search"]
        if !field.waitForExistence(timeout: 2), folded.exists { folded.tap() }
        XCTAssert(field.waitForExistence(timeout: 10), "Search has no field")
        field.tap()
        // Return puts the keyboard away, which would cover a lower result.
        field.typeText(title + "\n")
        let result = app.buttons.matching(NSPredicate(format: "identifier == %@ AND label CONTAINS %@", "work", title)).firstMatch
        XCTAssert(result.waitForExistence(timeout: 15), "Search didn't find \(title)")
        sleep(1)
        result.tap()
        XCTAssert(app.buttons["play"].waitForExistence(timeout: 20), "\(title)'s page has no Play")
        sleep(2)
    }
}
