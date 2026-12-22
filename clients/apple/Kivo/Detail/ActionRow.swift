import KivoCore
import KivoUI
import SwiftUI

/// What a page does with its work: what Play starts, where that names more
/// than the page, how far through it the user is, Play or Resume with
/// Restart, and Watchlist, Watched and [extra]. A missing file has no Play.
struct ActionRow<Primary: View, Extra: View>: View {
    let work: WorkSummary
    let page: WorkPageState
    /// The episode Play plays, on a series' page.
    var target: String?
    /// What Resume resumes; nil when Play starts from the beginning.
    var resuming: WorkSummary?
    @ViewBuilder let primary: () -> Primary
    @ViewBuilder let extra: () -> Extra
    @Environment(\.kivoPalette) private var palette
    @Environment(\.wide) private var wide

    var body: some View {
        VStack(alignment: .leading, spacing: KivoTokens.spacing * 2) {
            if work.available {
                if let target {
                    Text(target).font(.headline)
                        .foregroundStyle(palette.text)
                        .lineLimit(2)
                        .accessibilityIdentifier("episode-target")
                }
                if let resuming, let progress = resuming.progress, let left = resuming.timeLeft {
                    HStack(spacing: KivoTokens.spacing * 3) {
                        ProgressBar(value: progress).clipShape(Capsule())
                        Text(left)
                            .font(.footnote)
                            .foregroundStyle(palette.textMuted)
                            .fixedSize()
                    }
                    .accessibilityElement(children: .combine)
                    .accessibilityIdentifier("resume-progress")
                }
                HStack(spacing: KivoTokens.spacing * 2) { primary() }
            } else {
                Text("This file is missing")
                    .font(.headline)
                    .foregroundStyle(palette.danger)
            }
            HStack(alignment: .top, spacing: KivoTokens.spacing * 2) {
                UserStateButtons(work: work, page: page)
                if work.available { extra() }
            }
            .dynamicTypeSize(...DynamicTypeSize.accessibility2)
        }
        .wideWidth(KivoTokens.Container.form, wide: wide)
    }
}

/// A full-width tap target within one column of the detail actions.
struct DetailActionLabel<Glyph: View>: View {
    let title: String
    @ViewBuilder let glyph: () -> Glyph

    var body: some View {
        VStack(spacing: 5) {
            glyph()
            Text(title).font(.caption.weight(.medium)).multilineTextAlignment(.center).accessibilityHidden(true)
        }
        .frame(maxWidth: .infinity, minHeight: 52)
        .contentShape(Rectangle())
    }
}

/// The primary button: ▶ and a short label, never truncated.
struct PlayButton: View {
    let label: String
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
            }
            .font(.headline)
            // A list tints its buttons' text with the accent, which is this button's fill.
            .foregroundStyle(palette.onAccent)
            .frame(maxWidth: .infinity, minHeight: 36)
        }
        .accessibilityLabel(Text(label))
        .buttonStyle(.borderedProminent)
        .controlSize(.regular)
        .buttonBorderShape(.capsule)
        .accessibilityIdentifier(identifier)
    }
}

/// Plays from the beginning, beside Resume.
struct RestartButton: View {
    let action: () -> Void
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Button(action: action) {
            Label(String(localized: "Restart"), systemImage: Symbols.playFromBeginning)
                .font(.headline)
                .lineLimit(1)
                .fixedSize()
                .frame(minHeight: 36)
        }
        .buttonStyle(.bordered)
        .buttonBorderShape(.capsule)
        .tint(palette.text)
        .accessibilityIdentifier("play-from-beginning")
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
            DetailActionLabel(title: String(localized: "Watchlist")) {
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
            DetailActionLabel(title: work.kind == .book ? Words.markPlayed(!played, kind: work.kind) : String(localized: "Watched")) {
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
        VStack(spacing: 8) {
            PlayButton(label: String(localized: "Play")) {}
                .skeleton(Capsule())
            HStack {
                ForEach(0..<3, id: \.self) { _ in
                    DetailActionLabel(title: String(localized: "Download")) {
                        Image(systemName: "plus").roundButtonSymbol()
                    }
                    .skeleton(RoundedRectangle(cornerRadius: 8))
                }
            }
        }
    }
}
