/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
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

package com.yunget.app.data.download

import android.content.Context
import com.yunget.app.data.db.AppDatabase
import com.yunget.app.data.prefs.SettingsRepository

/**
 * 各下载引擎的构造入口（P9）。
 *
 * ## 为什么把它从 ViewModel 里搬出来
 *
 * 这些工厂原先写在 `DownloadManagerViewModel` 的私有方法里。那让"引擎有多少种"
 * 这件事**绑死在 UI 层**：一个引擎存在与否，要看某个 ViewModel 里有没有对应的
 * `createXxxManager()`；而 `DownloadEngineRegistry` 想按 id 构造时，
 * 又必须反过来依赖 UI 层，形成不该有的依赖方向。
 *
 * 搬到 data 层之后方向就正了：注册表 → 工厂 → 管理器，UI 只负责"用哪个 id"。
 *
 * ## 为什么每个引擎单独一个方法而不是一个带参数的通用方法
 *
 * 四个引擎的构造参数**确实不同**：
 *
 *  - TurboDL 要多传 `ignoreSsl` / `dohUrl` / `warmUp` / `slowStart`；
 *  - aria2 要多传一个 `runner`；
 *  - Legacy 不持久化请求头、也没有现场诊断。
 *
 * 总纲的风险提示是"宁可让接口宽一点，也不要为了统一削掉某个引擎的能力"。
 * 一个通用构造方法会强迫所有引擎接受同一组参数（其中大半对它是无意义的），
 * 或者退化成"传一个 Map 然后各自解析"——两种都比现在这样直白地写四个方法更容易出错。
 */
internal object EngineManagerFactory {

    /** 共享设置：所有引擎都要的下载目录、并发、限速、重试、通知开关。 */
    private fun SettingsRepository.commonThreads() = downloadThreads
    private fun SettingsRepository.commonConcurrency() = maxConcurrentDownloads
    private fun SettingsRepository.commonSpeedLimit() = downloadSpeedLimit
    private fun SettingsRepository.commonRetry() = downloadRetryCount
    private fun SettingsRepository.commonKeepWhenLocked() = keepDownloadWhenLocked
    private fun SettingsRepository.commonShowSpeed() = notificationShowSpeed
    private fun SettingsRepository.commonShowPercent() = notificationShowPercent

    /** TurboDL 内核（默认引擎）。 */
    fun createTurboDl(context: Context): DownloadManager {
        val settings = SettingsRepository(context)
        val dao = AppDatabase.get(context).downloadTaskDao()
        return TurboDownloadManager(
            context = context,
            dao = dao,
            threadProvider = { settings.commonThreads() },
            saveDirProvider = { settings.downloadDirUri },
            concurrencyProvider = { settings.commonConcurrency() },
            speedLimitProvider = { settings.commonSpeedLimit() },
            retryCountProvider = { settings.commonRetry() },
            keepWhenLockedProvider = { settings.commonKeepWhenLocked() },
            showSpeedProvider = { settings.commonShowSpeed() },
            showPercentProvider = { settings.commonShowPercent() },
            ignoreSslProvider = { settings.ignoreSslCert },
            dohUrlProvider = { settings.dohUrl },
            warmUpProvider = { settings.warmUpConnections },
            slowStartProvider = { settings.slowStart },
            // 高级引擎旋钮：以前全部硬编码在 TurboDownloadManager.buildConfig() 里，
            // 界面上没有任何入口。默认值与旧硬编码逐项相同，所以不碰开关的用户行为不变。
            forceHttp1Provider = { settings.forceHttp1 },
            dynamicSegmentationProvider = { settings.dynamicSegmentation },
            segmentsPerConnectionProvider = { settings.segmentsPerConnection },
            tailAssistProvider = { settings.tailAssist },
            adaptiveConcurrencyProvider = { settings.adaptiveConcurrency },
            overlapMergeProvider = { settings.overlapMerge },
            bufferedSegmentWriteProvider = { settings.bufferedSegmentWrite },
            backpressureFailuresProvider = { settings.backpressureFailures },
            maxConnectionsPerHostProvider = { settings.maxConnectionsPerHost },
            stallTimeoutMsProvider = { settings.stallTimeoutMs },
            trustWeakValidatorProvider = { settings.trustWeakValidator },
            skipProbeWhenSizeKnownProvider = { settings.skipProbeWhenSizeKnown },

            // 第二批旋钮：分片粒度 / 超时 / UA / HTTP 策略
            blockSizeProvider = { settings.engineBlockSizeBytes },
            minSegmentSizeProvider = { settings.engineMinSegmentSizeBytes },
            maxSegmentsPerTaskProvider = { settings.engineMaxSegmentsPerTask },
            maxSplitsPerSegmentProvider = { settings.engineMaxSplitsPerSegment },
            connectTimeoutMsProvider = { settings.engineConnectTimeoutMs },
            readTimeoutMsProvider = { settings.engineReadTimeoutMs },
            probeTimeoutMsProvider = { settings.engineProbeTimeoutMs },
            probeRetriesProvider = { settings.engineProbeRetries },
            slowStartInitialProvider = { settings.engineSlowStartInitial },
            userAgentProvider = { settings.engineUserAgent },
            httpVersionPolicyProvider = { settings.engineHttpVersionPolicy },
        )
    }
}
