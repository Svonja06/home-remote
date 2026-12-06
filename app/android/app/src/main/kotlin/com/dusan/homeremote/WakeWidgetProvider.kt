package com.dusan.homeremote

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.Looper
import android.widget.RemoteViews
import android.widget.Toast
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

/**
 * Home-screen quick-wake widget. Reads the device pinned by [WidgetService]
 * (home_widget's HomeWidgetPreferences) and sends a WoL magic packet
 * (ports 9 and 7, limited + subnet broadcast) without starting Flutter.
 */
class WakeWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray,
    ) {
        for (id in appWidgetIds) {
            appWidgetManager.updateAppWidget(id, buildViews(context, id))
        }
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        if (intent.action != ACTION_WAKE) return

        val app = context.applicationContext
        val saved = prefs(app)
        val mac = saved.getString("mac", "") ?: ""
        val broadcast = saved.getString("broadcast", "255.255.255.255") ?: "255.255.255.255"
        val name = saved.getString("deviceName", "PC") ?: "PC"
        if (mac.isBlank()) {
            toast(app, "Pin a device in Home Remote first", Toast.LENGTH_SHORT)
            return
        }

        // Network I/O is forbidden on the main thread (NetworkOnMainThreadException),
        // and onReceive runs on it. Do the send on a worker thread and keep the
        // receiver alive with goAsync() until it finishes.
        val pending = goAsync()
        Thread {
            var lock: WifiManager.MulticastLock? = null
            try {
                val wifi = app.getSystemService(Context.WIFI_SERVICE) as? WifiManager
                lock = wifi?.createMulticastLock("homeremote-wake")?.apply {
                    setReferenceCounted(false)
                    acquire()
                }
                sendMagicPacket(mac, broadcast)
                toast(app, "Wake sent to $name", Toast.LENGTH_SHORT)
            } catch (e: Exception) {
                toast(app, "Wake failed: ${e.message ?: e.javaClass.simpleName}", Toast.LENGTH_LONG)
            } finally {
                try { lock?.release() } catch (_: Exception) {}
                pending.finish()
            }
        }.start()
    }

    private fun toast(context: Context, text: String, length: Int) {
        Handler(Looper.getMainLooper()).post { Toast.makeText(context, text, length).show() }
    }

    private fun buildViews(context: Context, widgetId: Int): RemoteViews {
        val saved = prefs(context)
        val name = saved.getString("deviceName", "").orEmpty().ifBlank { "Pin a device in the app" }
        val views = RemoteViews(context.packageName, R.layout.wake_widget)
        views.setTextViewText(R.id.widget_name, name)

        val wakeIntent = Intent(context, WakeWidgetProvider::class.java).apply {
            action = ACTION_WAKE
            data = Uri.parse("homeremote://widget/wake/$widgetId")
        }
        val wakePending = PendingIntent.getBroadcast(
            context,
            widgetId,
            wakeIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        views.setOnClickPendingIntent(R.id.widget_wake, wakePending)

        val open = context.packageManager.getLaunchIntentForPackage(context.packageName)
        if (open != null) {
            val openPending = PendingIntent.getActivity(
                context,
                widgetId + 1000,
                open,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            views.setOnClickPendingIntent(R.id.widget_title, openPending)
            views.setOnClickPendingIntent(R.id.widget_name, openPending)
        }
        return views
    }

    companion object {
        const val ACTION_WAKE = "com.dusan.homeremote.action.WAKE"
        private const val PREFS = "HomeWidgetPreferences"

        fun prefs(context: Context) =
            context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

        fun sendMagicPacket(mac: String, broadcast: String) {
            val macBytes = mac.split(":", "-", " ").filter { it.isNotEmpty() }
                .map { it.toInt(16).toByte() }
                .toByteArray()
            require(macBytes.size == 6) { "Invalid MAC" }
            val packet = ByteArray(6 + 16 * 6)
            for (i in 0 until 6) packet[i] = 0xFF.toByte()
            for (i in 0 until 16) {
                System.arraycopy(macBytes, 0, packet, 6 + i * 6, 6)
            }
            val destinations = linkedSetOf("255.255.255.255", broadcast)
            DatagramSocket().use { socket ->
                socket.broadcast = true
                for (host in destinations) {
                    val address = InetAddress.getByName(host)
                    for (port in intArrayOf(9, 7)) {
                        socket.send(DatagramPacket(packet, packet.size, address, port))
                    }
                }
            }
        }
    }
}
