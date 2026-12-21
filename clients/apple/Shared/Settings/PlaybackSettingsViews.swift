import KivoCore
import KivoUI
import SwiftUI

/// Playback preferences for the account, followed by this device’s streaming settings.
struct PlaybackSettingsView: View {
    @Environment(ServerModel.self) private var server

    var body: some View {
        SettingsForm(title: String(localized: "Playback"), account: { playback, save in
            Section {
                Toggle(String(localized: "Play next episode automatically"), isOn: save.binding(playback.autoplayNext) { autoplay in
                    try await server.session.account.setAutoplayNext(autoplay: autoplay)
                })

                Toggle(String(localized: "Remember audio and subtitles"), isOn: save.binding(playback.rememberSeriesTracks) { remember in
                    try await server.session.account.setRememberTracks(remember: remember)
                })
            } footer: {
                Text("Use the same audio and subtitle choices for the next episode of a show.")
            }
        }, device: { settings, save in
            #if os(iOS)
            QualityControls(settings: settings, save: save)
            #elseif os(tvOS)
            Section {
                Toggle(String(localized: "Allow Direct Play"), isOn: save.binding(settings.allowDirectPlay) { allowed in
                    try await server.app.core.setAllowDirectPlay(allowed: allowed)
                })
            } footer: {
                Text("Play compatible files directly. If audio cuts out, turn this off to have the server repackage the video for streaming.")
            }
            #endif
        })
    }
}

/// Audio: the audio language, kept on the server; then the most channels
/// this device is sent, and whether its plays boost dialogue, as the
/// player's switch does.
struct AudioSettingsView: View {
    @Environment(ServerModel.self) private var server
    @Environment(AppModel.self) private var app

    /// Maximum audio channels' choices, each with the channels it keeps;
    /// Auto keeps 0, which the core stores as none.
    static let channelChoices: [(label: String, channels: Int32)] = [
        (String(localized: "Auto"), 0),
        (String(localized: "Stereo"), 2),
        ("5.1", 6),
        ("7.1", 8),
    ]

    var body: some View {
        SettingsForm(title: String(localized: "Audio")) { playback, save in
            Section {
                Picker(String(localized: "Audio language"), selection: save.binding(playback.audioLanguage) { language in
                    try await server.session.account.setAudioLanguage(language: language)
                }) {
                    Text("Original language").tag(String?.none)
                    languageOptions(selected: playback.audioLanguage)
                }
            }
        } device: { settings, save in
            Section {
                Picker(String(localized: "Maximum audio channels"), selection: save.binding(settings.audio.maxChannels?.int32Value ?? 0) { channels in
                    try await app.core.setMaxAudioChannels(channels: channels)
                }) {
                    ForEach(Self.channelChoices, id: \.channels) { choice in
                        Text(choice.label).tag(choice.channels)
                    }
                }
            } header: {
                Text("Output")
            } footer: {
                Text("Audio with more channels is mixed down on the server.")
            }
            Section {
                Toggle(String(localized: "Dialogue boost"), isOn: save.binding(settings.dialogueBoost) { on in
                    try await app.core.setDialogueBoost(on: on)
                })
            } footer: {
                Text("Makes speech clearer and evens out loud scenes in movies and shows. Some audio plays as AAC.")
            }
            #if os(iOS)
            Section {
                Picker(String(localized: "Volume boost"), selection: save.binding(settings.bookVolumeBoost) { boost in
                    try await app.core.setBookVolumeBoost(boost: boost)
                }) {
                    ForEach(VolumeBoost.allCases, id: \.self) { boost in
                        Text(BookWords.volumeBoost(boost)).tag(boost)
                    }
                }
            } header: {
                Text("Audiobooks")
            } footer: {
                Text("Makes quiet passages louder and evens out audiobook volume on this device.")
            }
            #endif
        }
    }
}

/// Subtitles: when subtitles show and in which language, kept on the
/// server; then the size and background of plain text subtitles on this
/// device.
struct SubtitleSettingsView: View {
    @Environment(ServerModel.self) private var server
    @Environment(AppModel.self) private var app

    var body: some View {
        @Bindable var app = app
        SettingsForm(title: String(localized: "Subtitles")) { playback, save in
            Section {
                Picker(String(localized: "Show subtitles"), selection: save.binding(playback.subtitleMode) { mode in
                    try await server.session.account.setSubtitleMode(mode: mode)
                }) {
                    Text("Off").tag(SubtitleMode.none)
                    Text("Only forced").tag(SubtitleMode.forced)
                    Text("Foreign audio only").tag(SubtitleMode.smart)
                    Text("Always").tag(SubtitleMode.always)
                }
                Picker(String(localized: "Subtitle language"), selection: save.binding(playback.subtitleLanguage) { language in
                    try await server.session.account.setSubtitleLanguage(language: language)
                }) {
                    Text("Server default").tag(String?.none)
                    languageOptions(selected: playback.subtitleLanguage)
                }
                .disabled(playback.subtitleMode == SubtitleMode.none)
            }
        } device: { _, _ in
            Section {
                #if os(iOS)
                Text("This is only the beginning.")
                    .font(.system(size: app.subtitleSize == .small ? 15 : app.subtitleSize == .large ? 25 : 19, weight: .medium))
                    .foregroundStyle(.white)
                    .padding(5)
                    .background(app.subtitleBackground == .box ? Color.black.opacity(0.8) : .clear)
                    .shadow(color: app.subtitleBackground == .shadow ? .black : .clear, radius: 2, y: 2)
                    .frame(maxWidth: .infinity, minHeight: 95)
                    .listRowBackground(LinearGradient(colors: [.indigo, .black], startPoint: .topLeading, endPoint: .bottomTrailing))
                    .accessibilityLabel("Subtitle preview")
                #endif
                Picker(String(localized: "Size"), selection: $app.subtitleSize) {
                    Text("Small").tag(SubtitleSize.small)
                    Text("Medium").tag(SubtitleSize.medium)
                    Text("Large").tag(SubtitleSize.large)
                }
                Picker(String(localized: "Background"), selection: $app.subtitleBackground) {
                    Text("None").tag(SubtitleBackground.none)
                    Text("Shadow").tag(SubtitleBackground.shadow)
                    Text("Box").tag(SubtitleBackground.box)
                }
            } header: {
                Text("Appearance")
            } footer: {
                Text("Styled subtitles keep their own look.")
            }
        }
    }
}

/// Quality: the most a play uses on the server's local network and away
/// from it, from Auto, Original and the server's ladder, kept on this
/// device. A stored rung the ladder doesn't have shows as Auto.
#if os(tvOS)
struct QualitySettingsView: View {
    var body: some View {
        SettingsForm(title: String(localized: "Quality"), device: { settings, save in
            QualityControls(settings: settings, save: save)
        })
    }
}
#endif

private struct QualityControls: View {
    let settings: DeviceSettings
    let save: DeviceSave
    @Environment(ServerModel.self) private var server
    @State private var qualities: [QualityOption] = []
    /// The most the server lets this user's remote streams use, if it limits them.
    @State private var cap: Int64?
    @State private var failure: String?

    var body: some View {
        Group {
            if !qualities.isEmpty {
                Section {
                    Picker(String(localized: "Local network quality"), selection: save.binding(shown(settings.localQuality)) { quality in
                        try await server.app.core.setLocalQuality(quality: quality)
                    }) {
                        options
                    }
                    Picker(String(localized: "Remote quality"), selection: save.binding(shown(settings.remoteQuality)) { quality in
                        try await server.app.core.setRemoteQuality(quality: quality)
                    }) {
                        options
                    }
                } header: {
                    Text("Streaming quality")
                } footer: {
                    if let cap {
                        Text("Limited to \(Display.app.bitrate(bps: cap)) by the server.")
                    }
                }
            } else if let failure {
                Section {
                    FailureRow(message: failure) { Task { await load() } }
                } header: {
                    Text("Streaming quality")
                }
            } else {
                Section {
                    ProgressView().frame(maxWidth: .infinity)
                } header: {
                    Text("Streaming quality")
                }
            }
        }
        .task { await load() }
    }

    private var options: some View {
        ForEach(qualities, id: \.self) { option in
            Text(Display.app.quality(option: option, sourceBps: nil)).tag(option.quality)
        }
    }

    /// The stored quality, or Auto when the server's ladder doesn't have it.
    private func shown(_ quality: Quality) -> Quality {
        quality.onLadder(rungs: qualities.compactMap(\.rung))
    }

    private func load() async {
        do {
            async let menu = server.session.playback.qualityMenu()
            async let user = server.session.account.currentUser()
            (qualities, cap) = try await (menu, user.limits.remoteQualityCapBps?.int64Value)
            failure = nil
        } catch {
            failure = error.problemSentence
        }
    }
}

/// The audio and subtitle languages offered: the system's two-letter
/// languages (base languages, as playback compares tracks), named in this
/// locale and sorted by name, with [selected] among them when it isn't one of them.
private func languageOptions(selected: String?) -> some View {
    let languages = Locale.LanguageCode.isoLanguageCodes.map(\.identifier).filter { $0.count == 2 }
    let codes = selected.map { languages.contains($0) ? languages : [$0] + languages } ?? languages
    var names = Set<String>()
    let named = codes
        .map { (code: $0, name: Locale.current.localizedString(forLanguageCode: $0) ?? $0) }
        // Languages the system has a name for, once each, and the one selected.
        .filter { $0.code == selected || $0.name != $0.code && names.insert($0.name).inserted }
        .sorted { $0.name.localizedCompare($1.name) == .orderedAscending }
    return ForEach(named, id: \.code) { language in
        Text(language.name).tag(String?.some(language.code))
    }
}
