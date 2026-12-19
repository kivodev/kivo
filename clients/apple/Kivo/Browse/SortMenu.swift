import KivoUI
import SwiftUI

/// The sort in a word or two ("A–Z", "Recently added"), which opens a menu
/// of [sorts], each with the direction it sorts in.
struct SortMenu<Key: SortMenuKey>: View {
    let sorts: [SortOption<Key>]
    @Binding var selection: SortOption<Key>

    var body: some View {
        Menu {
            Picker(selection: $selection) {
                ForEach(sorts) { sort in
                    Button {} label: {
                        Text(sort.label)
                        if !sort.direction.isEmpty { Text(sort.direction) }
                    }
                    .tag(sort)
                }
            } label: {
                Text("Sort by")
            }
            .pickerStyle(.inline)
        } label: {
            HStack(spacing: 3) {
                Text(selection.short)
                Image(systemName: "chevron.up.chevron.down").font(.caption2.weight(.semibold))
            }
            .contentShape(Rectangle())
        }
        .accessibilityIdentifier("count-sort")
    }
}

extension View {
    func browseControls(tint: Color) -> some View {
        self
            .font(.subheadline.weight(.medium))
            .buttonStyle(.bordered)
            .buttonBorderShape(.capsule)
            .tint(tint)
            .frame(minHeight: 44)
    }
}

struct CountAndSort<Key: SortMenuKey>: View {
    let count: String
    let sorts: [SortOption<Key>]
    @Binding var selection: SortOption<Key>
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            SortMenu(sorts: sorts, selection: $selection)
                .browseControls(tint: palette.text)
            Text(count)
                .font(.footnote)
                .foregroundStyle(palette.textMuted)
                .frame(minHeight: 32)
        }
    }
}
