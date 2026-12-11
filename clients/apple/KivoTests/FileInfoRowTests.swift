import KivoCore
import XCTest
@testable import Kivo

/// File info's rows: the file, the version's facts and a line for each
/// track, leaving out what the probe didn't say.
final class FileInfoRowTests: XCTestCase {
    private func facts(files: [FileFact], container: String? = "MKV", bitrate: String? = "30 Mb/s", resolution: String? = "4K · 3840×2160") -> FileFacts {
        FileFacts(
            files: files, container: container, size: "5.1 GB", duration: "2h 46m", bitrate: bitrate, resolution: resolution,
            video: ["HEVC Main 10 4K HDR10"], audio: ["English · TrueHD 7.1 · Default", "English · AC-3 2.0 · Commentary"],
            subtitles: ["English · ASS · Embedded"]
        )
    }

    private let heat = FileFact(name: "Heat (1995).mkv", size: "5.1 GB", duration: "2h 46m")

    func testOneFileInOrder() {
        let rows = FileInfoRow.rows(facts(files: [heat]))
        XCTAssertEqual(rows.map(\.label), ["File", "Container", "Size", "Duration", "Bitrate", "Resolution", "Video", "Audio", "Audio", "Subtitles"])
        XCTAssertEqual(rows.map(\.value), [
            "Heat (1995).mkv", "MKV", "5.1 GB", "2h 46m", "30 Mb/s", "4K · 3840×2160",
            "HEVC Main 10 4K HDR10", "English · TrueHD 7.1 · Default", "English · AC-3 2.0 · Commentary", "English · ASS · Embedded",
        ])
        XCTAssertEqual(rows.map(\.id), Array(0 ..< rows.count))
    }

    func testEachFileOfASplitVersionHasItsOwnSizeAndDuration() {
        let parts = [
            FileFact(name: "CD1.avi", size: "700 MB", duration: "52m"),
            FileFact(name: "CD2.avi", size: "690 MB", duration: "51m"),
        ]
        let rows = FileInfoRow.rows(facts(files: parts))
        XCTAssertEqual(Array(rows.prefix(6)).map { "\($0.label): \($0.value)" }, [
            "File 1: CD1.avi", "Size: 700 MB", "Duration: 52m",
            "File 2: CD2.avi", "Size: 690 MB", "Duration: 51m",
        ])
    }

    func testNoDurationForAFileNotYetProbed() {
        let unprobed = FileFacts(
            files: [FileFact(name: "Heat (1995).mkv", size: "5.1 GB", duration: nil)], container: nil, size: "5.1 GB", duration: nil,
            bitrate: nil, resolution: nil, video: [], audio: [], subtitles: []
        )
        XCTAssertEqual(FileInfoRow.rows(unprobed).map(\.label), ["File", "Size"])
    }

    func testLeavesOutWhatTheProbeDidntSay() {
        let rows = FileInfoRow.rows(facts(files: [heat], container: nil, bitrate: nil, resolution: nil))
        XCTAssertTrue(Set(rows.map(\.label)).isDisjoint(with: ["Container", "Bitrate", "Resolution"]))
    }
}
