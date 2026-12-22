package com.mmcdole.kivo.android.books

import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.StreamMetadata
import watch.kivo.player.core.settings.VolumeBoost
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.abs
import kotlin.math.sin
import kotlin.math.sqrt
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class VolumeBoostAudioProcessorTest {
    private fun pcm16(samples: ShortArray): ByteBuffer =
        ByteBuffer.allocate(samples.size * 2).order(ByteOrder.nativeOrder()).apply {
            for (s in samples) putShort(s)
            flip()
        }

    private fun readPcm16(buffer: ByteBuffer): ShortArray =
        ShortArray(buffer.remaining() / 2) { buffer.getShort() }

    private fun pcmFloat(samples: FloatArray): ByteBuffer =
        ByteBuffer.allocate(samples.size * 4).order(ByteOrder.nativeOrder()).apply {
            for (s in samples) putFloat(s)
            flip()
        }

    private fun readPcmFloat(buffer: ByteBuffer): FloatArray =
        FloatArray(buffer.remaining() / 4) { buffer.getFloat() }

    private fun rms(samples: ShortArray): Double =
        sqrt(samples.map { (it / 32768.0).let { v -> v * v } }.average())

    private fun sine(amplitude: Float, frames: Int, channels: Int = 2): ShortArray =
        ShortArray(frames * channels) { i ->
            val frame = i / channels
            (sin(2.0 * Math.PI * 440.0 * frame / 48_000.0) * amplitude * 32767.0).toInt().toShort()
        }

    @Test
    fun offPassesSamplesThroughUntouched() {
        val processor = VolumeBoostAudioProcessor()
        processor.configure(AudioFormat(48_000, 2, C.ENCODING_PCM_16BIT))
        processor.flush(StreamMetadata.DEFAULT)
        val input = sine(amplitude = 0.1f, frames = 512)
        processor.queueInput(pcm16(input))
        val output = readPcm16(processor.output)
        assertEquals(input.toList(), output.toList())
    }

    @Test
    fun levelsLiftQuietSpeechProgressivelyWithoutClipping() {
        checkLevels(sine(amplitude = 0.08f, frames = 4_800), minimumRatio = 1.25)
    }

    @Test
    fun boostDoesNotTurnDownLoudNarrationOrTheWordsAfterIt() {
        val loud = sine(amplitude = 0.8f, frames = 24_000)
        val quiet = sine(amplitude = 0.05f, frames = 4_800)
        checkLevels(loud)
        checkLevels(loud + quiet, skip = loud.size)
    }

    private fun checkLevels(input: ShortArray, skip: Int = 0, minimumRatio: Double = 1.0) {
        val levels = listOf(VolumeBoost.Off, VolumeBoost.Low, VolumeBoost.Medium, VolumeBoost.High)
        val energies = levels.map { boost ->
            val processor = VolumeBoostAudioProcessor().apply { this.boost = boost }
            processor.configure(AudioFormat(48_000, 2, C.ENCODING_PCM_16BIT))
            processor.flush(StreamMetadata.DEFAULT)
            processor.queueInput(pcm16(input))
            val out = readPcm16(processor.output)
            assertTrue(out.all { abs(it.toInt()) < 32_767 }, "$boost clipped")
            rms(out.copyOfRange(skip, out.size))
        }
        for (i in 0 until energies.lastIndex) {
            assertTrue(energies[i + 1] > energies[i] * minimumRatio, "${levels[i + 1]} (${energies[i + 1]}) should be louder than ${levels[i]} (${energies[i]})")
        }
    }

    @Test
    fun switchingOffClearsCompressionFromLoudPassages() {
        val processor = VolumeBoostAudioProcessor()
        processor.configure(AudioFormat(48_000, 1, C.ENCODING_PCM_FLOAT))
        processor.flush(StreamMetadata.DEFAULT)
        fun play(level: VolumeBoost, samples: FloatArray): FloatArray {
            processor.boost = level
            processor.queueInput(pcmFloat(samples))
            return readPcmFloat(processor.output)
        }

        val quiet = floatArrayOf(0.01f)
        val fresh = play(VolumeBoost.High, quiet).single()
        play(VolumeBoost.High, FloatArray(4_800) { 0.9f })
        play(VolumeBoost.Off, FloatArray(4_800))
        assertEquals(fresh, play(VolumeBoost.High, quiet).single())
    }

    @Test
    fun loudTransientsAreLimitedBelowFullScaleInFloatPcm() {
        val processor = VolumeBoostAudioProcessor().apply { boost = VolumeBoost.High }
        processor.configure(AudioFormat(48_000, 2, C.ENCODING_PCM_FLOAT))
        processor.flush(StreamMetadata.DEFAULT)
        val burst = FloatArray(1024) { if (it % 2 == 0) 0.95f else -0.95f }
        processor.queueInput(pcmFloat(burst))
        val out = readPcmFloat(processor.output)
        assertTrue(out.all { abs(it) <= VolumeBoost.LIMITER_CEILING }, "peaks should stay under limiter ceiling")
        assertTrue(out.all { it.isFinite() })
    }
}
