package io.github.sonarapp

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.IBinder
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import org.json.JSONObject

class SharingService : Service() {
    private val app get() = application as SonarApplication
    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private var session: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action != START || !canNotify(this)) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (session?.isActive == true) return START_NOT_STICKY
        val relay = intent.getStringExtra(EXTRA_RELAY)?.trim().orEmpty()

        startForeground(NOTIFICATION, notification("正在连接中转服务"), ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        session = scope.launch {
            app.shareSession.withLock {
                var failure = ""
                try {
                    check(canNotify(this@SharingService)) { "请允许 Sonar 显示共享通知" }
                    app.shareStatus.value = ShareState(running = true, state = "reconnecting")
                    runCatching { app.core.setLANAddresses(lanAddressesJSON(this@SharingService)) }
                    app.core.startSharing(relay, "", app.deviceName, app.documents.shared)
                    var summary = ""
                    while (isActive && canNotify(this@SharingService)) {
                        runCatching { app.core.setLANAddresses(lanAddressesJSON(this@SharingService)) }
                        val state = readStatus()
                        app.shareStatus.value = state
                        val media = app.documents.mediaState()
                        val shared = app.documents.folders().count { (folder, allowed) -> folder.shared && allowed } +
                            (if (media.visualEnabled) 2 else 0) + (if (media.audioEnabled) 1 else 0)
                        val text = when (state.state) {
                            "online" -> if (shared == 1) "电脑可以访问 1 个已共享位置" else "电脑可以访问 $shared 个已共享位置"
                            "error" -> "Sonar Connect 连接异常，点击查看"
                            else -> "正在重新连接中转服务"
                        }
                        if (summary != text && canNotify(this@SharingService)) {
                            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification(text))
                            summary = text
                        }
                        delay(1000)
                    }
                    if (isActive) failure = "共享通知已关闭"
                } catch (error: CancellationException) {
                    throw error
                } catch (error: Exception) {
                    failure = error.message ?: "无法开启共享"
                } finally {
                    runCatching { app.core.stopSharing() }
                    app.shareStatus.value = ShareState(error = failure)
                    stopSelfResult(startId)
                }
            }
        }
        return START_NOT_STICKY
    }

    private fun readStatus(): ShareState {
        val status = JSONObject(app.core.shareStatusJSON())
        return ShareState(
            running = true,
            state = status.optString("State"),
            error = status.optString("Error"),
            url = status.optString("InviteURL"),
            needsReset = status.optBoolean("NeedsReset"),
            lanAvailable = status.optBoolean("LANAvailable"),
            lanAddr = status.optString("LANAddr"),
            lanError = status.optString("LANError"),
        )
    }

    private fun notification(text: String): Notification {
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(
            this, 1, Intent(this, SharingService::class.java).setAction(STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_sonar_notification)
            .setContentTitle("Sonar 正在共享")
            .setContentText(text)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(open)
            .setDeleteIntent(stop)
            .addAction(Notification.Action.Builder(null, "停止共享", stop).build())
            .build()
    }

    override fun onDestroy() {
        scope.cancel()
        if (app.shareStatus.value.running) {
            app.shareStatus.value = ShareState()
        }
        super.onDestroy()
    }

    companion object {
        private const val START = "io.github.sonarapp.START_SHARING"
        private const val STOP = "io.github.sonarapp.STOP_SHARING"
        private const val EXTRA_RELAY = "io.github.sonarapp.EXTRA_RELAY"
        private const val CHANNEL = "sonar-connect"
        private const val NOTIFICATION = 31

        fun createChannel(context: Context) {
            context.getSystemService(NotificationManager::class.java).createNotificationChannel(
                NotificationChannel(CHANNEL, "Sonar Connect 共享", NotificationManager.IMPORTANCE_LOW),
            )
        }

        fun canNotify(context: Context): Boolean {
            val manager = context.getSystemService(NotificationManager::class.java)
            return manager.areNotificationsEnabled() &&
                manager.getNotificationChannel(CHANNEL)?.importance != NotificationManager.IMPORTANCE_NONE
        }

        fun start(context: Context, relay: String = "") {
            context.startForegroundService(
                Intent(context, SharingService::class.java)
                    .setAction(START)
                    .putExtra(EXTRA_RELAY, relay),
            )
        }

        fun stop(context: Context) {
            context.startService(Intent(context, SharingService::class.java).setAction(STOP))
        }
    }
}
