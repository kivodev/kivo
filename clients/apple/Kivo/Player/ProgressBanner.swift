import KivoCore
import KivoUI
import SwiftUI

/// The player keeps running while the viewer chooses which position to save.
struct ProgressBanner: View {
    let conflict: ProgressConflict
    let resolve: (Bool) -> Void

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                title.fixedSize()
                Spacer(minLength: 0)
                actions.fixedSize()
            }
            VStack(spacing: 4) {
                title
                actions
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(maxWidth: 520)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 20))
        .accessibilityIdentifier("progressChoice")
    }

    private var title: some View {
        Group {
            if conflict.finished {
                Text("Already finished")
            } else {
                Text("Continue from \(Display.app.clock(ms: conflict.positionMs))?")
            }
        }
        .font(.subheadline.weight(.semibold).monospacedDigit())
    }

    private var actions: some View {
        HStack(spacing: 8) {
            Button("Keep here") { resolve(false) }
                .foregroundStyle(.primary)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            Button { resolve(true) } label: {
                Group {
                    if conflict.finished { Text("Keep finished") } else { Text("Jump") }
                }
                .padding(.horizontal, 12)
                .frame(minHeight: 44)
                .background(Color.accentColor, in: Capsule())
                .foregroundStyle(.black)
            }
        }
        .font(.subheadline.weight(.semibold))
        .buttonStyle(.plain)
    }
}
