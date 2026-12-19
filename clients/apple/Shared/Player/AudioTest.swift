import AVFoundation
import KivoCore

/// Temporary tvOS investigation for #374. Only the Audio test menu starts a run.
enum AudioTest: String, CaseIterable {
    case original = "A · Original"
    case skip = "B · Skip redundant selection"
    case prepare = "C · Select audio before play"
    case native = "D · Native AVPlayer"
    case stream = "E · Direct Stream"
    case offset = "F · Start at 60 seconds"
    case session = "G · Default audio mode"

    static func delivery(_ play: PlayStarted) -> String {
        if play.delivery == .file { return "Direct Play" }
        return play.tracks.contains { $0.selected?.boolValue == true && $0.transcode != nil }
            ? "HLS with conversion" : "Direct Stream"
    }
}

/// Only log measurements. Playback URLs, access log URIs, names and error descriptions
/// can contain private data. The random short label separates runs without identifying files.
final class AudioTestRun {
    let mode: AudioTest
    private let label = UUID().uuidString.prefix(6)
    private let start = ProcessInfo.processInfo.systemUptime
    private weak var player: AVPlayer?
    private var timer: Timer?
    private var observers: [NSObjectProtocol] = []
    private var loadNumber = 0

    // Keep a second copy if Xcode loses the connection while changing speakers.
    // Append across launches so the HDMI control cannot erase the HomePod runs.
    private static let report: FileHandle? = {
        let url = URL.cachesDirectory.appending(path: "Kivo374.txt")
        if !FileManager.default.fileExists(atPath: url.path) {
            FileManager.default.createFile(atPath: url.path, contents: nil)
        }
        let file = try? FileHandle(forWritingTo: url)
        _ = try? file?.seekToEnd()
        return file
    }()

    init(_ mode: AudioTest, player: AVPlayer) {
        self.mode = mode
        self.player = player
        let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "unknown"
        log("begin utc=\(Date().ISO8601Format()) app=\(version) os=\(ProcessInfo.processInfo.operatingSystemVersionString)")
    }

    func log(_ message: String) {
        let elapsed = String(format: "%.2f", ProcessInfo.processInfo.systemUptime - start)
        let line = "KIVO374 \(label) \(mode.rawValue.prefix(1)) t=\(elapsed) \(message)"
        print(line)
        try? Self.report?.write(contentsOf: Data((line + "\n").utf8))
    }

    func load(_ play: PlayStarted) {
        loadNumber += 1
        log("load=\(loadNumber) delivery=\(AudioTest.delivery(play)) startMs=\(play.startMs) durationMs=\(play.durationMs) bitrate=\(play.bitrateBps?.int64Value ?? 0) parts=\(play.parts.count)")
        for track in play.tracks where track.selected?.boolValue == true {
            let kind = track.type == .audio ? "audio" : track.type == .video ? "video" : "subtitle"
            let codec = track.codec?.filter { $0.isLetter || $0.isNumber || $0 == "_" }.prefix(24) ?? "-"
            log("\(kind) index=\(track.index?.int32Value ?? -1) codec=\(codec) converted=\(track.transcode != nil)")
        }
    }

    func watch(_ item: AVPlayerItem) {
        stopWatching()
        let session = AVAudioSession.sharedInstance()
        log("session=\(session.mode.rawValue) sampleRate=\(session.sampleRate) channels=\(session.outputNumberOfChannels) forward=\(item.preferredForwardBufferDuration)")
        let names = [AVPlayerItem.mediaSelectionDidChangeNotification, AVPlayerItem.timeJumpedNotification,
                     AVPlayerItem.playbackStalledNotification, AVPlayerItem.newErrorLogEntryNotification,
                     AVAudioSession.routeChangeNotification, AVAudioSession.interruptionNotification,
                     AVAudioSession.mediaServicesWereResetNotification]
        for name in names {
            observers.append(NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { [weak self, weak item] note in
                guard let self, let item, item === self.player?.currentItem else { return }
                if let source = note.object as? AVPlayerItem, source !== item { return }
                let reason = note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? NSNumber
                self.sample(name.rawValue + (reason.map { " reason=\($0)" } ?? ""))
            })
        }
        // A wall clock keeps sampling even if the player's clock stops.
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in self?.sample("tick") }
    }

    func sample(_ event: String) {
        guard let player, let item = player.currentItem else { return }
        func number(_ value: Double) -> String { String(format: "%.2f", value) }
        let ranges = item.loadedTimeRanges.map { value in
            let r = value.timeRangeValue
            return "\(number(r.start.seconds))-\(number(r.end.seconds))"
        }
        let audio = item.tracks.compactMap { track -> String? in
            guard let asset = track.assetTrack, asset.mediaType == .audio else { return nil }
            return "\(asset.trackID)=\(track.isEnabled)"
        }
        let route = AVAudioSession.sharedInstance().currentRoute.outputs.map { $0.portType.rawValue }
        let access = item.accessLog()?.events.last
        let error = (item.error as NSError?)?.code ?? item.errorLog()?.events.last?.errorStatusCode ?? 0
        log("\(event) pos=\(number(player.currentTime().seconds)) rate=\(player.rate) state=\(player.timeControlStatus.rawValue) item=\(item.status.rawValue) ranges=\(ranges) audio=\(audio) route=\(route) external=\(player.isExternalPlaybackActive) muted=\(player.isMuted) volume=\(player.volume) keepUp=\(item.isPlaybackLikelyToKeepUp) empty=\(item.isPlaybackBufferEmpty) bytes=\(access?.numberOfBytesTransferred ?? -1) stalls=\(access?.numberOfStalls ?? -1) error=\(error)")
    }

    private func stopWatching() {
        timer?.invalidate()
        observers.forEach(NotificationCenter.default.removeObserver)
        observers.removeAll()
    }

    deinit { stopWatching() }
}
