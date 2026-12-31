package com.yunget.app.crash

import android.app.ActivityManager
import android.app.ApplicationExitInfo
import android.content.Context
import android.os.Build
import java.io.File

/** Diagnostic-only: no upload, no reset, and no dependency on UI initialization. */
internal object PreviousExitReport {
    fun record(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return
        val manager = context.getSystemService(ActivityManager::class.java) ?: return
        val exits = manager.getHistoricalProcessExitReasons(context.packageName, 0, 10)
            .filter { it.processName == context.packageName }
            .filter { it.reason == ApplicationExitInfo.REASON_CRASH ||
                it.reason == ApplicationExitInfo.REASON_CRASH_NATIVE ||
                it.reason == ApplicationExitInfo.REASON_ANR }
        if (exits.isEmpty()) return
        val dir = File(context.filesDir, "crash")
        if (!dir.isDirectory && !dir.mkdirs()) return
        val newest = exits.maxOf { it.timestamp }
        val report = File(dir, "crash_${newest}_system_exit.txt")
        if (report.exists()) return
        report.writeText(buildString {
            appendLine("YunGet Android historical process exits (local; no automatic upload)")
            exits.sortedByDescending { it.timestamp }.forEach {
                val kind = when (it.reason) {
                    ApplicationExitInfo.REASON_CRASH -> "Java crash"
                    ApplicationExitInfo.REASON_CRASH_NATIVE -> "Native crash"
                    ApplicationExitInfo.REASON_ANR -> "ANR"
                    else -> "other"
                }
                appendLine("timestampMs=${it.timestamp}; reason=${it.reason} ($kind); status=${it.status}")
            }
        })
    }
}
