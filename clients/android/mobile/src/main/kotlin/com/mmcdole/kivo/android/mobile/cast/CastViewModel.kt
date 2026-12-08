package com.mmcdole.kivo.android.mobile.cast

import androidx.lifecycle.ViewModel
import watch.kivo.player.core.cast.CastLink
import watch.kivo.player.core.session.CastRemote
import watch.kivo.player.core.session.KivoSession

/** Casting while signed in: the core's remote over [link], Google Cast, where Google Play services is. */
class CastViewModel(session: KivoSession, link: CastLink?) : ViewModel() {
    val remote: CastRemote? = link?.let(session.cast::remote)

    override fun onCleared() {
        remote?.close()
    }
}
