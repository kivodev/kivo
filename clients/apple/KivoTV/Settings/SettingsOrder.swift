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

    enum Outcome {
        case saved([Row])
        case failed(String)
    }

    private var confirmed: [Row] = []

    func receive(_ rows: [Row]) {
        if rows != confirmed { failure = nil }
        confirmed = rows
        guard !saving else { return }
        self.rows = rows
    }

    func save(_ next: [Row], using send: @escaping ([Row]) async throws -> Outcome) {
        guard !resetting else { return }
        rows = next
        failure = nil
        guard !saving else { return }
        saving = true
        var baseline = confirmed
        Task { [self] in
            defer {
                rows = confirmed
                saving = false
            }
            var sent = next
            while true {
                guard let result = try? await send(sent) else { return }
                switch result {
                case .saved(let updated):
                    confirmed = updated
                case .failed(let message):
                    // A retry of the full snapshot would undo a live change.
                    guard confirmed == baseline else { return }
                    if rows == sent {
                        failure = SaveFailure(message: message) { [weak self] in self?.save(sent, using: send) }
                        return
                    }
                }
                guard rows != sent else { return }
                baseline = confirmed
                sent = rows
            }
        }
    }
}

extension SettingsOrder where Row == HomeLayoutRow {
    /// The replacement order is unknown until the server returns it.
    func reset(_ home: SessionHome) {
        guard !saving else { return }
        saving = true
        resetting = true
        failure = nil
        Task { [self] in
            defer {
                rows = confirmed
                saving = false
                resetting = false
            }
            guard let result = try? await home.resetRows() else { return }
            if let reset = result.getOrNull() as? [HomeLayoutRow] {
                confirmed = reset
            } else if let problem = result.problemOrNull() {
                failure = SaveFailure(message: problem.sentence) { [weak self] in self?.reset(home) }
            }
        }
    }
}
