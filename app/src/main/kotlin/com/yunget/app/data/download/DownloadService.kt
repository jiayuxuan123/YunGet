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
        val promoted = runCatching { startAsForeground("准备下载…", -1, "", false, true, emptyList()); true }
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
        val showPercent = intent?.getBooleanExtra(EXTRA_SHOW_PERCENT, true) ?: true
        val lines = intent?.getStringArrayListExtra(EXTRA_LINES).orEmpty()
        val promoted = runCatching { startAsForeground(title, progress, speed, showSpeed, showPercent, lines); true }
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

    private fun startAsForeground(
        title: String,
        progress: Int,
        speed: String,
        showSpeed: Boolean,
        showPercent: Boolean,
        lines: List<String>,
    ) {
        ensureChannel(this)
        val notification = buildNotification(this, title, progress, speed, showSpeed, showPercent, lines)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    companion object {
        // Android 16/17 实时更新（ColorOS 流体云 / Live Updates）要求通知渠道重要性 >= IMPORTANCE_DEFAULT；
        // 使用独立静音渠道（无声无震动），既不打扰用户，又能让系统将其提升到状态栏流体云/胶囊区域。
        private const val CHANNEL_ID_LEGACY = "yunget_download"
        private const val CHANNEL_ID_LIVE = "yunget_download_live"
        private const val NOTIFICATION_ID = 1001
        private const val ACTION_STOP = "com.yunget.app.action.STOP_DOWNLOAD"
        private const val EXTRA_TITLE = "title"
        private const val EXTRA_PROGRESS = "progress"
        private const val EXTRA_SPEED = "speed"
        private const val EXTRA_SHOW_SPEED = "show_speed"
        private const val EXTRA_SHOW_PERCENT = "show_percent"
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

        private fun activeChannelId(): String =
            if (Build.VERSION.SDK_INT >= 36) CHANNEL_ID_LIVE else CHANNEL_ID_LEGACY

        private fun ensureChannel(context: Context) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                val nm = context.getSystemService(NOTIFICATION_SERVICE) as? NotificationManager ?: return
                val channelId = activeChannelId()
                if (nm.getNotificationChannel(channelId) == null) {
                    val importance = if (Build.VERSION.SDK_INT >= 36) {
                        NotificationManager.IMPORTANCE_DEFAULT
                    } else {
                        NotificationManager.IMPORTANCE_LOW
                    }
                    val channel = NotificationChannel(channelId, "下载任务与实时进度", importance).apply {
                        setSound(null, null)
                        enableVibration(false)
                        enableLights(false)
                        setShowBadge(false)
                    }
                    nm.createNotificationChannel(channel)
                }
            }
        }

        internal fun formatNotificationSummary(
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            showPercent: Boolean,
            lineCount: Int,
        ): String {
            val pctPart = if (showPercent && progress in 0..100) "${progress}%" else ""
            val speedPart = if (showSpeed && speed.isNotBlank()) speed else ""
            return when {
                lineCount >= 2 -> {
                    val parts = buildList {
                        add("共 ${lineCount} 个任务")
                        if (pctPart.isNotEmpty()) add("总进度 $pctPart")
                        if (speedPart.isNotEmpty()) add("总速度 $speedPart")
                    }
                    if (parts.size == 1) "共 ${lineCount} 个任务正在后台下载" else parts.joinToString(" · ")
                }
                pctPart.isNotEmpty() && speedPart.isNotEmpty() -> "$pctPart · $speedPart"
                pctPart.isNotEmpty() -> "已下载 $pctPart"
                speedPart.isNotEmpty() -> "下载速度 $speedPart"
                else -> "正在后台下载，完成前请勿关闭应用"
            }
        }

        internal fun formatPromotedChipText(progress: Int, speed: String, showPercent: Boolean): String {
            if (showPercent && progress in 0..100) return "${progress}%"
            val compactSpeed = speed.replace(" ", "").take(7)
            if (compactSpeed.isNotEmpty()) return compactSpeed
            return "下载中"
        }

        private fun buildNotification(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            showPercent: Boolean,
            lines: List<String>,
        ): Notification {
            val contentIntent = PendingIntent.getActivity(
                context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE
            )
            val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                Notification.Builder(context, activeChannelId())
            } else {
                @Suppress("DEPRECATION")
                Notification.Builder(context)
            }
            val summaryText = formatNotificationSummary(progress, speed, showSpeed, showPercent, lines.size)
            builder
                .setSmallIcon(R.drawable.yunget_mark_monochrome)
                .setContentTitle(title)
                .setContentText(summaryText)
                .setContentIntent(contentIntent)
                .setCategory(Notification.CATEGORY_PROGRESS)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
            val isLiveUpdateApi = Build.VERSION.SDK_INT >= 36
            if (isLiveUpdateApi) {
                runCatching {
                    // Android 16/17 官方 Live Updates（ColorOS 流体云 / 状态栏实况胶囊对接契约）：
                    // 框架层对应 Notification.EXTRA_REQUEST_PROMOTED_ONGOING ("android.requestPromotedOngoing")
                    val liveExtras = android.os.Bundle().apply {
                        putBoolean("android.requestPromotedOngoing", true)
                    }
                    builder.addExtras(liveExtras)
                    builder.setShortCriticalText(formatPromotedChipText(progress, speed, showPercent))
                }
            }
            if (lines.size >= 2) {
                val inbox = Notification.InboxStyle()
                    .setBigContentTitle(title)
                    .setSummaryText(summaryText)
                lines.take(6).forEach { inbox.addLine(it) }
                if (lines.size > 6) inbox.addLine("…以及另外 ${lines.size - 6} 个任务")
                builder.setStyle(inbox)
                if ((showSpeed || showPercent) && progress in 0..100) {
                    builder.setProgress(100, progress, false)
                }
            } else if (isLiveUpdateApi && (showSpeed || showPercent) && progress in 0..100) {
                val appliedProgressStyle = runCatching {
                    val progressStyle = Notification.ProgressStyle()
                        .setStyledByProgress(true)
                        .setProgress(progress.coerceIn(0, 100))
                    builder.setStyle(progressStyle)
                    true
                }.getOrDefault(false)
                if (!appliedProgressStyle) {
                    builder.setProgress(100, progress, false)
                }
            } else if ((showSpeed || showPercent) && progress in 0..100) {
                builder.setProgress(100, progress, false)
            }
            return builder.build()
        }

        /** 下载任务开始时调用（服务不存在则创建前台服务） */
        fun start(context: Context, title: String, progress: Int = 0) {
            synchronized(serviceLock) {
                pendingStop = false
                if (startForegroundCompat(context, title, progress, "", true, true, emptyList())) {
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
            showPercent: Boolean = true,
        ) {
            synchronized(serviceLock) {
                if (!serviceActive || keepAliveUsers.get() <= 0) return
                runCatching {
                    val appCtx = context.applicationContext
                    ensureChannel(appCtx)
                    val nm = appCtx.getSystemService(NOTIFICATION_SERVICE) as? NotificationManager ?: return
                    val notification = buildNotification(appCtx, title, progress, speed, showSpeed, showPercent, lines)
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
            showPercent: Boolean,
            lines: List<String>,
        ): Boolean {
            val appCtx = context.applicationContext
            val intent = Intent(appCtx, DownloadService::class.java)
                .putExtra(EXTRA_TITLE, title)
                .putExtra(EXTRA_PROGRESS, progress)
                .putExtra(EXTRA_SPEED, speed)
                .putExtra(EXTRA_SHOW_SPEED, showSpeed)
                .putExtra(EXTRA_SHOW_PERCENT, showPercent)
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
                        serviceActive = startForegroundCompat(context, title, 0, "", true, true, emptyList())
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