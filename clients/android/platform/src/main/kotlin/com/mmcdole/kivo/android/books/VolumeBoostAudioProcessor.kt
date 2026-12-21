package com.mmcdole.kivo.android.books

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.UnhandledAudioFormatException
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import watch.kivo.player.core.settings.VolumeBoost
import java.nio.ByteBuffer
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.tanh

/**
 * Raises quiet speech and evens out audiobook loudness in real time without
 * clipping. Stays active for supported PCM formats so changing [boost]
 * takes effect on the next audio buffer without reconfiguring the sink;
 * [VolumeBoost.Off] passes samples through untouched.
 */
@OptIn(UnstableApi::class)
internal class VolumeBoostAudioProcessor : BaseAudioProcessor() {
    @Volatile
    var boost: VolumeBoost = VolumeBoost.Off

    private var envelope = 0f
    private var attackCoeff = 0f
    private var releaseCoeff = 0f

    override fun onConfigure(inputAudioFormat: AudioFormat): AudioFormat {
        if (inputAudioFormat.encoding != C.ENCODING_PCM_16BIT && inputAudioFormat.encoding != C.ENCODING_PCM_FLOAT) {
            throw UnhandledAudioFormatException(inputAudioFormat)
        }
        val rate = inputAudioFormat.sampleRate.coerceAtLeast(1).toDouble()
        attackCoeff = exp(-1.0 / (ATTACK_SECONDS * rate)).toFloat()
        releaseCoeff = exp(-1.0 / (RELEASE_SECONDS * rate)).toFloat()
        return inputAudioFormat
    }

    override fun queueInput(inputBuffer: ByteBuffer) {
        val remaining = inputBuffer.remaining()
        if (remaining == 0) return
        val level = boost
        val out = replaceOutputBuffer(remaining)
        if (level == VolumeBoost.Off) {
            out.put(inputBuffer)
            out.flip()
            return
        }
        val channels = inputAudioFormat.channelCount.coerceAtLeast(1)
        val params = level.params()
        when (inputAudioFormat.encoding) {
            C.ENCODING_PCM_16BIT -> processPcm16(inputBuffer, out, channels, params)
            C.ENCODING_PCM_FLOAT -> processPcmFloat(inputBuffer, out, channels, params)
            else -> out.put(inputBuffer)
        }
        out.flip()
    }

    override fun onFlush() {
        envelope = 0f
    }

    override fun onReset() {
        envelope = 0f
    }

    private fun processPcm16(input: ByteBuffer, output: ByteBuffer, channels: Int, params: BoostParams) {
        val frameBytes = channels * 2
        val frames = input.remaining() / frameBytes
        val frame = FloatArray(channels)
        for (f in 0 until frames) {
            var peak = 0f
            for (c in 0 until channels) {
                val sample = input.getShort() / 32768f
                frame[c] = sample
                val magnitude = abs(sample)
                if (magnitude > peak) peak = magnitude
            }
            val gain = frameGain(peak, params)
            for (c in 0 until channels) {
                val limited = softLimit(frame[c] * gain)
                output.putShort((limited * 32767f).roundToInt().coerceIn(-32768, 32767).toShort())
            }
        }
        if (input.hasRemaining()) output.put(input)
    }

    private fun processPcmFloat(input: ByteBuffer, output: ByteBuffer, channels: Int, params: BoostParams) {
        val frameBytes = channels * 4
        val frames = input.remaining() / frameBytes
        val frame = FloatArray(channels)
        for (f in 0 until frames) {
            var peak = 0f
            for (c in 0 until channels) {
                val sample = input.getFloat()
                frame[c] = sample
                val magnitude = abs(sample)
                if (magnitude > peak) peak = magnitude
            }
            val gain = frameGain(peak, params)
            for (c in 0 until channels) {
                output.putFloat(softLimit(frame[c] * gain))
            }
        }
        if (input.hasRemaining()) output.put(input)
    }

    private fun frameGain(peak: Float, params: BoostParams): Float {
        val coeff = if (peak > envelope) attackCoeff else releaseCoeff
        envelope = coeff * envelope + (1f - coeff) * peak
        if (envelope <= THRESHOLD_LINEAR) return params.makeupLinear
        return params.makeupLinear * (THRESHOLD_LINEAR / envelope).pow(params.slope)
    }

    private fun softLimit(sample: Float): Float {
        val magnitude = abs(sample)
        if (magnitude <= LIMITER_KNEE) return sample
        val shaped = LIMITER_KNEE + LIMITER_SPAN * tanh(((magnitude - LIMITER_KNEE) / LIMITER_SPAN).toDouble()).toFloat()
        return if (sample >= 0f) shaped else -shaped
    }
}

private data class BoostParams(val slope: Float, val makeupLinear: Float)

private fun VolumeBoost.params(): BoostParams = when (this) {
    VolumeBoost.Off -> BoostParams(0f, 1f)
    VolumeBoost.Low -> BoostParams(slope = 1f - 1f / 2f, makeupLinear = 1.9952623f) // +6 dB
    VolumeBoost.Medium -> BoostParams(slope = 1f - 1f / 3f, makeupLinear = 3.5481339f) // +11 dB
    VolumeBoost.High -> BoostParams(slope = 1f - 1f / 4f, makeupLinear = 5.623413f) // +15 dB
}

private const val ATTACK_SECONDS = 0.005
private const val RELEASE_SECONDS = 0.200
private const val THRESHOLD_LINEAR = 0.063095734f // -24 dBFS
private const val LIMITER_KNEE = 0.7079458f // -3 dBFS
private const val LIMITER_CEILING = 0.9440609f // -0.5 dBFS
private const val LIMITER_SPAN = LIMITER_CEILING - LIMITER_KNEE
