import Foundation
import KivoCore

/// A line of File info: the file, the version's container, size, length,
/// bitrate and resolution, and each track in full, from the core's facts.
struct FileInfoRow: Identifiable {
    let label: String
    let value: String
    let id: Int

    /// File info's rows for [facts]; a fact the probe didn't give has no row.
    static func rows(_ facts: FileFacts) -> [FileInfoRow] {
        var lines: [(String, String)] = []
        let several = facts.files.count > 1
        for (n, file) in facts.files.enumerated() {
            lines.append((several ? String(localized: "File \(n + 1)") : String(localized: "File"), file.name))
            // A split version's files each say their own size and length; the version's follow.
            if several {
                lines.append((String(localized: "Size"), file.size))
                if let duration = file.duration { lines.append((String(localized: "Duration"), duration)) }
            }
        }
        if let container = facts.container { lines.append((String(localized: "Container"), container)) }
        lines.append((String(localized: "Size"), facts.size))
        if let duration = facts.duration { lines.append((String(localized: "Duration"), duration)) }
        if let bitrate = facts.bitrate { lines.append((String(localized: "Bitrate"), bitrate)) }
        if let resolution = facts.resolution { lines.append((String(localized: "Resolution"), resolution)) }
        lines += facts.video.map { (String(localized: "Video"), $0) }
        lines += facts.audio.map { (String(localized: "Audio"), $0) }
        lines += facts.subtitles.map { (String(localized: "Subtitles"), $0) }
        return lines.enumerated().map { FileInfoRow(label: $1.0, value: $1.1, id: $0) }
    }
}
