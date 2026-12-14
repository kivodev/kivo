import KivoCore
import Observation

/// Home and Libraries both save the full order. Keep edits responsive while
/// sending one snapshot at a time, skipping any superseded during a write.
@MainActor
@Observable
final class SettingsOrder<Row: Equatable> {
    private(set) var rows: [Row] = []
    private(set) var saving = false
    private(set) var resetting = false
    private(set) var failure: SaveFailure?

    func receive(_ rows: [Row]) {
        guard !saving else { return }
        self.rows = rows
    }

    func save(_ next: [Row], using send: @escaping ([Row]) async throws -> String?) {
        guard !resetting else { return }
        var confirmed = rows
        rows = next
        failure = nil
        guard !saving else { return }
        saving = true
        Task {
            defer { saving = false }
            var sent = next
            while true {
                let problem: String?
                do {
                    problem = try await send(sent)
                } catch {
                    // Core throws only on cancellation.
                    rows = confirmed
                    return
                }
                if problem == nil { confirmed = sent }
                if rows != sent {
                    sent = rows
                    continue
                }
                if let problem {
                    rows = confirmed
                    failure = SaveFailure(message: problem) { [weak self] in self?.save(sent, using: send) }
                }
                return
            }
        }
    }
}

extension SettingsOrder where Row == HomeRowInfo {
    /// The replacement order is unknown until the server returns it.
    func reset(_ home: SessionHome) {
        guard !saving else { return }
        saving = true
        resetting = true
        failure = nil
        Task {
            defer {
                saving = false
                resetting = false
            }
            guard let result = try? await home.resetRows() else { return }
            if let reset = result.getOrNull() as? [HomeRowInfo] {
                rows = reset
            } else if let problem = result.problemOrNull() {
                failure = SaveFailure(message: problem.sentence) { [weak self] in self?.reset(home) }
            }
        }
    }
}
