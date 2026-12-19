import KivoUI
import SwiftUI

/// A detail page's details line, with the selected version's quality boxed
/// after its first parts: "2024 [4K] [DOLBY VISION] · 2h 46m · PG-13 ·
/// Drama". Without badges it's the parts alone, as before.
struct DetailsLine: View {
    let parts: [String]
    var badges: [String] = []
    /// How many of the parts come before the badges (DetailWords.badgesFollow).
    var after = 0
    @Environment(\.multilineTextAlignment) private var alignment

    #if os(tvOS)
    /// A badge's space inside its box, its border and its corners, in
    /// proportion to the TV's details line, nearly twice the iPhone's size.
    private static let inset = (horizontal: KivoTokens.spacing * 2, vertical: KivoTokens.spacing)
    private static let border: CGFloat = 1.5
    private static let corner = KivoTokens.Radius.md
    #else
    private static let inset = (horizontal: KivoTokens.spacing, vertical: KivoTokens.spacing / 2)
    private static let border: CGFloat = 1
    private static let corner = KivoTokens.Radius.sm
    #endif

    var body: some View {
        if badges.isEmpty {
            Text(parts.joined(separator: " · "))
        } else {
            let lead = parts.prefix(after).joined(separator: " · ")
            let rest = parts.dropFirst(after).joined(separator: " · ")
            // On one line where it fits; else the rest wraps under the year
            // and badges; else, at the largest sizes, each on a line of its own.
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .firstTextBaseline, spacing: KivoTokens.spacing * 2) {
                    heading(lead)
                    if !rest.isEmpty {
                        Text("· " + rest)
                    }
                }
                VStack(alignment: stacked, spacing: KivoTokens.spacing) {
                    heading(lead)
                    wrapping(rest)
                }
                VStack(alignment: stacked, spacing: KivoTokens.spacing) {
                    wrapping(lead)
                    ViewThatFits(in: .horizontal) {
                        heading("")
                        VStack(alignment: stacked, spacing: KivoTokens.spacing) {
                            ForEach(badges, id: \.self, content: badge)
                        }
                    }
                    wrapping(rest)
                }
            }
            .accessibilityElement(children: .combine)
        }
    }

    /// The parts before the badges, then the badges, kept whole on one line.
    private func heading(_ lead: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: KivoTokens.spacing * 2) {
            if !lead.isEmpty {
                Text(lead)
            }
            ForEach(badges, id: \.self, content: badge)
        }
        .fixedSize()
    }

    /// "4K" in a box, a step smaller than the line and never broken.
    private func badge(_ badge: String) -> some View {
        Text(badge)
            .textCase(.uppercase)
            .textScale(.secondary)
            .fontWeight(.semibold)
            .fixedSize()
            .padding(.horizontal, Self.inset.horizontal)
            .padding(.vertical, Self.inset.vertical)
            .overlay {
                RoundedRectangle(cornerRadius: Self.corner).strokeBorder(.foreground, lineWidth: Self.border)
            }
            .accessibilityLabel(Text(badge))
    }

    /// Text that wraps to the line's width, asking for none of its own, so
    /// it doesn't stop a stacked layout from fitting.
    @ViewBuilder private func wrapping(_ text: String) -> some View {
        if !text.isEmpty {
            Text(text)
                .frame(minWidth: 0, idealWidth: 0, maxWidth: .infinity, alignment: Alignment(horizontal: stacked, vertical: .center))
        }
    }

    /// The stacked lines' alignment, as the line's text is aligned.
    private var stacked: HorizontalAlignment {
        switch alignment {
        case .center: .center
        case .trailing: .trailing
        default: .leading
        }
    }
}
