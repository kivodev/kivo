import KivoCore
import Observation

/// One playback and AVPlayer per presentation, including subsequent Play links.
@MainActor
@Observable
final class PlayerHost {
    private(set) var playback: VideoPlayback?
    @ObservationIgnored private unowned let server: ServerModel

    init(server: ServerModel) {
        self.server = server
    }

    func play(_ choice: PlayChoice, fromStart: Bool = false, test: AudioTest? = nil) {
        // A subtitle search belongs to the previous title.
        playback?.menuOpen = false
        let current = playback ?? makePlayback(for: choice.workId)
        current.engine.configureTest(test)
        current.start(choice, at: fromStart ? 0 : nil, downloadId: nil)
        playback = current
    }

    private func makePlayback(for workId: String) -> VideoPlayback {
        let app = server.app
        let playback = VideoPlayback(
            session: server.session,
            display: server.display,
            artwork: server.artwork,
            subtitleStyle: SubtitleStyle(size: app.subtitleSize, background: app.subtitleBackground),
            workId: workId
        )
        playback.exited = { [weak self, weak playback] exit in
            guard let playback else { return }
            self?.dismiss(playback, exit: exit)
        }
        return playback
    }

    /// Native dismissal may finish after the play ended or another player opened.
    func dismiss(_ current: VideoPlayback, exit: VideoPlayback.Exit = .back) {
        guard playback === current else { return }
        close()
        if case let .series(seriesId) = exit {
            server.navigation.push(.work(WorkRoute(id: seriesId, kind: .series)))
        }
        // Give the final position time to reach the server.
        server.refreshTopShelf(after: .seconds(5))
    }

    /// Sign-out also closes the player, without navigation or a shelf refresh.
    func close() {
        let current = playback
        playback = nil
        current?.close()
    }
}
