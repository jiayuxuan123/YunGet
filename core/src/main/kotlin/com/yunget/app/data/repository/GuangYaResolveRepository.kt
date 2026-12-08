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

package com.yunget.app.data.repository

import com.yunget.app.data.network.GuangYaApi
import com.yunget.app.data.network.GuangYaConstants
import com.yunget.app.data.network.GuangYaShareRestrictedException
import com.yunget.app.data.network.ShareLinkParser
import com.yunget.app.data.network.model.DownloadLink
import com.yunget.app.data.network.model.ShareFile
import com.yunget.app.data.network.model.ShareSession
import kotlinx.coroutines.delay
import java.util.UUID

/**
 * 光鸭云盘分享解析仓库（文档 §4）：
 * 摘要取标题 → 提取码换分享访问令牌（存 session.stoken）→ 游标翻页列目录 → 分享取下载地址；
 * 转存走 restore_share（需登录态 access token，由 ResolveViewModel 以 cookie 参数传入）。
 * 分享列目录与取链本身匿名可用（业务 API 公共头，无 Authorization）。
 */
class GuangYaResolveRepository(
    private val api: GuangYaApi,
    private val tokenProvider: suspend () -> String?
) : ShareResolveRepository {

    override suspend fun createSession(link: String, pwd: String?, cookie: String): Result<ShareSession> {
        val parsed = ShareLinkParser.parse(link)
            ?: return Result.failure(IllegalArgumentException("无法识别分享链接"))
        return runCatching {
            val sharePwd = pwd?.takeIf { it.isNotBlank() } ?: parsed.pwd.orEmpty()
            val accessToken = api.getShareAccessToken(parsed.shareId, sharePwd)
            val title = api.getShareSummary(parsed.shareId)?.ifBlank { null } ?: "光鸭分享"
            ShareSession(shareId = parsed.shareId, stoken = accessToken, title = title)
        }
    }

    override suspend fun listFiles(session: ShareSession, dirFid: String, cookie: String): Result<List<ShareFile>> =
        runCatching {
            val all = mutableListOf<ShareFile>()
            val seen = mutableSetOf<String>()
            var cursor: String? = null
            var page = 0
            do {
                val (files, next) = api.listShareFiles(session.stoken, dirFid, cursor)
                files.forEach { if (seen.add(it.fid)) all.add(it) }
                cursor = next
                page++
            } while (cursor != null && page < 1000)
            all
        }

    override suspend fun ensureTempDir(cookie: String): Result<String> =
        Result.failure(UnsupportedOperationException("光鸭分享无需预建临时目录"))

    override suspend fun transferFile(
        session: ShareSession,
        file: ShareFile,
        toDirFid: String,
        cookie: String
    ): Result<String> = runCatching {
        val token = cookie.ifBlank { tokenProvider() ?: "" }
        if (token.isBlank()) throw IllegalStateException("请先登录光鸭云盘")
        // body 用分享访问令牌，Authorization 用账号 token
        api.restoreShare(token, session.stoken, listOf(file.fid), toDirFid.ifBlank { "" })
        toDirFid
    }

    override suspend fun getDownloadLink(fid: String, cookie: String): Result<DownloadLink> =
        Result.failure(UnsupportedOperationException("光鸭分享请使用 getShareDownloadLink"))

    override suspend fun getShareDownloadLink(
        session: ShareSession,
        file: ShareFile,
        cookie: String
    ): Result<DownloadLink> = runCatching {
        try {
            api.getShareDownloadUrl(file, session.stoken)
                ?: throw IllegalStateException("光鸭未返回有效下载地址，请确认下载权限")
        } catch (e: GuangYaShareRestrictedException) {
            // 分享者未开启免登录下载：已登录则转存到临时目录再从个人盘取链（参考实现 wenxi _shareDownload）
            transferAndDownload(session, file, cookie)
        }
    }

    /**
     * 受限分享下载：复用个人盘根目录的单一「YunGet临时转存」目录（不再每次新建随机 UUID 根目录）→
     * restore_share 转存 → 轮询目标文件 → 取个人盘直链，并在清理时先删文件、目录为空则一并删除空目录。
     */
    private suspend fun transferAndDownload(
        session: ShareSession,
        file: ShareFile,
        cookie: String
    ): DownloadLink {
        val token = cookie.takeIf { it.isNotBlank() } ?: tokenProvider()
            ?: throw IllegalStateException("请先登录光鸭云盘")
        val rootFiles = runCatching { api.listCloudFiles(token, "") }.getOrDefault(emptyList())
        val folderId = rootFiles.firstOrNull { it.isdir && it.fname == "YunGet临时转存" }?.fid
            ?: api.createDir(token, "", "YunGet临时转存")
        var copiedFid: String? = null
        try {
            api.restoreShare(token, session.stoken, listOf(file.fid), folderId)
            val target = pollCopiedFile(token, folderId, file)
            copiedFid = target.fid
            val link = api.getDownloadLink(token, target)
                ?: throw IllegalStateException("光鸭未返回有效下载地址，请确认下载权限")
            return link.copy(fid = target.fid, filename = file.fname, cleanupDirFid = "$folderId|${target.fid}")
        } catch (e: Exception) {
            // 取链/校验失败：清掉刚转存的文件；若临时目录已空则顺手删掉空目录
            copiedFid?.let { runCatching { api.deleteFiles(token, listOf(it)) } }
            runCatching {
                val left = api.listCloudFiles(token, folderId)
                if (left.isEmpty()) api.deleteFiles(token, listOf(folderId))
            }
            throw e
        }
    }

    /** 轮询临时目录直到转存完成（同名文件出现），最多 30 次、间隔 taskDelay。 */
    private suspend fun pollCopiedFile(
        token: String,
        folderId: String,
        source: ShareFile
    ): ShareFile {
        repeat(30) {
            delay(GuangYaConstants.TASK_DELAY_MS)
            val files = runCatching { api.listCloudFiles(token, folderId) }.getOrDefault(emptyList())
            val matches = files.filter { !it.isdir && it.fname == source.fname }
            if (matches.size > 1) throw IllegalStateException("光鸭临时目录出现同名文件，无法确定下载目标")
            val target = matches.firstOrNull()
            if (target != null) {
                if (source.fsize > 0 && target.fsize > 0 && source.fsize != target.fsize) {
                    throw IllegalStateException("光鸭转存文件大小不一致")
                }
                return target
            }
        }
        throw IllegalStateException("光鸭转存已提交，目标文件暂不可见，请稍后重试")
    }

    /** 下载完成/放弃后清理临时转存文件；若临时目录已空则顺手删除空壳目录，避免网盘堆积空文件夹。 */
    override suspend fun cleanupTempDir(dirFid: String, cookie: String) {
        if (dirFid.isBlank()) return
        val token = cookie.takeIf { it.isNotBlank() } ?: tokenProvider() ?: return
        if ('|' in dirFid) {
            val folderId = dirFid.substringBefore('|').trim()
            val fileId = dirFid.substringAfter('|').trim()
            if (fileId.isNotBlank()) runCatching { api.deleteFiles(token, listOf(fileId)) }
            if (folderId.isNotBlank()) {
                runCatching {
                    val remaining = api.listCloudFiles(token, folderId)
                    if (remaining.isEmpty()) api.deleteFiles(token, listOf(folderId))
                }
            }
        } else {
            runCatching { api.deleteFiles(token, listOf(dirFid)) }
        }
    }

    override suspend fun getGuestShareDownloadLink(
        session: ShareSession,
        file: ShareFile
    ): Result<DownloadLink> = runCatching {
        try {
            api.getShareDownloadUrl(file, session.stoken)
                ?: throw IllegalStateException("光鸭未返回有效下载地址，请确认下载权限")
        } catch (e: GuangYaShareRestrictedException) {
            throw IllegalStateException("该光鸭分享需登录并转存后下载，请先登录光鸭云盘")
        }
    }
}
