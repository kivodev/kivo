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
        .padding(.leading, 16)
        .padding(.trailing, conflict.finished ? 12 : 4)
        .padding(.vertical, 6)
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
            if conflict.finished {
                Button("Keep here") { resolve(false) }
                    .frame(minHeight: 44)
            }
            Button { resolve(true) } label: {
                Group {
                    if conflict.finished { Text("Keep finished") } else { Text("Jump") }
                }
                .padding(.horizontal, 16)
                .frame(minHeight: 36)
                .background(Color.accentColor, in: Capsule())
                .foregroundStyle(.black)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            if !conflict.finished {
                Button { resolve(false) } label: {
                    Image(systemName: "xmark")
                        .font(.body.weight(.medium))
                        .foregroundStyle(.secondary)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel(Text("Keep playing here"))
            }
        }
        .font(.subheadline.weight(.semibold))
        .buttonStyle(.plain)
    }
}
