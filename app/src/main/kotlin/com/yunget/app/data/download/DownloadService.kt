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

/**
 * 下载前台服务：下载进行中保持前台运行。
 * 前台服务让系统将应用视为「前台」，避免 Doze/后台省电限速、防止进程被杀，
 * 从而保证切后台后下载速度不受影响。
 * 生命周期由 DownloadManager 驱动：任务开始 → start()，全部结束 → stop()。
 */
class DownloadService : Service() {

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        // 关键：startForegroundService() 之后必须在 ~5s 内调用 startForeground()，否则
        // 系统抛 ForegroundServiceDidNotStartInTimeException 崩溃应用。
        // 当任务秒失败（如大小校验失败）时，onTaskFinished→stopService 可能与本回调抢跑，
        // 因此无论什么 action，都先立即把自己提升为前台，满足契约，再处理停止逻辑。
        val title = intent?.getStringExtra(EXTRA_TITLE) ?: "下载中…"
        val progress = intent?.getIntExtra(EXTRA_PROGRESS, -1) ?: -1
        val speed = intent?.getStringExtra(EXTRA_SPEED) ?: ""
        val showSpeed = intent?.getBooleanExtra(EXTRA_SHOW_SPEED, true) ?: true
        val lines = intent?.getStringArrayListExtra(EXTRA_LINES).orEmpty()
        runCatching { startAsForeground(title, progress, speed, showSpeed, lines) }
            .onFailure { android.util.Log.e("YunGet-DL", "startForeground failed: ${it.message}", it) }

        if (intent?.action == ACTION_STOP) {
            // 已在上面满足 startForeground 契约，这里安全地退出前台并停止。
            stopForegroundCompat()
            stopSelf()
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
        stopForegroundCompat()
        super.onDestroy()
    }

    private fun startAsForeground(title: String, progress: Int, speed: String, showSpeed: Boolean, lines: List<String>) {
        ensureChannel()
        val notification = buildNotification(title, progress, speed, showSpeed, lines)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    private fun ensureChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
            if (nm.getNotificationChannel(CHANNEL_ID) == null) {
                nm.createNotificationChannel(
                    NotificationChannel(CHANNEL_ID, "下载任务", NotificationManager.IMPORTANCE_LOW)
                )
            }
        }
    }

    private fun buildNotification(
        title: String,
        progress: Int,
        speed: String,
        showSpeed: Boolean,
        lines: List<String>,
    ): Notification {
        val contentIntent = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE
        )
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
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

    companion object {
        private const val CHANNEL_ID = "yunget_download"
        private const val NOTIFICATION_ID = 1001
        private const val ACTION_STOP = "com.yunget.app.action.STOP_DOWNLOAD"
        private const val EXTRA_TITLE = "title"
        private const val EXTRA_PROGRESS = "progress"
        private const val EXTRA_SPEED = "speed"
        private const val EXTRA_SHOW_SPEED = "show_speed"
        private const val EXTRA_LINES = "lines"

        /** 下载任务开始时调用（服务不存在则创建前台服务） */
        fun start(context: Context, title: String, progress: Int = 0) {
            start(context, title, progress, "", true, emptyList())
        }

        /** 更新/启动前台通知（支持多任务多行展开；调用方节流） */
        fun update(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            lines: List<String> = emptyList(),
        ) {
            start(context, title, progress, speed, showSpeed, lines)
        }

        private fun start(
            context: Context,
            title: String,
            progress: Int,
            speed: String,
            showSpeed: Boolean,
            lines: List<String>,
        ) {
            val intent = Intent(context, DownloadService::class.java)
                .putExtra(EXTRA_TITLE, title)
                .putExtra(EXTRA_PROGRESS, progress)
                .putExtra(EXTRA_SPEED, speed)
                .putExtra(EXTRA_SHOW_SPEED, showSpeed)
                .putStringArrayListExtra(EXTRA_LINES, ArrayList(lines))
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        /** 全部任务结束：停止前台服务（stopService 无后台启动限制，安全） */
        fun stop(context: Context) {
            context.stopService(Intent(context, DownloadService::class.java))
        }

        /** 引用计数（跨来源共享：内置下载器的任务 + Gopeed 内核包下载，见 KernelProvisioner） */
        private val keepAliveUsers = java.util.concurrent.atomic.AtomicInteger(0)

        /**
         * 申请保活：**第一个**申请者才真正拉起前台服务（后续的只加计数，不动通知）。
         * 与 [release] 必须配对，调用方自己保证（内置下载管理器用它的任务计数配对，
         * Gopeed 内核包下载用自己的 try/finally 配对）。
         */
        fun acquire(context: Context, title: String) {
            if (keepAliveUsers.incrementAndGet() == 1) start(context, title)
        }

        /** 释放保活：最后一个走的才关掉服务，避免把别人的保活一起关掉 */
        fun release(context: Context) {
            if (keepAliveUsers.decrementAndGet() <= 0) {
                keepAliveUsers.set(0)
                stop(context)
            }
        }
    }
}