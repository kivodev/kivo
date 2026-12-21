import SwiftUI

struct ResumeCard: View {
    let time: String?
    let useSaved: () -> Void
    let keep: () -> Void
    let exit: () -> Void
    let toggle: () -> Void
    @FocusState private var focused: Choice?
    private enum Choice { case jump, keep }

    var body: some View {
        VStack(alignment: .leading, spacing: 26) {
            (time.map { Text("Continue from \($0)?") } ?? Text("Already finished"))
                .font(.system(size: 36, weight: .semibold))
                .monospacedDigit()
            HStack(spacing: 20) {
                Button(time == nil ? "Keep finished" : "Jump", action: useSaved)
                    .focused($focused, equals: .jump)
                Button("Keep watching here", action: keep).focused($focused, equals: .keep)
            }
            .buttonStyle(CardButton())
        }
        .foregroundStyle(.white)
        .padding(32)
        .background(Color(red: 0.074, green: 0.081, blue: 0.103).opacity(0.96), in: RoundedRectangle(cornerRadius: 26, style: .continuous))
        .shadow(color: .black.opacity(0.35), radius: 16, y: 10)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
        .onAppear { focused = .jump }
        .onExitCommand(perform: exit)
        .onPlayPauseCommand(perform: toggle)
    }
}

private struct CardButton: ButtonStyle {
    @Environment(\.isFocused) private var focused
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 28, weight: .semibold))
            .padding(.horizontal, 30)
            .frame(height: 74)
            .foregroundStyle(focused ? Color.black : Color.white)
            .background(focused ? Color.white : .white.opacity(0.13), in: Capsule())
            .scaleEffect(configuration.isPressed ? 0.97 : focused ? 1.05 : 1)
            .animation(.easeOut(duration: 0.14), value: focused)
    }
}
