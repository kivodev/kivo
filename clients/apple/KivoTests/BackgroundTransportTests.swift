import Foundation
import KivoCore
import XCTest
@testable import Kivo

final class BackgroundTransportTests: XCTestCase {
    private var tempDir: URL!

    override func setUpWithError() throws {
        tempDir = FileManager.default.temporaryDirectory.appendingPathComponent("kivo-transport-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: tempDir, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        try? FileManager.default.removeItem(at: tempDir)
    }

    func testInvalidURLFailsAndClearsRunning() {
        let transport = makeTransport()
        var failed: TransferEventFailed?
        transport.events = { event in
            if let f = event as? TransferEventFailed { failed = f }
        }
        let destination = tempDir.appendingPathComponent("out.mp4").path
        transport.start(request: TransferRequest(id: "d1", url: "ht tp://bad url", authorization: nil, destination: destination, cellular: false))

        XCTAssertNotNil(failed)
        XCTAssertEqual(failed?.id, "d1")
        XCTAssertTrue(transport.running().isEmpty)
    }

    func testExternalCancelWithoutResumeDataReportsFailure() {
        let transport = makeTransport()
        var failed: TransferEventFailed?
        transport.events = { event in
            if let f = event as? TransferEventFailed { failed = f }
        }
        let session = URLSession(configuration: .ephemeral)
        let task = session.downloadTask(with: URL(string: "http://127.0.0.1:9/file")!)
        task.taskDescription = "d2\n\(tempDir.appendingPathComponent("out.mp4").path)"
        let cancelled = NSError(domain: NSURLErrorDomain, code: NSURLErrorCancelled)
        transport.urlSession(session, task: task, didCompleteWithError: cancelled)

        XCTAssertNotNil(failed)
        XCTAssertEqual(failed?.id, "d2")
        session.invalidateAndCancel()
    }

    private func makeTransport() -> BackgroundTransport {
        BackgroundTransport(resumeFolder: tempDir.appendingPathComponent("resume", isDirectory: true)) { _, delegate in
            URLSession(configuration: .ephemeral, delegate: delegate, delegateQueue: nil)
        }
    }
}
