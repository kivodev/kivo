import KivoCore
import KivoUI
import SwiftUI

/// Download preferences and the space used by local copies.
struct DownloadSettingsView: View {
    @Environment(AppModel.self) private var app
    @Environment(ServerModel.self) private var server
    @State private var storage: DownloadStorage?
    @State private var removeMine = false
    @State private var clearDevice = false

    var body: some View {
        SettingsForm(title: String(localized: "Downloads"), device: { settings, save in
            Section {
                Picker(String(localized: "Quality"), selection: save.binding(settings.downloadQuality) { quality in
                    try await app.core.setDownloadQuality(quality: quality)
                }) {
                    ForEach(DownloadQuality.allCases, id: \.self) { quality in
                        Text(Display.app.downloadQuality(quality: quality)).tag(quality)
                    }
                }
                Toggle(String(localized: "Allow cellular downloads"), isOn: save.binding(settings.cellularDownloads) { allowed in
                    try await app.core.setCellularDownloads(allowed: allowed)
                })
            } header: {
                Text(ThisDevice.name)
            }
            if let storage {
                Section("Storage") {
                    LabeledContent("Your downloads", value: Display.app.size(bytes: storage.usedBytes))
                    if storage.hasOtherDownloads {
                        LabeledContent("Other accounts", value: Display.app.size(bytes: storage.otherBytes))
                    }
                    LabeledContent("Available space", value: Display.app.size(bytes: storage.freeBytes))
                }
                Section {
                    if storage.hasDownloads {
                        Button("Remove my downloads", role: .destructive) { removeMine = true }
                            .confirmationDialog("Remove my downloads?", isPresented: $removeMine, titleVisibility: .visible) {
                                Button("Remove my downloads", role: .destructive) {
                                    Task {
                                        server.tell(try? await server.session.downloads?.removeAll())
                                        await refresh()
                                    }
                                }
                            } message: {
                                Text("This removes only your downloads from this device and frees \(Display.app.size(bytes: storage.usedBytes)).")
                            }
                    }
                    if storage.hasOtherDownloads {
                        Button("Clear all downloads on this device", role: .destructive) { clearDevice = true }
                            .modifier(ClearDownloadsDialog(presented: $clearDevice, storage: storage, refresh: refresh))
                    }
                }
            }
        })
        .task(id: server.downloads.map(\.id)) { await refresh() }
    }

    private func refresh() async {
        storage = try? await app.core.downloadStorage()
    }
}

struct ClearDownloadsDialog: ViewModifier {
    @Binding var presented: Bool
    let storage: DownloadStorage
    let refresh: () async -> Void
    @Environment(AppModel.self) private var app
    @State private var failed = false

    func body(content: Content) -> some View {
        content
            .confirmationDialog("Clear all downloads?", isPresented: $presented, titleVisibility: .visible) {
                Button("Clear all downloads", role: .destructive) {
                    Task {
                        let result = try? await app.core.clearDeviceDownloads()
                        failed = result?.problemOrNull() != nil
                        await refresh()
                    }
                }
            } message: {
                Text("This removes downloads for every account on this device and frees \(Display.app.size(bytes: storage.totalBytes)).")
            }
            .alert("Couldn’t clear all downloads", isPresented: $failed) {
                Button("OK", role: .cancel) {}
            }
    }
}

/// Appearance: the theme, and the layout of a show's page in a wide window.
struct AppearanceSettingsView: View {
    @Environment(AppModel.self) private var app
    @AppStorage(AppSettingsKey.episodesBeside) private var episodesBeside = false

    var body: some View {
        @Bindable var app = app
        Form {
            Section {
                Picker(String(localized: "Theme"), selection: $app.theme) {
                    Text("System").tag(Theme.system)
                    Text("Dark").tag(Theme.dark)
                    Text("Light").tag(Theme.light)
                }
            }
            Section {
                Picker(String(localized: "TV Show Layout"), selection: $episodesBeside) {
                    Text("Rows").tag(false)
                    Text("Side by Side").tag(true)
                }
                .accessibilityIdentifier("show-layout")
            } footer: {
                Text("On an open iPhone Duo or an iPad in landscape, Side by Side lists a show's episodes next to its details.")
            }
        }
        .pickerStyle(.navigationLink)
        .scrollContentBackground(.hidden)
        .navigationTitle(String(localized: "Appearance"))
        .navigationBarTitleDisplayMode(.inline)
        .kivoPageBackground()
    }
}
