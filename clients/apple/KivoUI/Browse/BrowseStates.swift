import SwiftUI

/// A spinner that says what it waits for, as no spinner goes without a label.
public struct LoadingView: View {
    private let label: String
    @Environment(\.kivoPalette) private var palette

    public init(_ label: String) {
        self.label = label
    }

    public var body: some View {
        VStack(spacing: KivoTokens.spacing * 3) {
            ProgressView()
            Text(label)
                .kivoStyle(KivoTokens.TextSize.sm)
                .foregroundStyle(palette.textMuted)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// An empty or failed state: a one-line title, one sentence of explanation
/// and a primary action, and at most one more, so no screen is a dead end.
public struct MessageView: View {
    public typealias Action = (label: String, run: () -> Void)

    private let title: String
    private let sentence: String?
    private let action: Action?
    private let secondary: Action?
    @FocusState private var primaryFocused: Bool
    @Environment(\.kivoPalette) private var palette

    public init(_ title: String, sentence: String? = nil, action: Action? = nil, secondary: Action? = nil) {
        self.title = title
        self.sentence = sentence
        self.action = action
        self.secondary = secondary
    }

    public var body: some View {
        VStack(spacing: KivoTokens.spacing * 3) {
            Text(title)
                .kivoStyle(KivoTokens.TextSize.xl, weight: KivoTokens.Weight.semibold)
                .foregroundStyle(palette.text)
            if let sentence {
                Text(sentence)
                    .kivoStyle(KivoTokens.TextSize.base)
                    .foregroundStyle(palette.textMuted)
            }
            if let action {
                Button(action.label, action: action.run)
                    .buttonStyle(.borderedProminent)
                    .focused($primaryFocused)
            }
            if let secondary {
                Button(secondary.label, action: secondary.run)
                    .buttonStyle(.bordered)
            }
        }
        .defaultFocus($primaryFocused, true)
        .multilineTextAlignment(.center)
        .frame(maxWidth: KivoTokens.Container.form)
        .padding(KivoTokens.spacing * 6)
    }
}

public extension Animation {
    /// Content arriving: a short fade, easing out.
    static let kivoFade = Animation.easeOut(duration: 0.2)
}

private struct Fade<Value: Equatable>: ViewModifier {
    let value: Value
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content.animation(reduceMotion ? nil : .kivoFade, value: value)
    }
}

public extension View {
    /// Fades what comes and goes as [value] changes, unless Reduce Motion is on.
    func fades(with value: some Equatable) -> some View {
        modifier(Fade(value: value))
    }
}
