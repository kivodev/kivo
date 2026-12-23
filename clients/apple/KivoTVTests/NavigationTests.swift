import XCTest
@testable import Kivo

/// What choosing a tab in the sidebar does to its stack of pages.
@MainActor
final class NavigationTests: XCTestCase {
    private let movie = Route.work(WorkRoute(id: "movie"))

    func testChoosingTheTabShowingGoesBackToItsFirstPage() {
        for tab in [AppTab.home, .search, .lists, .library("movies"), .moreLibraries] {
            let navigation = Navigation()
            navigation.choose(tab)
            navigation.push(movie)
            navigation.push(movie)
            navigation.choose(tab)
            XCTAssertEqual(navigation.tab, tab)
            XCTAssertEqual(navigation.paths[tab], [])
        }
    }

    func testAnotherTabOpensWhereItWasLeft() {
        let navigation = Navigation()
        navigation.push(movie)
        navigation.choose(.library("movies"))
        XCTAssertEqual(navigation.tab, .library("movies"))
        navigation.choose(.home)
        XCTAssertEqual(navigation.paths[.home], [movie])
    }
}
