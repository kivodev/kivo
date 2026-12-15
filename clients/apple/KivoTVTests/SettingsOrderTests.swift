import KivoCore
import Synchronization
import XCTest
@testable import Kivo

@MainActor
final class SettingsOrderTests: XCTestCase {
    func testExistingSubscriptionFollowsLibrarySaves() async throws {
        let pinned = Mutex(false)
        let stub = try StubServer { request in
            switch request.path {
            case "/api/v1/server":
                return (200, #"{"id":"order","name":"Test","version":"1.0"}"#)
            case "/api/v1/libraries":
                let pin = pinned.withLock { $0 }
                return (200, #"{"items":[{"id":"movies","name":"Movies","kind":"movies","pinned":\#(pin),"workCount":0}]}"#)
            case "/api/v1/users/me":
                if request.method == "PATCH" { pinned.withLock { $0 = true } }
                return (200, #"{"id":"me","username":"Me","admin":false,"limits":{},"playback":{"subtitleMode":"smart","rememberSeriesTracks":true,"autoplayNext":true,"bookSpeed":1}}"#)
            default:
                return (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
            }
        }
        defer { stub.stop() }
        let address = try await stub.start()
        let app = AppModel.testApp
        let session = try await app.core.restore(server: SavedServer(id: "order", name: "Test", addresses: [address]))
        let server = ServerModel(session: session, app: app)
        defer { server.close() }
        try await waitUntil { server.otherLibraries.first?.id == "movies" }
        let done = try await session.account.setLibraryLayout(choices: [LibraryLayoutItem(libraryId: "movies", pinned: true)])
        XCTAssertNil(done.problemOrNull())
        try await waitUntil { server.pinnedLibraries.first?.id == "movies" }
        XCTAssertEqual(stub.requests(to: "/api/v1/libraries").count, 2)
    }

    func testRapidEditsSendOnlyTheLatestWaitingOrder() async throws {
        let order = SettingsOrder<Int>()
        order.receive([1])
        var sent: [[Int]] = []
        var finish: CheckedContinuation<SettingsOrder<Int>.Outcome, Never>?
        func send(_ rows: [Int]) async -> SettingsOrder<Int>.Outcome {
            sent.append(rows)
            if sent.count == 1 {
                return await withCheckedContinuation { finish = $0 }
            }
            return .saved(rows)
        }

        order.save([2], using: send)
        try await waitUntil { finish != nil }
        order.save([3], using: send)
        order.receive([1])
        order.save([4], using: send)
        XCTAssertEqual(order.rows, [4])
        XCTAssertEqual(sent, [[2]])
        finish?.resume(returning: .failed("refused"))
        try await waitUntil { !order.saving }
        XCTAssertEqual(sent, [[2], [4]])
        XCTAssertEqual(order.rows, [4])
        XCTAssertNil(order.failure)
    }

    func testFailureRestoresLastConfirmedOrderAndRetryResendsTheEdit() async throws {
        let order = SettingsOrder<Int>()
        order.receive([1])
        var sent: [[Int]] = []
        func send(_ rows: [Int]) async -> SettingsOrder<Int>.Outcome {
            sent.append(rows)
            return sent.count == 2 ? .failed("refused") : .saved(rows)
        }
        order.save([2], using: send)
        order.save([3], using: send)
        try await waitUntil { !order.saving }
        XCTAssertEqual(order.rows, [2])
        let failure = try XCTUnwrap(order.failure)
        XCTAssertEqual(failure.message, "refused")
        failure.retry()
        try await waitUntil { !order.saving }
        XCTAssertEqual(sent, [[2], [3], [3]])
        XCTAssertEqual(order.rows, [3])
        XCTAssertNil(order.failure)
    }

    func testLiveChangeSupersedesFailedEditAndRetry() async throws {
        let order = SettingsOrder<Int>()
        order.receive([1, 2])
        order.save([2, 1]) { _ in
            order.receive([1])
            return .failed("removed")
        }
        try await waitUntil { !order.saving }
        XCTAssertEqual(order.rows, [1])
        XCTAssertNil(order.failure)

        order.save([2]) { _ in .failed("refused") }
        try await waitUntil { !order.saving }
        XCTAssertNotNil(order.failure)
        order.receive([3])
        XCTAssertNil(order.failure)
        order.save([4]) { _ in .saved([4, 3]) }
        try await waitUntil { !order.saving }
        XCTAssertEqual(order.rows, [4, 3])
    }

    func testResetHomeCannotRaceAnEdit() async throws {
        let stub = try StubServer { request in
            switch request.path {
            case "/api/v1/server":
                (200, #"{"id":"reset","name":"Test","version":"1.0"}"#)
            case "/api/v1/home/rows/reset":
                (200, #"{"items":[{"id":"watch","kind":"continueWatching","shown":true}]}"#)
            default:
                (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
            }
        }
        defer { stub.stop() }
        let address = try await stub.start()
        let session = try await AppModel.testApp.core.restore(server: SavedServer(id: "reset", name: "Test", addresses: [address]))
        defer { session.close() }
        let order = SettingsOrder<HomeLayoutRow>()
        order.reset(session.home)
        order.save([]) { _ in XCTFail("cannot edit until the reset returns"); return .saved([]) }
        try await waitUntil { !order.saving }
        XCTAssertEqual(order.rows.map(\.id), ["watch"])
        order.save([]) { .saved($0) }
        order.reset(session.home)
        try await waitUntil { !order.saving }
        XCTAssertEqual(stub.requests(to: "/api/v1/home/rows/reset").count, 1)
        XCTAssertTrue(order.rows.isEmpty)
    }

    private func waitUntil(_ ready: () -> Bool) async throws {
        let deadline = ContinuousClock.now + .seconds(3)
        while !ready() {
            if ContinuousClock.now > deadline { throw URLError(.timedOut) }
            try await Task.sleep(for: .milliseconds(10))
        }
    }
}
