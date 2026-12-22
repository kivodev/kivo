import KivoCore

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

    /// What plays, by language: "English · Subtitles off", "Japanese ·
    /// English subtitles", with the version first where there's more than
    /// one: "4K · English commentary · Subtitles off".
    var words: String {
        let audio = (audio.first { $0.id == audioId } ?? audio.first).map { track in
            track.commentary?.boolValue == true ? String(localized: "\(track.languageName) commentary") : track.languageName
        }
        let subtitle = subtitles.first { $0.id == subtitleId }.map { String(localized: "\($0.languageName) subtitles") }
        return [work.versionWords(version: version), audio, subtitle ?? String(localized: "Subtitles off")]
            .compactMap { $0 }
            .joined(separator: " · ")
    }

    /// Whether the show remembers a choice of this [kind], "audio" or "subtitle".
    func remembers(_ kind: String) -> Bool {
        work.savedSeriesTracks?.contains(kind) == true
    }
}
