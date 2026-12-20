import KivoCore
import SwiftUI

/// The detail page's audio or subtitle menu: Automatic first, named after
/// the track a play starts with unless a series choice is saved, then each track by its
/// short name (`pickerName`) with its title under it, and for
/// subtitles that can be searched for, Search subtitles last, which calls
/// [search]. It shows only with more than one track to choose, Off and
/// one, or a search.
struct TrackPicker: View {
    enum Kind { case audio, subtitles }

    let kind: Kind
    let tracks: [Track]
    /// A track's ID, `off`, or nil for Automatic.
    @Binding var selection: String?
    private let effective: String?
    private let saved: Bool
    /// Opens the subtitle search; nil where there's none.
    let search: (() -> Void)?

    init(kind: Kind, work: WorkDetail, version: Version?, selection: Binding<String?>, search: (() -> Void)? = nil) {
        self.kind = kind
        self.search = search
        let audio = kind == .audio
        tracks = version?.tracks.filter { $0.type == (audio ? .audio : .subtitle) } ?? []
        let saved = work.savedSeriesTracks?.contains(audio ? "audio" : "subtitle") == true
        self.saved = saved
        let current = audio ? version?.audioTrackId : (version?.subtitleTrackId ?? SUBTITLES_OFF)
        effective = current
        _selection = Binding(
            get: { selection.wrappedValue ?? (saved ? current : nil) },
            set: { selection.wrappedValue = $0 }
        )
    }

    var shows: Bool {
        saved || (kind == .audio ? tracks.count > 1 : !tracks.isEmpty || search != nil)
    }

    var title: String {
        kind == .audio ? String(localized: "Audio") : String(localized: "Subtitles")
    }

    /// What plays: the track chosen, else the one Automatic plays.
    var value: String {
        name(selection ?? effective) ?? String(localized: "Automatic")
    }

    var detailValue: String {
        selection == nil ? automaticLabel : value
    }

    var body: some View {
        if shows {
            Section {
                Picker(title, selection: $selection) {
                    Text(automaticLabel).tag(String?.none)
                    if kind == .subtitles {
                        Text("Off").tag(String?.some(SUBTITLES_OFF))
                    }
                    ForEach(tracks, id: \.id) { track in
                        Button {} label: {
                            Text(track.pickerName.name)
                            if let note = track.pickerName.note { Text(note).lineLimit(2) }
                        }
                        .tag(String?.some(track.id))
                    }
                }
                .pickerStyle(.inline)
                if let search {
                    Button(String(localized: "Search subtitles…"), systemImage: "magnifyingglass", action: search)
                }
            } header: {
                if saved { Text("Remembered for this show") }
            }
        }
    }

    /// "Automatic (English · 5.1)".
    private var automaticLabel: String {
        if saved { return String(localized: "Automatic") }
        return name(effective).map { String(localized: "Automatic (\($0))") } ?? String(localized: "Automatic")
    }

    private func name(_ id: String?) -> String? {
        if id == SUBTITLES_OFF { return String(localized: "Off") }
        return id.flatMap { id in tracks.first { $0.id == id }?.name }
    }
}
