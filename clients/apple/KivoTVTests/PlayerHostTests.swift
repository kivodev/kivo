import AVKit
import KivoCore
import SwiftUI
import XCTest
@testable import Kivo

@MainActor
final class PlayerHostTests: XCTestCase {
    private var stub: StubServer!
    private var server: ServerModel!

    override func setUp() async throws {
        stub = try StubServer { request in
            if request.path == "/api/v1/server" {
                return (200, #"{"id":"host","name":"Test","version":"1.0"}"#)
            }
            return (404, #"{"type":"about:blank","title":"Not found","status":404,"code":"notFound","requestId":"r"}"#)
        }
        let address = try await stub.start()
        let session = try await AppModel.testApp.core.restore(server: SavedServer(id: "host", name: "Test", addresses: [address]))
        server = ServerModel(session: session, app: AppModel.testApp)
    }

    override func tearDown() async throws {
        server?.close()
        stub?.stop()
    }

    func testEpisodeHandoffKeepsThePlayerAndSeriesExitOpensItsPage() throws {
        server.play("first")
        let playback = try XCTUnwrap(server.player.playback)
        let first = try XCTUnwrap(playback.player)
        playback.start(PlayChoice(workId: "next"), downloadId: nil)
        XCTAssertTrue(server.player.playback === playback)
        XCTAssertFalse(playback.player === first)
        XCTAssertEqual(playback.workId, "next")
        playback.exited(.series("show"))
        XCTAssertNil(server.player.playback)
        XCTAssertNil(playback.player)
        XCTAssertEqual(server.navigation.paths[.home], [.work(WorkRoute(id: "show", kind: .series))])
    }

    func testDismissalReleasesTheCorePlayer() throws {
        server.play("movie")
        let playback = try XCTUnwrap(server.player.playback)
        server.player.dismiss(playback)
        XCTAssertNil(server.player.playback)
        XCTAssertNil(playback.player)
    }

    func testLateDismissalCannotCloseANewPresentationOrNavigate() throws {
        server.play("first")
        let previous = try XCTUnwrap(server.player.playback)
        server.player.dismiss(previous)
        server.play("second")
        server.player.dismiss(previous)
        previous.exited(.series("old"))
        XCTAssertEqual(server.player.playback?.workId, "second")
        XCTAssertNil(server.navigation.paths[.home])
    }

    func testEpisodeHandoffClosesThePreviousSubtitleSearch() async throws {
        server.play("first")
        let playback = try XCTUnwrap(server.player.playback)
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.first as? UIWindowScene)
        let window = UIWindow(windowScene: scene)
        let controller = AVPlayerViewController()
        window.rootViewController = controller
        window.isHidden = false
        let coordinator = SystemPlayer.Coordinator()
        coordinator.attach(to: controller, playback: playback)
        defer {
            coordinator.detach()
            window.isHidden = true
        }
        coordinator.search()
        try await waitForPresentation(controller)
        XCTAssertTrue(playback.menuOpen)
        playback.start(PlayChoice(workId: "next"), downloadId: nil)
        coordinator.showMedia()
        try await waitForPresentation(controller)
        XCTAssertNil(controller.presentedViewController)
        XCTAssertFalse(playback.menuOpen)
    }

    func testResumeChoiceUpdatesInPlaceAndYieldsToPlayerControls() async throws {
        server.play("movie")
        let playback = try XCTUnwrap(server.player.playback)
        let menus = PlayerMenus(playback)
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.first as? UIWindowScene)
        let window = UIWindow(windowScene: scene)
        let controller = AVPlayerViewController()
        window.rootViewController = controller
        window.isHidden = false
        let coordinator = SystemPlayer.Coordinator()
        coordinator.attach(to: controller, playback: playback)
        defer {
            coordinator.detach()
            window.isHidden = true
        }

        coordinator.show(menus: menus, action: .progress(time: "41:12"))
        try await waitForPresentation(controller)
        let card = try XCTUnwrap(controller.presentedViewController as? UIHostingController<ResumeCard>)
        XCTAssertEqual(card.rootView.time, "41:12")
        coordinator.show(menus: menus, action: .progress(time: nil))
        XCTAssertTrue(controller.presentedViewController === card)
        XCTAssertNil(card.rootView.time)
        coordinator.show(menus: menus, action: .skip("Skip credits"))
        try await waitForPresentation(controller)
        XCTAssertNil(controller.presentedViewController)
        XCTAssertEqual(controller.contextualActions.first?.title, "Skip credits")
    }

    private func waitForPresentation(_ controller: UIViewController) async throws {
        if let transition = controller.presentedViewController?.transitionCoordinator {
            let finished = expectation(description: "modal transition")
            transition.animate(alongsideTransition: nil) { _ in finished.fulfill() }
            await fulfillment(of: [finished], timeout: 3)
        }
        await Task.yield()
    }

    func testDetachedPlayerReleasesItsCoordinatorWithoutAnotherPlaybackUpdate() async throws {
        server.play("movie")
        let playback = try XCTUnwrap(server.player.playback)
        weak var released: SystemPlayer.Coordinator?
        do {
            let coordinator = SystemPlayer.Coordinator()
            released = coordinator
            coordinator.attach(to: AVPlayerViewController(), playback: playback)
            await Task.yield()
            server.player.dismiss(playback)
            coordinator.detach()
        }
        XCTAssertNil(released)
    }

    func testAnotherPlayLinkUsesThePlayerAlreadyOnScreen() throws {
        server.play("first")
        let playback = try XCTUnwrap(server.player.playback)
        playback.menuOpen = true
        server.play("second")
        XCTAssertFalse(playback.menuOpen)
        XCTAssertTrue(server.player.playback === playback)
        XCTAssertEqual(playback.workId, "second")
    }
}
