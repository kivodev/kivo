import KivoCore
import KivoUI
import SwiftUI

/// An unfolded phone half open on a table: the half lying flat holds the
/// controls as tiles on a six-column grid, to reach for across a table.
/// Close, the title, Cast where there's a device, AirPlay and Picture in
/// Picture; back 10, play or pause and forward 30, taking the room left;
/// the scrub bar; and Audio & Subtitles, Playback, and an episode's next
/// one or a movie's Fill, which while up next shows give way to it: the
/// next episode, Play now, and Hide or Watch credits, in the same tiles.
struct TabletopControls: View {
    let model: PlayerModel
    /// The grid's width, between the margins.
    let width: CGFloat
    let close: () -> Void
    @Environment(\.kivoPalette) private var palette

    /// From the screen's edges, and between tiles.
    static let margin: CGFloat = 9
    /// From the fold to the first row: the crease bends well past its line.
    static let foldClearance: CGFloat = 56
    private let gap = TabletopControls.margin

    var body: some View {
        let column = (width - gap * 5) / 6
        let span = { (columns: CGFloat) in column * columns + gap * (columns - 1) }
        let cast = model.cast.buttonShown
        let paused = model.state?.paused != false
        VStack(spacing: gap) {
            HStack(spacing: gap) {
                tile(String(localized: "Close"), action: close) {
                    Image(systemName: "xmark")
                }
                .frame(width: span(1))
                .accessibilityIdentifier("Close")
                PlayerTitle(model: model)
                    .padding(.horizontal, KivoTokens.spacing * 4)
                    .frame(width: span(cast ? 2 : 3), alignment: .leading)
                    .frame(maxHeight: .infinity)
                    .playerTile()
                if cast {
                    tile(String(localized: "Cast"), action: model.cast.buttonTapped) {
                        CastGlyph(connection: model.cast.connection)
                            .frame(width: 24, height: 24)
                            .foregroundStyle(model.cast.connection == .connected ? palette.accent : .white)
                    }
                    .frame(width: span(1))
                    .accessibilityIdentifier("cast")
                }
                AirPlayButton(active: model.airPlaying)
                    .frame(width: span(1))
                    .playerTile()
                tile(String(localized: "Picture in Picture"), action: model.startPictureInPicture) {
                    Image(systemName: "pip.enter")
                }
                .frame(width: span(1))
            }
            .frame(height: 77)
            HStack(spacing: gap) {
                tile(String(localized: "Back 10 seconds")) {
                    model.skip(by: -SKIP_BACK_MS)
                } label: {
                    Image(systemName: "gobackward.10")
                }
                if model.waiting {
                    ProgressView()
                        .controlSize(.large)
                        .tint(.white)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .playerTile()
                } else {
                    tile(paused ? String(localized: "Play") : String(localized: "Pause"), action: model.togglePlay) {
                        Image(systemName: paused ? "play.fill" : "pause.fill")
                            .contentTransition(.symbolEffect(.replace))
                    }
                    .accessibilityIdentifier(paused ? "Play" : "Pause")
                }
                tile(String(localized: "Forward 30 seconds")) {
                    model.skip(by: SKIP_FORWARD_MS)
                } label: {
                    Image(systemName: "goforward.30")
                }
            }
            .font(PlayerGlyph.transportTile)
            .frame(minHeight: 72, maxHeight: 143)
            .sensoryFeedback(.impact(weight: .light), trigger: paused) { _, _ in model.controlsVisible }
            ScrubBar(model: model)
                .padding(.horizontal, KivoTokens.spacing * 4)
                .frame(height: 51)
                .playerTile()
            HStack(spacing: gap) {
                // Not over an open panel, which hangs from its tile.
                if model.upNext.shows, model.sheet == nil, let next = model.next {
                    upNext(next)
                } else {
                    choices
                }
            }
            .frame(height: 51)
        }
        .font(PlayerGlyph.controlTile)
        .foregroundStyle(.white)
    }

    /// Audio & Subtitles, Playback, and the next episode or Fill.
    @ViewBuilder private var choices: some View {
                labelled(String(localized: "Subtitles"), systemImage: "captions.bubble") {
                    model.sheet = .tracks
                }
                .accessibilityLabel(Text("Audio & Subtitles"))
                .accessibilityIdentifier("tracks")
                .modifier(PlayerPanel(model: model, sheet: .tracks))
                labelled(String(localized: "Playback"), systemImage: "gearshape") {
                    model.sheet = .settings
                }
                .accessibilityLabel(Text("Playback Settings"))
                .accessibilityIdentifier("settings")
                .modifier(PlayerPanel(model: model, sheet: .settings))
                if model.next != nil {
                    labelled(String(localized: "Next Episode"), systemImage: "forward.end", action: model.playNextNow)
                } else {
                    labelled(model.fill ? String(localized: "Fit") : String(localized: "Fill"), systemImage: model.fillGlyph, action: model.toggleFill)
                        .accessibilityIdentifier("fill")
                }
    }

    /// Up next across the bottom row: what's next and its countdown, Play now, and Hide or Watch credits.
    @ViewBuilder private func upNext(_ next: WorkDetail) -> some View {
        let upNext = model.upNext
        let stillWatching = upNext.phase == .stillWatching
        VStack(alignment: .leading, spacing: 1) {
            Text(upNextLabel(upNext))
                .font(.caption.weight(stillWatching ? .semibold : .regular))
                .foregroundStyle(stillWatching ? palette.onPlayer : palette.onPlayerMuted)
            Text(next.episode.map { "\(Display.app.episodeCode(episode: $0)) · \(next.title)" } ?? next.title)
                .font(.system(size: 15, weight: .medium))
        }
        .lineLimit(1)
        .padding(.horizontal, KivoTokens.spacing * 4)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        .playerTile()
        .accessibilityElement(children: .combine)
        labelled(String(localized: "Play now"), systemImage: "play.fill", prominent: true, action: model.playNextNow)
        labelled(upNext.atCredits ? String(localized: "Watch credits") : String(localized: "Hide"), systemImage: "xmark", action: model.hideUpNext)
    }

    /// A control filling its tile, all of which takes the tap.
    private func tile(_ name: String, action: @escaping () -> Void, @ViewBuilder label: () -> some View) -> some View {
        Button(action: action) {
            label()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .contentShape(RoundedRectangle(cornerRadius: PlayerGlyph.tileRadius, style: .continuous))
        }
        .buttonStyle(TileStyle())
        .accessibilityLabel(Text(name))
    }

    /// A tile with its glyph and a word for what it does, white for the main choice ([prominent]).
    private func labelled(_ title: String, systemImage: String, prominent: Bool = false, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: KivoTokens.spacing * 2.5) {
                Image(systemName: systemImage)
                Text(title)
                    .font(.system(size: 15, weight: .medium))
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .contentShape(RoundedRectangle(cornerRadius: PlayerGlyph.tileRadius, style: .continuous))
        }
        .buttonStyle(TileStyle(prominent: prominent))
    }
}

/// A tile that lightens while pressed; white, for the main choice, if [prominent].
private struct TileStyle: ButtonStyle {
    var prominent = false

    func makeBody(configuration: Configuration) -> some View {
        if prominent {
            configuration.label
                .foregroundStyle(.black)
                .background(
                    .white.opacity(configuration.isPressed ? 0.8 : 1),
                    in: RoundedRectangle(cornerRadius: PlayerGlyph.tileRadius, style: .continuous)
                )
        } else {
            configuration.label
                .playerTile(pressed: configuration.isPressed)
        }
    }
}
