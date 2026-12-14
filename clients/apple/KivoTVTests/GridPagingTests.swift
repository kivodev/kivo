import KivoCore
import Synchronization
import XCTest
@testable import Kivo

@MainActor
final class GridPagingTests: XCTestCase {
    func testPagingDuringMotionAndRetryAfterAJump() async throws {
        let refuse = Mutex(true)
        let stub = try StubServer { request in
            switch request.path {
            case "/api/v1/server":
                return (200, #"{"id":"paging","name":"Test","version":"1.0"}"#)
            case "/api/v1/lists/l1/works":
                let start = request.query["offset"].flatMap(Int.init) ?? 0
                if start == 600 && refuse.withLock({ $0 }) {
                    return (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
                }
                let items = (start..<(start + 60)).map {
                    #"{"id":"w\#($0)","kind":"movie","title":"Movie","matchState":"matched","available":true,"images":{}}"#
                }
                return (200, #"{"total":1200,"items":[\#(items.joined(separator: ","))]}"#)
            default:
                return (404, "{}")
            }
        }
        defer { stub.stop() }
        let address = try await stub.start()
        let session = try await AppModel.testApp.core.restore(server: SavedServer(id: "paging", name: "Test", addresses: [address]))
        defer { session.close() }
        let grid = PagedGrid(session.lists.grid(listId: "l1", kinds: TVContent.workKinds, settleMs: PagedGrid.settleMs))
        let run = Task { await grid.run() }
        defer { run.cancel(); grid.close() }
        try await waitUntil { grid.total != nil }
        XCTAssertEqual(grid.total, 1200)

        // A held direction keeps changing the visible row. The next page
        // must be requested before visibility changes stop.
        stub.delay = 0.1
        let next = grid.page(containing: 60)
        for row in 4...9 {
            grid.show((row * 6)...(row * 6 + 11))
            try await Task.sleep(for: .milliseconds(40))
        }
        XCTAssertEqual(stub.requests(to: "/api/v1/lists/l1/works").filter { $0.query["offset"] == "60" }.count, 1)
        try await waitUntil { next.item(at: 60)?.id == "w60" }

        let distant = grid.page(containing: 600)
        grid.show(600...611)
        try await waitUntil { distant.failed }
        XCTAssertNil(grid.failed)
        refuse.withLock { $0 = false }
        session.retryNow()
        grid.show(600...600)
        try await waitUntil { distant.item(at: 600)?.id == "w600" }
        XCTAssertFalse(distant.failed)
        grid.show(60...71)
        XCTAssertEqual(grid.item(at: 60)?.id, "w60", "Retry must preserve earlier pages")
    }

    private func waitUntil(_ ready: () -> Bool) async throws {
        let deadline = ContinuousClock.now + .seconds(5)
        while !ready() {
            if ContinuousClock.now > deadline { throw URLError(.timedOut) }
            try await Task.sleep(for: .milliseconds(10))
        }
    }
}
