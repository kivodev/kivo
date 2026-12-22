import AVFoundation
import CoreMedia
import Foundation
import KivoCore
import Synchronization

/// Raises quiet speech and evens out audiobook loudness in real time without
/// clipping, matching the Android book engine's curve.
struct VolumeBoostProcessor {
    private let attackSeconds = VolumeBoost.companion.ATTACK_SECONDS
    private let releaseSeconds = VolumeBoost.companion.RELEASE_SECONDS
    private let thresholdLinear = VolumeBoost.companion.THRESHOLD_LINEAR
    private let limiterKnee = VolumeBoost.companion.LIMITER_KNEE
    private let limiterSpan = VolumeBoost.companion.LIMITER_CEILING - VolumeBoost.companion.LIMITER_KNEE

    private var envelope: Float = 0
    private var attackCoeff: Float = 0
    private var releaseCoeff: Float = 0

    mutating func configure(sampleRate: Double) {
        let rate = max(1, sampleRate)
        attackCoeff = Float(exp(-1.0 / (attackSeconds * rate)))
        releaseCoeff = Float(exp(-1.0 / (releaseSeconds * rate)))
        envelope = 0
    }

    mutating func reset() {
        envelope = 0
    }

    mutating func processNonInterleavedFloat(_ channels: [UnsafeMutablePointer<Float>], frameCount: Int, boost: BoostParams) {
        guard boost.level != .off, !channels.isEmpty, frameCount > 0 else { return }
        let channelCount = channels.count
        for frame in 0 ..< frameCount {
            var peak: Float = 0
            for c in 0 ..< channelCount {
                let magnitude = abs(channels[c][frame])
                if magnitude > peak { peak = magnitude }
            }
            let gain = frameGain(peak: peak, params: boost)
            for c in 0 ..< channelCount {
                channels[c][frame] = softLimit(channels[c][frame] * gain)
            }
        }
    }

    mutating func processInterleavedFloat(_ samples: UnsafeMutablePointer<Float>, frameCount: Int, channelCount: Int, boost: BoostParams) {
        guard boost.level != .off, channelCount > 0, frameCount > 0 else { return }
        for frame in 0 ..< frameCount {
            let base = frame * channelCount
            var peak: Float = 0
            for c in 0 ..< channelCount {
                let magnitude = abs(samples[base + c])
                if magnitude > peak { peak = magnitude }
            }
            let gain = frameGain(peak: peak, params: boost)
            for c in 0 ..< channelCount {
                samples[base + c] = softLimit(samples[base + c] * gain)
            }
        }
    }

    mutating func processNonInterleavedInt16(_ channels: [UnsafeMutablePointer<Int16>], frameCount: Int, boost: BoostParams) {
        guard boost.level != .off, !channels.isEmpty, frameCount > 0 else { return }
        let channelCount = channels.count
        for frame in 0 ..< frameCount {
            var peak: Float = 0
            for c in 0 ..< channelCount {
                let magnitude = abs(Float(channels[c][frame]) / 32_768)
                if magnitude > peak { peak = magnitude }
            }
            let gain = frameGain(peak: peak, params: boost)
            for c in 0 ..< channelCount {
                let limited = softLimit((Float(channels[c][frame]) / 32_768) * gain)
                channels[c][frame] = Int16(max(-32_768, min(32_767, Int((limited * 32_767).rounded()))))
            }
        }
    }

    mutating func processInterleavedInt16(_ samples: UnsafeMutablePointer<Int16>, frameCount: Int, channelCount: Int, boost: BoostParams) {
        guard boost.level != .off, channelCount > 0, frameCount > 0 else { return }
        for frame in 0 ..< frameCount {
            let base = frame * channelCount
            var peak: Float = 0
            for c in 0 ..< channelCount {
                let magnitude = abs(Float(samples[base + c]) / 32_768)
                if magnitude > peak { peak = magnitude }
            }
            let gain = frameGain(peak: peak, params: boost)
            for c in 0 ..< channelCount {
                let limited = softLimit((Float(samples[base + c]) / 32_768) * gain)
                samples[base + c] = Int16(max(-32_768, min(32_767, Int((limited * 32_767).rounded()))))
            }
        }
    }

    private mutating func frameGain(peak: Float, params: BoostParams) -> Float {
        let coeff = peak > envelope ? attackCoeff : releaseCoeff
        envelope = coeff * envelope + (1 - coeff) * peak
        if envelope <= thresholdLinear { return params.makeupLinear }
        return params.makeupLinear * powf(thresholdLinear / envelope, params.slope)
    }

    private func softLimit(_ sample: Float) -> Float {
        let magnitude = abs(sample)
        if magnitude <= limiterKnee { return sample }
        let shaped = limiterKnee + limiterSpan * tanhf((magnitude - limiterKnee) / limiterSpan)
        return sample >= 0 ? shaped : -shaped
    }
}

/// Copy the core's tuning before rendering so the callback stays entirely in Swift.
struct BoostParams {
    let level: VolumeBoost
    let slope: Float
    let makeupLinear: Float

    init(_ level: VolumeBoost) {
        self.level = level
        slope = level.slope
        makeupLinear = level.makeupLinear
    }
}

/// Builds a pre-effects AVAudioMix tap for book items while boost is active,
/// reading the live boost level on the render thread so level changes apply
/// immediately without rebuilding the mix. Pre-effects runs before
/// AVPlayer.volume, so the sleep timer's fade stays smooth.
final class BookVolumeBoost: Sendable {
    private let levels = VolumeBoost.allCases.map(BoostParams.init)
    private let index = Atomic<Int>(Int(VolumeBoost.off.ordinal))

    fileprivate var parameters: BoostParams { levels[index.load(ordering: .relaxed)] }

    var boost: VolumeBoost {
        get { parameters.level }
        set { index.store(Int(newValue.ordinal), ordering: .relaxed) }
    }

    func makeAudioMix(for asset: AVAsset) async -> AVAudioMix? {
        guard boost != .off else { return nil }
        guard let tracks = try? await asset.loadTracks(withMediaType: .audio), let track = tracks.first else {
            return nil
        }
        let context = TapContext(boost: self)
        let retained = Unmanaged.passRetained(context).toOpaque()
        var callbacks = MTAudioProcessingTapCallbacks(
            version: kMTAudioProcessingTapCallbacksVersion_0,
            clientInfo: retained,
            init: tapInit,
            finalize: tapFinalize,
            prepare: tapPrepare,
            unprepare: tapUnprepare,
            process: tapProcess
        )
        var tap: MTAudioProcessingTap?
        let status = MTAudioProcessingTapCreate(
            kCFAllocatorDefault,
            &callbacks,
            kMTAudioProcessingTapCreationFlag_PreEffects,
            &tap
        )
        guard status == noErr, let tap else {
            Unmanaged<TapContext>.fromOpaque(retained).release()
            return nil
        }
        let parameters = AVMutableAudioMixInputParameters(track: track)
        parameters.audioTapProcessor = tap
        let mix = AVMutableAudioMix()
        mix.inputParameters = [parameters]
        return mix
    }
}

private final class TapContext {
    let boost: BookVolumeBoost
    var processor = VolumeBoostProcessor()
    var isFloat = true
    var isNonInterleaved = true
    var bitsPerChannel: UInt32 = 32
    var channelCount = 2
    /// Pre-sized channel pointer scratch buffers so the real-time process callback allocates nothing.
    var floatChannels: [UnsafeMutablePointer<Float>] = []
    var int16Channels: [UnsafeMutablePointer<Int16>] = []

    init(boost: BookVolumeBoost) {
        self.boost = boost
    }
}

private let tapInit: MTAudioProcessingTapInitCallback = { _, clientInfo, tapStorageOut in
    tapStorageOut.pointee = clientInfo
}

private let tapFinalize: MTAudioProcessingTapFinalizeCallback = { tap in
    Unmanaged<TapContext>.fromOpaque(MTAudioProcessingTapGetStorage(tap)).release()
}

private let tapPrepare: MTAudioProcessingTapPrepareCallback = { tap, _, processingFormat in
    let context = Unmanaged<TapContext>.fromOpaque(MTAudioProcessingTapGetStorage(tap)).takeUnretainedValue()
    let asbd = processingFormat.pointee
    context.processor.configure(sampleRate: asbd.mSampleRate)
    context.isFloat = (asbd.mFormatFlags & kAudioFormatFlagIsFloat) != 0
    context.isNonInterleaved = (asbd.mFormatFlags & kAudioFormatFlagIsNonInterleaved) != 0
    context.bitsPerChannel = asbd.mBitsPerChannel
    context.channelCount = max(1, Int(asbd.mChannelsPerFrame))
    context.floatChannels.reserveCapacity(context.channelCount)
    context.int16Channels.reserveCapacity(context.channelCount)
}

private let tapUnprepare: MTAudioProcessingTapUnprepareCallback = { tap in
    let context = Unmanaged<TapContext>.fromOpaque(MTAudioProcessingTapGetStorage(tap)).takeUnretainedValue()
    context.processor.reset()
}

private let tapProcess: MTAudioProcessingTapProcessCallback = { tap, numberFrames, _, bufferListInOut, numberFramesOut, flagsOut in
    let status = MTAudioProcessingTapGetSourceAudio(tap, numberFrames, bufferListInOut, flagsOut, nil, numberFramesOut)
    guard status == noErr else { return }
    let frames = Int(numberFramesOut.pointee)
    guard frames > 0 else { return }

    let context = Unmanaged<TapContext>.fromOpaque(MTAudioProcessingTapGetStorage(tap)).takeUnretainedValue()
    let boost = context.boost.parameters
    guard boost.level != .off else { return }

    let buffers = UnsafeMutableAudioBufferListPointer(bufferListInOut)
    guard !buffers.isEmpty else { return }

    if context.isFloat && context.bitsPerChannel == 32 {
        if context.isNonInterleaved {
            context.floatChannels.removeAll(keepingCapacity: true)
            for buffer in buffers {
                guard let data = buffer.mData else { return }
                context.floatChannels.append(data.assumingMemoryBound(to: Float.self))
            }
            context.processor.processNonInterleavedFloat(context.floatChannels, frameCount: frames, boost: boost)
        } else if let data = buffers[0].mData {
            let channels = max(1, Int(buffers[0].mNumberChannels))
            context.processor.processInterleavedFloat(data.assumingMemoryBound(to: Float.self), frameCount: frames, channelCount: channels, boost: boost)
        }
    } else if !context.isFloat && context.bitsPerChannel == 16 {
        if context.isNonInterleaved {
            context.int16Channels.removeAll(keepingCapacity: true)
            for buffer in buffers {
                guard let data = buffer.mData else { return }
                context.int16Channels.append(data.assumingMemoryBound(to: Int16.self))
            }
            context.processor.processNonInterleavedInt16(context.int16Channels, frameCount: frames, boost: boost)
        } else if let data = buffers[0].mData {
            let channels = max(1, Int(buffers[0].mNumberChannels))
            context.processor.processInterleavedInt16(data.assumingMemoryBound(to: Int16.self), frameCount: frames, channelCount: channels, boost: boost)
        }
    }
}
