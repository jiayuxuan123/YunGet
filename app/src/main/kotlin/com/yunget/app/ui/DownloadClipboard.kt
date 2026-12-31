package com.yunget.app.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Build
import android.os.PersistableBundle

/** Signed URLs, extraction codes and exported request headers can contain credentials. */
internal fun copyDownloadText(context: Context, text: String, success: String) {
    if (text.isBlank()) {
        SnackbarController.show("没有可复制的内容")
        return
    }
    val copied = runCatching {
        val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = ClipData.newPlainText("YunGet", text)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            clip.description.extras = PersistableBundle().apply {
                putBoolean("android.content.extra.IS_SENSITIVE", true)
            }
        }
        clipboard.setPrimaryClip(clip)
    }.isSuccess
    SnackbarController.show(if (copied) success else "无法写入剪贴板，请重试")
}
