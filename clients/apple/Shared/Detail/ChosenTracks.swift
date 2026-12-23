import KivoCore
import SwiftUI

/// The version and tracks the next play uses: the ones chosen, else the server's.
struct ChosenTracks {
    let work: WorkDetail
    let version: Version
    let audio: [Track]
    let subtitles: [Track]
    let audioId: String?
    /// A subtitle track's ID, or `SUBTITLES_OFF`.
    let subtitleId: String

    init(work: WorkDetail, version: Version, choice: PlayChoice) {
        self.work = work
        self.version = version
        audio = version.tracks.filter { $0.type == .audio }
        subtitles = version.tracks.filter { $0.type == .subtitle }
        audioId = choice.audioTrackId ?? version.audioTrackId
        subtitleId = choice.subtitleTrackId ?? version.subtitleTrackId ?? SUBTITLES_OFF
    }

    /// Whether the show remembers a choice of this [kind], "audio" or "subtitle".
    func remembers(_ kind: String) -> Bool {
        work.savedSeriesTracks?.contains(kind) == true
    }

    /// "Audio English · Subtitles Off": the version first, with more than
    /// one and unnamed as "4K" says what it is, then the audio's language
    /// and the subtitles', or that they're off. Names are in [muted], what
    /// they're set to in [value].
    func words(muted: Color, value: Color) -> AttributedString {
        let audio = (audio.first { $0.id == audioId } ?? audio.first).map { track in
            track.commentary?.boolValue == true ? String(localized: "\(track.languageName) commentary") : track.languageName
        }
        let subtitle = subtitles.first { $0.id == subtitleId }?.languageName ?? String(localized: "Off")
        let settings: [(name: String?, value: String)] = [
            work.versionWords(version: version).map { (nil, $0) },
            audio.map { (String(localized: "Audio"), $0) },
            (String(localized: "Subtitles"), subtitle),
        ].compactMap { $0 }
        var words = AttributedString()
        for setting in settings {
            var name = AttributedString((words.characters.isEmpty ? "" : " · ") + (setting.name.map { "\($0) " } ?? ""))
            name.foregroundColor = muted
            var chosen = AttributedString(setting.value)
            chosen.foregroundColor = value
            chosen.inlinePresentationIntent = .stronglyEmphasized
            words += name + chosen
        }
        return words
    }
}
