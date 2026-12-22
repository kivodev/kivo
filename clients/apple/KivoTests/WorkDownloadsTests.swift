import KivoCore
import Observation
import XCTest
@testable import Kivo

/// What shows one work's download is drawn again only for that work: a menu
/// drawn again with every other download's progress loses taps.
@MainActor
final class WorkDownloadsTests: XCTestCase {
    private func item(_ workId: String, _ status: any DownloadStatus) -> DownloadItem {
        DownloadItem(
            id: "d-\(workId)", workId: workId, versionId: "v1", title: workId, kind: .movie,
            seriesId: nil, seriesTitle: nil, season: nil, episode: nil,
            authors: nil, quality: .high, durationMs: nil, sizeBytes: 100, sizeExact: true,
            prepared: false, status: status, artworkPath: nil, posterPath: nil, createdAtMs: 0
        )
    }

    private func downloading(_ bytes: Int64) -> any DownloadStatus {
        DownloadStatusDownloading(receivedBytes: bytes, totalBytes: 100, bytesPerSecond: 0)
    }

    /// Whether [read]'s answer is told as changed by [change].
    private func changes(_ read: () -> Void, by change: () -> Void) -> Bool {
        final class Flag: @unchecked Sendable { var set = false }
        let flag = Flag()
        withObservationTracking(read) { flag.set = true }
        change()
        return flag.set
    }

    func testProgressReachesItsOwnWorkOnly() {
        let downloads = WorkDownloads()
        downloads.take([item("a", downloading(1)), item("b", downloading(1))])
        let second = [item("a", downloading(2)), item("b", downloading(1))]
        XCTAssertFalse(changes({ _ = downloads["b"]?.item }, by: { downloads.take(second) }))
        let third = [item("a", downloading(3)), item("b", downloading(1))]
        XCTAssertTrue(changes({ _ = downloads["a"]?.item }, by: { downloads.take(third) }))
    }

    func testWhetherAWorkHasOneIgnoresProgress() {
        let downloads = WorkDownloads()
        downloads.take([item("a", downloading(1))])
        let more = [item("a", downloading(2))]
        XCTAssertFalse(changes({ _ = downloads["a"] != nil }, by: { downloads.take(more) }))
        XCTAssertTrue(changes({ _ = downloads["a"] != nil }, by: { downloads.take([]) }))
        XCTAssertNil(downloads["a"])
    }

    func testAFinishedDownloadIsReady() {
        let downloads = WorkDownloads()
        downloads.take([item("a", downloading(1))])
        XCTAssertNil(downloads["a"]?.ready)
        downloads.take([item("a", DownloadStatusReady.shared)])
        XCTAssertEqual(downloads["a"]?.ready?.workId, "a")
    }
}
