import Foundation
import KivoCore

/// A line of Stream info: the play's method, each track's method with
/// what it was and became, and why for every line that isn't direct; the
/// subtitle showing, the delivery and the bitrate, from the core's facts.
struct StreamInfoRow: Identifiable {
    let label: String
    let value: String
    var why: String?
    /// A line under the row that isn't a reason: how a download holds its subtitle.
    var note: String?
    var id: String { label }

    /// Stream info's rows for [facts].
    static func rows(_ facts: StreamFacts) -> [StreamInfoRow] {
        var rows = [
            StreamInfoRow(label: String(localized: "Playback"), value: facts.method),
            StreamInfoRow(label: String(localized: "Source"), value: sourceValue(facts)),
        ]
        if let container = facts.container {
            rows.append(StreamInfoRow(
                label: String(localized: "Container"),
                value: String(localized: "\(container.name) → HLS stream"),
                why: container.unsupported ? String(localized: "This device can't play \(container.name) files.") : nil
            ))
        }
        for track in facts.tracks {
            rows.append(StreamInfoRow(
                label: track.type == .video ? String(localized: "Video") : String(localized: "Audio"),
                value: track.summary,
                why: why(track.reason)
            ))
        }
        if let subtitle = facts.subtitle {
            // A download's subtitle is as the server prepared it; the streaming reason doesn't apply.
            rows.append(StreamInfoRow(
                label: String(localized: "Subtitles"),
                value: subtitle.summary,
                why: why(subtitle.reason),
                note: facts.offline ? downloadedNote(subtitle.delivery) : nil
            ))
        } else {
            rows.append(StreamInfoRow(label: String(localized: "Subtitles"), value: String(localized: "Off")))
        }
        if let quality = facts.quality {
            let cap = Display.app.bitrate(bps: quality.capBps)
            rows.append(StreamInfoRow(
                label: String(localized: "Quality"),
                value: quality.originalUnderBps.map {
                    String(localized: "Original: the file (\(Display.app.bitrate(bps: $0.int64Value))) is under your \(cap) limit")
                } ?? String(localized: "Limited to \(cap)")
            ))
        }
        rows.append(StreamInfoRow(
            label: String(localized: "Delivery"),
            value: [
                facts.delivery.map { $0 == .stream ? "HLS" : String(localized: "File") },
                facts.local ? String(localized: "Local") : String(localized: "Remote"),
            ].compactMap { $0 }.joined(separator: " · ")
        ))
        if let client = facts.client {
            rows.append(StreamInfoRow(label: String(localized: "Client"), value: client))
        }
        if let bitrate = facts.bitrateBps {
            rows.append(StreamInfoRow(label: String(localized: "Bitrate"), value: Display.app.bitrate(bps: bitrate.int64Value)))
        }
        return rows
    }

    /// The capability a file failed: "maxLevel 5.1; this device: 4.1".
    static func words(_ mismatch: CapabilityMismatch) -> String {
        guard let declared = mismatch.declared else { return "\(mismatch.field) \(mismatch.actual)" }
        return String(localized: "\(mismatch.field) \(mismatch.actual); this device: \(declared)")
    }

    /// "Server" when streaming; a download's "Downloaded", or "Downloaded (converted from HEVC 1080p)".
    private static func sourceValue(_ facts: StreamFacts) -> String {
        guard facts.offline else { return String(localized: "Server") }
        guard let from = facts.convertedFrom else { return String(localized: "Downloaded") }
        return String(localized: "Downloaded (converted from \(from))")
    }

    /// How a download holds its subtitle: burned into the conversion, a text track of its file, or a file beside it.
    private static func downloadedNote(_ delivery: TrackDelivery?) -> String {
        switch delivery {
        case .burn: String(localized: "Burned in at download")
        case .file: String(localized: "A text track in the downloaded file")
        default: String(localized: "A subtitle file downloaded with it")
        }
    }

    /// Why a track isn't as the file has it, with the capability it failed.
    private static func why(_ reason: StreamReason?) -> String? {
        guard let reason else { return nil }
        guard let mismatch = reason.mismatch else { return reason.text }
        return "\(reason.text) (\(words(mismatch)))"
    }
}
