import Foundation
import KivoCore
import Synchronization
import XCTest
@testable import Kivo

// Both test suites use the same preferences store, as the app does.
extension AppModel {
    static let testApp = AppModel()
}

@MainActor
final class TopShelfTests: XCTestCase {
    private var stub: StubServer!
    private var server: ServerModel!

    override func setUp() async throws {
        TopShelf.clear()
        let count = Mutex(0)
        stub = try StubServer { request in
            switch request.path {
            case "/api/v1/server":
                return (200, #"{"id":"shelf","name":"Test","version":"1.0"}"#)
            case "/api/v1/home":
                let id = count.withLock { count in
                    count += 1
                    return count
                }
                return (200, #"{"rows":[{"id":"r","kind":"continueWatching","items":[{"id":"movie-\#(id)","kind":"movie","title":"Movie","matchState":"matched","available":true,"images":{}}]}]}"#)
            default:
                return (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
            }
        }
        let address = try await stub.start()
        let app = AppModel.testApp
        let session = try await app.core.restore(server: SavedServer(id: "shelf", name: "Test", addresses: [address]))
        server = ServerModel(session: session, app: app)
        try await waitUntil { TopShelfItems.read().first?.id == "movie-1" }
    }

    override func tearDown() async throws {
        server?.close()
        stub?.stop()
        TopShelf.clear()
    }

    func testSignOutDuringAReadLeavesTheShelfEmpty() async throws {
        stub.delay = 0.35
        server.refreshTopShelf()
        try await waitUntil { self.reads == 2 }
        TopShelf.clear()
        server.close()
        server = nil
        try await Task.sleep(for: .milliseconds(550))
        XCTAssertTrue(TopShelfItems.read().isEmpty)
    }

    func testEarlierReadCannotOverwriteANewerResult() async throws {
        stub.delay = 0.35
        server.refreshTopShelf()
        try await waitUntil { self.reads == 2 }
        stub.delay = 0
        server.refreshTopShelf()
        try await waitUntil { TopShelfItems.read().first?.id == "movie-3" }
        try await Task.sleep(for: .milliseconds(550))
        XCTAssertEqual(TopShelfItems.read().first?.id, "movie-3")
    }

    func testForegroundDoesNotShortenTheWaitForPlaybackProgress() async throws {
        let start = ContinuousClock.now
        server.refreshTopShelf(after: .milliseconds(350))
        server.refreshTopShelf()
        try await waitUntil { self.reads >= 2 }
        XCTAssertGreaterThanOrEqual(start.duration(to: .now), .milliseconds(350))
        XCTAssertEqual(reads, 2)
    }

    func testSignOutRemovesArtworkEvenBeforeTheFirstListIsPublished() throws {
        TopShelf.clear()
        let folder = try XCTUnwrap(TopShelfItems.folder)
        let cover = folder.appending(path: "unfinished.jpg")
        try Data([1]).write(to: cover)
        TopShelf.clear()
        XCTAssertFalse(FileManager.default.fileExists(atPath: cover.path))
    }

    private var reads: Int { stub.requests(to: "/api/v1/home").count }

    private func waitUntil(_ ready: () -> Bool) async throws {
        let deadline = ContinuousClock.now + .seconds(3)
        while !ready() {
            if ContinuousClock.now > deadline { throw URLError(.timedOut) }
            try await Task.sleep(for: .milliseconds(10))
        }
    }
}
