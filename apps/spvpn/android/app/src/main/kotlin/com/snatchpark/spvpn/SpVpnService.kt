package com.snatchpark.spvpn

import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.util.Log
import com.snatchpark.core.mobile.Mobile
import com.snatchpark.core.mobile.Platform
import org.json.JSONObject

// SpVpnService runs the Go engine (core/mobile) inside the Android VPN.
// The engine asks for the tunnel through Platform.configure and keeps its
// own UDP sockets out of the VPN through Platform.protect.
class SpVpnService : VpnService(), Platform {
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_DISCONNECT -> {
                stopEngine()
                stopSelf()
                return START_NOT_STICKY
            }
            else -> startEngine()
        }
        return START_STICKY
    }

    private fun startEngine() {
        if (Mobile.running()) return
        val dir = filesDir.absolutePath
        Thread {
            try {
                Mobile.start(dir, hostName(), "android", this)
            } catch (e: Exception) {
                Log.w(TAG, "start: ${e.message}")
                stopSelf()
            }
        }.start()
    }

    private fun stopEngine() {
        Mobile.stop()
    }

    override fun onRevoke() {
        // The user gave the VPN to another app, or turned it off.
        stopEngine()
        stopSelf()
    }

    override fun onDestroy() {
        stopEngine()
        super.onDestroy()
    }

    // Platform: called by the Go engine.

    override fun protect(fd: Int): Boolean = super.protect(fd)

    override fun configure(configJSON: String): Int {
        return try {
            val c = JSONObject(configJSON)
            val b = Builder().setSession("SnatchPark VPN").setMtu(c.optInt("mtu", 1280))
            val (addr, bits) = split(c.getString("address"))
            b.addAddress(addr, bits)
            val routes = c.optJSONArray("routes")
            if (routes != null) {
                for (i in 0 until routes.length()) {
                    val (net, n) = split(routes.getString(i))
                    b.addRoute(net, n)
                }
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) b.setMetered(false)
            val pfd = b.establish() ?: return -1
            pfd.detachFd()
        } catch (e: Exception) {
            Log.w(TAG, "configure: ${e.message}")
            -1
        }
    }

    override fun log(line: String) {
        Log.i(TAG, line)
    }

    private fun split(cidr: String): Pair<String, Int> {
        val i = cidr.indexOf('/')
        return if (i < 0) Pair(cidr, 32) else Pair(cidr.substring(0, i), cidr.substring(i + 1).toInt())
    }

    companion object {
        const val TAG = "spvpn"
        const val ACTION_CONNECT = "com.snatchpark.spvpn.CONNECT"
        const val ACTION_DISCONNECT = "com.snatchpark.spvpn.DISCONNECT"

        fun hostName(): String {
            val m = (Build.MODEL ?: "android").lowercase().replace(Regex("[^a-z0-9-]+"), "-").trim('-')
            return if (m.isEmpty()) "android" else m
        }
    }
}
