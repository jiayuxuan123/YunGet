/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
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

package com.yunget.app

import android.app.ActivityManager
import android.app.Application
import android.content.ComponentCallbacks2
import android.content.Context
import android.os.Build
import android.os.Process
import com.yunget.app.crash.CrashHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import java.io.File

class YunGetApp : Application() {
    override fun onCreate() {
        super.onCreate()
        if (!isMainProcess()) return
        Thread.setDefaultUncaughtExceptionHandler(CrashHandler(this))
        // 网络日志拦截器需要上下文（读「诊断模式」开关）。
        // 放在最前面：之后任何一次 apiClient() 都会带上它。
        com.yunget.app.data.network.HttpClients.appContext = this.applicationContext
        com.yunget.app.util.DiagnosticRuntime.install(this.applicationContext)
        // 共享内核的两个出口：HTTP 客户端与日志。内核不依赖 Android，
        // 由这里把应用已配置好的网络栈与 logcat 装进去（内核默认是裸客户端/丢弃日志）。
        com.yunget.app.data.network.CoreHttp.install {
            com.yunget.app.data.network.HttpClients.apiClient()
        }
        com.yunget.app.data.network.LanzouLog.install { msg ->
            android.util.Log.d("LanzouParse", msg)
        }
        com.yunget.app.data.network.CoreLog.install(
            onEvent = { cat, tag, summary -> com.yunget.app.util.DiagnosticLog.event(cat, tag, summary) },
            onWarn = { cat, tag, summary -> com.yunget.app.util.DiagnosticLog.warn(cat, tag, summary) },
            onError = { cat, tag, summary, _ -> com.yunget.app.util.DiagnosticLog.error(cat, tag, summary = summary) },
        )
        com.yunget.app.data.network.CoreDeviceIds.installPan123LoginUuid {
            com.yunget.app.data.network.Pan123DeviceId.value()
        }
        com.yunget.app.data.network.video.HeadlessWebView.install(this)
        // 结构化诊断日志的落盘装配（滚动文件 + 后台写线程）。
        // 默认关闭，由设置里的「诊断模式」打开 —— 开启后所有出站请求、
        // WebView 事件、数据库操作都会留痕。
        com.yunget.app.util.DiagnosticLog.install(this.applicationContext)
        com.yunget.app.data.analytics.AnonymousAnalytics.initialize(this)
        com.yunget.app.data.network.NetworkAnomalyObserver.install(com.yunget.app.util.FlightRecorder)
        com.yunget.app.util.FlightRecorder.init(this)
        com.yunget.app.util.FlightRecorder.reportPendingCrash(this)
        com.yunget.app.util.FlightRecorder.startAnrWatchdog(this)
        com.yunget.app.data.analytics.AnonymousAnalytics.track("app_open")
        // 迅雷动态设备指纹：首次启动生成并持久化（开源分发后每台设备独立指纹）
        com.yunget.app.data.network.XunleiDeviceFingerprint.init(
            com.yunget.app.data.network.AndroidXunleiDeviceFingerprintStore(this)
        )
        // 139 口令 XML 设备信息：向共享内核注入 Android 系统信息与持久化安装 ID
        com.yunget.app.data.network.AndroidC139DeviceInfo.install(this)
        // 本机密钥失效自愈：必须在**任何**凭证读写之前装配。改锁屏密码/指纹会让 Android Keystore
        // 里的密钥被系统永久作废（KeyPermanentlyInvalidatedException / Key not found / Invalid
        // key blob 三种形态）。装配后这类事件只会记下「登录态已失效」的一次性提示，
        // 而不会把 Keystore 异常抛到主线程把应用崩掉。
        com.yunget.app.data.security.CredentialStore.installRecovery(this)
        // 下载引擎自愈 + 预热（选了 Gopeed 才加载内核，失败只记日志，绝不影响应用启动）
        autoStartGopeedIfSelected(this)
        // 3.0 -> 3.1 无损数据迁移守护：WAL 安全只读快照旧库并将历史下载任务与收藏去重归档为默认清单「历史任务迁移清单」
        runV3LegacyMigration(this)
        // 插件健康检查（P4）：把"已启用但加载不起来"的插件在启动时就记回库里。
        // 刻意放后台线程且吞掉异常 —— 插件坏了不该影响应用启动，也不该阻塞首屏。
        if (!StartupRecoveryPolicy.ISOLATE_PLUGIN_AUTOSTART) healthCheckPlugins(this)
        // The rescue draft records system-reported old process exits locally, after startup.
        // This also works for native crashes for which CrashHandler cannot run.
        if (StartupRecoveryPolicy.ISOLATE_PLUGIN_AUTOSTART) {
            CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
                kotlinx.coroutines.delay(1500L)
                runCatching {
                    com.yunget.app.crash.PreviousExitReport.record(this@YunGetApp)
                }.onFailure {
                    android.util.Log.w("YunGet", "Previous process exit report unavailable", it)
                }
            }
        }
        // 异步清理历史遗留的 MediaStore IS_PENDING=1 孤儿占位记录
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            com.yunget.app.data.download.DownloadSaver.purgeOwnPendingFiles(this@YunGetApp)
        }
    }

    private fun isMainProcess(): Boolean {
        val processName = currentProcessName()
        return processName.isNullOrBlank() || processName == packageName
    }

    private fun currentProcessName(): String? {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            return Application.getProcessName()
        }
        val cmdline = runCatching {
            File("/proc/self/cmdline").readText().substringBefore('\u0000').trim()
        }.getOrNull()
        if (!cmdline.isNullOrBlank()) return cmdline
        val pid = Process.myPid()
        val am = getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager
        return am?.runningAppProcesses?.firstOrNull { it.pid == pid }?.processName
    }

    /**
     * 内存压力回调：系统回收前先释放「可再生」的内存 —— 空闲 HTTP 连接及其 socket / TLS 缓冲。
     * 分片下载的数据全部流式落盘、不在堆上缓存，所以这里只丢弃空闲连接，不会影响进行中的下载。
     *
     * 【本回调在主线程】所以 [com.yunget.app.data.network.HttpClients.evictIdleConnections]
     * 内部自己切到后台线程 —— 关 socket 是网络 I/O，在这里直接做会抛
     * `NetworkOnMainThreadException`（2.6.18 的真实崩溃）。调用方无需再做线程处理。
     */
    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        if (level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW) {
            com.yunget.app.data.network.HttpClients.evictIdleConnections()
        }
    }
}

/**
 * 插件健康检查（P4，设计文档第 8.5 章）：启动时把"已启用但加载不起来"的插件记回库里。
 *
 * ## 为什么需要
 *
 * 插件坏掉（脚本被系统清理、更新后不兼容、调用了未授予的能力）**只在加载时才暴露**，
 * 而加载原先只在用户打开插件页时发生 —— 不进那个页面就永远发现不了，
 * 表现为"下载功能莫名失效，但插件列表看起来一切正常"。
 *
 * ## 边界（刻意保守）
 *
 * - **后台协程**：要读库、要读脚本文件、要建 QuickJS 运行时，绝不能占主线程（首屏会被拖慢）。
 * - **失败只记日志**：插件坏了不该影响应用启动 —— 与 [autoStartGopeedIfSelected] 同一原则。
 * - **不自动回滚**：回滚是用户的决定（也许他只是想补一个权限）。这里只把状态记清楚，
 *   详情页会显示"回退到上一版本"入口供他选。
 * - **没有插件时直接返回**：绝大多数用户没装插件，不该为此付任何启动成本。
 */
private fun runV3LegacyMigration(context: android.content.Context) {
    CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
        runCatching {
            val guard = com.yunget.app.data.db.MigrationV3Guard(context)
            // 已完成 v3.1 迁移则直接跳过，避免每次冷启动执行 WAL checkpoint 与全表扫描
            if (guard.isCompleted("v3.1")) return@launch
            val db = com.yunget.app.data.db.AppDatabase.get(context)
            val colRepo = com.yunget.app.data.collection.CollectionRepository(context)
            // 先把 Room WAL 合并进主库再拍只读备份，避免备份遗漏已提交事务；
            // 且本次迁移仅读取 Room 并原子写入 collections.json，回滚只作用于 collections.json，绝不覆写运行中 SQLite 库。
            runCatching {
                db.openHelper.writableDatabase.query("PRAGMA wal_checkpoint(PASSIVE)").close()
            }
            val collectionsFile = File(File(context.applicationContext.filesDir, "collections"), "collections.json")
            val legacyFiles = listOfNotNull(collectionsFile.takeIf { it.isFile })
            // 若数据库瞬时读取异常则中止本轮迁移，绝不误落盘已完成回执
            val tasks = db.downloadTaskDao().getAllSafe()
            val bookmarks = db.bookmarkDao().observeAll().first()

            guard.runTransactional(
                fromSchema = "v2.8",
                toSchema = "v3.1",
                legacyFiles = legacyFiles,
                execute = {
                    val migId = "legacy-migrated-collection"
                    val existing = colRepo.get(migId)
                    val dedup = HashSet<String>()
                    val merged = ArrayList<com.yunget.app.data.collection.CollectionEngine.CollectionItem>()
                    existing?.items?.forEach { it ->
                        val key = "${it.providerId.lowercase()}|${it.sourceUrl.trim().lowercase()}|${it.fileName.trim().lowercase()}"
                        if (dedup.add(key)) merged.add(it)
                    }
                    var added = 0
                    for (t in tasks) {
                        val url = t.url.trim()
                        val name = t.fileName.trim()
                        if (url.isEmpty() && name.isEmpty()) continue
                        val plat = t.platform.trim()
                        val key = "${plat.lowercase()}|${url.lowercase()}|${name.lowercase()}"
                        if (!dedup.add(key)) continue
                        val saved = t.status == com.yunget.app.data.db.DownloadTaskEntity.STATUS_COMPLETED && t.savePath.isNotBlank()
                        merged.add(
                            com.yunget.app.data.collection.CollectionEngine.CollectionItem(
                                id = "mig_task_${t.id}",
                                sourceUrl = url,
                                providerId = plat,
                                fileName = name.ifBlank { url },
                                expectedSize = if (t.totalSize > 0L) t.totalSize else -1L,
                                localState = if (saved) {
                                    com.yunget.app.data.collection.CollectionEngine.ItemLocalState.SAVED
                                } else {
                                    com.yunget.app.data.collection.CollectionEngine.ItemLocalState.MISSING
                                },
                                localPath = t.savePath,
                            )
                        )
                        added++
                    }
                    for (bm in bookmarks) {
                        val url = bm.link.trim()
                        if (url.isEmpty()) continue
                        val name = bm.title.trim().ifBlank { url }
                        val plat = bm.platform.trim()
                        val key = "${plat.lowercase()}|${url.lowercase()}|${name.lowercase()}"
                        if (!dedup.add(key)) continue
                        merged.add(
                            com.yunget.app.data.collection.CollectionEngine.CollectionItem(
                                id = "mig_bm_${bm.id}",
                                sourceUrl = url,
                                providerId = plat,
                                fileName = name,
                                expectedSize = -1L,
                                localState = com.yunget.app.data.collection.CollectionEngine.ItemLocalState.UNKNOWN,
                            )
                        )
                        added++
                    }
                    if (merged.isNotEmpty()) {
                        val col = (existing ?: com.yunget.app.data.collection.CollectionEngine.Collection(
                            id = migId,
                            name = "历史任务迁移清单",
                            template = "archive",
                        )).copy(items = merged)
                        colRepo.upsert(col)
                    }
                    mapOf(
                        "tasks" to tasks.size,
                        "bookmarks" to bookmarks.size,
                        "migratedCollectionItems" to merged.size,
                        "newlyMigratedItems" to added,
                    )
                },
                verify = { counts ->
                    val expected = counts["migratedCollectionItems"] ?: 0
                    if (expected == 0) true
                    else (colRepo.get("legacy-migrated-collection")?.items?.size ?: -1) == expected
                },
            ).onSuccess { rec ->
                android.util.Log.i(
                    "YunGet",
                    "3.1 无损数据迁移已核验：${rec.reconciledCounts}（备份：${rec.backupDir.name}）"
                )
            }.onFailure { err ->
                android.util.Log.w("YunGet", "3.1 数据迁移告警（已保留旧数据）：${err.message}")
            }
        }.onFailure {
            android.util.Log.w("YunGet", "3.1 数据迁移跳过：${it.message}")
        }
    }
}

private fun healthCheckPlugins(context: android.content.Context) {
    // 用 IO 调度器而不是 Thread：下面三步全是 suspend（读库、装插件、写回错误状态），
    // 裸线程里调 suspend 是编译不过的。各步骤本身已 flowOn/withContext(IO)，
    // 这里只是给它们一个启动用的作用域。
    CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
        runCatching {
            val safeReason = com.yunget.app.data.plugin.kernel.SafeModeGate.readReason(context.filesDir)
            if (safeReason != null) {
                android.util.Log.w("YunGet", "安全模式已启用，跳过启动插件健康检查：$safeReason")
                return@runCatching
            }
            val repo = com.yunget.app.data.plugin.PluginRepository(context)
            if (!repo.hasEnabledPlugins()) return@runCatching
            // 与插件管理页 / 编辑器共用**进程内唯一**的运行时，不能各建一个 PluginHost。
            val runtime = com.yunget.app.data.plugin.sharedPluginRuntime(context)
            // start() 会把已启用的插件装进引擎；随后 healthCheck() 判定装载结果是否健康。
            val started = runtime.start()
            val unhealthy = runtime.healthCheck()
            if (unhealthy.isNotEmpty()) {
                android.util.Log.w(
                    "YunGet",
                    "插件健康检查：${unhealthy.size} 个插件不健康 → $unhealthy（已记录，可在插件页查看）"
                )
            } else if (started.isNotEmpty()) {
                android.util.Log.i("YunGet", "插件健康检查：${started.size} 个插件全部正常")
            }
        }.onFailure {
            android.util.Log.e("YunGet", "插件健康检查失败（不影响启动）：${it.message}", it)
        }
    }
}

/**
 * 选了 Gopeed 引擎时，应用启动就把引擎加载起来。
 * 引擎是进程内单例，首次加载要 `System.load` 几十 MB 的 .so 并初始化 Go runtime，提前加载能让
 * 第一个下载任务不必等它。**任何失败都只记日志** —— 引擎起不来不能影响应用启动，下载侧会按失败任务处理。
 *
 * 另外无论选的是哪个下载器，都在这里把引擎的内存状态与真实文件对齐一次（`GopeedEngine.syncInstalledState`）：
 * 选内置下载器时下面会直接 return、整条下载流程都不会碰引擎，不对齐的话「下载引擎」页会以为「未导入内核」。
 */
private fun autoStartGopeedIfSelected(context: android.content.Context) {
    val settingsRepo = com.yunget.app.data.prefs.SettingsRepository(context)
    com.yunget.app.data.gopeed.GopeedEngine.syncInstalledState(context)
    if (settingsRepo.downloadEngine != com.yunget.app.data.prefs.SettingsRepository.ENGINE_GOPEED) return
    val engine = com.yunget.app.data.gopeed.GopeedEngine
    if (!engine.isInstalled(context)) {
        // 内核被删了（或从没导入过）但设置还停在 Gopeed：自愈回内置下载器，避免「设置说在用引擎、
        // 实际跑的是内置下载器」的错位（与「下载引擎」页删内核时的处理保持一致）。
        settingsRepo.downloadEngine = com.yunget.app.data.prefs.SettingsRepository.ENGINE_BUILTIN
        return
    }
    Thread {
        runCatching {
            engine.start(context, engine.resolveDownloadDir(context))
        }.onFailure {
            android.util.Log.e("YunGet", "启动时自动加载 Gopeed 引擎失败：${it.message}", it)
        }
    }.start()
}
