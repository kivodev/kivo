import KivoCore
import KivoUI
import SwiftUI

/// A show in the list: its series poster, its name, and how many episodes
/// are here and their size, or while any is coming one state for the
/// whole show and how much of it is done. At its end, a ring
/// while any is coming, a red warning when one failed, else a chevron;
/// nothing while editing.
struct ShowRow: View {
    let episodes: [DownloadItem]
    let editing: Bool
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let title = episodes.first?.seriesTitle ?? ""
        HStack(spacing: KivoTokens.spacing * 2) {
            HStack(spacing: KivoTokens.spacing * 3) {
                LocalArtwork(path: episodes.lazy.compactMap(\.posterPath).first ?? episodes.first?.artworkPath, title: title)
                    .frame(width: 56, height: 84)
                DownloadText(
                    title: title, line: DownloadWords.line(show: episodes, display: server.display),
                    failed: episodes.allSatisfy { $0.status is DownloadStatusFailed }
                )
            }
            if !editing {
                ControlSlot {
                    if failed {
                        Image(systemName: "exclamationmark.circle")
                            .font(.title3)
                            .foregroundStyle(palette.danger)
                    } else if let progress = showProgress(episodes: episodes) {
                        DownloadRowRing(progress: progress)
                    } else {
                        Image(systemName: "chevron.right")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(palette.textMuted.opacity(0.6))
                            .frame(maxWidth: .infinity, alignment: .trailing)
                    }
                }
            }
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
        .accessibilityValue(state)
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("download-show")
    }

    private var failed: Bool { episodes.contains { $0.status is DownloadStatusFailed } }

    private var state: String {
        if failed { return String(localized: "Download failed") }
        return episodes.allSatisfy { $0.status is DownloadStatusReady } ? String(localized: "Downloaded") : String(localized: "Downloading")
    }
}

/// A row's title, wrapping rather than cut short, and its line.
private struct DownloadText: View {
    let title: String
    let line: String
    let failed: Bool
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.body.weight(.semibold))
                .foregroundStyle(palette.text)
            Text(line)
                .font(.subheadline)
                .monospacedDigit()
                .foregroundStyle(failed ? palette.danger : palette.textMuted)
                .accessibilityIdentifier("download-state")
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// The end of every row, one size, so rings, buttons and chevrons line up
/// down the list.
private struct ControlSlot<Content: View>: View {
    @ViewBuilder let content: Content

    var body: some View {
        content.frame(width: 36, height: 36)
    }
}

/// A download's progress as a ring filling from the top, with [symbol] in
/// its middle when it's a button: the accent while the server prepares it
/// or it comes here, turning while the server prepares it with no percent
/// yet, and grey while it's in line, waits or is paused.
private struct DownloadRowRing: View {
    let progress: DownloadProgress
    var symbol: String?
    @Environment(\.kivoPalette) private var palette
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let tint = progress.active ? palette.accent : palette.textMuted
        ZStack {
            Circle()
                .stroke(palette.textMuted.opacity(0.3), lineWidth: 2.5)
            if progress.active, progress.fraction == nil {
                TimelineView(.animation(paused: reduceMotion)) { context in
                    Circle()
                        .trim(from: 0, to: 0.25)
                        .stroke(tint, style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
                        .rotationEffect(.degrees(context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1) * 360))
                }
            } else if let fraction = progress.fraction?.doubleValue, fraction > 0 {
                Circle()
                    .trim(from: 0, to: min(fraction, 1))
                    .stroke(tint, style: StrokeStyle(lineWidth: 2.5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
            }
            if let symbol {
                Image(systemName: symbol)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundStyle(palette.text)
            }
        }
        .frame(width: 30, height: 30)
        .animation(.default, value: progress.fraction)
    }
}

/// One download: its artwork, its title, one line of state, and at its end
/// a ring while it's under way, Pause in it while it comes or waits and
/// Resume while it's paused, a round Retry when it failed, and nothing once
/// it's here. On a show's page ([numbered]) an episode's number leads its
/// title. Tapping a ready one plays it from its files. While editing,
/// tapping selects it, and the end hides.
struct DownloadRow: View {
    let item: DownloadItem
    var numbered = false
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @Environment(\.editMode) private var editMode
    @State private var problem: String?

    var body: some View {
        HStack(spacing: KivoTokens.spacing * 2) {
            if editMode?.wrappedValue.isEditing == true {
                content
            } else {
                Button(action: play) { content }
                    .buttonStyle(.plain)
                    .accessibilityValue(state)
                    .accessibilityIdentifier("download")
                control
            }
        }
        .swipeActions(edge: .trailing) {
            Button(role: .destructive) {
                // A download that can't be deleted stays in the list, and the app says why.
                Task { server.tell(try? await server.session.downloads?.delete(id: item.id)) }
            } label: {
                Label(String(localized: "Delete"), systemImage: "trash")
            }
        }
        .alert(problem ?? "", isPresented: Binding(get: { problem != nil }, set: { if !$0 { problem = nil } })) {
            Button(String(localized: "OK"), role: .cancel) {}
        }
    }

    private var content: some View {
        HStack(spacing: KivoTokens.spacing * 3) {
            LocalArtwork(path: item.artworkPath, title: item.title)
                .frame(width: item.kind == .episode ? 96 : 56, height: item.kind == .episode ? 54 : (item.kind == .book ? 56 : 84))
            DownloadText(
                title: DownloadWords.title(item, numbered: numbered), line: DownloadWords.line(item, display: server.display),
                failed: item.status is DownloadStatusFailed
            )
        }
        .contentShape(Rectangle())
    }

    /// What the line doesn't say: that it's here, or that it failed.
    private var state: String {
        switch onEnum(of: item.status) {
        case .ready: DownloadWords.badge(item)
        case .failed: String(localized: "Download failed")
        default: ""
        }
    }

    @ViewBuilder private var control: some View {
        if item.status is DownloadStatusReady {
            EmptyView()
        } else {
            ControlSlot {
                switch onEnum(of: item.status) {
                case .downloading:
                    pause
                case let .waiting(waiting) where waiting.reason != .turn:
                    pause
                case .paused:
                    ring("arrow.down", label: String(localized: "Resume download"), id: "download-resume") {
                        try await server.session.downloads?.resume(id: item.id).problemOrNull()?.sentence
                    }
                case .failed:
                    Button {
                        act { [server] in
                            guard let start = try await server.session.downloads?.retry(id: item.id) else { return nil }
                            return server.display.downloadProblem(start: start)
                        }
                    } label: {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 13, weight: .bold))
                            .foregroundStyle(palette.text)
                            .frame(width: 30, height: 30)
                            .background(palette.textMuted.opacity(0.3), in: Circle())
                            .frame(width: 44, height: 44)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(Text("Retry"))
                    .accessibilityIdentifier("download-retry")
                default:
                    if let progress = item.progress {
                        DownloadRowRing(progress: progress)
                            .accessibilityHidden(true)
                    }
                }
            }
        }
    }

    private var pause: some View {
        ring("pause.fill", label: String(localized: "Pause download"), id: "download-pause") {
            try await server.session.downloads?.pause(id: item.id).problemOrNull()?.sentence
        }
    }

    /// The row's ring as a button, with [symbol] in its middle.
    private func ring(_ symbol: String, label: String, id: String, action: @escaping () async throws -> String?) -> some View {
        Button {
            act(action)
        } label: {
            if let progress = item.progress {
                DownloadRowRing(progress: progress, symbol: symbol)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(label))
        .accessibilityIdentifier(id)
    }

    private func play() {
        guard item.status is DownloadStatusReady else { return }
        if item.kind == .book {
            server.listen(item.workId)
        } else {
            server.player.play(PlayChoice(workId: item.workId), downloadId: item.id)
        }
    }

    /// Runs [action], showing the problem it words, when there's one.
    private func act(_ action: @escaping () async throws -> String?) {
        Task {
            if let sentence = try? await action() { problem = sentence }
        }
    }
}

/// Artwork from a download's file, or the title on a plain tile, filling
/// and clipped to the frame it's given.
struct LocalArtwork: View {
    let path: String?
    let title: String
    @Environment(\.kivoPalette) private var palette
    @State private var image: UIImage?

    var body: some View {
        palette.surfaceRaised
            .overlay {
                if let image {
                    Image(uiImage: image).resizable().scaledToFill()
                } else {
                    Text(title)
                        .font(.caption2)
                        .foregroundStyle(palette.textMuted)
                        .multilineTextAlignment(.center)
                        .padding(4)
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.sm, style: .continuous))
            .task(id: path) {
                guard let path else { return }
                image = await Task.detached { UIImage(contentsOfFile: path) }.value
            }
    }
}
