/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件源自上游 YunX (https://github.com/CYQawa/YunX) 并经大幅重构扩展
 * Copyright (C) 2026 CYQawa & YunGet Contributors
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

package com.yunget.app.ui.screens

import android.Manifest
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ChevronLeft
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.CloudDownload
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.yunget.app.BuildConfig
import com.yunget.app.R
import com.yunget.app.ui.components.YunGetWavyProgress
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import com.yunget.app.ui.theme.spatialDefault
import com.yunget.app.util.AppLinks
import com.yunget.app.util.PermissionState
import kotlinx.coroutines.launch
import kotlin.math.abs

/**
 * 首次启动深度功能引导页（6 页式，保持云取自身视觉语言）：
 * - 第 1 页：品牌欢迎 + 4 项核心能力速览 + 开源仓库入口
 * - 第 2 页：17+ 主流网盘聚合解析（剪贴板自动识别、提取码填充、多账号切换可视化卡片）
 * - 第 3 页：TurboDL C++20 原生引擎（波浪进度条演示卡、动态分片、慢连接接管、局部坏块修复）
 * - 第 4 页：双端协同、JS 插件扩展与安全本地加密/无凭证迁移快照
 * - 第 5 页：用户协议 + 免责声明 + 开源协议
 * - 第 6 页：系统权限准备（Android 9- 存储权限必选门禁完整保留）
 */
@Composable
fun OnboardingScreen(
    onFinish: () -> Unit,
    modifier: Modifier = Modifier,
    initialPage: Int = 0,
    previewVersionName: String? = null,
) {
    val context = LocalContext.current
    val pagerState = rememberPagerState(initialPage = initialPage, pageCount = { 6 })
    val scope = rememberCoroutineScope()
    val page = pagerState.currentPage

    var storageGranted by remember { mutableStateOf(PermissionState.storageGranted(context)) }
    var storageDenied by remember { mutableStateOf(false) }
    val storageLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        storageGranted = PermissionState.storageGranted(context)
        if (!granted) storageDenied = true
    }
    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                storageGranted = PermissionState.storageGranted(context)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }
    val storageBlocking = PermissionState.storagePermissionRequired() && !storageGranted
    val requestStorage: () -> Unit = {
        if (storageDenied) {
            PermissionState.openAppDetails(context)
        } else {
            storageLauncher.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
        }
    }

    Surface(
        modifier = modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.surface
    ) {
        Box(modifier = Modifier.fillMaxSize()) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .safeDrawingPadding()
            ) {
                // 顶部轻量化步骤提示 + 「跳过导览」（仅前 4 页功能展示时出现，直达条款与权限页）
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 20.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = "${page + 1} / ${pagerState.pageCount}",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    AnimatedVisibility(
                        visible = page < 4,
                        enter = fadeIn(effectsDefault()),
                        exit = fadeOut(effectsFast()),
                    ) {
                        TextButton(
                            onClick = { scope.launch { pagerState.animateScrollToPage(4) } },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Text(
                                text = "跳过导览",
                                style = MaterialTheme.typography.labelLarge,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }

                HorizontalPager(
                    state = pagerState,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                ) { index ->
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer {
                                val offset = (pagerState.currentPage - index) + pagerState.currentPageOffsetFraction
                                translationX = offset * size.width * 0.18f
                                val scale = 1f - abs(offset).coerceIn(0f, 1f) * 0.04f
                                scaleX = scale
                                scaleY = scale
                                alpha = (1f - abs(offset)).coerceIn(0f, 1f)
                            }
                    ) {
                        when (index) {
                            0 -> WelcomePage(context, previewVersionName)
                            1 -> FeatureDrivesPage()
                            2 -> FeatureEnginePage()
                            3 -> FeatureEcosystemPage()
                            4 -> TermsPage()
                            else -> PermissionPage(
                                storageGranted = storageGranted,
                                storageDenied = storageDenied,
                                onRequestStorage = requestStorage
                            )
                        }
                    }
                }

                OnboardingBottomBar(
                    page = page,
                    pageCount = pagerState.pageCount,
                    finishEnabled = !storageBlocking,
                    onPrev = { scope.launch { pagerState.animateScrollToPage(page - 1) } },
                    onNext = { scope.launch { pagerState.animateScrollToPage(page + 1) } },
                    onFinish = onFinish
                )
            }
        }
    }
}

// ==================== 顶部简洁页眉组件 ====================

@Composable
private fun OnboardingFeatureHeader(icon: ImageVector, badge: String) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Surface(
            modifier = Modifier.size(56.dp),
            shape = RoundedCornerShape(16.dp),
            color = MaterialTheme.colorScheme.primaryContainer,
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(28.dp),
                    tint = MaterialTheme.colorScheme.onPrimaryContainer,
                )
            }
        }
        Spacer(modifier = Modifier.height(10.dp))
        Text(
            text = badge,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.primary,
        )
    }
}

// ==================== 第 1 页：品牌欢迎与能力速览 ====================

@Composable
private fun WelcomePage(context: Context, previewVersionName: String? = null) {
    val versionName = previewVersionName ?: remember {
        runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull()
    } ?: BuildConfig.VERSION_NAME

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Surface(
            modifier = Modifier.size(96.dp),
            shape = RoundedCornerShape(26.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            tonalElevation = 2.dp,
        ) {
            Image(
                painter = painterResource(R.drawable.yunget_mark_approved),
                contentDescription = "云取图标",
                modifier = Modifier
                    .fillMaxSize()
                    .clip(RoundedCornerShape(26.dp)),
                contentScale = ContentScale.Crop
            )
        }

        Spacer(modifier = Modifier.height(20.dp))
        Text(
            text = "欢迎使用云取",
            style = MaterialTheme.typography.headlineMedium,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface
        )
        Spacer(modifier = Modifier.height(6.dp))
        Text(
            text = "YunGet · v$versionName · 开源免费无广告",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(modifier = Modifier.height(16.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FactChip("17+ 网盘")
            FactChip("TurboDL 内核")
            FactChip("本地直连")
        }

        Spacer(modifier = Modifier.height(22.dp))
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(20.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
        ) {
            Column(
                modifier = Modifier.padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                WelcomeBulletRow(
                    icon = Icons.Outlined.Cloud,
                    title = "多网盘分享聚合解析",
                    desc = "支持夸克、百度、123、迅雷、蓝奏、115 等 17+ 平台与多账号切换",
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                WelcomeBulletRow(
                    icon = Icons.Outlined.Speed,
                    title = "TurboDL C++20 多线程引擎",
                    desc = "动态分片、慢连接接管与局部修复，最高 512 并发",
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                WelcomeBulletRow(
                    icon = Icons.Outlined.Shield,
                    title = "零中转本地加密存储",
                    desc = "账号凭证与直链仅保留在你的设备本地，支持安全快照与跨端协同",
                )
            }
        }

        Spacer(modifier = Modifier.height(14.dp))
        GitHubCard(context)
    }
}

@Composable
private fun WelcomeBulletRow(icon: ImageVector, title: String, desc: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Surface(
            modifier = Modifier.size(36.dp),
            shape = RoundedCornerShape(10.dp),
            color = MaterialTheme.colorScheme.primaryContainer,
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.onPrimaryContainer,
                )
            }
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = desc,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                lineHeight = 18.sp,
            )
        }
    }
}

// ==================== 第 2 页：17+ 主流网盘聚合解析 ====================

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FeatureDrivesPage() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        OnboardingFeatureHeader(icon = Icons.Outlined.Cloud, badge = "多网盘聚合解析")
        Spacer(modifier = Modifier.height(18.dp))
        // 可视化解析演示卡（云取原生视觉语言）
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(22.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
        ) {
            Column(
                modifier = Modifier.padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                // 模拟剪贴板自动识别条
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ContentPaste,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(20.dp),
                        )
                        Column(Modifier.weight(1f)) {
                            Text(
                                text = "pan.quark.cn/s/2ded71cb99e0",
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                            )
                            Text(
                                text = "已自动提取平台「夸克网盘」与提取码 qb4u",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.primary,
                            )
                        }
                        Icon(
                            imageVector = Icons.Outlined.CheckCircle,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }

                // 平台支持矩阵
                Text(
                    text = "已内置 17+ 主流网盘与直链解析",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    listOf(
                        "夸克网盘", "百度网盘", "123 云盘", "迅雷云盘",
                        "蓝奏云", "115 网盘", "天翼云盘", "中国移动 139",
                        "UC 网盘", "小飞机网盘", "PikPak", "GitHub 直链",
                    ).forEach { name ->
                        Surface(
                            shape = RoundedCornerShape(10.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                        ) {
                            Text(
                                text = name,
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                            )
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    FeatureMiniMetric("多账号切换", "同盘随时切号")
                    FeatureMiniMetric("目录浏览", "批量勾选下载")
                    FeatureMiniMetric("智能容错", "过期自动换链")
                }
            }
        }

        Spacer(modifier = Modifier.height(26.dp))
        Text(
            text = "复制链接，直接开始下",
            style = MaterialTheme.typography.headlineSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
        )
        Spacer(modifier = Modifier.height(10.dp))
        Text(
            text = "不用反复安装十几个网盘客户端。复制分享链接或整段口令后打开云取，自动识别网盘与提取码，支持树形目录浏览与多账号自由切换。",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            lineHeight = 22.sp,
        )
    }
}

// ==================== 第 3 页：TurboDL 原生多线程引擎 ====================

@Composable
private fun FeatureEnginePage() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        OnboardingFeatureHeader(icon = Icons.Outlined.Speed, badge = "TurboDL C++20 引擎")
        Spacer(modifier = Modifier.height(18.dp))
        // 真实云取风格下载卡片 + M3E 波浪进度条演示
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(22.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
        ) {
            Column(
                modifier = Modifier.padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                ) {
                    Column(
                        modifier = Modifier.padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.primaryContainer,
                                modifier = Modifier.size(36.dp),
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(
                                        imageVector = Icons.Outlined.CloudDownload,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onPrimaryContainer,
                                        modifier = Modifier.size(20.dp),
                                    )
                                }
                            }
                            Column(Modifier.weight(1f)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = "4K_纪录片素材归档.zip",
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.SemiBold,
                                        color = MaterialTheme.colorScheme.onSurface,
                                    )
                                    Text(
                                        text = "60.4 MB/s",
                                        style = MaterialTheme.typography.labelLarge,
                                        fontWeight = FontWeight.Bold,
                                        color = MaterialTheme.colorScheme.primary,
                                    )
                                }
                                Text(
                                    text = "2.96 GB / 4.00 GB · 16 线程 · 剩余 17 秒",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                        YunGetWavyProgress(
                            progress = { 0.74f },
                            modifier = Modifier.fillMaxWidth().height(10.dp),
                            color = MaterialTheme.colorScheme.primary,
                            trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                            waving = true,
                        )
                    }
                }

                WelcomeBulletRow(
                    icon = Icons.Outlined.Bolt,
                    title = "动态分片与慢连接接管",
                    desc = "自动发现拖尾慢线程并由空闲连接接管，尾部下载提速最高 3.7 倍",
                )
                WelcomeBulletRow(
                    icon = Icons.Outlined.VerifiedUser,
                    title = "SHA-256 局部坏块修复",
                    desc = "大文件偶发损坏无需整包重下，仅补下受损区块即可完整恢复",
                )
                WelcomeBulletRow(
                    icon = Icons.Outlined.Memory,
                    title = "全协议统一 C++20 内核",
                    desc = "原生支持 HTTP/1.1·2·3、HLS/DASH 媒体流、FTP/SFTP 与 BT 磁力",
                )
            }
        }

        Spacer(modifier = Modifier.height(26.dp))
        Text(
            text = "TurboDL 引擎，满速不卡尾",
            style = MaterialTheme.typography.headlineSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
        )
        Spacer(modifier = Modifier.height(10.dp))
        Text(
            text = "Android 四架构与 Windows 桌面端共享同一套自研 C++20 原生内核，分片定位直写目标文件、免去漫长合并等待，并内置分网盘防限流保护。",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            lineHeight = 22.sp,
        )
    }
}

// ==================== 第 4 页：双端协同、插件扩展与安全迁移 ====================

@Composable
private fun FeatureEcosystemPage() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        OnboardingFeatureHeader(icon = Icons.Outlined.Shield, badge = "安全本地与生态扩展")
        Spacer(modifier = Modifier.height(18.dp))
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(22.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
        ) {
            Column(
                modifier = Modifier.padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                WelcomeBulletRow(
                    icon = Icons.Outlined.Extension,
                    title = "JS 插件市场与受限沙箱",
                    desc = "随时安装官方与社区解析插件，权限与文件系统完全隔离，安全扩展更多站点。",
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                WelcomeBulletRow(
                    icon = Icons.Outlined.Backup,
                    title = "大版本迁移准备与无凭证快照",
                    desc = "内置升级自检、目录修复、单任务重关联与严格排除 Cookie/Token 的本地设置快照。",
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                WelcomeBulletRow(
                    icon = Icons.Outlined.Shield,
                    title = "本机加密 + WebDAV 跨设备备份",
                    desc = "网盘凭证由系统 Keystore AES-256-GCM 保护；支持口令加密备份到坚果云等 WebDAV。",
                )
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.55f))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    FeatureMiniMetric("低打扰更新", "频率时段可控")
                    FeatureMiniMetric("双端互通", "Win + Android")
                    FeatureMiniMetric("完全开源", "AGPL-3.0")
                }
            }
        }

        Spacer(modifier = Modifier.height(26.dp))
        Text(
            text = "安全全在本地，玩法任你扩展",
            style = MaterialTheme.typography.headlineSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
        )
        Spacer(modifier = Modifier.height(10.dp))
        Text(
            text = "云取不设任何文件中转服务器，账号与下载直链均由本机直接访问目标网盘；配合浏览器扩展、插件市场与无凭证快照，换机升级都省心。",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            lineHeight = 22.sp,
        )
    }
}

@Composable
private fun FeatureMiniMetric(title: String, sub: String) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            text = title,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = sub,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** 小标签（胶囊） */
@Composable
private fun FactChip(text: String) {
    Surface(
        shape = CircleShape,
        color = MaterialTheme.colorScheme.surfaceContainerHigh
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 13.dp, vertical = 6.dp)
        )
    }
}

/** 开源仓库入口卡片 */
@Composable
private fun GitHubCard(context: Context) {
    Card(
        onClick = {
            runCatching {
                context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(AppLinks.GITHUB_REPO)))
            }
        },
        modifier = Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow
        )
    ) {
        Row(
            modifier = Modifier.padding(14.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Surface(
                modifier = Modifier.size(38.dp),
                shape = CircleShape,
                color = MaterialTheme.colorScheme.primaryContainer
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        imageVector = Icons.Outlined.Code,
                        contentDescription = null,
                        modifier = Modifier.size(19.dp),
                        tint = MaterialTheme.colorScheme.onPrimaryContainer
                    )
                }
            }
            Spacer(modifier = Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "开源仓库 · 欢迎点亮 Star",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Medium
                )
                Text(
                    text = AppLinks.GITHUB_REPO_DISPLAY,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            Icon(
                imageVector = Icons.Outlined.OpenInNew,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
                tint = MaterialTheme.colorScheme.outline
            )
        }
    }
}

// ==================== 第 5 页：协议与声明 ====================

@Composable
private fun TermsPage() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(start = 24.dp, end = 24.dp, top = 8.dp, bottom = 20.dp)
    ) {
        Text(
            text = "使用前请阅读",
            style = MaterialTheme.typography.headlineSmall,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface
        )
        Spacer(modifier = Modifier.height(4.dp))
        Text(
            text = "云取是开源工具，以下是使用条款与隐私边界说明",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(modifier = Modifier.height(16.dp))

        TermsCard(
            icon = Icons.Outlined.Description,
            title = "用户协议",
            paragraphs = listOf(
                "本应用是开源的网盘分享链接解析与下载工具，仅供个人学习、技术交流使用，请勿用于任何商业用途。",
                "请遵守你所使用网盘的服务条款及当地法律法规；不得利用本应用下载、传播侵权或违法内容。",
                "网盘账号凭证（Cookie / Token）仅保存在本机并采用系统级加密，不会上传到任何云取服务器。",
                "应用按「现状」提供，不保证解析成功率与下载速度，也不对你的使用结果作出任何承诺。"
            )
        )
        Spacer(modifier = Modifier.height(12.dp))

        TermsCard(
            icon = Icons.Outlined.Shield,
            title = "免责声明",
            paragraphs = listOf(
                "下载内容的版权归原作者所有，请于下载后 24 小时内删除。",
                "使用本应用产生的任何后果由使用者自行承担，开发者不承担由此引起的任何责任。"
            )
        )
        Spacer(modifier = Modifier.height(12.dp))

        TermsCard(
            icon = Icons.Outlined.Code,
            title = "开源协议",
            paragraphs = listOf(
                "本项目基于 GNU AGPL-3.0 协议开源，源码公开于 ${AppLinks.GITHUB_REPO_DISPLAY}。"
            )
        )

        Spacer(modifier = Modifier.height(18.dp))
        Text(
            text = "点击「下一步 / 开始使用」即表示你已阅读并同意以上条款",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
            modifier = Modifier.fillMaxWidth()
        )
    }
}

@Composable
private fun TermsCard(
    icon: ImageVector,
    title: String,
    paragraphs: List<String>
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow
        )
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.primary
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold
                )
            }
            Spacer(modifier = Modifier.height(10.dp))
            paragraphs.forEachIndexed { i, p ->
                if (i > 0) Spacer(modifier = Modifier.height(8.dp))
                Text(
                    text = p,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    lineHeight = 20.sp
                )
            }
        }
    }
}

// ==================== 底部导航 ====================

@Composable
private fun OnboardingBottomBar(
    page: Int,
    pageCount: Int,
    finishEnabled: Boolean = true,
    onPrev: () -> Unit,
    onNext: () -> Unit,
    onFinish: () -> Unit
) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 12.dp, end = 12.dp, top = 8.dp, bottom = 16.dp)
    ) {
        Row(
            modifier = Modifier.align(Alignment.Center),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically
        ) {
            repeat(pageCount) { i ->
                val selected = i == page
                val dotWidth by animateDpAsState(
                    targetValue = if (selected) 22.dp else 7.dp,
                    animationSpec = spatialDefault(),
                    label = "dotWidth"
                )
                val dotColor by animateColorAsState(
                    targetValue = if (selected) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.outlineVariant
                    },
                    animationSpec = effectsDefault(),
                    label = "dotColor"
                )
                Box(
                    modifier = Modifier
                        .padding(horizontal = 3.dp)
                        .size(width = dotWidth, height = 7.dp)
                        .clip(CircleShape)
                        .background(dotColor)
                )
            }
        }

        AnimatedVisibility(
            visible = page > 0,
            enter = fadeIn(effectsDefault()),
            exit = fadeOut(effectsFast()),
            modifier = Modifier.align(Alignment.CenterStart)
        ) {
            TextButton(
                onClick = onPrev,
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.ChevronLeft,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp)
                )
                Spacer(modifier = Modifier.width(2.dp))
                Text(text = "上一步", style = MaterialTheme.typography.labelLarge)
            }
        }

        AnimatedContent(
            targetState = page,
            transitionSpec = { fadeIn(effectsDefault()) togetherWith fadeOut(effectsFast()) },
            modifier = Modifier.align(Alignment.CenterEnd),
            label = "onboardingAction"
        ) { p ->
            val last = p == pageCount - 1
            Button(
                onClick = { if (last) onFinish() else onNext() },
                enabled = !last || finishEnabled,
                contentPadding = PaddingValues(horizontal = 18.dp, vertical = 8.dp)
            ) {
                if (last) {
                    Icon(
                        imageVector = Icons.Outlined.Check,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                }
                Text(
                    text = if (last) "开始使用" else "下一步",
                    style = MaterialTheme.typography.labelLarge
                )
                if (!last) {
                    Spacer(modifier = Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.Outlined.ChevronRight,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    }
}
