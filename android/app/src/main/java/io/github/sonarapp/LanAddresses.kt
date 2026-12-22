package io.github.sonarapp

import android.content.Context
import android.net.ConnectivityManager
import org.json.JSONArray
import java.net.InetAddress
import java.net.NetworkInterface

internal fun collectLanAddresses(context: Context): List<String> {
    val found = LinkedHashSet<String>()
    fun add(raw: String?) {
        val addr = raw?.substringBefore('%')?.trim().orEmpty()
        if (addr.isNotEmpty() && isPrivateLanAddress(addr)) {
            found.add(addr)
        }
    }
    try {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        val network = cm?.activeNetwork
        if (network != null) {
            cm.getLinkProperties(network)?.linkAddresses?.forEach { link ->
                add(link.address?.hostAddress)
            }
        }
    } catch (_: Exception) {
    }
    try {
        val interfaces = NetworkInterface.getNetworkInterfaces()
        while (interfaces.hasMoreElements()) {
            val iface = interfaces.nextElement()
            if (!iface.isUp || iface.isLoopback) continue
            val addresses = iface.inetAddresses
            while (addresses.hasMoreElements()) {
                add(addresses.nextElement().hostAddress)
            }
        }
    } catch (_: Exception) {
    }
    return found.toList()
}

internal fun lanAddressesJSON(context: Context): String = JSONArray(collectLanAddresses(context)).toString()

private fun isPrivateLanAddress(raw: String): Boolean {
    val bytes = runCatching { InetAddress.getByName(raw).address }.getOrNull() ?: return false
    if (bytes.size == 4) {
        val b0 = bytes[0].toInt() and 0xff
        val b1 = bytes[1].toInt() and 0xff
        return b0 == 10 || (b0 == 172 && b1 in 16..31) || (b0 == 192 && b1 == 168)
    }
    if (bytes.size == 16) {
        val b0 = bytes[0].toInt() and 0xff
        val b1 = bytes[1].toInt() and 0xff
        if (b0 == 0 && b1 == 0) return false
        return (b0 and 0xfe) == 0xfc
    }
    return false
}
