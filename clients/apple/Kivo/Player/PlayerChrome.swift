import KivoCore
import KivoUI
import SwiftUI

/// The title, marked when it plays from a download, with an episode's
/// code and name under it.
struct PlayerTitle: View {
    let model: PlayerModel

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: KivoTokens.spacing) {
                Text(model.title)
                if model.offline {
                    Image(systemName: "arrow.down.circle.fill")
                        .font(.footnote)
                        .foregroundStyle(.white.opacity(0.75))
                        .accessibilityLabel(Text("Downloaded"))
                }
            }
            .font(.headline)
            // The end time moves on while paused too.
            TimelineView(.everyMinute) { context in
                let line = [model.subtitleLine, model.endsAt(from: context.date)].compactMap { $0 }.joined(separator: " · ")
                if !line.isEmpty {
                    Text(line)
                        .font(.footnote)
                        .foregroundStyle(.white.opacity(0.75))
                }
            }
        }
        .lineLimit(1)
        .foregroundStyle(.white)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }
}

/// The player's top row on a phone, in glass: Close, the title with an
/// episode's code and name under it unless the controls carry it
/// ([titled]), no wider than [titleWidth], which keeps it short of an
/// unfolded phone's fold; and Cast, AirPlay and Picture in Picture unless
/// a ``RouteRail`` has them ([routes]).
struct PlayerTopRow: View {
    let model: PlayerModel
    var titled = true
    var routes = true
    var titleWidth: CGFloat = 320
    let close: () -> Void

    var body: some View {
        HStack(spacing: KivoTokens.spacing * 3) {
            Button(action: close) {
                Image(systemName: "xmark")
                    .frame(width: 44, height: 44)
                    .playerGlass(in: Circle())
            }
            .accessibilityLabel(Text("Close"))
            .accessibilityIdentifier("Close")
            if titled {
                PlayerTitle(model: model)
                    .frame(maxWidth: titleWidth, alignment: .leading)
            }
            Spacer(minLength: 0)
            if routes {
                HStack(spacing: 0) {
                    RouteButtons(model: model)
                }
                .padding(.horizontal, KivoTokens.spacing)
                .playerGlass(in: Capsule(), interactive: false)
            }
        }
        .font(PlayerGlyph.control)
        .buttonStyle(PlayerIconStyle())
        .foregroundStyle(.white)
    }
}

/// Cast where there's a device to cast to, AirPlay, and Picture in Picture.
private struct RouteButtons: View {
    let model: PlayerModel

    var body: some View {
        // Only with a device to cast to, rather than an empty slot.
        if model.cast.buttonShown {
            CastButton(cast: model.cast)
                .frame(width: 44, height: 44)
        }
        AirPlayButton(active: model.airPlaying)
            .frame(width: 44, height: 44)
        Button(action: model.startPictureInPicture) {
            Image(systemName: "pip.enter")
        }
        .accessibilityLabel(Text("Picture in Picture"))
    }
}

/// Cast, AirPlay and Picture in Picture in a glass column at the foot of
/// the rail a screen keeps down one side, as an iPhone Duo's does: the
/// system's clock stands at its head, and nothing else in its foot. The
/// column's foot lines up with the controls' at [bottom] from the safe
/// area's.
struct RouteRail: View {
    /// The side the rail is on.
    enum Side {
        case leading
        case trailing

        /// The rail in a screen's [insets]: a wide inset on one side and none on the other.
        init?(_ insets: EdgeInsets) {
            if insets.leading >= Self.least, insets.trailing < 1 {
                self = .leading
            } else if insets.trailing >= Self.least, insets.leading < 1 {
                self = .trailing
            } else {
                return nil
            }
        }

        private static let least: CGFloat = 60
    }

    let model: PlayerModel
    let side: Side
    let insets: EdgeInsets
    let bottom: CGFloat

    var body: some View {
        VStack(spacing: 0) {
            RouteButtons(model: model)
        }
        .padding(.vertical, KivoTokens.spacing)
        .playerGlass(in: Capsule(), interactive: false)
        .font(PlayerGlyph.control)
        .buttonStyle(PlayerIconStyle())
        .foregroundStyle(.white)
        .keepsControlsUp(model)
        // Centred across the rail, its foot on the controls'.
        .frame(width: side == .leading ? insets.leading : insets.trailing)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: side == .leading ? .bottomLeading : .bottomTrailing)
        .padding(.bottom, insets.bottom + bottom)
        .ignoresSafeArea()
    }
}

/// The next episode under the video: its still, "Up next" or its
/// countdown, its code and title, and Play now, with Hide or Watch credits
/// while it shows, as at the credits. The buttons sit at the end of the
/// row, or under it where it's [narrow].
struct UpNextRow: View {
    let next: WorkDetail
    let upNext: UpNext
    let play: () -> Void
    let hide: () -> Void
    var narrow = false
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        let stillWatching = upNext.shows && upNext.phase == .stillWatching
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2.5) {
            HStack(spacing: KivoTokens.spacing * 3) {
                ArtworkImage(next.images.still ?? next.images.backdrop, title: next.title, pointWidth: 112)
                    .frame(width: 112, height: 63)
                    .clipShape(RoundedRectangle(cornerRadius: KivoTokens.Radius.md))
                VStack(alignment: .leading, spacing: 2) {
                    Text(upNext.shows ? upNextLabel(upNext) : String(localized: "Up next"))
                        .font(.caption.weight(stillWatching ? .semibold : .regular))
                        .foregroundStyle(stillWatching ? palette.onPlayer : palette.onPlayerMuted)
                    Text(next.episode.map { "\(Display.shared.episodeCode(episode: $0)) · \(next.title)" } ?? next.title)
                        .font(.subheadline.weight(.semibold))
                        .lineLimit(2)
                }
                Spacer(minLength: 0)
                if !narrow { buttons }
            }
            if narrow { buttons }
        }
        .foregroundStyle(.white)
        .padding(KivoTokens.spacing * 2.5)
        .playerGlass(in: RoundedRectangle(cornerRadius: 22, style: .continuous), interactive: false)
    }

    private var buttons: some View {
        HStack(spacing: KivoTokens.spacing * 2) {
            Button(String(localized: "Play now"), action: play)
                .buttonStyle(PlayerPillStyle(prominent: true))
            if upNext.shows {
                Button(upNext.atCredits ? String(localized: "Watch credits") : String(localized: "Hide"), action: hide)
                    .buttonStyle(PlayerPillStyle(prominent: false))
            }
        }
    }
}

/// What up next says while it shows: still watching, waiting, or its countdown.
func upNextLabel(_ upNext: UpNext) -> String {
    switch upNext.phase {
    case .stillWatching: String(localized: "Still watching?")
    case .waiting: String(localized: "Up next")
    default: String(localized: "Up next in \(upNext.secondsLeft)")
    }
}

/// The panel a bottom-bar button opens, Audio & Subtitles or Playback
/// settings: a popover from the button in a regular-width window, and a
/// sheet in a compact one, as on a phone; Audio & Subtitles' is wider, for
/// its two lists.
struct PlayerPanel: ViewModifier {
    let model: any PlayerChoices
    let sheet: PlayerSheet

    func body(content: Content) -> some View {
        content.popover(isPresented: shown) {
            Group {
                switch sheet {
                case .tracks:
                    NavigationStack { TracksPanel(model: model) }
                        // Wide enough for its two lists.
                        .presentationSizing(.page)
                case .settings: PlaybackSettingsSheet(model: model)
                }
            }
            // A popover's size; a sheet takes the screen's.
            .frame(idealWidth: sheet == .tracks ? TracksPanel.width : KivoTokens.Layout.playerPanelWidth, idealHeight: KivoTokens.Layout.chapterListHeight)
            .presentationCompactAdaptation(horizontal: .sheet, vertical: .sheet)
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
            .preferredColorScheme(.dark)
        }
    }

    private var shown: Binding<Bool> {
        Binding(
            get: { model.sheet == sheet },
            set: { if !$0, model.sheet == sheet { model.sheet = nil } }
        )
    }
}

/// The player's top bar on an iPad, in the system's toolbar so that it
/// keeps clear of the window's controls, and in its glass: Close, then the
/// title with an episode's code and name under it, and Cast, AirPlay and
/// Picture in Picture.
struct PlayerTopBar: ToolbarContent {
    let model: PlayerModel
    /// How wide the title may grow.
    var titleWidth: CGFloat = 320
    let close: () -> Void

    var body: some ToolbarContent {
        ToolbarItem(placement: .topBarLeading) {
            Button(action: close) {
                Image(systemName: "xmark")
            }
            .accessibilityLabel(Text("Close"))
            .accessibilityIdentifier("Close")
        }
        if #available(iOS 26.0, *) {
            ToolbarItem(placement: .topBarLeading) { title }
                .sharedBackgroundVisibility(.hidden)
        } else {
            ToolbarItem(placement: .topBarLeading) { title }
        }
        ToolbarItemGroup(placement: .topBarTrailing) {
            CastButton(cast: model.cast)
            AirPlayButton(active: model.airPlaying)
                .frame(width: 44, height: 44)
            Button(action: model.startPictureInPicture) {
                Image(systemName: "pip.enter")
            }
            .accessibilityLabel(Text("Picture in Picture"))
        }
    }

    private var title: some View {
        PlayerTitle(model: model)
            // As wide as it reads, up to the width it may have: the bar would
            // otherwise squeeze it to a few letters.
            .frame(maxWidth: titleWidth, alignment: .leading)
            .fixedSize()
    }
}

/// The player's glyph sizes and tile shape, so its controls read as one set.
enum PlayerGlyph {
    /// Close, Cast, AirPlay, Picture in Picture, Fill, Audio & Subtitles and
    /// Playback settings.
    static let control = Font.system(size: 19, weight: .semibold)
    /// Back 10, play or pause and forward 30 in a bar.
    static let transport = Font.system(size: 22, weight: .semibold)
    /// Back 10, play or pause and forward 30 as tiles on a table: large
    /// and light, as the tiles are.
    static let transportTile = Font.system(size: 44, weight: .light)
    /// The other tiles on a table.
    static let controlTile = Font.system(size: 22, weight: .regular)
    /// Every tile's corners.
    static let tileRadius: CGFloat = 19
    /// How far a bar glyph sits inside its 44-point target.
    static let inset: CGFloat = 11
    /// From the safe area's sides to the rows of controls over the video.
    static let edge: CGFloat = 16
}

extension View {
    /// Controls that take a tap missing their buttons as use, keeping them
    /// up, rather than letting it through to the screen, which hides them.
    func keepsControlsUp(_ model: PlayerModel) -> some View {
        contentShape(Rectangle())
            .onTapGesture { model.input() }
    }

    /// A flat tile behind a control across a table, lighter while [pressed].
    func playerTile(pressed: Bool = false) -> some View {
        let shape = RoundedRectangle(cornerRadius: PlayerGlyph.tileRadius, style: .continuous)
        return background {
            shape.fill(.white.opacity(pressed ? 0.22 : 0.13))
            shape.strokeBorder(.white.opacity(0.08))
        }
    }

    /// Liquid Glass behind a player control, reacting to touch when
    /// [interactive]; a material before iOS 26. None unless [enabled].
    @ViewBuilder func playerGlass(in shape: some Shape, interactive: Bool = true, when enabled: Bool = true) -> some View {
        if !enabled {
            self
        } else if #available(iOS 26.0, *) {
            glassEffect(interactive ? .regular.interactive() : .regular, in: shape)
        } else {
            background(.ultraThinMaterial, in: shape)
        }
    }
}

/// A control's glyph with at least a 44-point square to tap, dimming while pressed.
struct PlayerIconStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(PlayerGlyph.control)
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(Rectangle())
            .opacity(configuration.isPressed ? 0.5 : 1)
    }
}
