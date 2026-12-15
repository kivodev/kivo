import SwiftUI
import UIKit
import XCTest
@testable import Kivo

/// The details line keeps its badges beside the year and lets the rest
/// wrap at the line's width, from the default text size to the largest,
/// rather than squeezing each piece into a column of its own.
@MainActor
final class DetailsLineTests: XCTestCase {
    private static let parts = ["2024", "2h 46m", "★ 8.1", "PG-13", "Science Fiction, Adventure"]

    /// The line's height in an iPhone's width, as the page lays it out.
    private func height(_ line: DetailsLine, _ size: DynamicTypeSize) -> CGFloat {
        let host = UIHostingController(rootView: line.font(.footnote).multilineTextAlignment(.center).dynamicTypeSize(size))
        return host.sizeThatFits(in: CGSize(width: 362, height: CGFloat.greatestFiniteMagnitude)).height
    }

    func testTheBadgesAddNoMoreThanTheirOwnLines() {
        for size in [DynamicTypeSize.large, .accessibility3, .accessibility5] {
            let badges = ["4K", "Dolby Vision"]
            let plain = height(DetailsLine(parts: Self.parts), size)
            let line = height(DetailsLine(parts: ["2024"]), size)
            let badged = height(DetailsLine(parts: Self.parts, badges: badges, after: 1), size)
            XCTAssertLessThanOrEqual(badged - plain, line * CGFloat(badges.count + 1), "\(size)")
        }
    }
}
