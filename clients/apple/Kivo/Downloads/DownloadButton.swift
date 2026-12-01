import KivoCore
import KivoUI
import SwiftUI

/// A detail page's Download button, round beside My List and
/// Watched. A tap downloads at the download quality setting; a video's
/// long press lists every quality with its size, "1080p · 8 Mb/s" over
/// "~3.6 GB", exact where the original goes as it is, the setting's
/// checked; a book downloads its original. Once asked for, it shows where
/// the download is: a dashed ring while the server is asked, and taps wait
/// for its answer, then a ring while it comes, a check when it's ready, a
/// warning when it failed, and its menu says so, with Pause or Resume
/// while it comes, Retry when it failed, and Remove Download.
struct DownloadButton: View {
    let work: WorkSummary
    /// The work with the version and tracks chosen on its page.
    let choice: PlayChoice
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @State private var estimate: DownloadEstimate?
    @State private var problem: String?

    var body: some View {
        Group {
            if let item = server.download(of: work.id) {
                Menu {
                    Text(DownloadWords.line(item, display: server.display))
                    if item.status is DownloadStatusFailed {
                        Button {
                            start { try await $0.retry(id: item.id) }
                        } label: {
                            Label(String(localized: "Retry"), systemImage: "arrow.clockwise")
                        }
                    } else if item.status is DownloadStatusPaused {
                        Button {
                            change { try await $0.resume(id: item.id) }
                        } label: {
                            Label(String(localized: "Resume download"), systemImage: "arrow.down.circle")
                        }
                    } else if item.status is DownloadStatusDownloading || item.status is DownloadStatusWaiting {
                        Button {
                            change { try await $0.pause(id: item.id) }
                        } label: {
                            Label(String(localized: "Pause download"), systemImage: "pause.circle")
                        }
                    }
                    Button(role: .destructive) {
                        change { try await $0.delete(id: item.id) }
                    } label: {
                        Label(String(localized: "Remove download"), systemImage: "trash")
                    }
                } label: {
                    DownloadGlyph(item: item)
                }
            } else if server.asking.contains(work.id) {
                Button {} label: {
                    DownloadGlyph(item: nil, asking: true)
                }
            } else if let estimate, !estimate.playable {
                Button {
                    problem = estimate.reason.map { server.display.reason(code: $0) } ?? String(localized: "This can't be downloaded to this device.")
                } label: {
                    DownloadGlyph(item: nil)
                }
            } else if work.book != nil {
                Button {
                    download(nil)
                } label: {
                    DownloadGlyph(item: nil)
                }
            } else {
                Menu {
                    Section(String(localized: "Download")) {
                        ForEach(estimate?.options ?? [], id: \.quality) { option in
                            optionToggle(option)
                        }
                        if estimate == nil {
                            Text("Loading…")
                        }
                    }
                } label: {
                    DownloadGlyph(item: nil)
                } primaryAction: {
                    download(nil)
                }
            }
        }
        .buttonStyle(.bordered)
        .buttonBorderShape(.circle)
        .tint(palette.text)
        .accessibilityIdentifier("download")
        .task(id: choice) {
            // Without an estimate the menu goes on working out the sizes.
            estimate = try? await server.session.downloads?.estimates(choices: [choice]).first
        }
        .alert(problem ?? "", isPresented: Binding(get: { problem != nil }, set: { if !$0 { problem = nil } })) {
            Button(String(localized: "OK"), role: .cancel) {}
        }
    }

    /// A toggle, for the setting's checkmark; either way it downloads.
    private func optionToggle(_ option: DownloadOption) -> some View {
        let quality: DownloadQuality? = DownloadQuality.allCases.first { $0.value == option.quality }
        let isSetting: Bool = option.quality == server.app.settings?.downloadQuality.value
        let name: String = DownloadQuality.companion.parseOrNull(value: option.quality).map { server.display.downloadQuality(quality: $0) } ?? option.quality
        return Toggle(name, isOn: Binding(get: { isSetting }, set: { _ in download(quality) }))
        .accessibilityIdentifier("download-\(option.quality)")
    }

    /// Downloads at [quality], or the setting's when nil.
    private func download(_ quality: DownloadQuality?) {
        // A book has no tracks to choose.
        let wanted = work.book == nil ? choice : PlayChoice(workId: work.id, versionId: choice.versionId)
        start { try await $0.download(choice: wanted, quality: quality) }
    }

    /// Asks for a download, or for a failed one again, saying why it couldn't start.
    private func start(_ asking: @escaping (SessionDownloads) async throws -> DownloadStart) {
        act { [display = server.display] in display.downloadProblem(start: try await asking($0)) }
    }

    /// Changes a download, saying why when it fails.
    private func change(_ making: @escaping (SessionDownloads) async throws -> Done<KotlinUnit>) {
        act { try await making($0).problemOrNull()?.sentence }
    }

    /// Runs [action], showing the problem it words, when there's one.
    private func act(_ action: @escaping (SessionDownloads) async throws -> String?) {
        guard let downloads = server.session.downloads else { return }
        Haptics.success()
        Task {
            if let sentence = try? await action(downloads) { problem = sentence }
        }
    }
}

/// The button's glyph: an arrow to download, a dashed ring while it's
/// asked for, a ring filling with how much
/// of the whole job is done (dashed while the server has it, an arrow in
/// it while paused), a check when it's ready, a warning when it failed.
private struct DownloadGlyph: View {
    let item: DownloadItem?
    var asking = false
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Group {
            switch item.map({ onEnum(of: $0.status) }) {
            case nil where asking:
                DownloadRing(value: 0, dashed: true)
                    .padding(2)
                    .accessibilityLabel(Text("Waiting on the server"))
            case nil:
                Image(systemName: "arrow.down.circle")
                    .accessibilityLabel(Text("Download"))
            case .ready:
                Image(systemName: "arrow.down.circle.fill")
                    .accessibilityLabel(Text("Downloaded"))
            case .failed:
                Image(systemName: "exclamationmark.circle")
                    .foregroundStyle(palette.danger)
                    .accessibilityLabel(Text("Download failed"))
            case .downloading:
                DownloadRing(value: done, center: "stop.fill")
                    .padding(2)
                    .accessibilityLabel(Text("Downloading"))
            case .waiting:
                DownloadRing(value: done, center: "stop.fill")
                    .padding(2)
                    .accessibilityLabel(Text("Waiting to download"))
            case .paused:
                DownloadRing(value: done, center: "arrow.down")
                    .padding(2)
                    .accessibilityLabel(Text("Download paused"))
            case .converting:
                DownloadRing(value: done, dashed: true)
                    .padding(2)
                    .accessibilityLabel(Text("Preparing on the server"))
            case .queued:
                DownloadRing(value: 0, dashed: true)
                    .padding(2)
                    .accessibilityLabel(Text("Waiting on the server"))
            }
        }
        .roundButtonSymbol()
        .contentTransition(.symbolEffect(.replace))
    }

    /// The ring's fill: the same share of the whole job as the badge's percent.
    private var done: Double { Double(item?.done?.intValue ?? 0) / 100 }
}

/// A download's progress as a ring filling from the top, dashed while the
/// server has it, with a small symbol in its centre.
struct DownloadRing: View {
    let value: Double
    var dashed = false
    var center: String?
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        ZStack {
            Circle()
                .stroke(palette.textMuted.opacity(0.4), style: StrokeStyle(lineWidth: 2.5, dash: dashed ? [3, 3] : []))
            Circle()
                .trim(from: 0, to: max(0.02, value))
                .stroke(palette.accent, style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
                .rotationEffect(.degrees(-90))
            if let center {
                Image(systemName: center).font(.system(size: 8, weight: .bold))
            }
        }
    }
}

/// Under a detail page's actions, once a download is asked for: a small
/// "Downloaded" when it's ready, else where it is, "Downloading · 42%".
struct DownloadBadge: View {
    let workId: String
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        if let item = server.download(of: workId) {
            Label {
                Text(DownloadWords.badge(item))
                    .monospacedDigit()
            } icon: {
                Image(systemName: item.status is DownloadStatusReady ? "arrow.down.circle.fill" : "arrow.down.circle")
            }
            .font(.footnote.weight(.medium))
            .foregroundStyle(item.status is DownloadStatusFailed ? palette.danger : palette.textMuted)
            .padding(.horizontal, KivoTokens.spacing * 2.5)
            .padding(.vertical, KivoTokens.spacing)
            .background(palette.surfaceRaised, in: Capsule())
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("download-badge")
        }
    }
}
