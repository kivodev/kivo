import KivoCore
import KivoUI
import SwiftUI

/// The controls over the video, in landscape: on a phone the top row
/// (``PlayerTopRow``), on an iPad the system's top bar (``PlayerTopBar``);
/// and one glass bar along the bottom with back 10, play or pause and
/// forward 30, the scrub bar between the time played and the time left,
/// and Fill, Audio & Subtitles and Playback settings, so nothing covers the
/// middle of the picture, nor an unfolded phone's fold. The two rows share
/// their margins. Soft gradients at the top and bottom keep them legible. A
/// tap that lands in the bar but misses a button keeps the controls up
/// rather than hiding them.
struct PlayerControls: View {
    let model: PlayerModel
    /// The top row, on a phone; an iPad has the system's top bar.
    var topRow = true
    /// Cast, AirPlay and Picture in Picture in the top row, unless a ``RouteRail`` has them.
    var routes = true
    /// From the safe area's top to the top row.
    var top: CGFloat = PlayerGlyph.edge
    var titleWidth: CGFloat = 320
    let close: () -> Void

    /// From the safe area's foot to the bar.
    static let bottom = KivoTokens.spacing * 3

    var body: some View {
        ZStack {
            VStack(spacing: 0) {
                LinearGradient(colors: [.black.opacity(0.5), .clear], startPoint: .top, endPoint: .bottom)
                    .frame(height: 110)
                Spacer(minLength: 0)
                LinearGradient(colors: [.clear, .black.opacity(0.6)], startPoint: .top, endPoint: .bottom)
                    .frame(height: 130)
            }
            .ignoresSafeArea()
            .allowsHitTesting(false)

            VStack(spacing: 0) {
                if topRow {
                    PlayerTopRow(model: model, routes: routes, titleWidth: titleWidth, close: close)
                        .padding(.top, top)
                }
                Spacer(minLength: 0)
                ControlBar(model: model, fill: true)
                    .keepsControlsUp(model)
            }
            .padding(.horizontal, PlayerGlyph.edge)
            .padding(.bottom, Self.bottom)
        }
    }
}

/// The controls under the video on a phone held upright, in one glass
/// card: the title, the scrub bar, and back 10, play or
/// pause and forward 30 with Audio & Subtitles and Playback settings.
struct UprightControls: View {
    let model: PlayerModel

    /// From the safe area's foot to the controls under the video.
    static let bottom = KivoTokens.spacing * 2

    var body: some View {
        // Spaced by what shows, the track and the glyphs, not by their
        // 44-point targets, which overlap the gaps between them.
        VStack(alignment: .leading, spacing: 0) {
            PlayerTitle(model: model)
            ScrubBar(model: model)
            HStack(spacing: 0) {
                Transport(model: model)
                Spacer(minLength: 0)
                PanelButtons(model: model)
            }
            // The glyphs, not their 44-point targets, line up with the text.
            .padding(.horizontal, -PlayerGlyph.inset)
            .padding(.top, -PlayerGlyph.inset)
        }
        .padding([.horizontal, .top], KivoTokens.spacing * 4)
        .padding(.bottom, KivoTokens.spacing * 4 - PlayerGlyph.inset)
        .playerGlass(in: RoundedRectangle(cornerRadius: 28, style: .continuous), interactive: false)
        .buttonStyle(PlayerIconStyle())
        .foregroundStyle(.white)
    }
}

/// The glass bar of controls: back 10, play or pause and forward 30, the
/// scrub bar, and Fill ([fill]) and Audio & Subtitles and Playback
/// settings ([panels]).
struct ControlBar: View {
    let model: PlayerModel
    var fill = false
    var panels = true

    var body: some View {
        HStack(spacing: KivoTokens.spacing * 2) {
            Transport(model: model)
            ScrubBar(model: model)
            if fill || panels {
                HStack(spacing: 0) {
                    if fill {
                        Button(action: model.toggleFill) {
                            Image(systemName: model.fillGlyph)
                        }
                        .accessibilityLabel(model.fill ? Text("Fit to Screen") : Text("Fill Screen"))
                        .accessibilityIdentifier("fill")
                    }
                    if panels { PanelButtons(model: model) }
                }
            }
        }
        .padding(.horizontal, KivoTokens.spacing * 2.5)
        .frame(minHeight: 60)
        .playerGlass(in: Capsule(), interactive: false)
        .buttonStyle(PlayerIconStyle())
        .foregroundStyle(.white)
    }
}

/// Back 10, play or pause, and forward 30; a spinner takes play's place
/// while the video loads or buffers.
private struct Transport: View {
    let model: PlayerModel

    var body: some View {
        let paused = model.state?.paused != false
        let side: CGFloat = 44
        HStack(spacing: 0) {
            Button { model.skip(by: -SKIP_BACK_MS) } label: {
                Image(systemName: "gobackward.10")
                    .font(PlayerGlyph.transport)
                    .frame(width: side, height: side)
            }
            .accessibilityLabel(Text("Back 10 seconds"))
            Group {
                if model.waiting {
                    ProgressView()
                        .tint(.white)
                } else {
                    Button(action: model.togglePlay) {
                        Image(systemName: paused ? "play.fill" : "pause.fill")
                            .font(PlayerGlyph.transport)
                            .contentTransition(.symbolEffect(.replace))
                            .frame(width: side, height: side)
                    }
                    .accessibilityLabel(paused ? Text("Play") : Text("Pause"))
                    .accessibilityIdentifier(paused ? "Play" : "Pause")
                }
            }
            .frame(width: side, height: side)
            Button { model.skip(by: SKIP_FORWARD_MS) } label: {
                Image(systemName: "goforward.30")
                    .font(PlayerGlyph.transport)
                    .frame(width: side, height: side)
            }
            .accessibilityLabel(Text("Forward 30 seconds"))
        }
        .sensoryFeedback(.impact(weight: .light), trigger: paused) { _, _ in model.controlsVisible }
    }
}

extension PlayerModel {
    /// Loading, buffering or seeking, while a spinner takes play's place.
    var waiting: Bool {
        switch state?.status {
        case .loading, .buffering, .seeking: true
        default: false
        }
    }

    /// Fill's glyph: to fill the screen, or back to fit once it does.
    var fillGlyph: String {
        fill ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right"
    }

    func toggleFill() {
        input()
        fill.toggle()
    }
}

/// Audio & Subtitles and Playback settings, each opening its panel.
private struct PanelButtons: View {
    let model: PlayerModel

    var body: some View {
        HStack(spacing: 0) {
            if model.showsTracks {
                Button {
                    model.sheet = .tracks
                } label: {
                    Image(systemName: "captions.bubble")
                }
                .accessibilityLabel(Text("Audio & Subtitles"))
                .accessibilityIdentifier("tracks")
                .modifier(PlayerPanel(model: model, sheet: .tracks))
            }
            Button {
                model.sheet = .settings
            } label: {
                Image(systemName: "gearshape")
            }
            .accessibilityLabel(Text("Playback Settings"))
            .accessibilityIdentifier("settings")
            .modifier(PlayerPanel(model: model, sheet: .settings))
        }
    }
}
