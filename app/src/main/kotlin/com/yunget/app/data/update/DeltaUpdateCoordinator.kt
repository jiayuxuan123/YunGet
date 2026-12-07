package com.yunget.app.data.update

import android.content.Context
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

/**
 * 全局 Android 增量更新协调器：
 * 1. 使用应用级协程作用域，切换底部导航或离开设置页不会中断补丁下载与合并；
 * 2. 通过 [state] 实时暴露下载字节/百分比/速度、本地合并校验阶段以及就绪安装态；
 * 3. 合并验签通过后立即尝试直接拉起系统安装器，同时保留「立即安装」弹窗按钮兜底，
 *    避免系统弹窗拦截或未知来源权限跳转后找不到已合并好的安装包。
 */
object DeltaUpdateCoordinator {

    sealed interface State {
        data object Idle : State

        data class Downloading(
            val targetVersion: String,
            val patchName: String,
            val downloadedBytes: Long,
            val totalBytes: Long,
            val speedBps: Long,
        ) : State

        data class Merging(
            val targetVersion: String,
            val stageText: String,
        ) : State

        data class ReadyToInstall(
            val targetVersion: String,
            val apkFile: File,
            val launchError: String? = null,
            val needsUnknownSourcesPermission: Boolean = false,
        ) : State
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val _state = MutableStateFlow<State>(State.Idle)
    val state: StateFlow<State> = _state.asStateFlow()

    @Volatile
    private var activeJob: Job? = null

    fun start(
        context: Context,
        release: UpdateChecker.Release,
        targetApk: UpdateChecker.Asset,
        preferGhProxy: Boolean,
        onFallbackFullApk: (reason: String) -> Unit,
    ) {
        val appCtx = context.applicationContext
        activeJob?.cancel()
        val delta = UpdateChecker.selectDeltaPatch(release, targetApk, UpdateChecker.currentVersion(appCtx))
        if (delta == null) {
            _state.value = State.Idle
            onFallbackFullApk("当前版本暂无匹配增量补丁")
            return
        }

        _state.value = State.Downloading(
            targetVersion = release.tagName,
            patchName = delta.name,
            downloadedBytes = 0L,
            totalBytes = delta.size.coerceAtLeast(0L),
            speedBps = 0L,
        )

        activeJob = scope.launch {
            try {
                val result = UpdateChecker.tryDownloadAndMergeDeltaApkDetailed(
                    context = appCtx,
                    release = release,
                    targetApk = targetApk,
                    preferGhProxy = preferGhProxy,
                    onDownloadProgress = { downloaded, total, speedBps ->
                        _state.value = State.Downloading(
                            targetVersion = release.tagName,
                            patchName = delta.name,
                            downloadedBytes = downloaded,
                            totalBytes = if (total > 0L) total else delta.size.coerceAtLeast(0L),
                            speedBps = speedBps,
                        )
                    },
                    onStage = { stageText ->
                        _state.value = State.Merging(
                            targetVersion = release.tagName,
                            stageText = stageText,
                        )
                    },
                )
                when (result) {
                    is UpdateChecker.DeltaMergeResult.Success -> {
                        val launchRes = withContext(Dispatchers.Main) {
                            UpdateChecker.launchApkInstallerDetailed(context, result.apkFile)
                        }
                        _state.value = when (launchRes) {
                            UpdateChecker.InstallLaunchResult.Launched -> State.ReadyToInstall(
                                targetVersion = release.tagName,
                                apkFile = result.apkFile,
                                launchError = null,
                                needsUnknownSourcesPermission = false,
                            )
                            UpdateChecker.InstallLaunchResult.NeedsUnknownSourcesPermission -> State.ReadyToInstall(
                                targetVersion = release.tagName,
                                apkFile = result.apkFile,
                                launchError = "请先在系统设置中开启「允许安装未知来源应用」，授权后返回点击下方「立即安装」",
                                needsUnknownSourcesPermission = true,
                            )
                            is UpdateChecker.InstallLaunchResult.Failed -> State.ReadyToInstall(
                                targetVersion = release.tagName,
                                apkFile = result.apkFile,
                                launchError = "自动拉起系统安装器失败（${launchRes.reason}），请点击下方「立即安装」重试",
                                needsUnknownSourcesPermission = false,
                            )
                        }
                    }
                    is UpdateChecker.DeltaMergeResult.Failure -> {
                        _state.value = State.Idle
                        withContext(Dispatchers.Main) {
                            onFallbackFullApk(result.reason)
                        }
                    }
                }
            } catch (_: CancellationException) {
                _state.value = State.Idle
            } catch (t: Throwable) {
                _state.value = State.Idle
                withContext(Dispatchers.Main) {
                    onFallbackFullApk(t.message ?: t::class.java.simpleName)
                }
            }
        }
    }

    fun retryInstall(context: Context) {
        val current = _state.value as? State.ReadyToInstall ?: return
        val launchRes = UpdateChecker.launchApkInstallerDetailed(context, current.apkFile)
        _state.value = when (launchRes) {
            UpdateChecker.InstallLaunchResult.Launched -> current.copy(
                launchError = null,
                needsUnknownSourcesPermission = false,
            )
            UpdateChecker.InstallLaunchResult.NeedsUnknownSourcesPermission -> current.copy(
                launchError = "请先允许云取「安装未知来源应用」，开启后返回点击「立即安装」",
                needsUnknownSourcesPermission = true,
            )
            is UpdateChecker.InstallLaunchResult.Failed -> current.copy(
                launchError = "拉起系统安装器失败：${launchRes.reason}",
                needsUnknownSourcesPermission = false,
            )
        }
    }

    fun cancel() {
        activeJob?.cancel()
        activeJob = null
        _state.value = State.Idle
    }

    fun dismiss() {
        if (_state.value is State.ReadyToInstall) {
            _state.value = State.Idle
        }
    }
}
