import Foundation
import KivoCore
import KivoUI

/// A download's state in words; its sizes, quality and failure are the
/// core's Display's.
@MainActor
enum DownloadWords {
    /// A row's line under its title. While it's under way, its state and
    /// how much of the whole job is done: "Queued", "Preparing · 26%",
    /// "Downloading · 70%", "Waiting for Wi-Fi · 31%", "Offline · 8%",
    /// "Paused · 40%". Once it's here, how long it plays and its size,
    /// "47m · 312 MB", a book's authors in its runtime's place. A failed
    /// one says only why.
    static func line(_ item: DownloadItem, display: Display = .app) -> String {
        if let progress = item.progress { return progress.words }
        if let failed = item.status as? DownloadStatusFailed { return display.downloadFailure(reason: failed.reason) }
        let what = item.kind == .book
            ? item.authors
            : item.durationMs.map(\.int64Value).flatMap { $0 > 0 ? display.runtime(ms: $0) : nil }
        return [what, display.size(bytes: item.sizeBytes)].compactMap { $0 }.joined(separator: " · ")
    }

    /// A row's title: an episode's number leads it on its show's page
    /// ([numbered]), "2. Trouble in Lumpy Space".
    static func title(_ item: DownloadItem, numbered: Bool) -> String {
        guard numbered, let episode = item.episode?.intValue else { return item.title }
        return "\(episode). \(item.title)"
    }

    /// A show's line under its name: "6 episodes · 2.3 GB" once every
    /// episode that hasn't failed is here, else one state for the whole
    /// show and how much of it is done, "Downloading · 47%". When every one
    /// failed, why the first did.
    static func line(show episodes: [DownloadItem], display: Display = .app) -> String {
        if let progress = showProgress(episodes: episodes) { return progress.words }
        let ready = episodes.filter { $0.status is DownloadStatusReady }
        if ready.isEmpty, let failed = episodes.lazy.compactMap({ $0.status as? DownloadStatusFailed }).first {
            return display.downloadFailure(reason: failed.reason)
        }
        let size = display.size(bytes: ready.reduce(Int64(0)) { $0 + $1.sizeBytes })
        return ready.count == 1 ? String(localized: "1 episode · \(size)") : String(localized: "\(ready.count) episodes · \(size)")
    }

    /// The state in short, as a detail page shows it under its actions:
    /// "Downloaded" once it's here, "Download failed", else the line's
    /// words, "Downloading · 42%".
    static func badge(_ item: DownloadItem) -> String {
        if let progress = item.progress { return progress.words }
        if item.status is DownloadStatusFailed { return String(localized: "Download failed") }
        return String(localized: "Downloaded")
    }
}

extension DownloadProgress {
    /// "Downloading · 52%", or "Queued" with no percent.
    var words: String {
        let word = switch stage {
        case .queued: String(localized: "Queued")
        case .preparing: String(localized: "Preparing")
        case .downloading: String(localized: "Downloading")
        case .waitingForWifi: String(localized: "Waiting for Wi-Fi")
        case .waitingForServer: String(localized: "Waiting for server")
        case .offline: String(localized: "Offline")
        case .paused: String(localized: "Paused")
        }
        return percent.map { "\(word) · \($0.intValue)%" } ?? word
    }
}
