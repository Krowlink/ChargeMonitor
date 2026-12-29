package io.github.krowlink.chargemonitor.net

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkAddress
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.util.Log
import kotlinx.coroutines.channels.ProducerScope
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow

/**
 * Watches the Wi-Fi network of the device (docs/android.md §5 item 7; docs/protocol.md §1;
 * docs/architecture.md D13).
 *
 * The watcher registers a network callback for the transport `TRANSPORT_WIFI` only. The request
 * must not ask for `NET_CAPABILITY_INTERNET` or `NET_CAPABILITY_VALIDATED`: a local Wi-Fi
 * network without internet access must work, and the builder of the request adds
 * `NET_CAPABILITY_INTERNET`, `NET_CAPABILITY_NOT_RESTRICTED` and `NET_CAPABILITY_TRUSTED` by
 * default, so they are removed explicitly.
 *
 * The flow is cold: every collector registers its own callback, and the callback is
 * unregistered when the collection stops.
 *
 * The events that the watcher handles:
 * - `onAvailable`: the network appeared; its addresses are read;
 * - `onLinkPropertiesChanged`: the addresses of the network changed, for example after the
 *   DHCP lease was renewed;
 * - `onLost`: the network is gone, so nothing can be sent any more.
 */
class NetworkWatcher(context: Context) {

    /** The application context, so that the watcher does not keep an Activity alive. */
    private val appContext = context.applicationContext

    /**
     * The states of the Wi-Fi network.
     *
     * The flow emits [WifiState.Unavailable] when there is no usable Wi-Fi network and
     * [WifiState.Available] when there is one with an IPv4 address.
     */
    fun states(): Flow<WifiState> = callbackFlow {
        val connectivityManager = appContext
            .getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager

        // The Wi-Fi networks that the callback reported. There is usually only one of them,
        // but a device can know more than one.
        val known = mutableSetOf<Network>()

        // The last state that was sent, so that the same state is not sent twice.
        var last: WifiState? = null

        // Sends the state, unless it is the state that was sent already.
        fun send(state: WifiState) {
            if (last == state) {
                return
            }
            last = state
            trySend(state)
        }

        val callback = object : ConnectivityManager.NetworkCallback() {

            override fun onAvailable(network: Network) {
                known.add(network)
                emitState(connectivityManager, network, null, ::send)
            }

            override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) {
                known.add(network)
                emitState(connectivityManager, network, linkProperties, ::send)
            }

            override fun onLost(network: Network) {
                known.remove(network)
                val other = known.firstOrNull()
                if (other != null) {
                    // Another Wi-Fi network is still there: the sender keeps sending.
                    emitState(connectivityManager, other, null, ::send)
                } else {
                    send(WifiState.Unavailable)
                }
            }
        }

        connectivityManager.registerNetworkCallback(wifiRequest(), callback)

        // The callback reports the networks that are already there, but only after the
        // registration. The networks that are known right now are reported here, so that the
        // sender knows at once whether it has to wait for the Wi-Fi.
        val existing = existingWifiNetwork(connectivityManager)
        if (existing != null) {
            known.add(existing)
            emitState(connectivityManager, existing, null, ::send)
        } else {
            send(WifiState.Unavailable)
        }

        awaitClose {
            runCatching { connectivityManager.unregisterNetworkCallback(callback) }
                .onFailure { Log.w(TAG, "The network callback could not be unregistered", it) }
        }
    }

    /**
     * The network request of the watcher.
     *
     * Only the transport is asked for. The capabilities that the builder adds by default are
     * removed, because they would exclude the local networks without internet access. The
     * removal of a capability that the request does not have throws on some versions of the
     * platform, so every removal is guarded.
     */
    private fun wifiRequest(): NetworkRequest {
        val builder = NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
        for (capability in EXCLUDED_CAPABILITIES) {
            runCatching { builder.removeCapability(capability) }
                .onFailure {
                    Log.d(TAG, "The capability $capability is not part of the request")
                }
        }
        val request = builder.build()
        for (capability in EXCLUDED_CAPABILITIES) {
            if (hasCapability(request, capability)) {
                Log.w(
                    TAG,
                    "The network request still requires the capability $capability: " +
                        "a network without internet access may not be reported"
                )
            }
        }
        return request
    }

    /**
     * Reports whether the request has the given capability.
     *
     * `NetworkRequest.hasCapability` was added in API level 28. On the older versions the
     * capability list of the request is not readable, so the check is skipped there: the
     * capabilities were removed from the builder anyway, and the removal is checked by the
     * builder itself.
     *
     * The version of the platform is checked at runtime before the call. Lint cannot see
     * through [ApiLevels.canReadRequestCapabilities], so the warning is suppressed here; the
     * guard is covered by the tests of [ApiLevels].
     */
    @Suppress("NewApi")
    private fun hasCapability(request: NetworkRequest, capability: Int): Boolean {
        if (!ApiLevels.canReadRequestCapabilities(Build.VERSION.SDK_INT)) {
            return false
        }
        return request.hasCapability(capability)
    }

    /**
     * Returns the Wi-Fi network that is known to the platform right now, or `null`.
     *
     * The list of all networks is deprecated on the newer versions of the platform, but it is
     * the only way to know the networks that are already there before the first callback.
     */
    @Suppress("DEPRECATION")
    private fun existingWifiNetwork(connectivityManager: ConnectivityManager): Network? =
        connectivityManager.allNetworks.firstOrNull { network ->
            val capabilities = connectivityManager.getNetworkCapabilities(network)
                ?: return@firstOrNull false
            capabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
        }

    companion object {

        /** The tag of the log messages of the watcher (docs/android.md §7). */
        const val TAG = "ChargeMonitor"

        /**
         * The capabilities that the request must not have.
         *
         * The builder of a network request adds `NET_CAPABILITY_NOT_RESTRICTED`,
         * `NET_CAPABILITY_TRUSTED` and `NET_CAPABILITY_NOT_VPN` by default, and
         * `NET_CAPABILITY_INTERNET` and `NET_CAPABILITY_VALIDATED` are the capabilities that
         * would exclude a local network without internet access. All of them are removed, so
         * that the request matches every Wi-Fi network (docs/protocol.md §1).
         */
        val EXCLUDED_CAPABILITIES = listOf(
            NetworkCapabilities.NET_CAPABILITY_INTERNET,
            NetworkCapabilities.NET_CAPABILITY_VALIDATED,
            NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED,
            NetworkCapabilities.NET_CAPABILITY_TRUSTED,
            NetworkCapabilities.NET_CAPABILITY_NOT_VPN
        )
    }
}

/**
 * Sends the state of the given network to the collector.
 *
 * The addresses come from the link properties of the network. A network without an IPv4
 * address is not usable for the sender, so it produces the unavailable state.
 *
 * @param connectivityManager the manager that knows the network.
 * @param network the network whose state is built.
 * @param linkProperties the link properties of the network, or `null` when they are not known
 *   yet and must be read from the manager.
 * @param send the function that sends the state to the collector.
 */
private fun ProducerScope<WifiState>.emitState(
    connectivityManager: ConnectivityManager,
    network: Network,
    linkProperties: LinkProperties?,
    send: (WifiState) -> Unit
) {
    val properties = linkProperties ?: connectivityManager.getLinkProperties(network)
    val addresses = properties?.let { addressesOf(it) } ?: emptyList()
    send(WifiStateMapper.map(addresses, network))
}

/**
 * Returns the addresses of the network with their prefix lengths.
 *
 * The IPv6 addresses are kept in the list, so that the pure mapping can ignore them; the
 * result does not depend on the order of the addresses.
 */
private fun addressesOf(linkProperties: LinkProperties): List<AddressPrefix> =
    linkProperties.linkAddresses.map { linkAddress: LinkAddress ->
        AddressPrefix(
            family = if (linkAddress.address is java.net.Inet4Address) {
                AddressFamily.IPV4
            } else {
                AddressFamily.IPV6
            },
            address = linkAddress.address.address,
            prefixLength = linkAddress.prefixLength
        )
    }
