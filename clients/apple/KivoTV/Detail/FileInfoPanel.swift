import KivoCore
import KivoUI
import SwiftUI

/// File info over a title's page: each line's label and value
/// (FileInfoRow), laid out as Stream info's panel is. Each value takes
/// focus so the remote scrolls through them, since a file can have many
/// tracks, and long values wrap.
struct FileInfoPanel: View {
    let facts: FileFacts
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        NavigationStack {
            ScrollView {
                Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: KivoTokens.spacing * 10, verticalSpacing: KivoTokens.spacing * 3) {
                    ForEach(FileInfoRow.rows(facts)) { row in
                        GridRow {
                            Text(row.label)
                                .foregroundStyle(palette.textMuted)
                            Text(row.value)
                                .fixedSize(horizontal: false, vertical: true)
                                .focusable()
                        }
                    }
                }
                .font(.callout)
                .padding(.horizontal, KivoTokens.spacing * 20)
                .padding(.vertical, KivoTokens.spacing * 10)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .navigationTitle(String(localized: "File info"))
        }
    }
}
