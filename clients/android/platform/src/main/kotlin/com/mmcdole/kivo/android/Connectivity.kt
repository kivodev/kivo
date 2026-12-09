package com.mmcdole.kivo.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import watch.kivo.player.core.session.KivoClient

/**
 * Tells the core each time the device's network changes, as to another
 * network or a VPN, so the session picks its server's address again:
 * whether there's one, and whether it's metered. Only a new default network,
 * a change in whether it's metered or losing it counts, not each change in
 * its signal.
 */
fun watchNetwork(context: Context, core: KivoClient) {
    val manager = context.getSystemService(ConnectivityManager::class.java) ?: return
    manager.registerDefaultNetworkCallback(
        object : ConnectivityManager.NetworkCallback() {
            private var current: Network? = null
            private var expensive = false

            // Follows onAvailable for each new default network, with its capabilities complete.
            override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
                val metered = !capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
                if (network == current && metered == expensive) return
                current = network
                expensive = metered
                core.networkChanged(online = true, expensive = metered)
            }

            override fun onLost(network: Network) {
                if (network != current) return
                current = null
                core.networkChanged(online = false, expensive = false)
            }
        },
    )
}
