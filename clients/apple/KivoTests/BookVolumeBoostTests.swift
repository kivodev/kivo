import AVFoundation
import KivoCore
import XCTest
@testable import Kivo

final class BookVolumeBoostTests: XCTestCase {
    private func sine(amplitude: Float, frames: Int) -> [Float] {
        (0 ..< frames).map { frame in
            sinf(2 * .pi * 440 * Float(frame) / 48_000) * amplitude
        }
    }

    private func rms(_ samples: [Float]) -> Float {
        guard !samples.isEmpty else { return 0 }
        let sum = samples.reduce(Float(0)) { $0 + $1 * $1 }
        return sqrtf(sum / Float(samples.count))
    }

    func testOffLeavesSamplesUntouched() {
        var processor = VolumeBoostProcessor()
        processor.configure(sampleRate: 48_000)
        var left = sine(amplitude: 0.1, frames: 512)
        var right = left
        let original = left
        left.withUnsafeMutableBufferPointer { l in
            right.withUnsafeMutableBufferPointer { r in
                processor.processNonInterleavedFloat([l.baseAddress!, r.baseAddress!], frameCount: 512, boost: BoostParams(.off))
            }
        }
        XCTAssertEqual(left, original)
        XCTAssertEqual(right, original)
    }

    func testLevelsLiftQuietSpeechProgressivelyWithoutClipping() {
        checkLevels(sine(amplitude: 0.08, frames: 4_800), minimumRatio: 1.25)
    }

    func testBoostDoesNotTurnDownLoudNarrationOrTheWordsAfterIt() {
        let loud = sine(amplitude: 0.8, frames: 24_000)
        let quiet = sine(amplitude: 0.05, frames: 4_800)
        checkLevels(loud)
        checkLevels(loud + quiet, skip: loud.count)
    }

    private func checkLevels(_ input: [Float], skip: Int = 0, minimumRatio: Float = 1) {
        let levels: [VolumeBoost] = [.off, .low, .medium, .high]
        let energies: [Float] = levels.map { boost in
            var processor = VolumeBoostProcessor()
            processor.configure(sampleRate: 48_000)
            var left = input
            var right = input
            left.withUnsafeMutableBufferPointer { l in
                right.withUnsafeMutableBufferPointer { r in
                    processor.processNonInterleavedFloat([l.baseAddress!, r.baseAddress!], frameCount: input.count, boost: BoostParams(boost))
                }
            }
            XCTAssertTrue(left.allSatisfy { abs($0) <= VolumeBoost.companion.LIMITER_CEILING }, "\(boost) clipped")
            return rms(Array(left.dropFirst(skip)))
        }
        for i in 0 ..< energies.count - 1 {
            XCTAssertGreaterThan(energies[i + 1], energies[i] * minimumRatio, "\(levels[i + 1]) should be louder than \(levels[i])")
        }
    }

    func testLoudTransientsStayBelowFullScale() {
        var processor = VolumeBoostProcessor()
        processor.configure(sampleRate: 48_000)
        var interleaved = (0 ..< 1_024).map { $0.isMultiple(of: 2) ? Float(0.95) : Float(-0.95) }
        interleaved.withUnsafeMutableBufferPointer { ptr in
            processor.processInterleavedFloat(ptr.baseAddress!, frameCount: 512, channelCount: 2, boost: BoostParams(.high))
        }
        XCTAssertTrue(interleaved.allSatisfy { $0.isFinite && abs($0) <= VolumeBoost.companion.LIMITER_CEILING })
    }

    func testLiveLevelsMatchCore() {
        let tap = BookVolumeBoost()
        for level in VolumeBoost.allCases {
            tap.boost = level
            XCTAssertEqual(tap.boost, level)
        }
    }

    func testAudioMixIsNilWhenOffAndAttachedWhenBoosted() async throws {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "two-audio", withExtension: "mp4"))
        let asset = AVURLAsset(url: url)
        let boost = BookVolumeBoost()

        let none = await boost.makeAudioMix(for: asset)
        XCTAssertNil(none)

        boost.boost = .medium
        let mix = await boost.makeAudioMix(for: asset)
        XCTAssertNotNil(mix)
        XCTAssertNotNil(mix?.inputParameters.first?.audioTapProcessor)
    }
}
