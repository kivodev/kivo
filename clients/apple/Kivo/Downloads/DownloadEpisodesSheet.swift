import KivoCore
import KivoUI
import SwiftUI

/// Downloads a season's or a series' episodes at the chosen quality.
struct DownloadEpisodesSheet: View {
    let title: String
    let seasonIds: [String]
    @Environment(ServerModel.self) private var server
    @Environment(\.dismiss) private var dismiss
    @Environment(\.kivoPalette) private var palette
    @State private var plan: EpisodePlan?
    @State private var selection: (plan: EpisodePlan, quality: DownloadQuality)?
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            List {
                if selection != nil {
                    ProgressView("Starting downloads…").frame(maxWidth: .infinity)
                } else if let plan {
                    if plan.count == 0 || plan.options.isEmpty {
                        Section {
                            Group {
                                if !plan.hasPlayable {
                                    Text("No episodes can be downloaded to this device.")
                                } else if plan.count == 0 {
                                    Text("All available episodes are already downloaded or queued.")
                                } else {
                                    Text("These episodes have no download quality in common.")
                                }
                            }
                            .foregroundStyle(palette.textMuted)
                        }
                    } else {
                        Section {
                            ForEach(plan.options, id: \.quality) { option in
                                Button {
                                    guard selection == nil else { return }
                                    selection = (plan, option.quality)
                                } label: {
                                    HStack {
                                        Text(Display.app.downloadQuality(quality: option.quality))
                                            .foregroundStyle(palette.text)
                                        Spacer()
                                        if option.sizeBytes > 0 {
                                            let size = Display.app.size(bytes: option.sizeBytes)
                                            Text(option.asIs ? size : String(localized: "About \(size)"))
                                                .foregroundStyle(palette.textMuted)
                                        }
                                        if option.quality == server.app.settings?.downloadQuality {
                                            Image(systemName: "checkmark").foregroundStyle(palette.accent)
                                        }
                                    }
                                }
                                .accessibilityIdentifier("download-\(option.quality.value)")
                            }
                        } footer: {
                            Text(plan.count == 1 ? String(localized: "1 episode to download.") : String(localized: "\(Int(plan.count)) episodes to download."))
                        }
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
            .navigationTitle(title)
            .toolbarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "Cancel")) { dismiss() }
                }
            }
        }
        .presentationDetents([.medium])
        .task(id: selection?.quality) {
            guard let downloads = server.session.downloads else {
                problem = String(localized: "No episodes can be downloaded to this device.")
                return
            }
            if let selection {
                await download(selection.plan, at: selection.quality, using: downloads)
            } else {
                for await load in downloads.episodePlan(seasonIds: seasonIds) {
                    guard !Task.isCancelled, selection == nil else { return }
                    if let failure = load.problemOrNull() {
                        problem = failure.sentence
                        return
                    }
                    plan = load.getOrNull()
                }
            }
        }
        .problemAlert($problem) { dismiss() }
    }

    private func download(_ plan: EpisodePlan, at quality: DownloadQuality, using downloads: SessionDownloads) async {
        do {
            let result = try await downloads.downloadEpisodes(plan: plan, quality: quality)
            guard !Task.isCancelled else { return }
            if let failure = result.problem {
                let summary = String(localized: "\(result.started) started, \(result.failed) failed, \(result.remaining) remaining.")
                problem = [summary, Display.app.downloadProblem(start: failure)].compactMap { $0 }.joined(separator: " ")
            } else {
                Haptics.success()
                dismiss()
            }
        } catch is CancellationError {
            selection = nil
        } catch {
            guard !Task.isCancelled else { return }
            problem = error.problemSentence
        }
    }
}
