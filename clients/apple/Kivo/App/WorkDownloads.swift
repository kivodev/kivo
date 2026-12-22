import KivoCore
import Observation

/// A server's downloads by work. What shows one work's follows that one
/// alone: every download's progress comes several times a second, and a
/// menu drawn again that often loses taps.
@MainActor
@Observable
final class WorkDownloads {
    /// One work's download.
    @MainActor
    @Observable
    final class Entry {
        fileprivate(set) var item: DownloadItem
        /// The download once it's ready to play, which its progress leaves alone.
        fileprivate(set) var ready: DownloadItem?

        fileprivate init(_ item: DownloadItem) {
            self.item = item
            ready = Self.ready(item)
        }

        fileprivate func take(_ item: DownloadItem) {
            if self.item != item { self.item = item }
            let ready = Self.ready(item)
            if self.ready != ready { self.ready = ready }
        }

        private static func ready(_ item: DownloadItem) -> DownloadItem? {
            item.status is DownloadStatusReady ? item : nil
        }
    }

    /// Changes only as a work's download comes or goes.
    private var entries: [String: Entry] = [:]

    subscript(workId: String) -> Entry? { entries[workId] }

    /// Takes the device's downloads, newest first; a work's newest is its own.
    func take(_ items: [DownloadItem]) {
        let newest = Dictionary(items.map { ($0.workId, $0) }, uniquingKeysWith: { first, _ in first })
        for (workId, item) in newest {
            if let entry = entries[workId] {
                entry.take(item)
            } else {
                entries[workId] = Entry(item)
            }
        }
        for workId in entries.keys where newest[workId] == nil {
            entries[workId] = nil
        }
    }
}
