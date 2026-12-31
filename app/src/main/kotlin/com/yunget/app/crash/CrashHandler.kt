package com.yunget.app.crash

import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Process
import java.io.File
import java.io.PrintWriter
import java.io.StringWriter
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * 全局崩溃捕获：
 * 1. 生成崩溃报告（时间 / 线程 / 设备 / 堆栈）；
 * 2. 落盘到 filesDir/crash/；
 * 3. 启动独立进程(:crash)的崩溃界面，随后终止当前进程。
 */
class CrashHandler(private val context: Context) : Thread.UncaughtExceptionHandler {

    override fun uncaughtException(thread: Thread, throwable: Throwable) {
        runCatching { android.util.Log.e("YunGetCrash", "Uncaught exception on " + thread.name, throwable) }
        val log = runCatching { buildCrashLog(thread, throwable) }.getOrElse { throwable.toString() }
        saveCrashLog(log)
        // 同步进诊断日志体系（boot.log + errors.log）：否则下次启动的「日志」「导出」
        // 对这次崩溃一无所知，用户报问题附来的日志里没有崩溃现场。
        runCatching { com.yunget.app.util.DiagLog.recordCrash(context, log) }
        runCatching { com.yunget.app.util.FlightRecorder.recordCrashMarker(context, throwable) }

        // 崩溃可能发生在主线程（主线程已终止），因此崩溃界面必须跑在独立进程
        val intent = Intent(context, CrashActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
            putExtra(EXTRA_CRASH_LOG, log.take(64_000))
        }
        runCatching { context.startActivity(intent) }

        Process.killProcess(Process.myPid())
        System.exit(1)
    }

    private fun buildCrashLog(thread: Thread, throwable: Throwable): String {
        val sw = StringWriter()
        throwable.printStackTrace(PrintWriter(sw))
        val time = SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.getDefault()).format(Date())
        val versionName = runCatching {
            context.packageManager.getPackageInfo(context.packageName, 0).versionName
        }.getOrNull() ?: "?"

        return buildString {
            appendLine("云取 Crash Report")
            appendLine("时间：$time")
            appendLine("线程：${thread.name}")
            appendLine("设备：${Build.MANUFACTURER} ${Build.MODEL}（Android ${Build.VERSION.RELEASE}，SDK ${Build.VERSION.SDK_INT}）")
            appendLine("版本：$versionName")
            appendLine()
            appendLine(sw.toString())
        }
    }

    private fun saveCrashLog(log: String) {
        runCatching {
            val dir = File(context.filesDir, "crash").apply { mkdirs() }
            val file = File(dir, "crash_${System.currentTimeMillis()}.txt")
            file.writeText(log)
        }
    }

    companion object {
        const val EXTRA_CRASH_LOG = "extra_crash_log"
    }
}