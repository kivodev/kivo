package com.mmcdole.kivo.android.books

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.StreamMetadata
import androidx.media3.common.audio.AudioProcessor.UnhandledAudioFormatException
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import watch.kivo.player.core.settings.VolumeBoost
import watch.kivo.player.core.settings.VolumeBoost.Companion.ATTACK_SECONDS
import watch.kivo.player.core.settings.VolumeBoost.Companion.LIMITER_CEILING
import watch.kivo.player.core.settings.VolumeBoost.Companion.LIMITER_KNEE
import watch.kivo.player.core.settings.VolumeBoost.Companion.RELEASE_SECONDS
import watch.kivo.player.core.settings.VolumeBoost.Companion.THRESHOLD_LINEAR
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

    private var frame = FloatArray(0)
    private var envelope = 0f
    private var attackCoeff = 0f
    private var releaseCoeff = 0f

    override fun onConfigure(inputAudioFormat: AudioFormat): AudioFormat {
        if (inputAudioFormat.encoding != C.ENCODING_PCM_16BIT && inputAudioFormat.encoding != C.ENCODING_PCM_FLOAT) {
            throw UnhandledAudioFormatException(inputAudioFormat)
        }
        return inputAudioFormat
    }

    override fun onFlush(streamMetadata: StreamMetadata) {
        envelope = 0f
        if (inputAudioFormat == AudioFormat.NOT_SET) return
        if (frame.size != inputAudioFormat.channelCount) frame = FloatArray(inputAudioFormat.channelCount)
        val rate = inputAudioFormat.sampleRate.coerceAtLeast(1).toDouble()
        attackCoeff = exp(-1.0 / (ATTACK_SECONDS * rate)).toFloat()
        releaseCoeff = exp(-1.0 / (RELEASE_SECONDS * rate)).toFloat()
    }

    override fun queueInput(inputBuffer: ByteBuffer) {
        val remaining = inputBuffer.remaining()
        if (remaining == 0) return
        val level = boost
        val out = replaceOutputBuffer(remaining)
        if (level == VolumeBoost.Off) {
            envelope = 0f
            out.put(inputBuffer)
            out.flip()
            return
        }
        when (inputAudioFormat.encoding) {
            C.ENCODING_PCM_16BIT -> processPcm16(inputBuffer, out, level)
            C.ENCODING_PCM_FLOAT -> processPcmFloat(inputBuffer, out, level)
            else -> out.put(inputBuffer)
        }
        out.flip()
    }

    private fun processPcm16(input: ByteBuffer, output: ByteBuffer, level: VolumeBoost) {
        val channels = frame.size
        val frameBytes = channels * 2
        val frames = input.remaining() / frameBytes
        for (f in 0 until frames) {
            var peak = 0f
            for (c in 0 until channels) {
                val sample = input.getShort() / 32768f
                frame[c] = sample
                val magnitude = abs(sample)
                if (magnitude > peak) peak = magnitude
            }
            val gain = frameGain(peak, level)
            for (c in 0 until channels) {
                val limited = softLimit(frame[c] * gain)
                output.putShort((limited * 32767f).roundToInt().coerceIn(-32768, 32767).toShort())
            }
        }
        if (input.hasRemaining()) output.put(input)
    }

    private fun processPcmFloat(input: ByteBuffer, output: ByteBuffer, level: VolumeBoost) {
        val channels = frame.size
        val frameBytes = channels * 4
        val frames = input.remaining() / frameBytes
        for (f in 0 until frames) {
            var peak = 0f
            for (c in 0 until channels) {
                val sample = input.getFloat()
                frame[c] = sample
                val magnitude = abs(sample)
                if (magnitude > peak) peak = magnitude
            }
            val gain = frameGain(peak, level)
            for (c in 0 until channels) {
                output.putFloat(softLimit(frame[c] * gain))
            }
        }
        if (input.hasRemaining()) output.put(input)
    }

    private fun frameGain(peak: Float, level: VolumeBoost): Float {
        val coeff = if (peak > envelope) attackCoeff else releaseCoeff
        envelope = coeff * envelope + (1f - coeff) * peak
        if (envelope <= THRESHOLD_LINEAR) return level.makeupLinear
        return level.makeupLinear * (THRESHOLD_LINEAR / envelope).pow(level.slope)
    }

    private fun softLimit(sample: Float): Float {
        val magnitude = abs(sample)
        if (magnitude <= LIMITER_KNEE) return sample
        val span = LIMITER_CEILING - LIMITER_KNEE
        val shaped = LIMITER_KNEE + span * tanh(((magnitude - LIMITER_KNEE) / span).toDouble()).toFloat()
        return if (sample >= 0f) shaped else -shaped
    }
}
