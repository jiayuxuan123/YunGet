/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件取自上游 YunX (https://github.com/CYQawa/YunX)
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

package com.yunget.app.util

import android.net.Uri
import android.os.Environment
import android.provider.DocumentsContract
import java.io.File

/**
 * 下载目录的公共口径（内置分片下载器与 Gopeed 引擎共用，别各自写死一份）。
 *
 * 两套下载器的落盘方式完全不同 —— 内置的走 MediaStore/SAF（写 `content://`，Android 10+ 免存储权限），
 * 引擎是原生核心、**只能按真实文件路径写** —— 但**默认目录是同一个**：
 * 公共 `Download` 根目录，也就是 `/storage/emulated/0/Download/`（用户要求「默认下载目录统一」）。
 */
object StorageDirs {

    /**
     * 默认下载目录：公共 `Download` 根目录。
     *
     * 内置下载器落点就是这里（MediaStore 的 `RELATIVE_PATH = Download`）；引擎直接拿绝对路径。
     * 注意 `getExternalStoragePublicDirectory` 已废弃（分区存储时代推荐 MediaStore），
     * 但引擎本来就必须用真实路径，这里没有替代品。
     */
    @Suppress("DEPRECATION")
    fun defaultDownloadDir(): File =
        Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)

    /** 默认下载目录的绝对路径（UI 展示用） */
    fun defaultDownloadPath(): String = defaultDownloadDir().absolutePath

    /**
     * 将 SAF `OpenDocumentTree` 返回的 `content://.../tree/...` URI 反解为真实文件系统路径。
     * 例如 `primary:Download/临时` → `/storage/emulated/0/Download/临时`，
     * 供原生文件系统引擎（如 Gopeed）与主设置页「下载保存目录」保持同一落盘位置。
     */
    @Suppress("DEPRECATION")
    fun safTreeUriToRealPath(treeUriString: String?): String? {
        if (treeUriString.isNullOrBlank()) return null
        return runCatching {
            val uri = Uri.parse(treeUriString)
            val treeId = runCatching { DocumentsContract.getTreeDocumentId(uri) }.getOrNull()
                ?.takeIf { it.isNotBlank() }
                ?: Uri.decode(treeUriString).substringAfter("/tree/", "").substringBefore('?')
            if (treeId.isBlank()) return@runCatching null
            val colon = treeId.indexOf(':')
            if (colon <= 0) return@runCatching null
            val volume = treeId.substring(0, colon)
            val rel = treeId.substring(colon + 1).trimStart('/')
            val base = if (volume.equals("primary", ignoreCase = true)) {
                Environment.getExternalStorageDirectory().absolutePath
            } else {
                "/storage/$volume"
            }
            if (rel.isEmpty()) base else "$base/$rel"
        }.getOrNull()
    }
}
