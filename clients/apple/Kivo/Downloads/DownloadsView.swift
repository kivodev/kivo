import KivoCore
import KivoUI
import SwiftUI

/// Downloads: Books, Movies and Shows, a show opening to its
/// episodes by season, each with its artwork, title and one line of
/// state, newest first, and while it's under way a ring at its end.
/// A row swipes to delete, a show all its episodes once confirmed; Edit
/// selects rows to delete together. While downloads convert or come, Keep
/// screen on keeps the screen on as the page shows.
/// Its foot gives the space they take and what's free. A ready download
/// plays here from its files, with or without the server.
struct DownloadsView: View {
    @Environment(AppModel.self) private var app
    @Environment(ServerModel.self) private var server
    @State private var editMode: EditMode = .inactive
    /// Selected rows: a download's ID, or a show's series ID for all its episodes.
    @State private var selection: Set<String> = []

    var body: some View {
        @Bindable var app = app
        let items = server.downloads
        let coming = items.contains {
            $0.status is DownloadStatusQueued || $0.status is DownloadStatusConverting || $0.status is DownloadStatusDownloading
        }
        let books = items.filter { $0.kind == .book }
        let movies = items.filter { $0.kind != .book && $0.seriesId == nil }
        let shows = Dictionary(grouping: items.filter { $0.seriesId != nil }) { $0.seriesId ?? "" }
            .sorted { ($0.value.map(\.createdAtMs).max() ?? 0) > ($1.value.map(\.createdAtMs).max() ?? 0) }
        Group {
            if items.isEmpty {
                ContentUnavailableView {
                    Label(String(localized: "Downloads"), systemImage: "arrow.down.circle")
                } description: {
                    Text("Downloaded books and videos appear here for offline playback.")
                } actions: {
                    if server.deletedDownloads > 0 { DeletedNotice(count: server.deletedDownloads) }
                }
            } else {
                List(selection: editMode.isEditing ? $selection : nil) {
                    if server.deletedDownloads > 0 {
                        DeletedNotice(count: server.deletedDownloads)
                            .listRowBackground(Color.clear)
                            .selectionDisabled()
                    }
                    if coming {
                        Section {
                            Toggle(String(localized: "Keep screen on"), isOn: $app.keepScreenOn)
                                .selectionDisabled()
                        }
                    }
                    if !books.isEmpty {
                        Section(String(localized: "Books")) { rows(books) }
                    }
                    if !movies.isEmpty {
                        Section(String(localized: "Movies")) { rows(movies) }
                    }
                    if !shows.isEmpty {
                        Section(String(localized: "Shows")) {
                            ForEach(shows, id: \.key) { show in
                                ShowItem(seriesId: show.key, episodes: show.value)
                            }
                        }
                    }
                    Section {} footer: { StorageLine() }
                }
                .listStyle(.insetGrouped)
                .readableRows()
                .scrollContentBackground(.hidden)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .downloadEditing(
            title: String(localized: "Downloads"), large: true, rows: (books + movies).map(\.id) + shows.map(\.key), items: items,
            editMode: $editMode, selection: $selection
        )
        // As the page shows, and as downloads or the setting change.
        .task(id: coming && app.keepScreenOn) {
            UIApplication.shared.isIdleTimerDisabled = coming && app.keepScreenOn
        }
        .onDisappear {
            UIApplication.shared.isIdleTimerDisabled = false
            if server.deletedDownloads > 0 { server.session.downloads?.deletionsSeen() }
        }
    }

    private func rows(_ items: [DownloadItem]) -> some View {
        ForEach(items, id: \.id) { item in
            DownloadRow(item: item)
        }
    }
}

/// A show's downloaded episodes, by season and number, with Edit to
/// delete several at once.
private struct ShowDownloadsView: View {
    let seriesId: String
    let title: String
    @Environment(ServerModel.self) private var server
    @Environment(\.dismiss) private var dismiss
    @State private var editMode: EditMode = .inactive
    @State private var selection: Set<String> = []

    var body: some View {
        let episodes = server.downloads
            .filter { $0.seriesId == seriesId }
            .sorted { ($0.season?.intValue ?? 0, $0.episode?.intValue ?? 0) < ($1.season?.intValue ?? 0, $1.episode?.intValue ?? 0) }
        let seasons = Dictionary(grouping: episodes) { $0.season?.intValue ?? 0 }.sorted { $0.key < $1.key }
        List(selection: editMode.isEditing ? $selection : nil) {
            ForEach(seasons, id: \.key) { season in
                Section(season.key == 0 ? String(localized: "Specials") : String(localized: "Season \(season.key)")) {
                    ForEach(season.value, id: \.id) { DownloadRow(item: $0, numbered: true) }
                }
            }
            Section {} footer: { StorageLine() }
        }
        .listStyle(.insetGrouped)
        .readableRows()
        .scrollContentBackground(.hidden)
        .downloadEditing(title: title, large: false, rows: episodes.map(\.id), items: episodes, editMode: $editMode, selection: $selection)
        .onChange(of: episodes.isEmpty) {
            if episodes.isEmpty { dismiss() }
        }
    }
}

private extension View {
    /// Edit for a list of downloads: [title], or "3 Selected" while rows are selected, and a bottom
    /// bar with Select All or Deselect All and Delete, which asks once for every row selected.
    func downloadEditing(
        title: String, large: Bool, rows: [String], items: [DownloadItem],
        editMode: Binding<EditMode>, selection: Binding<Set<String>>
    ) -> some View {
        modifier(DownloadEditing(title: title, large: large, rows: rows, items: items, editMode: editMode, selection: selection))
    }
}

/// [rows] are the selection IDs: a download's ID, or a show's series ID for all its episodes.
private struct DownloadEditing: ViewModifier {
    let title: String
    let large: Bool
    let rows: [String]
    let items: [DownloadItem]
    @Binding var editMode: EditMode
    @Binding var selection: Set<String>
    @Environment(\.kivoPalette) private var palette
    @State private var deleting: DownloadDeletion?

    func body(content: Content) -> some View {
        let editing = editMode.isEditing
        let selected = selection.intersection(rows)
        content
            .navigationTitle(editing && !selected.isEmpty ? String(localized: "\(selected.count) Selected") : title)
            .toolbarTitleDisplayMode(large && !editing ? .large : .inline)
            .environment(\.editMode, $editMode)
            .toolbar {
                if !rows.isEmpty {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(editing ? String(localized: "Done") : String(localized: "Edit")) {
                            withAnimation {
                                editMode = editing ? .inactive : .active
                                selection = []
                            }
                        }
                        .fontWeight(editing ? .semibold : .regular)
                        .accessibilityIdentifier("downloads-edit")
                    }
                }
                if editing {
                    ToolbarItemGroup(placement: .bottomBar) {
                        let all = !rows.isEmpty && selected.count == rows.count
                        Button(all ? String(localized: "Deselect All") : String(localized: "Select All")) {
                            selection = all ? [] : Set(rows)
                        }
                        .accessibilityIdentifier("downloads-select-all")
                        Spacer()
                        Button(selected.isEmpty ? String(localized: "Delete") : String(localized: "Delete (\(selected.count))"), role: .destructive) {
                            deleting = DownloadDeletion(
                                rows: selected.count,
                                items: items.filter { selected.contains($0.id) || selected.contains($0.seriesId ?? "") }
                            )
                        }
                        .tint(palette.danger)
                        .disabled(selected.isEmpty)
                        .accessibilityIdentifier("downloads-delete-selected")
                    }
                }
            }
            .toolbar(editing ? .hidden : .automatic, for: .tabBar)
            .downloadDeletion($deleting) {
                withAnimation {
                    editMode = .inactive
                    selection = []
                }
            }
            .onChange(of: rows.isEmpty) {
                if rows.isEmpty {
                    editMode = .inactive
                    selection = []
                }
            }
    }
}

/// A show in Downloads: it opens to its episodes, or while editing is
/// selected, and swipes to delete them all once confirmed. Its row draws
/// its own end, so the list's chevron is hidden behind it.
private struct ShowItem: View {
    let seriesId: String
    let episodes: [DownloadItem]
    @Environment(\.editMode) private var editMode
    @State private var deleting: DownloadDeletion?

    var body: some View {
        ShowRow(episodes: episodes, editing: editMode?.wrappedValue.isEditing == true)
            .background {
                if editMode?.wrappedValue.isEditing != true {
                    NavigationLink {
                        ShowDownloadsView(seriesId: seriesId, title: episodes.first?.seriesTitle ?? "")
                            .kivoPageBackground()
                    } label: {
                        EmptyView()
                    }
                    .opacity(0)
                }
            }
            .swipeActions(edge: .trailing) {
                Button {
                    deleting = DownloadDeletion(episodes: episodes)
                } label: {
                    Label(String(localized: "Delete"), systemImage: "trash")
                }
                .tint(.red)
            }
            .downloadDeletion($deleting) {}
    }
}

/// Downloads about to be deleted together, and how the confirmation asks:
/// "Delete 6 episodes (2.1 GB)?".
private struct DownloadDeletion {
    let ids: [String]
    /// "Delete 6 episodes (2.1 GB)", or "Delete 2 items (1.4 GB)".
    let action: String

    var question: String { "\(action)?" }

    /// A show's episodes.
    init(episodes: [DownloadItem]) {
        ids = episodes.map(\.id)
        let size = Display.app.size(bytes: episodes.reduce(Int64(0)) { $0 + $1.sizeBytes })
        action = episodes.count == 1
            ? String(localized: "Delete 1 episode (\(size))")
            : String(localized: "Delete \(episodes.count) episodes (\(size))")
    }

    /// Selected rows, a show among them standing for all its episodes.
    init(rows: Int, items: [DownloadItem]) {
        ids = items.map(\.id)
        let size = Display.app.size(bytes: items.reduce(Int64(0)) { $0 + $1.sizeBytes })
        action = rows == 1
            ? String(localized: "Delete 1 item (\(size))")
            : String(localized: "Delete \(rows) items (\(size))")
    }
}

private extension View {
    /// Asks before deleting [deletion]'s downloads, then deletes them, those under way cancelled.
    func downloadDeletion(_ deletion: Binding<DownloadDeletion?>, deleted: @escaping () -> Void) -> some View {
        modifier(DownloadDeletionDialog(deletion: deletion, deleted: deleted))
    }
}

private struct DownloadDeletionDialog: ViewModifier {
    @Binding var deletion: DownloadDeletion?
    let deleted: () -> Void
    @Environment(ServerModel.self) private var server

    func body(content: Content) -> some View {
        content.confirmationDialog(
            deletion?.question ?? "",
            isPresented: Binding(get: { deletion != nil }, set: { if !$0 { deletion = nil } }),
            titleVisibility: .visible,
            presenting: deletion
        ) { deletion in
            Button(String(localized: "Delete"), role: .destructive) {
                deleted()
                // Downloads that can't be deleted stay in the list, and the app says why.
                Task { server.tell(try? await server.session.downloads?.delete(ids: deletion.ids)) }
            }
            .accessibilityIdentifier("download-delete-confirm")
        }
    }
}

/// "2 downloads were removed because they're no longer available to you."
private struct DeletedNotice: View {
    let count: Int32
    @Environment(\.kivoPalette) private var palette

    var body: some View {
        Text(count == 1
            ? String(localized: "1 download removed: no longer available.")
            : String(localized: "\(count) downloads removed: no longer available."))
            .font(.footnote)
            .foregroundStyle(palette.textMuted)
    }
}

/// "3.2 GB used · 41 GB free".
private struct StorageLine: View {
    @Environment(ServerModel.self) private var server
    @State private var storage: DownloadStorage?

    var body: some View {
        Text(storage.map { String(localized: "\(Display.app.size(bytes: $0.usedBytes)) used · \(Display.app.size(bytes: $0.freeBytes)) free") } ?? " ")
            .frame(maxWidth: .infinity)
            .accessibilityIdentifier("download-storage")
            .task(id: server.downloads.map { String(describing: $0.status) }) {
                storage = try? await server.session.downloads?.storage()
            }
    }
}
