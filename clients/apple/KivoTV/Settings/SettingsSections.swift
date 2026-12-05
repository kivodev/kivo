import KivoCore
import KivoUI
import SwiftUI

// What the right panel of Settings shows for each entry of the list. A
// section's first row that the remote can stop on takes [first], so Select
// on the list's entry can move focus there.

/// Account: who's signed in, to which server, then Switch account and
/// Change server, which sign this Apple TV out for a sign-in code or for
/// choosing a server, Link a device, and Sign out. Each sign-out asks first.
struct AccountSection: View {
    let first: FocusState<Bool>.Binding

    private enum Action: Identifiable {
        case switchAccount, changeServer, signOut
        var id: Self { self }
    }

    @Environment(AppModel.self) private var app
    @Environment(ServerModel.self) private var server
    @State private var confirming: Action?

    var body: some View {
        SettingsCard {
            ValueRow(label: server.user?.username ?? "", description: String(localized: "Signed in to \(server.serverName)"))
            ActionRow(label: String(localized: "Switch account")) { confirming = .switchAccount }
                .focused(first)
            ActionRow(label: String(localized: "Change server")) { confirming = .changeServer }
            LinkRow(label: String(localized: "Link a device")) { LinkDeviceView() }
            ActionRow(label: String(localized: "Sign out"), danger: true) { confirming = .signOut }
        }
        .confirmationDialog(title, isPresented: Binding(get: { confirming != nil }, set: { if !$0 { confirming = nil } }), titleVisibility: .visible, presenting: confirming) { action in
            Button(label(action), role: .destructive) {
                if action == .changeServer { app.core.changeServer() }
                Task { await server.signOut() }
            }
            Button(String(localized: "Cancel"), role: .cancel) {}
        } message: { action in
            switch action {
            case .switchAccount: Text("Signs out this Apple TV and shows a sign-in code.")
            case .changeServer: Text("Signs out this Apple TV and looks for servers.")
            case .signOut: EmptyView()
            }
        }
    }

    private var title: String {
        switch confirming {
        case .switchAccount: String(localized: "Switch account?")
        case .changeServer: String(localized: "Change server?")
        case .signOut, nil: ThisDevice.signOutQuestion
        }
    }

    private func label(_ action: Action) -> String {
        switch action {
        case .switchAccount: String(localized: "Switch account")
        case .changeServer: String(localized: "Change server")
        case .signOut: String(localized: "Sign out")
        }
    }
}

/// The user's playback settings once the server has said, or a spinner while it
/// hasn't, or why it couldn't, with Retry, for the sections that show them.
private struct PlaybackGate<Content: View>: View {
    @ViewBuilder let content: (PlaybackPreferences) -> Content
    @Environment(ServerModel.self) private var server
    @Environment(SettingsStore.self) private var store

    var body: some View {
        if let playback = store.user?.playback {
            content(playback)
        } else if let failure = store.loadFailure {
            SettingsCard {
                FailureRow(message: failure) { Task { await store.load(using: server) } }
                    .padding(KivoTokens.spacing * 6)
            }
        } else {
            ProgressView().frame(maxWidth: .infinity).padding(KivoTokens.spacing * 6)
        }
    }
}

/// Playback: whether up next plays the next episode by itself, and whether
/// a show remembers the tracks last chosen, kept on the server, so they
/// follow the user to every device.
struct PlaybackSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @Environment(SettingsStore.self) private var store

    var body: some View {
        PlaybackGate { playback in
            SettingsCard {
                ToggleRow(
                    id: "autoplayNext",
                    label: String(localized: "Play next episode automatically"),
                    isOn: store.account("autoplayNext", playback.autoplayNext) { autoplay in
                        try await server.session.account.setAutoplayNext(autoplay: autoplay)
                    }
                )
                .focused(first)
                ToggleRow(
                    id: "rememberTracks",
                    label: String(localized: "Remember choices per show"),
                    description: String(localized: "Episodes use the tracks last chosen for the show."),
                    isOn: store.account("rememberTracks", playback.rememberTracks) { remember in
                        try await server.session.account.setRememberTracks(remember: remember)
                    }
                )
            }
        }
    }
}

/// Audio: the audio language, kept on the server; then the most channels
/// this device is sent, and whether its plays boost dialogue, as the
/// player's switch does.
struct AudioSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @Environment(AppModel.self) private var app
    @Environment(SettingsStore.self) private var store

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 8) {
            PlaybackGate { playback in
                SettingsCard {
                    ChoiceRow(
                        id: "audioLanguage",
                        label: String(localized: "Audio language"),
                        value: playback.audioLanguage.map(languageName) ?? String(localized: "Original language"),
                        selection: store.account("audioLanguage", playback.audioLanguage) { language in
                            try await server.session.account.setAudioLanguage(language: language)
                        }
                    ) {
                        Text("Original language").tag(String?.none)
                        languageOptions(selected: playback.audioLanguage)
                    }
                    .focused(first)
                }
            }
            if let settings = app.settings {
                SettingsCard {
                    let channels = settings.audio.maxChannels?.int32Value ?? 0
                    ChoiceRow(
                        id: "maxChannels",
                        label: String(localized: "Maximum audio channels"),
                        description: String(localized: "Audio with more channels is mixed down on the server."),
                        device: true,
                        value: AudioSettingsView.channelChoices.first { $0.channels == channels }?.label ?? "",
                        selection: store.device("maxChannels", channels) { channels in
                            try await app.core.setMaxAudioChannels(channels: channels)
                        }
                    ) {
                        ForEach(AudioSettingsView.channelChoices, id: \.channels) { choice in
                            Text(choice.label).tag(choice.channels)
                        }
                    }
                    ToggleRow(
                        id: "dialogueBoost",
                        label: String(localized: "Dialogue boost"),
                        description: String(localized: "Makes speech clearer and evens out loud scenes, playing some audio as AAC."),
                        device: true,
                        isOn: store.device("dialogueBoost", settings.dialogueBoost) { on in
                            try await app.core.setDialogueBoost(on: on)
                        }
                    )
                }
            }
        }
    }
}

/// Subtitles: when subtitles show and in which language, kept on the
/// server; then the size and background of plain text subtitles on this
/// device.
struct SubtitlesSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @Environment(AppModel.self) private var app
    @Environment(SettingsStore.self) private var store

    private static let modes: [(label: String, mode: SubtitleMode)] = [
        (String(localized: "Off"), SubtitleMode.none),
        (String(localized: "Only forced"), SubtitleMode.forced),
        (String(localized: "Foreign audio only"), SubtitleMode.smart),
        (String(localized: "Always"), SubtitleMode.always),
    ]
    private static let sizes: [(label: String, size: SubtitleSize)] = [
        (String(localized: "Small"), .small),
        (String(localized: "Medium"), .medium),
        (String(localized: "Large"), .large),
    ]
    private static let backgrounds: [(label: String, background: SubtitleBackground)] = [
        (String(localized: "None"), SubtitleBackground.none),
        (String(localized: "Shadow"), .shadow),
        (String(localized: "Box"), .box),
    ]

    var body: some View {
        @Bindable var app = app
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 8) {
            PlaybackGate { playback in
                SettingsCard {
                    ChoiceRow(
                        id: "subtitleMode",
                        label: String(localized: "Show subtitles"),
                        value: Self.modes.first { $0.mode == playback.subtitleMode }?.label ?? "",
                        selection: store.account("subtitleMode", playback.subtitleMode) { mode in
                            try await server.session.account.setSubtitleMode(mode: mode)
                        }
                    ) {
                        ForEach(Self.modes, id: \.label) { choice in
                            Text(choice.label).tag(choice.mode)
                        }
                    }
                    .focused(first)
                    ChoiceRow(
                        id: "subtitleLanguage",
                        label: String(localized: "Subtitle language"),
                        value: playback.subtitleLanguage.map(languageName) ?? String(localized: "Server default"),
                        selection: store.account("subtitleLanguage", playback.subtitleLanguage) { language in
                            try await server.session.account.setSubtitleLanguage(language: language)
                        }
                    ) {
                        Text("Server default").tag(String?.none)
                        languageOptions(selected: playback.subtitleLanguage)
                    }
                    .disabled(playback.subtitleMode == SubtitleMode.none)
                }
            }
            SettingsCard(footer: String(localized: "Styled subtitles keep their own look.")) {
                ChoiceRow(
                    id: "subtitleSize",
                    label: String(localized: "Size"),
                    device: true,
                    value: Self.sizes.first { $0.size == app.subtitleSize }?.label ?? "",
                    selection: $app.subtitleSize
                ) {
                    ForEach(Self.sizes, id: \.label) { choice in
                        Text(choice.label).tag(choice.size)
                    }
                }
                ChoiceRow(
                    id: "subtitleBackground",
                    label: String(localized: "Background"),
                    device: true,
                    value: Self.backgrounds.first { $0.background == app.subtitleBackground }?.label ?? "",
                    selection: $app.subtitleBackground
                ) {
                    ForEach(Self.backgrounds, id: \.label) { choice in
                        Text(choice.label).tag(choice.background)
                    }
                }
            }
        }
    }
}

/// Quality: the most a play uses on the server's local network and away
/// from it, from Auto, Original and the server's ladder, kept on this
/// device. A stored rung the ladder doesn't have shows as Auto.
struct QualitySection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @Environment(AppModel.self) private var app
    @Environment(SettingsStore.self) private var store

    var body: some View {
        Group {
            if let settings = app.settings, !store.qualities.isEmpty {
                // The most the server lets this user's remote streams use, if it limits them.
                let cap = store.user?.limits.remoteQualityCapBps?.int64Value
                SettingsCard {
                    ChoiceRow(
                        id: "localQuality",
                        label: String(localized: "Local network quality"),
                        device: true,
                        value: label(of: shown(settings.localQuality)),
                        selection: store.device("localQuality", shown(settings.localQuality)) { quality in
                            try await app.core.setLocalQuality(quality: quality)
                        }
                    ) {
                        options
                    }
                    .focused(first)
                    ChoiceRow(
                        id: "remoteQuality",
                        label: String(localized: "Remote quality"),
                        description: cap.map { String(localized: "Limited to \(Display.app.bitrate(bps: $0)) by the server.") },
                        device: true,
                        value: label(of: shown(settings.remoteQuality)),
                        selection: store.device("remoteQuality", shown(settings.remoteQuality)) { quality in
                            try await app.core.setRemoteQuality(quality: quality)
                        }
                    ) {
                        options
                    }
                }
            } else if let failure = store.qualitiesFailure {
                SettingsCard {
                    FailureRow(message: failure) { Task { await store.loadQualities(using: server) } }
                        .padding(KivoTokens.spacing * 6)
                }
            } else {
                ProgressView().frame(maxWidth: .infinity).padding(KivoTokens.spacing * 6)
            }
        }
        .task { await store.loadQualities(using: server) }
    }

    private var options: some View {
        ForEach(store.qualities, id: \.self) { option in
            Text(server.display.quality(option: option, sourceBps: nil)).tag(option.quality)
        }
    }

    /// The stored quality, or Auto when the server's ladder doesn't have it.
    private func shown(_ quality: Quality) -> Quality {
        quality.onLadder(rungs: store.qualities.compactMap(\.rung))
    }

    private func label(of quality: Quality) -> String {
        store.qualities.first { $0.quality == quality }.map { server.display.quality(option: $0, sourceBps: nil) } ?? ""
    }
}

/// About: the app's and the server's versions, where the server is, then
/// Credits and Open source licenses.
struct AboutSection: View {
    let first: FocusState<Bool>.Binding
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    @State private var serverVersion: String?
    @State private var failure: String?

    /// The version and, after it, the build, so two builds of one version can be told apart.
    private var appVersion: String {
        let info = Bundle.main.infoDictionary ?? [:]
        let version = info["CFBundleShortVersionString"] as? String ?? ""
        guard let build = info["CFBundleVersion"] as? String, !build.isEmpty else { return version }
        return "\(version) (\(build))"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 8) {
            SettingsCard(footer: String(localized: "To manage this server, open this address in a browser.")) {
                ValueRow(label: String(localized: "App version"), value: appVersion)
                if let failure {
                    FailureRow(message: failure) { Task { await load() } }
                        .padding(KivoTokens.spacing * 6)
                } else {
                    ValueRow(label: String(localized: "Server version"), value: serverVersion ?? "")
                }
                ValueRow(label: String(localized: "Server address"), value: server.baseUrl)
            }
            VStack(alignment: .leading, spacing: KivoTokens.spacing * 3) {
                Text("Credits")
                    .kivoStyle(KivoTokens.TextSize.lg, weight: KivoTokens.Weight.semibold)
                    .foregroundStyle(palette.text)
                SettingsCard {
                    VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
                        Image("TMDBLogo")
                            .resizable()
                            .scaledToFit()
                            .frame(height: 28)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .accessibilityLabel(Text(verbatim: "TMDB"))
                        Text(String(localized: "This product uses the TMDB API but is not endorsed or certified by TMDB."))
                            .kivoStyle(KivoTokens.TextSize.sm)
                            .foregroundStyle(palette.textMuted)
                    }
                    .padding(KivoTokens.spacing * 9)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    ValueRow(label: String(localized: "Audiobook metadata from Audnexus"))
                    ValueRow(label: String(localized: "Transcoding by jellyfin-ffmpeg (GPL)"))
                    LinkRow(label: String(localized: "Open source licenses")) { LicensesView() }
                        .focused(first)
                }
            }
        }
        .task { await load() }
    }

    private func load() async {
        do {
            serverVersion = try await server.session.serverInfo().version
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
        .map { (code: $0, name: languageName($0)) }
        // Languages the system has a name for, once each, and the one selected.
        .filter { $0.code == selected || $0.name != $0.code && names.insert($0.name).inserted }
        .sorted { $0.name.localizedCompare($1.name) == .orderedAscending }
    return ForEach(named, id: \.code) { language in
        Text(language.name).tag(String?.some(language.code))
    }
}

/// A language's name in this locale, or its code when the system has none.
private func languageName(_ code: String) -> String {
    Locale.current.localizedString(forLanguageCode: code) ?? code
}
