import SwiftUI

/// The played mark.
public struct PlayedCheck: View {
    @Environment(\.kivoPalette) private var palette

    public init() {}

    public var body: some View {
        Image(systemName: "checkmark")
            .font(.caption.weight(.bold))
            .foregroundStyle(palette.onBadge)
            .padding(KivoTokens.spacing)
            .background(palette.badge, in: Circle())
            .accessibilityLabel(Text("Played"))
    }
}

/// A short label on artwork, with text, never colour alone.
public struct Badge: View {
    let text: String
    @Environment(\.kivoPalette) private var palette

    public init(text: String) {
        self.text = text
    }

    public var body: some View {
        Text(text)
            .kivoStyle(KivoTokens.TextSize.xs, weight: KivoTokens.Weight.semibold)
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .foregroundStyle(palette.onBadge)
            .padding(.horizontal, KivoTokens.spacing * 1.5)
            .padding(.vertical, KivoTokens.spacing * 0.5)
            .background(palette.badge, in: RoundedRectangle(cornerRadius: KivoTokens.Radius.sm))
    }
}

/// Progress along the bottom edge of a card or an episode's still.
public struct ProgressBar: View {
    let value: Double
    @Environment(\.kivoPalette) private var palette

    public init(value: Double) {
        self.value = value
    }

    public var body: some View {
        GeometryReader { geometry in
            ZStack(alignment: .leading) {
                palette.progressTrack
                palette.progress.frame(width: geometry.size.width * value)
            }
        }
        .frame(height: 4)
        .accessibilityLabel(Text("\(Int(value * 100))% watched"))
    }
}
