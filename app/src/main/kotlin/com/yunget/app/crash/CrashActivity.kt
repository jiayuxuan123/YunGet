/*
 * YunX (云析) - A network drive share-link parser and high-speed downloader for Android.
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.crash

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import com.yunget.app.MainActivity

/** Minimal independent crash reporter: no Compose, application palette, plugin or cloud runtime. */
class CrashActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val report = intent.getStringExtra(CrashHandler.EXTRA_CRASH_LOG) ?: "未知错误"
        val padding = (16 * resources.displayMetrics.density).toInt()
        val column = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(padding, padding, padding, padding)
        }
        column.addView(TextView(this).apply {
            text = "云取发生崩溃"
            textSize = 22f
        })
        column.addView(TextView(this).apply {
            text = "可以复制本机崩溃日志反馈。不会主动上传。"
            textSize = 14f
        })
        fun action(label: String, click: () -> Unit) {
            column.addView(Button(this).apply {
                text = label
                setOnClickListener { click() }
            })
        }
        action("复制崩溃信息") {
            runCatching {
                (getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager)
                    .setPrimaryClip(ClipData.newPlainText("云取崩溃报告", report))
            }.onSuccess {
                Toast.makeText(this, "已复制", Toast.LENGTH_SHORT).show()
            }.onFailure {
                Toast.makeText(this, "复制失败，可选中下面文字", Toast.LENGTH_LONG).show()
            }
        }
        action("重启应用") {
            startActivity(Intent(this, MainActivity::class.java).addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK
            ))
            finish()
        }
        action("退出") { finishAndRemoveTask() }
        column.addView(TextView(this).apply {
            text = report
            textSize = 12f
            setTextIsSelectable(true)
            typeface = android.graphics.Typeface.MONOSPACE
        })
        setContentView(ScrollView(this).apply { addView(column) })
    }
}
