import KivoCore
import SwiftUI
import XCTest
@testable import Kivo

@MainActor
final class ScreenLifetimeTests: XCTestCase {
    func testRedrawingScreensDoesNotStartTheirReadsAgain() async throws {
        let stub = try StubServer { request in
            switch request.path {
            case "/api/v1/server":
                return (200, #"{"id":"screens","name":"Test","version":"1.0"}"#)
            case "/api/v1/libraries":
                return (200, #"{"items":[{"id":"lib","name":"Movies","kind":"movies","pinned":true,"workCount":0}]}"#)
            case "/api/v1/works/query", "/api/v1/libraries/lib/collections", "/api/v1/lists/l1/works", "/api/v1/lists/l2/works":
                return (200, #"{"items":[],"total":0}"#)
            default:
                return (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
            }
        }
        defer { stub.stop() }
        let address = try await stub.start()
        let app = AppModel.testApp
        let session = try await app.core.restore(server: SavedServer(id: "screens", name: "Test", addresses: [address]))
        let server = ServerModel(session: session, app: app)
        defer { server.close() }
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.first as? UIWindowScene)
        let window = UIWindow(windowScene: scene)
        defer { window.isHidden = true }

        try await waitUntil { !server.libraries.isEmpty }
        let library = try XCTUnwrap(server.libraries.first)
        func screens(_ revision: Int, item: Int = 1) -> some View {
            VStack {
                LibraryView(library: library, titled: revision.isMultiple(of: 2))
                ListWorksView(list: ListRef(id: "l\(item)", name: "List \(revision)", kind: .manual))
                DetailView(route: WorkRoute(id: "w\(item)"))
            }
            .environment(server)
        }

        let host = UIHostingController(rootView: screens(0))
        window.rootViewController = host
        window.isHidden = false
        let paths = ["/api/v1/works/query", "/api/v1/lists/l1/works", "/api/v1/works/w1"]
        try await waitUntil { paths.allSatisfy { !stub.requests(to: $0).isEmpty } }
        for revision in 1...3 {
            host.rootView = screens(revision)
            host.view.layoutIfNeeded()
            // Let SwiftUI commit each redraw and Core dispatch any new reads.
            try await Task.sleep(for: .milliseconds(150))
        }

        // New destinations must still start their own reads.
        host.rootView = screens(4, item: 2)
        try await waitUntil {
            !stub.requests(to: "/api/v1/lists/l2/works").isEmpty && !stub.requests(to: "/api/v1/works/w2").isEmpty
        }
        for path in paths {
            XCTAssertEqual(stub.requests(to: path).count, 1, path)
        }
    }

    private func waitUntil(_ ready: () -> Bool) async throws {
        let deadline = ContinuousClock.now + .seconds(5)
        while !ready() {
            if ContinuousClock.now > deadline { throw URLError(.timedOut) }
            try await Task.sleep(for: .milliseconds(10))
        }
    }
}
