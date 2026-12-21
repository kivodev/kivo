package watch.kivo.player.core.settings

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.MutablePreferences
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import watch.kivo.player.api.models.ClientPlatform
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.core.caps.AudioSettings
import watch.kivo.player.core.caps.PassthroughMode
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlin.math.ln

/**
 * This device's settings the core plays and downloads by ("This device" in
 * Settings), kept on the device: a phone and a TV signed in as one user want
 * different ones. Those only an app's own screens follow, such as its theme
 * and its subtitle style, the app keeps itself.
 */
data class DeviceSettings(
    /** For a play on the server's local networks. */
    val localQuality: Quality = Quality.Auto,
    /** For a play from anywhere else. */
    val remoteQuality: Quality = Quality.Auto,
    /** Passthrough and Maximum audio channels; passthrough on Android TV only. */
    val audio: AudioSettings = AudioSettings(),
    /** Whether plays boost dialogue, as switched in the player. */
    val dialogueBoost: Boolean = false,
    /** How much audiobook playback lifts quiet speech on this device. */
    val bookVolumeBoost: VolumeBoost = VolumeBoost.Off,
    /** The quality videos download at, unless a download asks for another (phones and tablets): Standard on a phone, else High. */
    val downloadQuality: DownloadQuality = DownloadQuality.High,
    /** Whether downloads may use mobile data; otherwise they wait for Wi-Fi. */
    val cellularDownloads: Boolean = false,
    /** Whether the server may send the original video file to this device. */
    val allowDirectPlay: Boolean = true,
) {
    /** These settings with both qualities as the server offers them ([Quality.onLadder]). */
    fun onLadder(rungs: List<QualityRung>): DeviceSettings =
        copy(localQuality = localQuality.onLadder(rungs), remoteQuality = remoteQuality.onLadder(rungs))
}

private const val BOOST_THRESHOLD = 0.063095734f // -24 dBFS

/**
 * How much the book player raises quiet speech and evens out loudness on
 * this device: Off plays the file untouched; Low, Medium and High add
 * progressively stronger compression and makeup gain with peak limiting.
 */
enum class VolumeBoost(val value: String, val makeupLinear: Float) {
    Off("off", 1f),
    Low("low", 1.9952623f), // +6 dB
    Medium("medium", 3.5481339f), // +11 dB
    High("high", 5.623413f), // +15 dB
    ;

    // Taper the boost to unity at full scale. Only the limiter should reduce peaks.
    val slope = ln(makeupLinear) / -ln(BOOST_THRESHOLD)

    companion object {
        const val ATTACK_SECONDS = 0.001
        const val RELEASE_SECONDS = 0.200
        const val THRESHOLD_LINEAR = BOOST_THRESHOLD
        const val LIMITER_KNEE = 0.63095737f // -4 dBFS
        const val LIMITER_CEILING = 0.84139514f // -1.5 dBFS

        /** The boost by its stored name, or null for one this version doesn't know. */
        fun parseOrNull(value: String?): VolumeBoost? = entries.firstOrNull { it.value == value }
    }
}

/**
 * A download's quality, by the name the server knows it by: the tallest
 * picture and the cap on the video's bitrate a conversion makes. High is
 * for any screen, Standard for a phone's. The original goes as it is when
 * it's no larger than the quality's conversion could be.
 */
enum class DownloadQuality(val value: String, val height: Int?, val bitrateBps: Long?) {
    Original("original", null, null),
    High("high", 1080, 8_000_000),
    Standard("standard", 1080, 3_000_000),
    ;

    companion object {
        /** The quality by its name, or null for one this version doesn't know. */
        fun parseOrNull(value: String?): DownloadQuality? = entries.firstOrNull { it.value == value }

        /** The quality a device on [platform] downloads at until it's set: Standard on a phone, else High. */
        internal fun defaultOn(platform: ClientPlatform): DownloadQuality =
            if (platform == ClientPlatform.IPhone || platform == ClientPlatform.AndroidPhone) Standard else High
    }
}

/**
 * This device's settings in the app's DataStore, defaults for anything
 * unset or unknown, the download quality's [downloadDefault].
 */
internal class DeviceSettingsStore(
    private val store: DataStore<Preferences>,
    private val downloadDefault: DownloadQuality = DownloadQuality.High,
) {
    val values: Flow<DeviceSettings> = store.data.map { it.read() }

    /** Saves [transform] of the current values. */
    suspend fun update(transform: (DeviceSettings) -> DeviceSettings) {
        store.edit { prefs -> prefs.write(transform(prefs.read())) }
    }

    private fun Preferences.read() = DeviceSettings(
        localQuality = Quality.of(this[Keys.localQuality]),
        remoteQuality = Quality.of(this[Keys.remoteQuality]),
        audio = AudioSettings(
            passthrough = enumOf(this[Keys.passthrough], PassthroughMode.Auto),
            maxChannels = this[Keys.maxAudioChannels]?.takeIf { it in listOf(2, 6, 8) },
        ),
        dialogueBoost = this[Keys.dialogueBoost] ?: false,
        bookVolumeBoost = VolumeBoost.parseOrNull(this[Keys.bookVolumeBoost]) ?: VolumeBoost.Off,
        downloadQuality = DownloadQuality.parseOrNull(this[Keys.downloadQuality]) ?: downloadDefault,
        cellularDownloads = this[Keys.cellularDownloads] ?: false,
        allowDirectPlay = this[Keys.allowDirectPlay] ?: true,
    )

    private fun MutablePreferences.write(values: DeviceSettings) {
        set(Keys.localQuality, values.localQuality.key)
        set(Keys.remoteQuality, values.remoteQuality.key)
        set(Keys.passthrough, values.audio.passthrough.name)
        values.audio.maxChannels?.let { set(Keys.maxAudioChannels, it) } ?: remove(Keys.maxAudioChannels)
        set(Keys.dialogueBoost, values.dialogueBoost)
        set(Keys.bookVolumeBoost, values.bookVolumeBoost.value)
        set(Keys.downloadQuality, values.downloadQuality.value)
        set(Keys.cellularDownloads, values.cellularDownloads)
        set(Keys.allowDirectPlay, values.allowDirectPlay)
    }

    private object Keys {
        val localQuality = stringPreferencesKey("kivo.quality.local")
        val remoteQuality = stringPreferencesKey("kivo.quality.remote")
        val passthrough = stringPreferencesKey("kivo.audio.passthrough")
        val maxAudioChannels = intPreferencesKey("kivo.audio.maxChannels")
        val dialogueBoost = booleanPreferencesKey("kivo.audio.dialogueBoost")
        val bookVolumeBoost = stringPreferencesKey("kivo.audio.bookVolumeBoost")
        val downloadQuality = stringPreferencesKey("kivo.download.quality")
        val cellularDownloads = booleanPreferencesKey("kivo.download.cellular")
        val allowDirectPlay = booleanPreferencesKey("kivo.playback.allowDirectPlay")
    }
}

private inline fun <reified T : Enum<T>> enumOf(name: String?, default: T): T =
    enumValues<T>().firstOrNull { it.name == name } ?: default
