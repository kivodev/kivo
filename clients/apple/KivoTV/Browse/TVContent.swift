import KivoCore

/// Apple TV shows video. Settings still save the full order, including hidden libraries and rows.
enum TVContent {
    static let workKinds: [WorkKind] = [.movie, .series, .episode, .season, .video, .extra]

    static func shows(_ work: WorkSummary) -> Bool {
        workKinds.contains(work.kind)
    }

    static func showsLibrary(_ kind: LibraryKind) -> Bool {
        kind != .audiobooks
    }

    static func showsRow(_ kind: HomeRowKind, library: LibraryRef?) -> Bool {
        if let library, !showsLibrary(library.kind) { return false }
        return [HomeRowKind.continueWatching, .recentlyAdded, .list].contains(kind)
    }

    static func showsSearchCategory(_ category: SearchCategory) -> Bool {
        category != .books
    }
}
