@testable import Kivo
import XCTest

final class GoogleCastLinkTests: XCTestCase {
    /// A length or position the Cast SDK doesn't know is 0, not a crash.
    func testMilliseconds() {
        XCTAssertEqual(GoogleCastLink.milliseconds(12.5), 12_500)
        XCTAssertEqual(GoogleCastLink.milliseconds(-1), 0)
        XCTAssertEqual(GoogleCastLink.milliseconds(.nan), 0)
        XCTAssertEqual(GoogleCastLink.milliseconds(.infinity), 0)
    }
}
