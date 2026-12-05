import KivoCore
import SwiftUI

/// What Settings' sections share: the user as the server last said it, the
/// server's quality choices, and the last change of each row the server or
/// the device refused, so a section that's left and shown again still says so.
@MainActor
@Observable
final class SettingsStore {
    /// The user, whose playback settings the Playback, Audio, Subtitles and Quality sections show.
    private(set) var user: CurrentUser?
    /// Why reading the user failed.
    private(set) var loadFailure: String?
    /// The qualities a play can be limited to, once the server has said.
    private(set) var qualities: [QualityOption] = []
    /// Why reading the qualities failed.
    private(set) var qualitiesFailure: String?
    /// The change each row couldn't keep, by the row's name, with Retry.
    private(set) var failures: [String: SaveFailure] = [:]

    func load(using server: ServerModel) async {
        do {
            user = try await server.session.account.currentUser()
            loadFailure = nil
        } catch {
            loadFailure = error.problemSentence
        }
    }

    func loadQualities(using server: ServerModel) async {
        do {
            qualities = try await server.session.playback.qualityMenu()
            qualitiesFailure = nil
        } catch {
            qualitiesFailure = error.problemSentence
        }
    }

    /// A binding showing [value] that sends each change to the server with [send] and
    /// keeps the user it answers with; a refusal leaves [value] showing and says why under [row].
    func account<Value>(_ row: String, _ value: Value, send: @escaping (Value) async throws -> Done<CurrentUser>) -> Binding<Value> {
        Binding(get: { value }, set: { [self] new in saveAccount(row) { try await send(new) } })
    }

    /// A binding showing [value] that keeps each change on this device with [send];
    /// a failure says why under [row].
    func device<Value>(_ row: String, _ value: Value, send: @escaping (Value) async throws -> Void) -> Binding<Value> {
        Binding(get: { value }, set: { [self] new in keep(row) { try await send(new) } })
    }

    private func saveAccount(_ row: String, _ change: @escaping () async throws -> Done<CurrentUser>) {
        Task {
            guard let done = try? await change() else { return }
            if let saved = done.getOrNull() {
                user = saved
                failures[row] = nil
            } else if let failed = done.problemOrNull() {
                failures[row] = SaveFailure(message: failed.sentence) { [self] in saveAccount(row, change) }
            }
        }
    }

    private func keep(_ row: String, _ change: @escaping () async throws -> Void) {
        Task {
            do {
                try await change()
                failures[row] = nil
            } catch {
                failures[row] = SaveFailure(message: error.problemSentence) { [self] in keep(row, change) }
            }
        }
    }
}
