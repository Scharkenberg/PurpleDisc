package dev.scharkenberg.purpledisc.player

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import dev.scharkenberg.purpledisc.engine.Engine

/**
 * Tells the engine whether the network is metered (Smart downloads' Only on Wi-Fi), from the
 * platform's default-network callback, registered only while Smart downloads is on; and, while
 * Connect is on, that the device's addresses changed, so the Connect host's discovery joins its
 * group again on the new network (Android gives the engine no notice of its own).
 */
object NetworkWatch {
    private var callback: ConnectivityManager.NetworkCallback? = null
    private var addresses: ConnectivityManager.NetworkCallback? = null

    /** Registers or unregisters the address callback as Connect now stands. */
    fun followAddresses(context: Context, on: Boolean) {
        if (on == (addresses != null)) return
        val cm = context.getSystemService(ConnectivityManager::class.java)
        addresses?.let { cm.unregisterNetworkCallback(it); addresses = null }
        if (!on) return
        addresses = object : ConnectivityManager.NetworkCallback() {
            override fun onLinkPropertiesChanged(network: Network, link: LinkProperties) = Engine.addressesChanged()
            override fun onLost(network: Network) = Engine.addressesChanged()
        }.also { cm.registerDefaultNetworkCallback(it) }
    }

    /** Registers or unregisters the callback as the setting now stands. */
    fun follow(context: Context) {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        val on = Engine.smartDownloads() > 0
        if (on == (callback != null)) return
        callback?.let { cm.unregisterNetworkCallback(it); callback = null }
        if (!on) return
        callback = object : ConnectivityManager.NetworkCallback() {
            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) =
                Engine.setNetworkMetered(!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED))
        }.also { cm.registerDefaultNetworkCallback(it) }
    }
}