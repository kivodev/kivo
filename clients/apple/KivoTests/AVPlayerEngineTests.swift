import AVFoundation
import KivoCore
import XCTest
@testable import Kivo

/// The core's engine on AVPlayer.
@MainActor
final class AVPlayerEngineTests: XCTestCase {
    func testAPlayLoadedOverAnotherReplacesItsItemWithoutEmptyingThePlayer() {
        let engine = Self.engine()
        var items: [AVPlayerItem?] = []
        let observation = engine.player.observe(\.currentItem, options: [.new]) { player, _ in
            items.append(player.currentItem)
        }
        engine.load(play: Self.play("p1", url: "plays/p1/media"), events: Events())
        engine.load(play: Self.play("p2", url: "plays/p2/media"), events: Events())
        observation.invalidate()

        XCTAssertEqual(items.count, 2)
        XCTAssertFalse(items.contains { $0 == nil }, "Picture in Picture closes on an empty player")

        engine.unload()
        XCTAssertNil(engine.player.currentItem)
    }

    /// A 500 falls back as the media's failure, logged while AVPlayer
    /// retried or under the item's error, as the Simulator reports it.
    func testA500FallsBackRatherThanReconnecting() {
        let status = { (code: Int) in NSError(domain: "CoreMediaErrorDomain", code: code) }
        let unavailable = { (status: NSError?) in
            NSError(domain: NSURLErrorDomain, code: NSURLErrorResourceUnavailable, userInfo: status.map { [NSUnderlyingErrorKey: $0] } ?? [:])
        }
        XCTAssertEqual(AVPlayerEngine.failureCode(unavailable(status(-16847)), logged: [status(-16847)]), "mediaSourceError")
        XCTAssertEqual(AVPlayerEngine.failureCode(unavailable(status(-16847)), logged: []), "mediaSourceError")
        XCTAssertEqual(AVPlayerEngine.failureCode(unavailable(nil), logged: [status(-16847)]), "mediaSourceError")
        for code in [-16848, -16849, -16850] {
            XCTAssertEqual(AVPlayerEngine.failureCode(unavailable(status(code)), logged: [status(code)]), "networkError")
        }
        let lost = NSError(domain: NSURLErrorDomain, code: NSURLErrorNetworkConnectionLost)
        XCTAssertEqual(AVPlayerEngine.failureCode(lost, logged: [lost]), "networkError")
    }

    /// A file with two audio tracks and a text track (Fixtures/two-audio.mp4,
    /// streams: 0 video, 1 English audio, 2 French audio, 3 English text):
    /// each plays by its stream index, and the subtitle shows and goes.
    func testAFilesAudioAndTextTracksAreSelectedByStreamIndex() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        engine.load(play: Self.play("p1", url: url.absoluteString), events: Events())
        engine.showSubtitle(show: TrackShowFile(index: 3))
        engine.selectAudio(index: 2)
        // The Simulator's media services can take a while to start.
        try await until("the file ready", seconds: 60) { engine.player.currentItem?.status == .readyToPlay }

        try await until("French audio and the text track") {
            let audio = await self.selected(.audible, in: engine)
            let text = await self.selected(.legible, in: engine)
            return audio?.extendedLanguageTag?.hasPrefix("fr") == true
                && text?.mediaType == .subtitle && text?.hasMediaCharacteristic(.containsOnlyForcedSubtitles) == false
        }

        engine.selectAudio(index: 1)
        engine.showSubtitle(show: TrackShowOff.shared)
        try await until("English audio and no subtitle") {
            let audio = await self.selected(.audible, in: engine)
            let text = await self.selected(.legible, in: engine)
            return audio?.extendedLanguageTag?.hasPrefix("en") == true && text == nil
        }
        engine.unload()
    }

    func testSeekingWithinTheSamePartWhileLoadingKeepsItsItem() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        let events = Events()
        engine.load(play: Self.play("p1", url: url.absoluteString), events: events)
        let firstItem = try XCTUnwrap(engine.player.currentItem)
        engine.seek(positionMs: 400)
        XCTAssertTrue(engine.player.currentItem === firstItem, "same-part seek while loading shouldn't replace the AVPlayerItem")
        try await until("ready at sought offset", seconds: 60) { events.readyCount == 1 }
        XCTAssertEqual(Double(engine.positionMs), 400, accuracy: 200)
        engine.unload()
    }

    func testReplacingAPlayDisconnectsItsItemAndItsPendingSeek() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        let old = Events()
        engine.load(play: Self.play("old", url: url.absoluteString), events: old)
        try await until("first play ready", seconds: 60) { old.readyCount == 1 }
        let previous = try XCTUnwrap(engine.player.currentItem)
        engine.seek(positionMs: 350)

        let next = Events()
        engine.load(play: Self.play("next", url: url.absoluteString), events: next)
        NotificationCenter.default.post(name: AVPlayerItem.didPlayToEndTimeNotification, object: previous)
        NotificationCenter.default.post(name: AVPlayerItem.failedToPlayToEndTimeNotification, object: previous)
        try await until("replacement ready") { next.readyCount == 1 }
        XCTAssertEqual(next.seekCount, 0)
        XCTAssertEqual(next.endCount, 0)
        XCTAssertEqual(next.failureCount, 0)
        XCTAssertEqual(old.endCount, 0)
        XCTAssertEqual(old.failureCount, 0)
    }

    func testOnlyTheLatestPartAndOffsetCompleteASeek() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        let events = Events()
        engine.load(play: Self.play("parts", url: url.absoluteString, partCount: 2), events: events)
        try await until("first part ready", seconds: 60) { events.readyCount == 1 }
        let first = try XCTUnwrap(engine.player.currentItem)
        engine.seek(positionMs: 1_150)
        let second = try XCTUnwrap(engine.player.currentItem)
        XCTAssertFalse(first === second)
        engine.seek(positionMs: 1_450)
        XCTAssertTrue(second === engine.player.currentItem)
        XCTAssertEqual(engine.positionMs, 1_450)
        try await until("seek completed") { events.seekCount == 1 }
        XCTAssertEqual(Double(engine.positionMs), 1_450, accuracy: 150)
        XCTAssertEqual(events.readyCount, 1)
        XCTAssertTrue(engine.paused)
    }

    func testResumingDuringAPausedReloadStartsAtTheRequestedPosition() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        // Like Core on a paused reconnect, this listener does not call play from onReady.
        let events = Events()
        engine.load(play: Self.play("reload", url: url.absoluteString), events: events)
        engine.seek(positionMs: 300)
        engine.play()
        XCTAssertEqual(engine.player.rate, 0)
        try await until("resumed after positioning", seconds: 60) { events.readyCount == 1 }
        XCTAssertGreaterThan(engine.player.rate, 0)
        XCTAssertGreaterThanOrEqual(engine.positionMs, 250)
    }

    func testPausingDuringAPartChangeSurvivesAnotherJump() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        let events = Events()
        engine.load(play: Self.play("parts", url: url.absoluteString, partCount: 2), events: events)
        try await until("first part ready", seconds: 60) { events.readyCount == 1 }
        engine.play()
        let pauses = events.pauseCount
        engine.seek(positionMs: 1_250)
        XCTAssertFalse(engine.paused)
        engine.pause()
        XCTAssertEqual(events.pauseCount, pauses + 1)
        engine.seek(positionMs: 200)
        try await until("jump back completed") { events.seekCount == 1 }
        XCTAssertTrue(engine.paused)
        XCTAssertEqual(events.pauseCount, pauses + 1)

        engine.seek(positionMs: 1_200)
        engine.play()
        XCTAssertFalse(engine.paused)
        XCTAssertEqual(engine.player.rate, 0, "wait for the requested position before resuming")
        try await until("playing the second part") { events.seekCount == 2 && engine.player.rate > 0 }
    }

    func testOnlyTheLatestSeekReportsCompletionOnAReadyItem() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        let events = Events()
        engine.load(play: Self.play("seeks", url: url.absoluteString), events: events)
        try await until("file ready", seconds: 60) { events.readyCount == 1 }
        engine.seek(positionMs: 100)
        engine.seek(positionMs: 300)
        engine.seek(positionMs: 550)
        try await until("last position") { events.seekCount > 0 && engine.positionMs > 450 }
        XCTAssertEqual(events.seekCount, 1)
    }

    func testFailedSubtitleLoadDoesNotRetryForTheSameKey() async throws {
        let engine = Self.engine()
        let overlay = SubtitleOverlayView(engine: engine) { _ in .zero }
        var attempts = 0
        let fail: @Sendable () async throws -> SubtitleRenderer? = {
            await MainActor.run { attempts += 1 }
            throw URLError(.cannotFindHost)
        }
        overlay.draw("play-1\n/sub.ass", make: fail)
        try await until("first failed attempt") { attempts == 1 }
        // Give the load task a tick to finish its failure path.
        try await Task.sleep(for: .milliseconds(50))
        overlay.draw("play-1\n/sub.ass", make: fail)
        try await Task.sleep(for: .milliseconds(50))
        XCTAssertEqual(attempts, 1, "repeated updates with the same failing key must not re-fetch")

        overlay.draw("play-2\n/sub.ass", make: fail)
        try await until("new play retries") { attempts == 2 }
    }

    func testAudioMixAppliesAndRefreshesLive() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let engine = Self.engine()
        defer { engine.unload() }
        let audio = BookAudioOutput(engine: engine)

        let events = Events()
        engine.load(play: Self.play("p1", url: url.absoluteString), events: events)
        try await until("file ready", seconds: 60) { events.readyCount == 1 }
        XCTAssertNil(engine.player.currentItem?.audioMix)

        audio.setVolumeBoost(boost: .high)
        try await until("audio mix attached") { engine.player.currentItem?.audioMix != nil }

        let mix = engine.player.currentItem?.audioMix
        audio.setVolumeBoost(boost: .low)
        XCTAssertTrue(engine.player.currentItem?.audioMix === mix)
        audio.setVolumeBoost(boost: .off)
        try await until("audio mix detached") { engine.player.currentItem?.audioMix == nil }
    }

    private func selected(_ characteristic: AVMediaCharacteristic, in engine: AVPlayerEngine) async -> AVMediaSelectionOption? {
        guard let item = engine.player.currentItem,
              let group = try? await item.asset.loadMediaSelectionGroup(for: characteristic)
        else { return nil }
        return item.currentMediaSelection.selectedMediaOption(in: group)
    }

    /// Waits up to [seconds] for [condition].
    private func until(_ what: String, seconds: Double = 10, _ condition: () async -> Bool) async throws {
        let deadline = Date().addingTimeInterval(seconds)
        while Date() < deadline {
            if await condition() { return }
            try await Task.sleep(for: .milliseconds(50))
        }
        XCTFail("timed out waiting for \(what)")
    }

    private static func engine() -> AVPlayerEngine {
        AVPlayerEngine(mediaUrl: { "http://127.0.0.1:9/api/v1/\($0)" }, subtitleStyle: SubtitleStyle(size: .medium, background: .shadow))
    }

    private static func play(_ id: String, url: String, partCount: Int = 1) -> PlayStarted {
        PlayStarted(
            id: id,
            workId: "w1",
            versionId: "v1",
            startMs: 0,
            durationMs: Int32(partCount * 1_000),
            local: true,
            delivery: .file,
            url: url,
            tracks: [],
            parts: (0..<partCount).map { _ in PlayPart(durationMs: 1_000, url: nil) },
            chapters: [],
            bitrateBps: nil,
            bitrateLimitBps: nil,
            previews: nil,
            markers: nil,
            quality: nil,
            dialogueBoost: nil
        )
    }
}

private final class Events: NSObject, PlayerEngineEvents {
    var readyCount = 0
    var seekCount = 0
    var pauseCount = 0
    var endCount = 0
    var failureCount = 0
    func onReady() { readyCount += 1 }
    func onPlay() {}
    func onPause() { pauseCount += 1 }
    func onWaiting() {}
    func onPlaying() {}
    func onSeeked() { seekCount += 1 }
    func onTime() {}
    func onEnded() { endCount += 1 }
    func onFailure(failure: PlayerError) { failureCount += 1 }
}
