import AVFoundation
import KivoCore

/// The core's PlayerEngine on AVPlayer. An HLS play is one item on the
/// version's timeline; direct play is each part's file in turn, positions
/// offset by the parts before it through the core's PartTimeline. The
/// subtitle and audio track the controller says are selected in AVPlayer:
/// a rendition of the stream, or a track of the file by its stream index.
/// A subtitle file is the overlay's to draw (SubtitleOverlay). A download's
/// URLs are its files here. It reports on the main thread, the controller's.
final class AVPlayerEngine: NSObject, PlayerEngine {
    let player = AVPlayer()
    private(set) var test: AudioTestRun?

    func configureTest(_ mode: AudioTest?) {
        test = mode.map { AudioTestRun($0, player: player) }
        player.appliesMediaSelectionCriteriaAutomatically = mode == .native
    }
    var subtitleStyle: SubtitleStyle {
        didSet { player.currentItem?.textStyleRules = textStyleRules }
    }
    /// The title Now Playing shows, on every item the engine loads.
    var metadata: [AVMetadataItem] = [] {
        didSet { if test?.mode != .native { player.currentItem?.externalMetadata = metadata } }
    }
    /// How a speed other than 1 keeps the pitch, on every item the engine loads; the book player's is for speech at up to 3×.
    var pitchAlgorithm: AVAudioTimePitchAlgorithm = .timeDomain

    /// Media URLs are relative to the API root and carry the play, so they need no token; a download's are absolute `file:` URLs.
    /// The root is at the server's address in use as each item loads.
    private let mediaUrl: (String) -> String
    private var events: (any PlayerEngineEvents)?
    private var parts: [URL] = []
    private var timeline: PartTimeline?
    private var part = 0
    /// A seek during loading changes the destination without replacing the item.
    private struct PendingStart {
        var offsetMs: Int64
        var resume: Bool
    }
    private var pendingStart: PendingStart?
    private var seekSequence = 0
    private var reportedReady = false
    private var failed = false
    /// How the play's subtitle shows, as the controller last said; nil for none.
    private var subtitle: (any TrackShow)?
    /// The stream index of the file's audio track to play; nil for the file's default.
    private var audioIndex: Int?
    /// Observes status only until the current item can accept seeks.
    private var itemObservation: NSKeyValueObservation?
    private var statusObservation: NSKeyValueObservation?
    private var notifications: [NSObjectProtocol] = []
    private var timeObserver: Any?

    init(mediaUrl: @escaping (String) -> String, subtitleStyle: SubtitleStyle) {
        self.mediaUrl = mediaUrl
        self.subtitleStyle = subtitleStyle
        super.init()
        // Kivo picks the subtitle: the system's caption preferences don't add one.
        player.appliesMediaSelectionCriteriaAutomatically = false
        player.allowsExternalPlayback = true
        statusObservation = player.observe(\.timeControlStatus, options: [.new]) { [weak self] player, _ in
            let status = player.timeControlStatus
            guard let item = player.currentItem else { return }
            DispatchQueue.main.async { [weak item] in
                guard let self, let item, item === self.player.currentItem else { return }
                self.timeControlChanged(status)
            }
        }
        timeObserver = player.addPeriodicTimeObserver(forInterval: CMTime(value: 250, timescale: 1000), queue: .main) { [weak self] _ in
            guard let self, self.reportedReady, self.pendingStart == nil else { return }
            self.events?.onTime()
        }
    }

    deinit {
        if let timeObserver { player.removeTimeObserver(timeObserver) }
        notifications.forEach(NotificationCenter.default.removeObserver)
    }

    // MARK: PlayerEngine

    var positionMs: Int64 {
        let seconds = player.currentTime().seconds
        let offset = pendingStart?.offsetMs ?? (seconds.isFinite ? Int64(seconds * 1000) : 0)
        guard let timeline else { return offset }
        return timeline.position(part: Int32(part), offsetMs: offset)
    }

    var paused: Bool {
        if let pendingStart { return !pendingStart.resume }
        return player.rate == 0
    }

    var bandwidthBps: KotlinLong? {
        guard let observed = player.currentItem?.accessLog()?.events.last?.observedBitrate, observed > 0 else { return nil }
        return KotlinLong(longLong: Int64(observed))
    }

    /// The play's first item replaces the one loaded, never leaving the
    /// player empty between them: Picture in Picture closes on an empty player.
    func load(play: PlayStarted, events: any PlayerEngineEvents) {
        reset()
        self.events = events
        test?.load(play)
        let start = test?.mode == .offset ? 60_000 : Int64(play.startMs)
        if play.delivery == .stream {
            parts = [mediaURL(play.url)]
            open(part: 0, offsetMs: start, play: false)
        } else {
            let timeline = PartTimeline(durationsMs: play.parts.map { KotlinLong(longLong: Int64($0.durationMs)) })
            self.timeline = timeline
            parts = play.parts.map { mediaURL($0.url ?? play.url) }
            let at = timeline.locate(positionMs: start)
            open(part: Int(at.part), offsetMs: at.offsetMs, play: false)
        }
    }

    func unload() {
        test?.sample("end")
        test = nil
        reset()
        player.pause()
        player.replaceCurrentItem(with: nil)
    }

    private func reset() {
        events = nil
        clearItem()
        parts = []
        timeline = nil
        part = 0
        subtitle = nil
        audioIndex = nil
        reportedReady = false
        failed = false
    }

    func play() {
        if pendingStart != nil {
            pendingStart?.resume = true
            return
        }
        test?.sample("play")
        player.play()
    }

    func pause() {
        if let pendingStart {
            self.pendingStart?.resume = false
            // AVPlayer is already paused for positioning, so it won't report this user pause.
            if reportedReady && pendingStart.resume { events?.onPause() }
            return
        }
        player.pause()
    }

    func seek(positionMs: Int64) {
        guard let item = player.currentItem else { return }
        let target = timeline?.locate(positionMs: positionMs)
        if let target, Int(target.part) != part {
            open(part: Int(target.part), offsetMs: target.offsetMs, play: pendingStart?.resume ?? (player.rate > 0))
            return
        }

        let offset = target?.offsetMs ?? positionMs
        pendingStart?.offsetMs = offset
        // The status observer will start the first seek when the item is ready.
        if itemObservation == nil { seek(item, to: offset) }
    }

    /// Selected in the item playing once it's ready, and in each part's as it becomes ready.
    func showSubtitle(show: any TrackShow) {
        subtitle = show
        if let item = player.currentItem, item.status == .readyToPlay { selectSubtitle(in: item) }
    }

    func selectAudio(index: Int32) {
        audioIndex = Int(index)
        if let item = player.currentItem, item.status == .readyToPlay { selectAudio(in: item) }
    }

    // MARK: Parts

    /// How far ahead of the playhead the player reads, instead of
    /// AVPlayer's own cautious choice, so a slow stretch on a remote
    /// connection drains the buffer before it reaches the screen. The
    /// server keeps packaging a stream 90 s past the furthest segment asked
    /// for, so it stays ahead of this.
    static let forwardBufferSeconds: TimeInterval = 60

    private func open(part index: Int, offsetMs: Int64, play: Bool) {
        clearItem()
        part = index
        pendingStart = PendingStart(offsetMs: offsetMs, resume: play)
        // Replace the item at rest so it cannot play from zero before the initial seek.
        player.pause()
        let item = AVPlayerItem(url: parts[index])
        if test?.mode != .native {
            item.preferredForwardBufferDuration = Self.forwardBufferSeconds
            item.textStyleRules = textStyleRules
            item.externalMetadata = metadata
            item.audioTimePitchAlgorithm = pitchAlgorithm
        }
        test?.watch(item)
        itemObservation = item.observe(\.status, options: [.new]) { [weak self] item, _ in
            DispatchQueue.main.async { self?.statusChanged(item) }
        }
        let center = NotificationCenter.default
        notifications = [
            center.addObserver(forName: AVPlayerItem.didPlayToEndTimeNotification, object: item, queue: .main) { [weak self] note in
                guard let self, let item = note.object as? AVPlayerItem, item === self.player.currentItem else { return }
                self.partEnded()
            },
            center.addObserver(forName: AVPlayerItem.failedToPlayToEndTimeNotification, object: item, queue: .main) { [weak self] note in
                self?.fail(note.userInfo?[AVPlayerItemFailedToPlayToEndTimeErrorKey] as? Error, in: note.object as? AVPlayerItem)
            },
        ]
        player.replaceCurrentItem(with: item)
    }

    private func clearItem() {
        itemObservation = nil
        pendingStart = nil
        notifications.forEach(NotificationCenter.default.removeObserver)
        notifications = []
    }

    private func statusChanged(_ item: AVPlayerItem) {
        guard item === player.currentItem, itemObservation != nil, let pendingStart else { return }
        switch item.status {
        case .readyToPlay:
            itemObservation = nil
            if test?.mode == .prepare {
                selectSubtitle(in: item)
                selectAudio(in: item) { [weak self, weak item] in
                    guard let self, let item, item === self.player.currentItem, self.pendingStart != nil else { return }
                    self.finishPositioning()
                }
                return
            }
            if test?.mode != .native {
                selectSubtitle(in: item)
                selectAudio(in: item)
            }
            if pendingStart.offsetMs > 0 {
                seek(item, to: pendingStart.offsetMs)
            } else {
                finishPositioning()
            }
        case .failed:
            fail(item.error, in: item)
        default:
            break
        }
    }

    private func seek(_ item: AVPlayerItem, to ms: Int64) {
        // A completed seek can still be waiting on the main queue when the next one starts.
        seekSequence += 1
        let sequence = seekSequence
        player.seek(to: time(ms), toleranceBefore: .zero, toleranceAfter: .zero) { [weak self, weak item] finished in
            guard finished else { return }
            DispatchQueue.main.async {
                guard let self, let item, item === self.player.currentItem, sequence == self.seekSequence else { return }
                self.finishPositioning()
            }
        }
    }

    /// Honor a play request made while positioning, including during a paused reconnect.
    private func finishPositioning() {
        let resume = pendingStart?.resume == true
        pendingStart = nil
        if resume { player.play() }
        if reportedReady {
            events?.onSeeked()
        } else {
            reportedReady = true
            events?.onReady()
        }
    }

    private func partEnded() {
        if part + 1 < parts.count {
            open(part: part + 1, offsetMs: 0, play: true)
        } else {
            events?.onEnded()
        }
    }

    private func timeControlChanged(_ status: AVPlayer.TimeControlStatus) {
        test?.sample("timeControl=\(status.rawValue)")
        guard reportedReady, pendingStart == nil, let events else { return }
        switch status {
        case .playing:
            events.onPlay()
            events.onPlaying()
        case .waitingToPlayAtSpecifiedRate:
            guard player.reasonForWaitingToPlay != .noItemToPlay else { return }
            events.onPlay()
            events.onWaiting()
        case .paused:
            events.onPause()
        @unknown default:
            break
        }
    }

    // MARK: Failure

    /// Media failed: once per load, in the fallback request's codes.
    private func fail(_ error: Error?, in item: AVPlayerItem?) {
        guard let item, item === player.currentItem, !failed, let events else { return }
        failed = true
        let ns = error as NSError?
        let logged = item.errorLog()?.events.map { NSError(domain: $0.errorDomain, code: $0.errorStatusCode) } ?? []
        events.onFailure(failure: PlayerError(code: Self.failureCode(ns, logged: logged), detail: Self.detail(ns)))
    }

    /// The item's error, and the errors it logged on the way, as the
    /// fallback request's codes. A 500 is the server's answer that the
    /// transcode failed, which loading the same play again would get again,
    /// so it's the media's failure and not the network's. AVPlayer retries a
    /// segment's 500 for about 30 seconds, logging each, then fails with
    /// "resource unavailable" over it; a playlist's fails the item at once,
    /// with the 500 underneath.
    static func failureCode(_ error: NSError?, logged: [NSError]) -> String {
        let chain = error.map { Array(sequence(first: $0) { $0.userInfo[NSUnderlyingErrorKey] as? NSError }) } ?? []
        return (logged + chain).contains(where: isServerError) ? "mediaSourceError" : failureCode(error)
    }

    /// CoreMedia's code for an HTTP 500 answer; 502 to 504 are -16848 to -16850.
    private static func isServerError(_ error: NSError) -> Bool {
        error.domain == "CoreMediaErrorDomain" && error.code == -16847
    }

    private static func failureCode(_ error: NSError?) -> String {
        guard let error else { return "mediaSourceError" }
        if error.domain == NSURLErrorDomain { return "networkError" }
        if error.domain == AVFoundationErrorDomain, let code = AVError.Code(rawValue: error.code) {
            switch code {
            case .decoderNotFound, .decodeFailed, .decoderTemporarilyUnavailable: return "mediaDecodeError"
            case .fileFormatNotRecognized, .failedToParse: return "unsupported"
            default: break
            }
        }
        if let underlying = error.userInfo[NSUnderlyingErrorKey] as? NSError { return failureCode(underlying) }
        return "mediaSourceError"
    }

    /// The player's own words for the server log: each error's domain, code and description, outermost first.
    private static func detail(_ error: NSError?) -> String {
        var lines: [String] = []
        var next = error
        while let error = next {
            lines.append("\(error.domain) \(error.code): \(error.localizedDescription)")
            next = error.userInfo[NSUnderlyingErrorKey] as? NSError
        }
        return lines.isEmpty ? "AVPlayerItem failed without an error" : lines.joined(separator: " / ")
    }

    // MARK: Tracks

    /// Selects the subtitle as the controller last said: the stream's
    /// rendition at its position among the play's streamed subtitles, as the
    /// playlist lists them in the same order, since AVPlayer doesn't say a
    /// rendition's ID; a text track of the file by its stream index; or none.
    private func selectSubtitle(in item: AVPlayerItem) {
        guard test?.mode != .native else { return }
        Task { @MainActor [weak self] in
            let wanted = self?.subtitle
            guard let group = try? await item.asset.loadMediaSelectionGroup(for: .legible) else { return }
            var option: AVMediaSelectionOption?
            switch wanted.map({ onEnum(of: $0) }) {
            case let .stream(stream):
                let renditions = group.options.filter { $0.mediaType == .subtitle }
                option = renditions.indices.contains(Int(stream.position)) ? renditions[Int(stream.position)] : nil
            case let .file(file):
                // AVFoundation adds a forced-only option beside each of a file's subtitle tracks.
                let options = group.options.filter { !$0.hasMediaCharacteristic(.containsOnlyForcedSubtitles) }
                option = await Self.option(of: options, in: item.asset, index: Int(file.index), types: Self.legible)
            default:
                option = nil
            }
            // A later choice selects its own.
            guard let self, item === self.player.currentItem, self.subtitle as AnyObject? === wanted as AnyObject? else { return }
            item.select(option, in: group)
        }
    }

    /// Plays the file's audio track the controller chose, by its stream
    /// index: that option of the file's audio alternatives, or where its
    /// audio tracks aren't alternatives, which AVPlayer would play together,
    /// that track alone.
    private func selectAudio(in item: AVPlayerItem, completion: (() -> Void)? = nil) {
        guard test?.mode != .native else { return }
        Task { @MainActor [weak self] in
            defer { completion?() }
            guard let index = self?.audioIndex else { return }
            let group = try? await item.asset.loadMediaSelectionGroup(for: .audible)
            var option: AVMediaSelectionOption?
            if let group { option = await Self.option(of: group.options, in: item.asset, index: index, types: [.audio]) }
            let tracks = (try? await item.asset.load(.tracks)) ?? []
            guard let self, item === self.player.currentItem, self.audioIndex == index else { return }
            if let group, let option {
                if let test = self.test {
                    let same = item.currentMediaSelection.selectedMediaOption(in: group) == option
                    let skip = same && test.mode == .skip
                    test.sample("selectAudio same=\(same) skip=\(skip)")
                    if skip { return }
                }
                item.select(option, in: group)
            } else if tracks.indices.contains(index) {
                let chosen = tracks[index].trackID
                for track in item.tracks where track.assetTrack?.mediaType == .audio {
                    let enable = track.assetTrack?.trackID == chosen
                    if let test = self.test {
                        let same = track.isEnabled == enable
                        let skip = same && test.mode == .skip
                        test.sample("enableAudio same=\(same) skip=\(skip)")
                        if skip { continue }
                    }
                    track.isEnabled = enable
                }
            }
        }
    }

    /// Which of the file's audio tracks, in its order, [item] has selected,
    /// as the system's own menu may choose it; nil for a stream, or none.
    func selectedAudioPosition(in item: AVPlayerItem) async -> Int? {
        guard timeline != nil,
              let group = try? await item.asset.loadMediaSelectionGroup(for: .audible),
              item === player.currentItem,
              let option = item.currentMediaSelection.selectedMediaOption(in: group)
        else { return nil }
        return group.options.filter { $0.mediaType == .audio }.firstIndex(of: option)
    }

    private static let legible: Set<AVMediaType> = [.subtitle, .text, .closedCaption]

    /// The option of a group's [options] that plays the file's track at
    /// stream [index]: the asset lists the file's tracks in their order, and
    /// the options are its tracks of [types] in the same order.
    private static func option(of options: [AVMediaSelectionOption], in asset: AVAsset, index: Int, types: Set<AVMediaType>) async -> AVMediaSelectionOption? {
        guard let tracks = try? await asset.load(.tracks), tracks.indices.contains(index), types.contains(tracks[index].mediaType) else { return nil }
        let position = tracks[..<index].filter { types.contains($0.mediaType) }.count
        let options = options.filter { types.contains($0.mediaType) }
        return options.indices.contains(position) ? options[position] : nil
    }

    private var textStyleRules: [AVTextStyleRule] {
        var attributes: [String: Any] = [
            kCMTextMarkupAttribute_RelativeFontSize as String: subtitleStyle.size.relativeFontSize,
        ]
        switch subtitleStyle.background {
        case .box:
            attributes[kCMTextMarkupAttribute_CharacterBackgroundColorARGB as String] = [0.75, 0, 0, 0]
        case .shadow:
            attributes[kCMTextMarkupAttribute_CharacterEdgeStyle as String] = kCMTextMarkupCharacterEdgeStyle_DropShadow as String
        case .none:
            attributes[kCMTextMarkupAttribute_CharacterEdgeStyle as String] = kCMTextMarkupCharacterEdgeStyle_None as String
        }
        return AVTextStyleRule(textMarkupAttributes: attributes).map { [$0] } ?? []
    }

    /// A media URL the play names, resolved by the core against the server's API root, or a download's file.
    func mediaURL(_ relative: String) -> URL {
        if relative.hasPrefix("file://"), let file = URL(string: relative) { return file }
        return URL(string: mediaUrl(relative)) ?? URL(fileURLWithPath: "/")
    }

    private func time(_ ms: Int64) -> CMTime {
        CMTime(value: ms, timescale: 1000)
    }
}

private extension SubtitleSize {
    /// Percent of AVPlayer's default size.
    var relativeFontSize: Int {
        switch self {
        case .small: 80
        case .medium: 100
        case .large: 130
        }
    }
}

/// How the stream's plain text subtitles look: this device's size and background.
struct SubtitleStyle: Equatable {
    var size: SubtitleSize
    var background: SubtitleBackground
}
