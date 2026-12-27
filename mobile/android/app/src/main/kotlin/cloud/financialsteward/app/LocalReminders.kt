package cloud.financialsteward.app

import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Build
import io.flutter.plugin.common.MethodCall
import java.util.UUID
import org.json.JSONObject

class ReminderReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        LocalReminders(context).deliver()
    }
}

class LocalReminders(private val context: Context) {
    private val prefs = context.getSharedPreferences("cu.reminders", Context.MODE_PRIVATE)
    private val notifications = context.getSystemService(NotificationManager::class.java)
    private val alarms = context.getSystemService(AlarmManager::class.java)
    private val channel = "cu.reminders"
    private val alarm by lazy {
        PendingIntent.getBroadcast(context, 0, Intent(context, ReminderReceiver::class.java),
            PendingIntent.FLAG_IMMUTABLE)
    }

    private fun permission(): String {
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) !=
                android.content.pm.PackageManager.PERMISSION_GRANTED) {
            return if (prefs.getBoolean("asked", false)) "denied" else "notDetermined"
        }
        if (!notifications.areNotificationsEnabled() || (Build.VERSION.SDK_INT >= 26 &&
            notifications.getNotificationChannel(channel)?.importance == NotificationManager.IMPORTANCE_NONE))
            return "denied"
        return "authorized"
    }

    private fun key(call: MethodCall): String {
        val owner = UUID.fromString(call.argument<String>("owner"))
        val session = UUID.fromString(call.argument<String>("session"))
        return "$owner:$session"
    }

    fun canRequest(call: MethodCall) =
        key(call) == prefs.getString("key", null) && permission() == "notDetermined"

    private fun clear() {
        val saved = prefs.edit().remove("key").remove("enabled").remove("times").remove("bodies").commit()
        alarms.cancel(alarm)
        notifications.cancel(1)
        check(saved)
    }

    fun handle(call: MethodCall, granted: Boolean?): Any {
        if (call.method == "supported") return true
        val key = key(call)
        val current = prefs.getString("key", null)
        if (call.method == "bind") {
            if (current != key) {
                clear()
                check(prefs.edit().putString("key", key).commit())
            }
            return true
        }
        if (call.method == "clear" && current != key) return true
        check(current == key)
        when (call.method) {
            "disable", "clear" -> clear()
            "enable", "status" -> {
                if (call.method == "enable") {
                    if (granted != null) check(prefs.edit().putBoolean("asked", true).commit())
                    if (Build.VERSION.SDK_INT >= 26) {
                        notifications.createNotificationChannel(NotificationChannel(
                            channel, "Lời nhắc của Cú", NotificationManager.IMPORTANCE_DEFAULT))
                    }
                    if (granted != false && permission() == "authorized")
                        check(prefs.edit().putBoolean("enabled", true).commit())
                }
                return mapOf("permission" to permission(), "enabled" to prefs.getBoolean("enabled", false))
            }
            "replace" -> {
                check(prefs.getBoolean("enabled", false) && permission() == "authorized")
                val rows = requireNotNull(call.argument<List<Map<String, Any>>>("reminders"))
                require(rows.size <= 50)
                val ids = mutableSetOf<UUID>()
                val bodies = JSONObject()
                val times = rows.map { row ->
                    val id = UUID.fromString(row["id"] as String)
                    require(ids.add(id))
                    val ms = row["dueAtMs"] as Long
                    require(ms > 0)
                    (row["body"] as? String)?.let { bodies.put(ms.toString(), it.take(200)) }
                    if (id.toString().startsWith("c0ffee00-0000-4000-8000-")) -ms else ms
                }
                deliver(times)
                // After delivery, so a late alarm still finds its own text.
                check(prefs.edit().putString("bodies", bodies.toString()).commit())
            }
            else -> error("Unknown method")
        }
        return true
    }

    // One inexact alarm for the next batch. Negative timestamps mark check-ins.
    private fun save(times: List<Long>) {
        val next = times.minOfOrNull { kotlin.math.abs(it) }
        if (next == null) alarms.cancel(alarm)
        else alarms.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, next, alarm)
        check(prefs.edit().putString("times", times.joinToString(",")).commit())
    }

    fun deliver(replacement: List<Long>? = null) {
        if (!prefs.getBoolean("enabled", false)) return
        val now = System.currentTimeMillis()
        val (due, later) = prefs.getString("times", "").orEmpty().split(',')
            .mapNotNull { it.toLongOrNull() }.partition { kotlin.math.abs(it) <= now }
        // A refresh excludes past deadlines even while Android is delaying the alarm.
        // Drain the old due batch once; replace only future alarms.
        save(replacement?.filter { kotlin.math.abs(it) > now } ?: later)
        if (due.isEmpty() || permission() != "authorized") return
        val count = due.count { it > 0 }
        val asked = due.filter { it < 0 }.maxByOrNull { -it }
            ?.let { JSONObject(prefs.getString("bodies", null) ?: "{}").optString((-it).toString()) }
        val body = if (count == 0 && !asked.isNullOrEmpty()) asked else when (count) {
            // 02:00 UTC is the 09:00 Vietnam payment check-in.
            0 -> if (due.any { (-it / 3_600_000L) % 24L == 2L })
                "Có lịch thanh toán sắp đến. Mở Cú để kiểm tra nhé."
            else "Mình cùng xem lại ngày hôm nay nhé?"
            1 -> "Bạn có một lời nhắc đến hạn. Mở ứng dụng để xem."
            else -> "Bạn có $count lời nhắc đến hạn. Mở ứng dụng để xem."
        }
        val open = PendingIntent.getActivity(context, 0,
            Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra("cu.opened", count == 0),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val builder = if (Build.VERSION.SDK_INT >= 26) Notification.Builder(context, channel)
            else @Suppress("DEPRECATION") Notification.Builder(context).setDefaults(Notification.DEFAULT_ALL)
        try {
            notifications.notify(1, builder.setSmallIcon(R.drawable.ic_reminder)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setContentTitle("Cú Quản Gia").setContentText(body)
                .setStyle(Notification.BigTextStyle().bigText(body))
                .setContentIntent(open).setAutoCancel(true).build())
        } catch (_: SecurityException) {
            // Permission revoked between check and delivery.
        }
    }
}
