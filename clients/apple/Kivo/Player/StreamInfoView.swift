import KivoCore
import KivoUI
import SwiftUI

/// Stream info: the play's method, each track's method with
/// what it was and became, and why for every line that isn't direct; the
/// subtitle showing, the delivery and the bitrate. Words come from the
/// shared display tables. It's pushed from Playback settings.
struct StreamInfoView: View {
    let model: any PlayerChoices

    private struct Row: Identifiable {
        let label: String
        let value: String
        var why: String?
        /// A line under the row that isn't a reason: how a download holds its subtitle.
        var note: String?
        var id: String { label }
    }

    var body: some View {
        List(rows) { row in
            VStack(alignment: .leading, spacing: KivoTokens.spacing) {
                LabeledContent(row.label, value: row.value)
                if let why = row.why {
                    Text("Why: \(why)").font(.footnote).foregroundStyle(.secondary)
                }
                if let note = row.note {
                    Text(note).font(.footnote).foregroundStyle(.secondary)
                }
            }
        }
        .navigationTitle(String(localized: "Stream info"))
        .navigationBarTitleDisplayMode(.inline)
    }

    private var rows: [Row] {
        guard let facts = model.streamFacts else { return [] }
        var rows = [
            Row(label: String(localized: "Playback"), value: facts.method),
            Row(label: String(localized: "Source"), value: sourceValue(facts)),
        ]
        if let container = facts.container {
            rows.append(Row(
                label: String(localized: "Container"),
                value: String(localized: "\(container.name) → HLS stream"),
                why: container.unsupported ? String(localized: "This device can't play \(container.name) files.") : nil
            ))
        }
        for track in facts.tracks {
            rows.append(Row(
                label: track.type == .video ? String(localized: "Video") : String(localized: "Audio"),
                value: track.summary,
                why: why(track.reason)
            ))
        }
        if let subtitle = facts.subtitle {
            // A download's subtitle is as the server prepared it; the streaming reason doesn't apply.
            rows.append(Row(
                label: String(localized: "Subtitles"),
                value: subtitle.summary,
                why: why(subtitle.reason),
                note: facts.offline ? downloadedNote(subtitle.delivery) : nil
            ))
        } else {
            rows.append(Row(label: String(localized: "Subtitles"), value: String(localized: "Off")))
        }
        if let quality = facts.quality {
            let cap = Display.app.bitrate(bps: quality.capBps)
            rows.append(Row(
                label: String(localized: "Quality"),
                value: quality.originalUnderBps.map {
                    String(localized: "Original: the file (\(Display.app.bitrate(bps: $0.int64Value))) is under your \(cap) limit")
                } ?? String(localized: "Limited to \(cap)")
            ))
        }
        rows.append(Row(
            label: String(localized: "Delivery"),
            value: [
                facts.delivery.map { $0 == .stream ? "HLS" : String(localized: "File") },
                facts.local ? String(localized: "Local") : String(localized: "Remote"),
            ].compactMap { $0 }.joined(separator: " · ")
        ))
        if let client = facts.client {
            rows.append(Row(label: String(localized: "Client"), value: client))
        }
        if let bitrate = facts.bitrateBps {
            rows.append(Row(label: String(localized: "Bitrate"), value: Display.app.bitrate(bps: bitrate.int64Value)))
        }
        return rows
    }

    /// "Server" when streaming; a download's "Downloaded", or "Downloaded (converted from HEVC 1080p)".
    private func sourceValue(_ facts: StreamFacts) -> String {
        guard facts.offline else { return String(localized: "Server") }
        guard let from = facts.convertedFrom else { return String(localized: "Downloaded") }
        return String(localized: "Downloaded (converted from \(from))")
    }

    /// How a download holds its subtitle: burned into the conversion, a text track of its file, or a file beside it.
    private func downloadedNote(_ delivery: TrackDelivery?) -> String {
        switch delivery {
        case .burn: String(localized: "Burned in at download")
        case .file: String(localized: "A text track in the downloaded file")
        default: String(localized: "A subtitle file downloaded with it")
        }
    }

    /// Why a track isn't as the file has it, with the capability it failed.
    private func why(_ reason: StreamReason?) -> String? {
        guard let reason else { return nil }
        guard let mismatch = reason.mismatch else { return reason.text }
        return "\(reason.text) (\(Self.words(mismatch)))"
    }

    /// The capability a file failed: "maxLevel 5.1; this device: 4.1".
    static func words(_ mismatch: CapabilityMismatch) -> String {
        guard let declared = mismatch.declared else { return "\(mismatch.field) \(mismatch.actual)" }
        return String(localized: "\(mismatch.field) \(mismatch.actual); this device: \(declared)")
    }
}
