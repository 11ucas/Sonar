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
        when (intent?.action) {
            STOP -> {
                // An explicit stop is the only thing that clears the saved
                // intent, so reopening the app keeps sharing off until the user
                // turns it back on.
                app.sharingIntent = false
                stopSelf()
                return START_NOT_STICKY
            }
            START -> {
                app.sharingIntent = true
                app.sharingRelay = intent?.getStringExtra(EXTRA_RELAY)?.trim().orEmpty()
            }
            null -> {
                // Android restarted the service on its own with a null intent.
                // Resume only while the user still expects this phone to share.
                if (!app.sharingIntent) {
                    stopSelf()
                    return START_NOT_STICKY
                }
            }
            else -> {
                stopSelf()
                return START_NOT_STICKY
            }
        }
        if (!canNotify(this)) {
            stopSelf()
            return START_NOT_STICKY
        }
        // A second start while a session runs keeps the sticky policy of that
        // session instead of downgrading it.
        if (session?.isActive == true) return START_STICKY
        val relay = intent?.getStringExtra(EXTRA_RELAY)?.trim().orEmpty().ifEmpty { app.sharingRelay }

        startForeground(NOTIFICATION, notification("正在连接中转服务"), ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        // Publish the running state before the coroutine starts so a second
        // resume pass observes it instead of requesting another session.
        app.shareStatus.value = ShareState(running = true, state = "reconnecting")
        session = scope.launch {
            app.shareSession.withLock {
                var failure = ""
                try {
                    check(canNotify(this@SharingService)) { "请允许 Sonar 显示共享通知" }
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
                    // The saved intent survives, so reopening the app or a later
                    // system restart can bring sharing back without a new scan.
                    stopSelfResult(startId)
                }
            }
        }
        // Sticky so Android restarts the service with a null intent after the
        // process is reclaimed; onStartCommand then resumes only if the user
        // still wants to share.
        return START_STICKY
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

        /**
         * Stops sharing and forgets the saved intent so the next launch stays idle.
         *
         * Uses stopService so the foreground notification disappears immediately;
         * clearing the intent first is what keeps the next launch from resuming.
         */
        fun stop(context: Context) {
            (context.applicationContext as? SonarApplication)?.sharingIntent = false
            context.stopService(Intent(context, SharingService::class.java))
        }
    }
}
