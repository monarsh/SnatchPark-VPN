package com.snatchpark.spvpn

import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Handler
import android.os.Looper
import com.snatchpark.core.mobile.Mobile
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel

// MainActivity hosts the Flutter GUI and answers the "spvpn/tunnel" channel.
// Calls that touch the network or disk run on a worker thread.
class MainActivity : FlutterActivity() {
    private val main = Handler(Looper.getMainLooper())
    private var pendingConnect: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)
            .setMethodCallHandler { call, result -> handle(call, result) }
    }

    private fun handle(call: MethodCall, result: MethodChannel.Result) {
        val dir = filesDir.absolutePath
        when (call.method) {
            "version" -> result.success(Mobile.version())
            "platform" -> result.success("android")
            "isEnrolled" -> result.success(Mobile.isEnrolled(dir))
            "server" -> result.success(Mobile.server(dir))
            "status" -> result.success(Mobile.status())
            "logs" -> result.success(Mobile.logs())
            "netcheck" -> work(result) {
                Mobile.netcheck(dir, call.argument<Boolean>("public") ?: true)
            }
            "login" -> work(result) {
                val server = call.argument<String>("server") ?: ""
                val key = call.argument<String>("authkey") ?: ""
                val host = call.argument<String>("hostname")?.takeIf { it.isNotBlank() }
                    ?: SpVpnService.hostName()
                Mobile.login(dir, server, key, host, "android")
            }
            "logout" -> work(result) {
                stopVpn()
                Mobile.logout(dir)
                null
            }
            "connect" -> connect(result)
            "disconnect" -> {
                stopVpn()
                result.success(null)
            }
            else -> result.notImplemented()
        }
    }

    private fun work(result: MethodChannel.Result, f: () -> Any?) {
        Thread {
            try {
                val v = f()
                main.post { result.success(v) }
            } catch (e: Exception) {
                main.post { result.error("spvpn", e.message ?: e.toString(), null) }
            }
        }.start()
    }

    private fun connect(result: MethodChannel.Result) {
        // Android asks the user once for VPN permission.
        val ask = VpnService.prepare(this)
        if (ask == null) {
            startVpn()
            result.success(true)
            return
        }
        pendingConnect?.success(false)
        pendingConnect = result
        startActivityForResult(ask, REQ_VPN)
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQ_VPN) return
        val ok = resultCode == Activity.RESULT_OK
        if (ok) startVpn()
        pendingConnect?.success(ok)
        pendingConnect = null
    }

    private fun startVpn() {
        startService(Intent(this, SpVpnService::class.java).setAction(SpVpnService.ACTION_CONNECT))
    }

    private fun stopVpn() {
        Mobile.stop()
        startService(Intent(this, SpVpnService::class.java).setAction(SpVpnService.ACTION_DISCONNECT))
    }

    companion object {
        const val CHANNEL = "spvpn/tunnel"
        const val REQ_VPN = 7001
    }
}
