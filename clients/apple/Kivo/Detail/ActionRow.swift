import KivoCore
import KivoUI
import SwiftUI

/// What a page does with its work: Play or Resume, and Watchlist, Watched
/// and [extra] as round buttons. They're beside Play in a wide window, where
/// they fit, else centred under a Play as wide as the page. A missing file
/// has no Play.
struct ActionRow<Primary: View, Extra: View>: View {
    let work: WorkSummary
    let page: WorkPageState
    @ViewBuilder let primary: () -> Primary
    @ViewBuilder let extra: () -> Extra
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        ActionRowLayout {
            if work.available {
                primary()
            } else {
                Text("This file is missing")
                    .font(.headline)
                    .foregroundStyle(palette.danger)
            }
        } buttons: {
            UserStateButtons(work: work, page: page)
            if work.available { extra() }
        }
    }
}

/// Play and the round [buttons], on one line or stacked.
private struct ActionRowLayout<Primary: View, Buttons: View>: View {
    @ViewBuilder let primary: () -> Primary
    @ViewBuilder let buttons: () -> Buttons
    @Environment(\.detailLine) private var line

    var body: some View {
        if line {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: KivoTokens.spacing * 3) {
                    primary().fixedSize(horizontal: true, vertical: false)
                    row(spacing: 3)
                }
                stack(alignment: .leading)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            stack(alignment: .center)
        }
    }

    private func stack(alignment: HorizontalAlignment) -> some View {
        VStack(alignment: alignment, spacing: KivoTokens.spacing * 3) {
            primary()
            row(spacing: 5)
        }
        .frame(maxWidth: .infinity, alignment: Alignment(horizontal: alignment, vertical: .center))
    }

    private func row(spacing: CGFloat) -> some View {
        HStack(spacing: KivoTokens.spacing * spacing) { buttons() }
            .dynamicTypeSize(...DynamicTypeSize.accessibility2)
    }
}

/// A round button of a page's actions: its symbol, whose own label says what it does.
struct RoundActionLabel<Glyph: View>: View {
    @ViewBuilder let glyph: () -> Glyph
    @ScaledMetric(relativeTo: .headline) private var side = 44.0
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        glyph()
            .frame(width: max(44, side), height: max(44, side))
            .background(palette.text.opacity(0.12), in: Circle())
            .contentShape(Circle())
    }
}

/// The primary button: ▶ and a short label, never truncated, then how much
/// is [left] to play.
struct PlayButton: View {
    let label: String
    var left: String?
    var symbol = "play.fill"
    var identifier = "play"
    let action: () -> Void
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Button(action: action) {
            HStack(spacing: KivoTokens.spacing * 2) {
                Image(systemName: symbol)
                Text(label)
                    .lineLimit(1)
                    .fixedSize()
                if let left {
                    Text(left)
                        .font(.subheadline.weight(.medium))
                        .lineLimit(1)
                        .minimumScaleFactor(0.7)
                        .opacity(0.8)
                }
            }
            .font(.headline)
            // A list tints its buttons' text with the accent, which is this button's fill.
            .foregroundStyle(palette.onAccent)
            .padding(.horizontal, KivoTokens.spacing * 2)
            // At least 128 points with the button's own padding, so Play alone still leads the round buttons beside it.
            .frame(minWidth: 104, maxWidth: .infinity, minHeight: 34)
        }
        .accessibilityLabel(Text(label))
        .accessibilityValue(Text(left ?? ""))
        .buttonStyle(.borderedProminent)
        .controlSize(.regular)
        .buttonBorderShape(.capsule)
        .accessibilityIdentifier(identifier)
    }
}

/// Plays from the beginning, in the ⋯ menu of a page whose button is Resume.
struct RestartItem: View {
    let action: () -> Void

    var body: some View {
        Section {
            Button(action: action) {
                Label(String(localized: "Restart"), systemImage: Symbols.playFromBeginning)
            }
        }
    }
}

/// Watchlist and completion actions for this work.
private struct UserStateButtons: View {
    let work: WorkSummary
    let page: WorkPageState
    @Environment(ServerModel.self) private var server
    @Environment(\.kivoPalette) private var palette
    // What a tap last asked for, so a symbol animates when that answer
    // arrives and not when a read or another device changes it.
    @State private var askedOnList: Bool?
    @State private var askedPlayed: Bool?

    var body: some View {
        let myListId = page.myListId
        let onMyList = page.onMyList
        let played = page.played
        // The buttons show the state the server's events send back, so a
        // mark that fails leaves them as they were, and the app says why.
        Button {
            guard let myListId else { return }
            Haptics.success()
            askedOnList = !onMyList
            server.session.workActions.setOnList(listId: myListId, workId: work.id, on: !onMyList)
        } label: {
            RoundActionLabel {
                Image(systemName: Symbols.myList(onMyList))
                    .roundButtonSymbol()
                    .symbolReplace(animated: askedOnList == onMyList)
            }
            .accessibilityLabel(onMyList ? Text("Remove from Watchlist") : Text("Add to Watchlist"))
        }
        .buttonStyle(.plain)
        .foregroundStyle(onMyList ? palette.accent : palette.text)
        .disabled(myListId == nil)
        .accessibilityIdentifier("my-list")
        Button {
            Haptics.success()
            askedPlayed = !played
            server.session.workActions.setPlayed(workId: work.id, played: !played)
        } label: {
            RoundActionLabel {
                Image(systemName: Symbols.watched(played))
                    .roundButtonSymbol()
                    .symbolReplace(animated: askedPlayed == played)
            }
            .accessibilityLabel(Text(Words.markPlayed(!played, kind: work.kind)))
        }
        .buttonStyle(.plain)
        .foregroundStyle(played ? palette.accent : palette.text)
        .accessibilityIdentifier("watched")
    }
}

/// A round button's symbol, at the size every one has, which grows with the text size.
private struct RoundButtonSymbol: ViewModifier {
    @ScaledMetric(relativeTo: .headline) private var side = 22.0

    func body(content: Content) -> some View {
        content.font(.headline).frame(width: side, height: side)
    }
}

extension View {
    /// A round button's symbol, at the size every one has.
    func roundButtonSymbol() -> some View {
        modifier(RoundButtonSymbol())
    }

    /// Swaps a symbol with the replace effect when [animated], else at once.
    func symbolReplace(animated: Bool) -> some View {
        contentTransition(animated ? .symbolEffect(.replace) : .identity)
    }

    /// A text button's label, tall enough to tap: 44 points at least.
    func tapTarget() -> some View {
        frame(minHeight: 44).contentShape(Rectangle())
    }

    /// The row of a page's actions, under its hero.
    func actionRowInsets() -> some View {
        detailRow(EdgeInsets(top: 4, leading: 20, bottom: 14, trailing: 20))
    }
}

struct ActionRowSkeleton: View {
    var body: some View {
        ActionRowLayout {
            PlayButton(label: String(localized: "Play")) {}
                .skeleton(Capsule())
        } buttons: {
            ForEach(0..<3, id: \.self) { _ in
                RoundActionLabel {
                    Image(systemName: "plus").roundButtonSymbol()
                }
                .skeleton(Circle())
            }
        }
    }
}
