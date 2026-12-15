package com.mmcdole.kivo.android.settings

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.tv.material3.Text
import com.mmcdole.kivo.android.tv.R
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.quietly
import com.mmcdole.kivo.android.theme.Kivo
import com.mmcdole.kivo.android.theme.TvType
import com.mmcdole.kivo.android.ui.Choice
import com.mmcdole.kivo.android.ui.InlineFailed
import watch.kivo.player.core.Load
import com.mmcdole.kivo.android.ui.Navigator
import com.mmcdole.kivo.android.ui.Screen
import watch.kivo.player.core.RequestProblem
import com.mmcdole.kivo.android.ui.focusKey
import com.mmcdole.kivo.android.ui.rememberFocusMemory
import watch.kivo.player.api.models.QualityRung
import watch.kivo.player.api.models.ServerInfo
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.bitrate
import watch.kivo.player.core.display.quality
import watch.kivo.player.core.settings.DeviceSettings
import watch.kivo.player.core.settings.Quality
import watch.kivo.player.core.settings.qualityMenu
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** This TV's settings, the core's and the screens' own, kept on the device, each change kept as it's made. */
class ThisDeviceViewModel(private val session: ServerSession) : ViewModel() {
    val settings: StateFlow<DeviceSettings?> =
        session.graph.core.settings.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    val screen: StateFlow<ScreenSettings?> =
        session.graph.screenSettings.values.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    fun update(transform: (DeviceSettings) -> DeviceSettings) {
        viewModelScope.launch { session.graph.core.updateDeviceSettings(transform) }
    }

    fun updateScreen(change: suspend ScreenSettingsStore.() -> Unit) {
        viewModelScope.launch { session.graph.screenSettings.change() }
    }
}

/**
 * What the server tells Quality: its quality ladder and the user's remote
 * streaming limit, each read quietly, the page offering Auto and Original
 * without the ladder.
 */
class QualityViewModel(private val session: ServerSession) : ViewModel() {
    /** The server's ladder; null until read, and if it can't be. */
    var rungs by mutableStateOf<List<QualityRung>?>(null)
        private set

    /** The most the user's remote streams may use, when the server limits them. */
    var remoteCapBps by mutableStateOf<Long?>(null)
        private set

    private var rungsJob: Job? = null
    private var capJob: Job? = null

    init {
        refresh()
    }

    /** Fetches whichever server details haven't loaded yet, skipping any already in flight. */
    fun refresh() {
        if (rungs == null && rungsJob?.isActive != true) {
            rungsJob = viewModelScope.launch { quietly { rungs = session.session.playback.qualityLadder() } }
        }
        if (remoteCapBps == null && capJob?.isActive != true) {
            capJob = viewModelScope.launch { quietly { remoteCapBps = session.session.account.currentUser().limits.remoteQualityCapBps } }
        }
    }
}

/**
 * Quality, on this TV: the most a play uses at home and away, a stored rung
 * the server doesn't offer showing as Auto.
 */
@Composable
internal fun QualityPage(session: ServerSession) {
    val model = viewModel { ThisDeviceViewModel(session) }
    val server = viewModel { QualityViewModel(session) }
    LaunchedEffect(Unit) { server.refresh() }
    val settings by model.settings.collectAsStateWithLifecycle()
    val memory = rememberFocusMemory()
    var picking by remember { mutableStateOf<Picking?>(null) }
    val pick: (Picking) -> Unit = { picking = it }

    SettingsPage(SettingsGroup.Quality, memory, initial = "localQuality".takeIf { settings != null }) {
        val device = settings ?: return@SettingsPage
        val rungs = server.rungs
        val shown = rungs?.let { device.onLadder(it) } ?: device
        item { ThisTvHeading() }
        item {
            val title = stringResource(R.string.home_quality)
            val choices = qualityChoices(rungs.orEmpty())
            SettingRow(title, choices.label(shown.localQuality), {
                pick(Picking(title, choices, shown.localQuality.key) { id -> model.update { it.copy(localQuality = Quality.of(id)) } })
            }, Modifier.focusKey(memory, "localQuality"))
        }
        item {
            val title = stringResource(R.string.remote_quality)
            val choices = qualityChoices(rungs.orEmpty())
            val cap = server.remoteCapBps?.let { stringResource(R.string.limited_by_server, Display.bitrate(it)) }
            SettingRow(title, choices.label(shown.remoteQuality), {
                pick(Picking(title, choices, shown.remoteQuality.key) { id -> model.update { it.copy(remoteQuality = Quality.of(id)) } })
            }, Modifier.focusKey(memory, "remoteQuality"), supporting = cap)
        }
    }
    picking?.let { PickingPanel(it) { picking = null } }
}

/** Display, on this TV below Android 12: frame-rate matching. */
@Composable
internal fun DisplayPage(session: ServerSession) {
    val model = viewModel { ThisDeviceViewModel(session) }
    val settings by model.screen.collectAsStateWithLifecycle()
    val memory = rememberFocusMemory()

    SettingsPage(SettingsGroup.Display, memory, initial = "frameRate".takeIf { settings != null }) {
        val screen = settings ?: return@SettingsPage
        item { ThisTvHeading() }
        item {
            Toggle(stringResource(R.string.frame_rate_matching), screen.frameRateMatching, Modifier.focusKey(memory, "frameRate")) { on ->
                model.updateScreen { setFrameRateMatching(on) }
            }
        }
    }
}

/** Auto, Original, then each rung of the ladder. */
@Composable
private fun qualityChoices(rungs: List<QualityRung>): List<Choice> {
    val autoDetail = stringResource(R.string.auto_detail)
    return qualityMenu(rungs).map { option ->
        Choice(option.quality.key, Display.quality(option, null), autoDetail.takeIf { option.quality == Quality.Auto })
    }
}

private fun List<Choice>.label(quality: Quality) = firstOrNull { it.id == quality.key }?.label ?: first().label

/** The server's name and version, for About. */
class AboutViewModel(private val session: ServerSession) : ViewModel() {
    var server by mutableStateOf<Load<ServerInfo>>(Load.Loading)
        private set
    private var reading: Job? = null

    init {
        load()
    }

    fun load() {
        reading?.cancel()
        server = Load.Loading
        reading = viewModelScope.launch {
            server = try {
                Load.Loaded(session.session.serverInfo())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(RequestProblem.of(e))
            }
        }
    }
}

/**
 * About: this app's version, the server's and its address, rows that take
 * no focus, then Credits, which opens the credits.
 */
@Composable
internal fun AboutPage(session: ServerSession, navigator: Navigator) {
    val model = viewModel { AboutViewModel(session) }
    val memory = rememberFocusMemory()
    val server = model.server
    SettingsPage(SettingsGroup.About, memory, initial = if (server is Load.Failed) "retryLoad" else "credits") {
        item { InfoRow(stringResource(R.string.app_version), session.graph.build.versionName) }
        when (server) {
            Load.Loading -> Unit
            is Load.Failed -> item {
                InlineFailed(
                    server.problem,
                    session.session.baseUrl,
                    model::load,
                    Modifier.fillMaxWidth().padding(horizontal = Kivo.space(4)),
                    retryModifier = Modifier.focusRequester(memory.requester("retryLoad")),
                )
            }
            is Load.Loaded -> item { InfoRow(stringResource(R.string.server_version), server.value.version) }
        }
        item(key = "server") {
            val address = server.getOrNull()?.let(::serverAddress) ?: session.session.baseUrl
            InfoRow(stringResource(R.string.server), address.substringAfter("://"))
        }
        // Keyed, so focus stays on it as the server version arrives above it.
        item(key = "credits") {
            ActionRow(
                stringResource(R.string.credits),
                { navigator.push(Screen.Credits) },
                Modifier.focusKey(memory, "credits").testTag("credits"),
                opensPage = true,
            )
        }
    }
}

/**
 * The server's address, for a browser to manage it: its public URL when it
 * has one, else its first local URL.
 */
private fun serverAddress(info: ServerInfo): String? = info.publicUrl ?: info.localUrls?.firstOrNull()

/**
 * Credits, opened from About: TMDB's logo and the notice its API terms ask
 * for, then Audnexus and jellyfin-ffmpeg. Under them, Open source
 * licenses, which takes focus, opens the app's.
 */
@Composable
internal fun CreditsPage(navigator: Navigator) {
    val memory = rememberFocusMemory()
    SettingsList(stringResource(R.string.credits), memory, initial = "licenses") {
        item {
            Column(Modifier.padding(start = Kivo.space(4)), verticalArrangement = Arrangement.spacedBy(Kivo.space(2))) {
                Image(
                    painterResource(R.drawable.tmdb_logo),
                    stringResource(R.string.tmdb),
                    Modifier.padding(bottom = Kivo.space(2)).height(Kivo.space(4)),
                )
                Text(stringResource(R.string.tmdb_notice), style = TvType.body, color = Kivo.colors.textMuted)
                Text(stringResource(R.string.credit_audnexus), style = TvType.body, color = Kivo.colors.textMuted)
                Text(stringResource(R.string.credit_jellyfin_ffmpeg), style = TvType.body, color = Kivo.colors.textMuted)
            }
        }
        item {
            ActionRow(
                stringResource(R.string.open_source_licenses),
                { navigator.push(Screen.Licenses) },
                Modifier.padding(top = Kivo.space(4)).focusKey(memory, "licenses").testTag("licenses"),
                opensPage = true,
            )
        }
    }
}
