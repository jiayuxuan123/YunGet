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

package com.yunget.app.ui.components

import android.content.ComponentCallbacks2
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.util.LruCache
import com.yunget.app.data.network.HttpClients
import com.yunget.app.data.update.UpdateChecker
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

/**
 * 全项目唯一的远程图片加载器：**用项目已有的 OkHttp 自己加载，刻意不引入 Coil**。
 *
 * 内存与流量硬边界：
 * - 按字节预算的 [LruCache]（上限 `min(maxMemory / 8, 24 MiB)`），彻底消除按张数缓存导致的百兆级 OOM 风险；
 * - 流式读取单图响应体硬上限 [MAX_IMAGE_BYTES]（12 MiB），避免异常大图直接撑爆堆内存；
 * - [Semaphore] 限制同时在飞的请求数，滚动长列表不抢占下载连接；
 * - 响应系统 [trimMemory] 信号在内存紧张时主动淘汰缓存；
 * - SVG 直接跳过，仅对 GitHub 系域名套用镜像前缀并失败自动回退直连。
 */
object RemoteImageLoader {

    private const val MAX_CACHE_BYTES = 24 * 1024 * 1024 // 24 MiB 硬顶
    private const val MIN_CACHE_BYTES = 4 * 1024 * 1024
    private const val MAX_IMAGE_BYTES = 12 * 1024 * 1024 // 单图下载体积上限 12 MiB

    private val budgetBytes: Int = run {
        val eighth = (Runtime.getRuntime().maxMemory() / 8L).coerceAtMost(MAX_CACHE_BYTES.toLong())
        eighth.coerceAtLeast(MIN_CACHE_BYTES.toLong()).toInt()
    }

    private val cache = object : LruCache<String, Bitmap>(budgetBytes) {
        override fun sizeOf(key: String, value: Bitmap): Int =
            value.allocationByteCount.coerceAtLeast(1)
    }

    private val semaphore = Semaphore(4)

    /** 镜像前缀（由调用方在读取设置后设置；null / 空 = 直连）。只对 GitHub 系域名生效 */
    @Volatile
    var mirrorPrefix: String? = null

    /** 取已缓存的图（没有则 null）：调用方用它做首帧直出，避免闪一下占位色 */
    fun cached(url: String): Bitmap? = cache.get(url.trim())

    /** 当前内存图片缓存占用字节数（用于诊断与内存观测） */
    fun cachedBytes(): Int = cache.size()

    /** 清空全部内存图片缓存 */
    fun clearMemoryCache() {
        cache.evictAll()
    }

    /** 响应 Android onTrimMemory，内存紧张时分级裁剪缓存 */
    @Suppress("DEPRECATION")
    fun trimMemory(level: Int) {
        when {
            level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW ||
                level >= ComponentCallbacks2.TRIM_MEMORY_MODERATE -> cache.evictAll()
            level >= ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN -> cache.trimToSize(budgetBytes / 2)
        }
    }

    /** 加载远程图片；失败（网络 / 非 2xx / 超出体积上限 / 不是图片 / 不支持 svg）返回 null，不抛异常 */
    suspend fun load(url: String): Bitmap? {
        val link = url.trim()
        if (link.isEmpty()) return null
        return withContext(Dispatchers.IO) {
            cache.get(link)?.let { return@withContext it }
            val ext = link.substringBefore('?').substringBefore('#').substringAfterLast('.').lowercase()
            if (ext == "svg") return@withContext null
            val useMirror = !mirrorPrefix.isNullOrBlank() && isGitHubDomain(link)
            val candidates = buildList {
                if (useMirror) add(UpdateChecker.mirrorUrl(link, mirrorPrefix!!))
                add(link)
            }
            val client = HttpClients.downloadClient()
            for (candidate in candidates) {
                val bytes: ByteArray? = runCatching {
                    semaphore.withPermit {
                        val req = okhttp3.Request.Builder().url(candidate)
                            .header("User-Agent", "YunGet").build()
                        client.newCall(req).execute().use { resp ->
                            if (!resp.isSuccessful) return@withPermit null
                            val contentLen = resp.body?.contentLength() ?: -1L
                            if (contentLen > MAX_IMAGE_BYTES) return@withPermit null
                            val stream = resp.body?.byteStream() ?: return@withPermit null
                            readBounded(stream, MAX_IMAGE_BYTES)
                        }
                    }
                }.getOrNull()
                if (bytes != null && bytes.isNotEmpty()) {
                    val bmp = decodeSampled(bytes)
                    if (bmp != null) {
                        cache.put(link, bmp)
                        return@withContext bmp
                    }
                }
            }
            null
        }
    }

    private fun readBounded(stream: java.io.InputStream, limit: Int): ByteArray? {
        val out = ByteArrayOutputStream(minOf(limit, 32 * 1024))
        val buf = ByteArray(16 * 1024)
        var total = 0
        while (true) {
            val n = stream.read(buf)
            if (n < 0) break
            total += n
            if (total > limit) return null
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    /** 是否为 GitHub 系域名（仅这些域套镜像前缀才有意义）；严格匹配防止 evilgithub.com 等仿冒域被误套 */
    private fun isGitHubDomain(url: String): Boolean {
        val host = runCatching { java.net.URI(url).host }.getOrNull()?.lowercase() ?: return false
        return host == "github.com" || host.endsWith(".github.com") ||
            host == "raw.githubusercontent.com" || host.endsWith(".githubusercontent.com")
    }

    /**
     * 降采样解码：先读边界尺寸，再按「总像素上限」算 inSampleSize（2 的幂）。
     */
    private fun decodeSampled(bytes: ByteArray): Bitmap? = runCatching {
        val maxPixels = 1080 * 1920
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return@runCatching null
        var sample = 1
        while (bounds.outWidth / sample * (bounds.outHeight / sample) > maxPixels) {
            sample *= 2
        }
        val opts = BitmapFactory.Options().apply { inSampleSize = sample }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
    }.getOrNull()
}
