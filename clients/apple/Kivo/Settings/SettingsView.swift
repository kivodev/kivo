import KivoCore
import KivoUI
import SwiftUI

struct SettingsView: View {
    @Environment(ServerModel.self) private var server
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        List {
            Section {
                NavigationLink {
                    AccountSettingsView { dismiss() }
                } label: {
                    profile
                }
                .accessibilityIdentifier("account")
            }
            Section {
                NavigationLink { HomeSettingsView() } label: {
                    Label("Home", systemImage: "house")
                }
                NavigationLink { LibrariesSettingsView() } label: {
                    Label("Libraries", systemImage: "square.grid.2x2")
                }
                NavigationLink { PlaybackSettingsView() } label: {
                    Label("Playback", systemImage: "play")
                }
                NavigationLink { AudioSettingsView() } label: {
                    Label("Audio", systemImage: "speaker.wave.2")
                }
                NavigationLink { SubtitleSettingsView() } label: {
                    Label("Subtitles", systemImage: "captions.bubble")
                }
                NavigationLink { DownloadSettingsView() } label: {
                    Label("Downloads", systemImage: "arrow.down.circle")
                }
                NavigationLink { AppearanceSettingsView() } label: {
                    Label("Appearance", systemImage: "circle.lefthalf.filled")
                }
            }
            Section {
                NavigationLink { AboutView() } label: {
                    Label("About", systemImage: "info.circle")
                }
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(String(localized: "Settings"))
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(String(localized: "Done")) { dismiss() }
            }
        }
    }

    /// The user's avatar and name, with the server under them.
    private var profile: some View {
        HStack(spacing: 14) {
            Avatar(initial: server.user?.initial, size: 56)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(server.user?.username ?? "")
                    .font(.title3.weight(.semibold))
                Text(server.serverName)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 4)
    }
}
