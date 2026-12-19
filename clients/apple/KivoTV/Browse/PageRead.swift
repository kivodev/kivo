import KivoCore
import KivoUI
import SwiftUI

/// Core retries an outage. Keep the last answer across SwiftUI task restarts,
/// but surface a refusal even when the page has previously loaded.
struct PageRead<Value: Equatable> {
    private(set) var value: Value?
    private(set) var problem: RequestProblem?

    mutating func receive(_ answer: Value?, problem: RequestProblem?) {
        if let answer {
            if value != answer { value = answer }
            self.problem = nil
        } else if let problem, value == nil || !problem.isUnreachable {
            self.problem = problem
        }
    }
}

struct PageFailure: View {
    let title: String
    let problem: RequestProblem
    var retry: (() -> Void)?

    var body: some View {
        if problem.isUnreachable {
            UnreachableView(retry: retry)
        } else {
            MessageView(title, sentence: problem.sentence)
        }
    }
}

/// Where a screen's content would be, when it has none to show because the
/// server doesn't answer: Retry asks again at once.
struct UnreachableView: View {
    var retry: (() -> Void)?
    @Environment(ServerModel.self) private var server

    var body: some View {
        MessageView(
            String(localized: "Can't reach \(server.serverName)."),
            sentence: retry == nil ? String(localized: "Check your connection. Retrying automatically.") : String(localized: "Check your connection."),
            action: (label: String(localized: "Retry"), run: retry ?? server.session.retryNow)
        )
    }
}
