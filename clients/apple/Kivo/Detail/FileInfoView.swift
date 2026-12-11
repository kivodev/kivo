import KivoCore
import KivoUI
import SwiftUI

/// File info: the selected version's file, its container, size, length,
/// bitrate and resolution, and each track in full (FileInfoRow). It opens
/// from the page's ⋯ menu.
struct FileInfoView: View {
    let facts: FileFacts
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        List(FileInfoRow.rows(facts)) { row in
            LabeledContent(row.label, value: row.value)
                .textSelection(.enabled)
        }
        .navigationTitle(String(localized: "File info"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(String(localized: "Done")) { dismiss() }
            }
        }
    }
}
