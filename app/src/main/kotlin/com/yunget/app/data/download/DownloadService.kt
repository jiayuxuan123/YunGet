package com.yunget.app.data.download

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import com.yunget.app.MainActivity
import com.yunget.app.R
import com.yunget.app.util.DiagLog

/**
 * 下载前台服务：下载进行中保持前台运行。
 * 前台服务让系统将应用视为「前台」，避免 Doze/后台省电限速、防止进程被杀，
 * 从而保证切后台后下载速度不受影响。
 * 生命周期由 DownloadManager 驱动：任务开始 → start()，全部结束 → stop()。
 */
class DownloadService : Service() {

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        synchronized(serviceLock) {
            runningInstance = this
        }
        // 在 onCreate 即提前满足 startForeground 契约，避免 Android 14–16 下因主线程排队或快速 stopService 触发 ForegroundServiceDidNotStartInTimeException
        val promoted = runCatching { startAsForeground("准备下载…", -1, "", false, emptyList()); true }
            .onFailure { android.util.Log.e("YunGet-DL", "onCreate startForeground failed: ${it.message}", it) }
            .getOrDefault(false)
        synchronized(serviceLock) {
            if (promoted) foregroundPromoted = true
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        // 关键：startForegroundService() 之后必须在 ~5s 内调用 startForeground()，否则
        // 系统抛 ForegroundServiceDidNotStartInTimeException 崩溃应用。
        // 无论什么 action，都先立即把自己提升为前台，满足契约，再处理停止逻辑。
        val title = intent?.getStringExtra(EXTRA_TITLE) ?: "下载中…"
        val progress = intent?.getIntExtra(EXTRA_PROGRESS, -1) ?: -1
        val speed = intent?.getStringExtra(EXTRA_SPEED) ?: ""
        val showSpeed = intent?.getBooleanExtra(EXTRA_SHOW_SPEED, true) ?: true
        val lines = intent?.getStringArrayListExtra(EXTRA_LINES).orEmpty()
        val promoted = runCatching { startAsForeground(title, progress, speed, showSpeed, lines); true }
            .onFailure { android.util.Log.e("YunGet-DL", "startForeground failed: ${it.message}", it) }
            .getOrDefault(false)

        val shouldStop = synchronized(serviceLock) {
            if (promoted) foregroundPromoted = true
            val done = intent?.action == ACTION_STOP || pendingStop || keepAliveUsers.get() <= 0
            if (done) {
                serviceActive = false
                pendingStop = false
            }
            done
        }
        if (shouldStop) {
            stopForegroundCompat()
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    private fun stopForegroundCompat() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } else {
            @Suppress("DEPRECATION")
            stopForeground(true)
        }
    }

    override fun onDestroy() {
        synchronized(serviceLock) {
            if (runningInstance === this) runningInstance = null
            foregroundPromoted = false
            if (keepAliveUsers.get() <= 0) {
                serviceActive = false
                pendingStop = false
            }
        }
        stopForegroundCompat()
        super.onDestroy()
    }

    private fun startAsForeground(title: String, progress: Int, speed: String, showSpeed: Boolean, lines: List<String>) {
        ensureChannel(this)
        val notification = buildNotification(this, title, progress, speed, showSpeed, lines)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    companion object {
        private const val CHANNEL_ID = "yunget_download"
        private const val NOTIFICATION_ID = 1001
        private const val ACTION_STOP = "com.yunget.app.action.STOP_DOWNLOAD"
        private const val EXTRA_TITLE = "title"
        private const val EXTRA_PROGRESS = "progress"
        private const val EXTRA_SPEED = "speed"
        private const val EXTRA_SHOW_SPEED = "show_speed"
        private const val EXTRA_LINES = "lines"

        private val serviceLock = Any()
        @Volatile
        private var serviceActive = false
        @Volatile
        private var runningInstance: DownloadService? = null
        @Volatile
        private var foregroundPromoted = false
        @Volatile
        private var pendingStop = false

        private fun ensureChannel(context: Context) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                val nm = context.getSystemService(NOTIFICATION_SERVICE) as? NotificationManager ?: return
                if (nm.getNotificationChannel(CHANNEL_ID) == null) {
                    nm.createNotificationChannel(
                        NotificationChannel(CHANNEL_ID, "下载任务", NotificationManager.IMPORTANCE_LOW)
                    )
                }
            }
        }

        private fun buildNotification(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            lines: List<String>,
        ): Notification {
            val contentIntent = PendingIntent.getActivity(
                context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE
            )
            val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                Notification.Builder(context, CHANNEL_ID)
            } else {
                @Suppress("DEPRECATION")
                Notification.Builder(context)
            }
            val summaryText = when {
                lines.size >= 2 && showSpeed && speed.isNotBlank() -> "共 ${lines.size} 个任务 · 总速度 $speed"
                lines.size >= 2 -> "共 ${lines.size} 个任务正在后台下载"
                showSpeed && speed.isNotBlank() -> "下载速度 $speed"
                else -> "正在后台下载，完成前请勿关闭应用"
            }
            builder
                .setSmallIcon(R.drawable.yunget_mark_monochrome)
                .setContentTitle(title)
                .setContentText(summaryText)
                .setContentIntent(contentIntent)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
            if (lines.size >= 2) {
                val inbox = Notification.InboxStyle()
                    .setBigContentTitle(title)
                    .setSummaryText(summaryText)
                lines.take(6).forEach { inbox.addLine(it) }
                if (lines.size > 6) inbox.addLine("…以及另外 ${lines.size - 6} 个任务")
                builder.setStyle(inbox)
            }
            // 仅「完整通知」模式显示进度条；简化模式隐藏进度条
            if (showSpeed && progress in 0..100) {
                builder.setProgress(100, progress, false)
            }
            return builder.build()
        }

        /** 下载任务开始时调用（服务不存在则创建前台服务） */
        fun start(context: Context, title: String, progress: Int = 0) {
            synchronized(serviceLock) {
                pendingStop = false
                if (startForegroundCompat(context, title, progress, "", true, emptyList())) {
                    serviceActive = true
                }
            }
        }

        /** 仅在服务已处于活跃态且保活计数 > 0 时直接通过 NotificationManager 刷新通知 */
        fun update(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            lines: List<String> = emptyList(),
        ) {
            synchronized(serviceLock) {
                if (!serviceActive || keepAliveUsers.get() <= 0) return
                runCatching {
                    val appCtx = context.applicationContext
                    ensureChannel(appCtx)
                    val nm = appCtx.getSystemService(NOTIFICATION_SERVICE) as? NotificationManager ?: return
                    val notification = buildNotification(appCtx, title, progress, speed, showSpeed, lines)
                    nm.notify(NOTIFICATION_ID, notification)
                }.onFailure { e ->
                    android.util.Log.w("YunGet-DL", "update notification failed: ${e.message}")
                }
            }
        }

        private fun startForegroundCompat(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            lines: List<String>,
        ): Boolean {
            val appCtx = context.applicationContext
            val intent = Intent(appCtx, DownloadService::class.java)
                .putExtra(EXTRA_TITLE, title)
                .putExtra(EXTRA_PROGRESS, progress)
                .putExtra(EXTRA_SPEED, speed)
                .putExtra(EXTRA_SHOW_SPEED, showSpeed)
                .putStringArrayListExtra(EXTRA_LINES, ArrayList(lines))
            return runCatching {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    appCtx.startForegroundService(intent)
                } else {
                    appCtx.startService(intent)
                }
                true
            }.onFailure { e ->
                android.util.Log.w("YunGet-DL", "startForegroundService failed: ${e.message}", e)
                DiagLog.w(appCtx, DiagLog.Category.DOWNLOAD, "拉起下载前台服务失败（${e.javaClass.simpleName}）：${e.message}")
            }.getOrDefault(false)
        }

        /** 全部任务结束：仅在服务已完成 startForeground 后才停服；若尚在排队启动则置 pendingStop 交给 onStartCommand 安全收尾 */
        fun stop(context: Context) {
            val appCtx = context.applicationContext
            val readyInstance = synchronized(serviceLock) {
                serviceActive = false
                val inst = runningInstance
                if (inst != null && foregroundPromoted) {
                    pendingStop = false
                    inst
                } else {
                    pendingStop = true
                    null
                }
            }
            if (readyInstance != null) {
                runCatching {
                    readyInstance.stopForegroundCompat()
                    readyInstance.stopSelf()
                }.onFailure { android.util.Log.w("YunGet-DL", "stopSelf failed: ${it.message}") }
            }
            runCatching {
                (appCtx.getSystemService(NOTIFICATION_SERVICE) as? NotificationManager)?.cancel(NOTIFICATION_ID)
            }
        }

        /** 引用计数（跨来源共享：内置下载器的任务 + Gopeed 内核包下载，见 KernelProvisioner） */
        private val keepAliveUsers = java.util.concurrent.atomic.AtomicInteger(0)

        /**
         * 申请保活：**第一个**申请者才真正拉起前台服务（后续的只加计数，不动通知）。
         * 与 [release] 必须配对，调用方自己保证（内置下载管理器用它的任务计数配对，
         * Gopeed 内核包下载用自己的 try/finally 配对）。
         */
        fun acquire(context: Context, title: String) {
            runCatching {
                synchronized(serviceLock) {
                    pendingStop = false
                    if (keepAliveUsers.incrementAndGet() == 1) {
                        serviceActive = startForegroundCompat(context, title, 0, "", true, emptyList())
                    }
                }
            }.onFailure { e ->
                android.util.Log.w("YunGet-DL", "acquire keep-alive failed: ${e.message}", e)
                DiagLog.w(
                    context.applicationContext,
                    DiagLog.Category.DOWNLOAD,
                    "申请下载保活失败（${e.javaClass.simpleName}）：${e.message}",
                )
            }
        }

        /** 释放保活：最后一个走的才关掉服务，避免把别人的保活一起关掉 */
        fun release(context: Context) {
            val shouldStop = synchronized(serviceLock) {
                val next = keepAliveUsers.updateAndGet { cur -> if (cur > 0) cur - 1 else 0 }
                next == 0
            }
            if (shouldStop) {
                stop(context)
            }
        }
    }
}