import KivoCore
import XCTest
@testable import Kivo

@MainActor
final class PageReadTests: XCTestCase {
    func testOutageBeforeAndAfterAnAnswer() {
        var page = PageRead<[String]>()
        page.receive(nil, problem: RequestProblem.Unreachable.shared)
        XCTAssertTrue(page.problem?.isUnreachable == true)
        page.receive([], problem: nil)
        XCTAssertEqual(page.value, [])
        XCTAssertNil(page.problem)

        page.receive(nil, problem: nil)
        page.receive(nil, problem: RequestProblem.Unreachable.shared)
        XCTAssertEqual(page.value, [])
        XCTAssertNil(page.problem)
    }

    func testRefusalKeepsTheHeadingUntilTheNextAnswer() {
        var page = PageRead<String>()
        page.receive("Known", problem: nil)
        page.receive(nil, problem: RequestProblem.Unexpected.shared)
        XCTAssertNotNil(page.problem)
        XCTAssertEqual(page.value, "Known")
        page.receive("Updated", problem: nil)
        XCTAssertEqual(page.value, "Updated")
        XCTAssertNil(page.problem)
    }
}
