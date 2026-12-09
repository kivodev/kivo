package watch.kivo.player.core.session

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import app.cash.sqldelight.driver.native.NativeSqliteDriver
import co.touchlab.sqliter.DatabaseConfiguration
import watch.kivo.player.api.models.SubtitleEntry
import watch.kivo.player.core.server.ClientIdentity
import watch.kivo.player.core.server.KeychainSecureStore
import watch.kivo.player.core.server.SecureStore
import watch.kivo.player.core.server.fixedClientId
import watch.kivo.player.core.caps.AppleCapabilityProbe
import watch.kivo.player.core.caps.CapabilityProbe
import watch.kivo.player.core.downloads.AppleDownloadDisk
import watch.kivo.player.core.downloads.DownloadTransport
import watch.kivo.player.core.downloads.db.DownloadDatabase
import okio.Path.Companion.toPath

/**
 * An Apple device (iPhone, iPad or Apple TV) as the core runs on it: the
 * Keychain, VideoToolbox and AVAudioSession, and optionally downloads by the
 * app's background `URLSession`.
 *
 * [directory] is the app's Application Support folder, which holds the
 * app's preferences, the download store and the downloads; [name] is the
 * device's name; [identity] is the app and device as every request says them;
 * [clientId], when given, is the client ID it signs in with in place of this
 * install's own, as UI tests launch the app with; [subtitles] are the subtitles
 * the app shows, each with the deliveries it shows it in, and [trackSelection]
 * whether its player plays any audio track of a file, for the capability report;
 * [transport], when given, is the app's background `URLSession`, which reports to
 * [watch.kivo.player.core.session.KivoClient.transferChanged], or null on a
 * device without downloads (such as Apple TV).
 */
class AppleDevice(
    directory: String,
    override val name: String,
    override val identity: ClientIdentity,
    clientId: String?,
    subtitles: List<SubtitleEntry>,
    trackSelection: Boolean,
    transport: DownloadTransport?,
) : Device {
    override val preferences: DataStore<Preferences> = PreferenceDataStoreFactory.createWithPath(
        migrations = listOfNotNull(clientId?.let(::fixedClientId)),
        produceFile = { "$directory/kivo.preferences_pb".toPath() },
    )

    override val secureStore: SecureStore = KeychainSecureStore()

    override val capabilities: CapabilityProbe = AppleCapabilityProbe(subtitles, trackSelection)

    override val downloads: DownloadDevice? = transport?.let {
        DownloadDevice(
            NativeSqliteDriver(DownloadDatabase.Schema, "downloads.db", onConfiguration = { config ->
                config.copy(extendedConfig = DatabaseConfiguration.Extended(basePath = directory))
            }),
            AppleDownloadDisk("$directory/Downloads"),
            it,
        )
    }
}
