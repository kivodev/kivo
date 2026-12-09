package com.mmcdole.kivo.android

import android.app.Application
import com.mmcdole.kivo.android.watchnext.WatchNext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/** This build, from BuildConfig, which the app's build.gradle.kts fills from the one version release-please stamps. */
internal fun appBuild() = AppBuild(BuildConfig.VERSION_NAME, BuildConfig.KIVO_VERSION, R.raw.aboutlibraries)

/**
 * The process: it holds the [AppGraph], opens the last server at start,
 * tells the core as the network changes, starts the playback service as
 * the phone's player offers itself to it and, on a TV, keeps the Watch Next
 * row up to date.
 */
class KivoApp : Application(), HasAppGraph {
    private val tv: Boolean by lazy { chooseUi(this) == Ui.Tv }

    override val graph: AppGraph by lazy {
        AppGraph(
            this,
            appBuild(),
            onOpened = { if (tv) WatchNext.refresh(this) },
            onLeft = { if (tv) graph.scope.launch(Dispatchers.IO) { WatchNext.clear(this@KivoApp) } },
        )
    }

    override fun onCreate() {
        super.onCreate()
        graph.core.start()
        graph.scope.launch {
            graph.sessionPlayers.current.map { it != null }.distinctUntilChanged().filter { it }.collect { PlaybackService.start(this@KivoApp) }
        }
        watchNetwork(this, graph.core)
        if (tv) WatchNext.schedule(this)
    }
}
