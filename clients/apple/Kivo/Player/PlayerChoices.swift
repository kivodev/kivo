import KivoCore
import SwiftUI

/// What Audio & Subtitles, Playback Settings and Stream info show and
/// change: the player's own play, or a cast's on the TV.
@MainActor
protocol PlayerChoices: AnyObject {
    /// The sheet open: Audio & Subtitles, or Playback settings.
    var sheet: PlayerSheet? { get set }
    var options: PlaybackOptions? { get }
    /// The version playing.
    var version: Version? { get }
    /// A download has a fixed quality and version. Its tracks depend on the files on this device.
    var offline: Bool { get }
    var audioTrackId: String? { get }
    var dialogueBoost: DialogueBoost? { get }
    /// The subtitle track showing, or off.
    var subtitle: String { get }
    /// The quality playing.
    var quality: Quality? { get }
    /// The bitrate cap the server sets on the play, when one applies: no quality above it can be chosen.
    var bitrateLimitBps: Int64? { get }
    var speed: Float { get }
    /// What Stream info says of the play; nil before it starts.
    var streamFacts: StreamFacts? { get }
    /// Whether Subtitles offers "Search subtitles…": a video the server
    /// plays, even with no subtitle track, never a download from its files.
    var searchesSubtitles: Bool { get }

    func chooseAudio(_ trackId: String)
    func chooseSubtitle(_ trackId: String)
    func boostDialogue(_ on: Bool)
    func chooseQuality(_ option: QualityOption)
    func chooseVersion(_ versionId: String)
    func setSpeed(_ speed: Float)
    /// The subtitle search's results for the version playing, best first.
    func searchSubtitles() async throws -> [SubtitleResult]
    /// Downloads a result to the server, adds its track to the version and plays on with it.
    func downloadSubtitle(_ result: SubtitleResult) async throws
}

extension PlayerChoices {
    var showsTracks: Bool { options?.hasTrackChoices == true || searchesSubtitles || dialogueBoost != nil }
    var qualities: [QualityOption] { options?.qualities ?? [] }
    var versions: [Version] { options?.versions ?? [] }
}
