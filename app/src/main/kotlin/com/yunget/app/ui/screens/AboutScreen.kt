package com.yunget.app.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Image
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.HelpOutline
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Public
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material.icons.outlined.VolunteerActivism
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yunget.app.BuildConfig
import com.yunget.app.R
import com.yunget.app.data.about.ContributorInfo
import com.yunget.app.data.about.OpenSourceRepository
import com.yunget.app.data.download.EngineBuildInfo
import com.yunget.app.ui.SnackbarController
import com.yunget.app.util.AppLinks

/** 关于页：组织产品信息、动态贡献者入口与离线内置开源许可/第三方组件浏览器。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AboutScreen(
    onBack: () -> Unit,
    onPreviewOnboarding: () -> Unit,
    onFaqClick: () -> Unit = {},
    onWhatsNewClick: () -> Unit = {},
    onSupportClick: () -> Unit = {},
    onContributorsClick: () -> Unit = {},
    onOpenLicenses: (LicensesTab, String?) -> Unit = { _, _ -> },
    modifier: Modifier = Modifier,
    previewVersionName: String? = null,
    previewVersionCode: Int? = null,
) {
    val context = LocalContext.current
    BackHandler(onBack = onBack)
    val pkgInfo = remember(context) {
        runCatching { context.packageManager.getPackageInfo(context.packageName, 0) }.getOrNull()
    }
    val versionName = previewVersionName ?: pkgInfo?.versionName ?: BuildConfig.VERSION_NAME
    val versionCode = previewVersionCode ?: pkgInfo?.versionCode ?: BuildConfig.VERSION_CODE
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()
    val openLink: (String) -> Unit = { url ->
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
            .onFailure { SnackbarController.show("无法打开链接，请检查是否已安装浏览器") }
    }

    // 仅在预览缓存或静默刷新时获取贡献者头像堆叠，不阻塞页面渲染
    var previewContributors by remember {
        mutableStateOf<List<ContributorInfo>>(
            OpenSourceRepository.readCachedContributors(context)?.projectContributors.orEmpty()
        )
    }
    var thirdPartyCount by remember { mutableStateOf(25) }
    LaunchedEffect(Unit) {
        val catalog = OpenSourceRepository.loadThirdPartyCatalog(context)
        if (catalog.isNotEmpty()) thirdPartyCount = catalog.size
        if (previewContributors.isEmpty()) {
            OpenSourceRepository.loadContributors(context, forceRefresh = false)
                .onSuccess { previewContributors = it.projectContributors }
        }
    }

    Scaffold(
        modifier = modifier.fillMaxSize().nestedScroll(scrollBehavior.nestedScrollConnection),
        containerColor = MaterialTheme.colorScheme.surface,
        topBar = {
            TopAppBar(
                title = { Text("关于云取") },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                scrollBehavior = scrollBehavior,
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                    scrolledContainerColor = MaterialTheme.colorScheme.surfaceContainer
                )
            )
        }
    ) { innerPadding ->
        Box(Modifier.fillMaxSize().padding(innerPadding), contentAlignment = Alignment.TopCenter) {
            LazyColumn(
                modifier = Modifier.widthIn(max = 720.dp).fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 24.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                item(key = "brand") { AppHeader(versionName, versionCode) }
                item(key = "project_links") {
                    AboutPanel("项目与帮助", Icons.Outlined.Public) {
                        AboutActionRow(
                            Icons.Outlined.Campaign, "本版更新内容", "查看 v$versionName 的重点更新、声明与修复",
                            onClick = onWhatsNewClick, external = false
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.VolunteerActivism, "支持开发与 GitHub 星标", "赞赏支持或前往 GitHub 为项目点亮 Star",
                            onClick = onSupportClick, external = false
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.Code, "开源仓库", AppLinks.GITHUB_REPO_DISPLAY,
                            onClick = { openLink(AppLinks.GITHUB_REPO) }
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.Public, "云取官网", AppLinks.WEBSITE_DISPLAY,
                            onClick = { openLink(AppLinks.WEBSITE) }
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.Memory, "下载引擎官网（TurboDL）", AppLinks.ENGINE_WEBSITE_DISPLAY,
                            onClick = { openLink(AppLinks.ENGINE_WEBSITE) }
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.HelpOutline, "常见问题汇总", "平台限制说明、近期已修复问题与离线检索",
                            onClick = onFaqClick, external = false
                        )
                        AboutDivider()
                        AboutActionRow(
                            Icons.Outlined.Info, "重新预览欢迎界面", "重新展示首次启动引导页",
                            onClick = onPreviewOnboarding, external = false
                        )
                    }
                }
                item(key = "contributors_and_licenses") {
                    AboutPanel("开源贡献与许可", Icons.Outlined.Shield) {
                        // 动态贡献者入口：实时展示 GitHub 头像堆叠，点击进入完整动态贡献者页
                        Surface(
                            onClick = onContributorsClick,
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerLow,
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp, horizontal = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                Icon(
                                    Icons.Outlined.Person,
                                    contentDescription = null,
                                    modifier = Modifier.size(24.dp),
                                    tint = MaterialTheme.colorScheme.primary,
                                )
                                Column(
                                    modifier = Modifier.weight(1f),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Text("贡献者与致谢", style = MaterialTheme.typography.bodyLarge)
                                    Text(
                                        if (previewContributors.isNotEmpty()) {
                                            "实时同步自 GitHub · 已加载 ${previewContributors.size} 位贡献者及上游致谢"
                                        } else {
                                            "实时同步 GitHub 贡献者头像、提交统计与上游 CYQawa/YunX 致谢"
                                        },
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                if (previewContributors.isNotEmpty()) {
                                    val shown = previewContributors.take(4)
                                    Box(
                                        modifier = Modifier.width((28 + (shown.size - 1) * 18).dp),
                                        contentAlignment = Alignment.CenterStart,
                                    ) {
                                        shown.forEachIndexed { idx, c ->
                                            ContributorAvatar(
                                                avatarUrl = c.avatarUrl,
                                                login = c.login,
                                                sizeDp = 28,
                                                modifier = Modifier
                                                    .offset(x = (idx * 18).dp)
                                                    .border(
                                                        1.5.dp,
                                                        MaterialTheme.colorScheme.surfaceContainerLow,
                                                        CircleShape,
                                                    ),
                                            )
                                        }
                                    }
                                }
                                Icon(
                                    Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                        AboutDivider()
                        AboutActionRow(
                            icon = Icons.Outlined.Memory,
                            title = "第三方开源组件许可（$thirdPartyCount 项）",
                            description = "可搜索、按协议筛选，展开并阅读 TurboDL、Kotlin/Compose、Go/MyGo、libcurl、FFmpeg 等完整许可正文",
                            onClick = { onOpenLicenses(LicensesTab.THIRD_PARTY, null) },
                            external = false,
                        )
                        AboutDivider()
                        AboutActionRow(
                            icon = Icons.Outlined.Description,
                            title = "GNU AGPL-3.0 开源许可协议",
                            description = "在应用内直接翻阅、复制完整的 GNU AGPL-3.0 协议全文",
                            onClick = { onOpenLicenses(LicensesTab.PROJECT, "agpl-3.0") },
                            external = false,
                        )
                        AboutDivider()
                        AboutActionRow(
                            icon = Icons.Outlined.Description,
                            title = "NOTICE · 上游署名与修改说明",
                            description = "保留上游 CYQawa/YunX 版权声明与主要架构修改记录",
                            onClick = { onOpenLicenses(LicensesTab.PROJECT, "notice") },
                            external = false,
                        )
                        AboutDivider()
                        AboutActionRow(
                            icon = Icons.Outlined.Shield,
                            title = "CLAUDE.md · AI 协作与贡献边界",
                            description = "查看官方仓库 AI 工具与外部贡献准入约定",
                            onClick = { onOpenLicenses(LicensesTab.PROJECT, "claude-policy") },
                            external = false,
                        )
                    }
                }
                item(key = "introduction") {
                    AboutPanel("应用简介", Icons.Outlined.Cloud) {
                        Text(
                            "云取（YunGet）是一款跨平台网盘分享链接解析与本地高速下载客户端，内置自研 TurboDL C++20 原生多线程引擎。" +
                                "粘贴分享链接即可浏览目录、多账号切换并直接高速下载文件，全程本地直连无中转。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
                item(key = "platforms") { PlatformCard() }
                item(key = "features") { FeatureCard() }
                item(key = "technology") { TechCard() }
                item(key = "legal") { DisclaimerCard() }
                item(key = "credits") {
                    Column(Modifier.padding(horizontal = 4.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(
                            "本项目基于 GNU AGPL-3.0 协议开源 · 早期版本源自 CYQawa/YunX",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            "云取 v$versionName · TurboDL ${EngineBuildInfo.TURBO_DL_VERSION}\n" +
                                "由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨（拒绝 Claude 参与，详见 CLAUDE.md）",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun AppHeader(versionName: String, versionCode: Int) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(24.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer)
    ) {
        Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                Surface(
                    modifier = Modifier.size(80.dp),
                    shape = RoundedCornerShape(22.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLowest,
                    tonalElevation = 1.dp,
                ) {
                    Image(
                        painter = painterResource(R.drawable.yunget_mark_approved),
                        contentDescription = "云取图标",
                        modifier = Modifier
                            .fillMaxSize()
                            .clip(RoundedCornerShape(22.dp)),
                        contentScale = ContentScale.Crop
                    )
                }
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text("云取", style = MaterialTheme.typography.headlineSmall, color = MaterialTheme.colorScheme.onPrimaryContainer)
                    Text("YunGet", style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onPrimaryContainer)
                    Text("v$versionName ($versionCode)", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onPrimaryContainer)
                }
            }
            Text("网盘链接解析与高速下载", style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onPrimaryContainer)
        }
    }
}

@Composable
private fun AboutPanel(title: String, icon: ImageVector, content: @Composable ColumnScope.() -> Unit) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(24.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Icon(icon, null, Modifier.size(24.dp), tint = MaterialTheme.colorScheme.primary)
                Text(title, modifier = Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
            }
            content()
        }
    }
}

@Composable
private fun AboutDivider() {
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
}

@Composable
private fun AboutActionRow(
    icon: ImageVector, title: String, description: String, onClick: () -> Unit, external: Boolean = true
) {
    Surface(
        onClick = onClick, modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow
    ) {
        Column(Modifier.heightIn(min = 64.dp).padding(vertical = 12.dp, horizontal = 4.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Icon(icon, null, Modifier.size(24.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(title, modifier = Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
                Icon(
                    if (external) Icons.Outlined.OpenInNew else Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                    null,
                    Modifier.size(20.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Text(description, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PlatformCard() {
    val platforms = listOf(
        "quark" to "夸克网盘", "uc" to "UC 网盘", "xunlei" to "迅雷网盘",
        "baidu" to "百度网盘", "c139" to "139 网盘", "pan123" to "123 云盘",
        "pan115" to "115 网盘", "guangya" to "光鸭云盘",
        "ilanzou" to "蓝奏云优享版", "lanzou" to "蓝奏云"
    )
    AboutPanel("支持平台", Icons.Outlined.Storage) {
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            platforms.forEach { (id, name) ->
                Surface(shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.surfaceContainerHigh) {
                    Row(Modifier.padding(horizontal = 12.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        com.yunget.app.ui.items.platformLogoRes(id)?.let { logo ->
                            Image(painterResource(logo), null, Modifier.size(20.dp), contentScale = ContentScale.Fit)
                        }
                        Text(name, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

@Composable
private fun FeatureCard() {
    val features = listOf(
        "一键解析分享链接" to "识别支持平台的分享链接，浏览目录并选择文件",
        "自适应高速下载" to "工作窃取调度 + 动态并发 + 自适应分块，HTTP/2 连接复用，断点续传",
        "取链即删" to "转存后立即清理，不留残留",
        "凭证本地化" to "Cookie 加密落库，仅存本机"
    )
    AboutPanel("功能特性", Icons.Outlined.CheckCircle) {
        features.forEachIndexed { index, (title, description) ->
            if (index > 0) AboutDivider()
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(title, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Medium)
                Text(description, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TechCard() {
    AboutPanel("技术栈", Icons.Outlined.Code) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("Kotlin", "Jetpack Compose", "YunUI", "TurboDL C++20", "Room", "OkHttp").forEach { name ->
                Surface(shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.surfaceContainerHigh) {
                    Text(name, Modifier.padding(horizontal = 12.dp, vertical = 8.dp), style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
    }
}

@Composable
private fun DisclaimerCard() {
    AboutPanel("免责声明", Icons.Outlined.Shield) {
        Text(
            "本应用仅供个人学习与技术交流使用，请勿用于任何商业用途。" +
                "下载内容版权归原作者所有，请遵守当地法律法规与相关平台服务条款；" +
                "使用本应用产生的任何后果由使用者自行承担。",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}
