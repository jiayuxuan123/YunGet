package com.yunget.app.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.HelpOutline
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Verified
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yunget.app.ui.SnackbarController
import com.yunget.app.util.AppLinks

enum class FaqCategory(val label: String) {
    ALL("全部"),
    UNFIXABLE("平台限制(修不了)"),
    FIXED("近期已修复"),
    LOGIN("网盘与登录"),
    DOWNLOAD("下载与更新"),
    BACKUP("备份与反馈"),
}

data class FaqEntry(
    val id: String,
    val category: FaqCategory,
    val badge: String,
    val question: String,
    val answer: String,
)

/**
 * 离线可用的内置常见问题库（与官网 docs/FAQ.md 保持同步，同时供发帖/反馈前 5 秒必看弹窗复用）。
 */
object BuiltInFaqCatalog {
    /** 发帖/反馈前 5 秒弹窗精选必看条目（聚焦不可修复的平台限制与高频重复问题）。 */
    val prePostHighlights: List<Pair<String, String>> = listOf(
        "为什么下载速度慢 / 115 只有 2 连接？" to "限速与并发封顶由各网盘服务器在出口施加（非会员限速、115 安全上限 2 连接），客户端无法突破平台硬上限；盲目开 512 线程易触发 429/503 风控或拖慢解析，推荐 16~64 线程。",
        "123 云盘提示「流量包不足 / 限流」怎么办？" to "这是 123 服务端对该账号/IP 的每日免费流量配额限制，任何客户端都无法绕过。可在云盘页多账号管理中切换备用号、等待次日刷新或官方购包。",
        "为什么不改包名来规避其他应用检测？" to "修改 Android 包名（com.yunget.app）会导致所有老用户无法覆盖升级、增量差分更新失效并丢失本地账号和任务，因此正式版不会改包名。",
        "锁屏密码/指纹修改后全部网盘掉登录？" to "Android Keystore 在锁屏安全凭据变更时会自动销毁旧加密密钥。建议平时使用「导出网盘认证」或 WebDAV 加密备份，失效后导入或重登即可。",
        "更新卡住或下不动 / 校验失败？" to "GitHub 官方源直连易丢包，请在更新弹窗切换至下方「国内镜像源」重试；小版本优先增量更新，异常会自动回退完整包。",
        "以下问题已在 v2.8.9 / v2.8.10 修复，请先升级最新版：" to "大文件换链断点校验失败、迅雷 HTTP 400、天翼登录页只显示一半、123 平板白屏崩溃（新增账密直登）、蓝奏加密单文件 0KB、移动云盘下载无权限、Windows 增量更新失败。",
    )

    val entries: List<FaqEntry> = listOf(
        // 一、平台硬限制（修不了）
        FaqEntry(
            id = "speed-limit",
            category = FaqCategory.UNFIXABLE,
            badge = "平台限制",
            question = "为什么用了云取，百度/夸克/115/123 等下载速度还是很慢？",
            answer = "限速发生在网盘服务器出口：百度非会员、123 流量受限后、夸克/UC 高峰期普通账号等均受服务端硬上限约束，客户端只能尽量跑满可用连接，无法突破平台硬限速。另外，把线程盲目拉到 512 并同时下多个大文件会打满本地 Socket 并触发 429/503 风控，反而变慢或让解析页一直转圈，日常建议单任务 16~64 线程。",
        ),
        FaqEntry(
            id = "115-two-conns",
            category = FaqCategory.UNFIXABLE,
            badge = "平台限制",
            question = "115 网盘为什么一直显示 2/2 连接，不能开更高并发？",
            answer = "115 网盘服务端对单任务并发连接数风控极严，连接数超过安全阈值会直接返回 403/503 或作废当前直链。客户端主动将 115 单任务并发封顶在 2 连接，是为了防止断链失败而非 Bug。",
        ),
        FaqEntry(
            id = "123-quota",
            category = FaqCategory.UNFIXABLE,
            badge = "平台限制",
            question = "123 云盘提示「流量包不足 / 超出每日流量限制」怎么办？",
            answer = "该提示由 123 云盘服务端直接返回，表示当前账号或出口 IP 已用完免费下载流量额度，云取无法绕过或免费解除。可在「云盘 → 123云盘」开启「保存为新增账号」登录多个备用号一键切换，或等待次日额度刷新。",
        ),
        FaqEntry(
            id = "package-name",
            category = FaqCategory.UNFIXABLE,
            badge = "无法修改",
            question = "能不能修改安装包名来防其他软件检测闪退？",
            answer = "不能。Android 系统以包名（com.yunget.app）和签名共同标识应用，更改包名会导致所有老用户无法覆盖安装、增量差分更新失效，且本地加密账号和任务无法迁移。",
        ),
        FaqEntry(
            id = "keystore-reset",
            category = FaqCategory.UNFIXABLE,
            badge = "系统机制",
            question = "修改手机锁屏密码、指纹或面部后，全部网盘登录失效？",
            answer = "这是 Android Keystore 硬件安全机制：设备锁屏安全凭据变更后，系统会自动作废旧加密密钥以防数据泄露。请平时提前用「设置 → 导出网盘认证」或 WebDAV 加密备份，遇到后重新导入或登录即可。",
        ),
        FaqEntry(
            id = "custom-dir-perm",
            category = FaqCategory.UNFIXABLE,
            badge = "系统权限",
            question = "Android 11+ 修改自定义下载目录后保存失败？",
            answer = "Android 11 及以上系统受分区存储限制：使用默认公共 Download 目录无需额外授权；若改到其他自定义公共目录，请在系统设置中授予云取「所有文件访问」权限。",
        ),
        FaqEntry(
            id = "http-403-412",
            category = FaqCategory.UNFIXABLE,
            badge = "平台风控",
            question = "下载遇到 HTTP 403 / 410 / 412 / 429 怎么办？",
            answer = "403/410 通常是签名直链过期或网络切换导致，客户端会自动尝试用原账号重新换链；412/429 多由短时间高并发触发网盘限流风控，建议降低单任务线程数（如 16~32），稍等 15~30 分钟后再试或切换账号。",
        ),
        FaqEntry(
            id = "unknown-source",
            category = FaqCategory.UNFIXABLE,
            badge = "系统拦截",
            question = "系统提示「未知来源应用」或拦截更新安装？",
            answer = "云取未上架商业应用商店，首次安装和应用内更新都会触发系统安装确认或手机管家提醒，允许本来源安装即可。所有正式版均开源并提供 SHA-256 校验值。",
        ),

        // 二、近期已修复问题汇总
        FaqEntry(
            id = "fix-2810-resume-id",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "大文件下载中途报错「无法校验原生断点（Resume identity cannot be verified）」",
            answer = "已在 v2.8.10 彻底修复。此前迅雷/百度/夸克等大文件下载时，直链过期换链或切换 CDN 节点会触发原生引擎来源校验报错；现已透传稳定资源标识（representationId），换链后直接复用已下载分片无缝续传。",
        ),
        FaqEntry(
            id = "fix-2810-xunlei-400",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "迅雷网盘频繁报 HTTP 400 或未登录游客解析失败",
            answer = "已在 v2.8.10 修复。补全了后台换链、旧版网页账号与游客分享路径的 Web 验证码自愈，不再误回退到 App 通道触发 client_id not match 400 错误。",
        ),
        FaqEntry(
            id = "fix-2810-tianyi",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "天翼云盘登录页面只显示一半、二维码和账密登录框看不到，或登录后不可用",
            answer = "已在 v2.8.10 修复。针对天翼 PC 固定宽登录页注入了手机竖屏自适应缩放与居中布局，完整显示二维码与账密面板；同时补齐 Browser-Id 与 Origin 请求头解决登录后 HTTP 400 问题。",
        ),
        FaqEntry(
            id = "fix-2810-pan123-tablet",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "123 云盘在 Android 10 平板登录全白屏 / 闪退",
            answer = "已在 v2.8.10 修复。旧版平板 WebView 渲染进程容易崩溃，现已为 123 云盘登录页新增「网页登录 / 账号密码登录」双标签，检测到 WebView 渲染崩溃时自动切换至账号密码直登。",
        ),
        FaqEntry(
            id = "fix-2810-lanzou-0kb",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "蓝奏云加密分享输入提取码后显示 0 KB 空文件或无法下载",
            answer = "已在 v2.8.10 修复。解析带提取码的蓝奏单文件时，立即校验提取码并补全真实文件名与文件大小；同时第一时间识别已取消分享或失效链接。",
        ),
        FaqEntry(
            id = "fix-2810-c139-perm",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "中国移动云盘（139）解析能看到文件，但点下载提示「没有权限」",
            answer = "已在 v2.8.10 修复。部分 139 分享禁止外链直下，现在遇到「没有权限」会自动降级为转存个人云盘临时目录并提取个人直链，下载完成后自动清理临时文件。",
        ),
        FaqEntry(
            id = "fix-2810-quark-timeout",
            category = FaqCategory.FIXED,
            badge = "v2.8.10 已修复",
            question = "夸克同时下载多个大文件时，解析页面一直转圈加载",
            answer = "已在 v2.8.10 优化。收紧了平台 API 读写超时至 12s/25s，避免后台满连接任务将解析请求拖入 60 秒长阻塞；同时也建议将单任务并发控制在 16~64 以获得最稳速度。",
        ),
        FaqEntry(
            id = "fix-289-win-delta",
            category = FaqCategory.FIXED,
            badge = "v2.8.9 已修复",
            question = "Windows 增量更新失败、Android 更新卡住不调起安装",
            answer = "已在 v2.8.9 修复。完善了增量差分包校验与自动回退完整包逻辑；若 GitHub 源直连不稳定，请在更新弹窗选择下方的国内镜像源下载。",
        ),
        FaqEntry(
            id = "fix-289-multi-account",
            category = FaqCategory.FIXED,
            badge = "v2.8.9 已修复",
            question = "小飞机与其他网盘支持多账号切换和备注吗？",
            answer = "已全面支持。登录页开启「保存为新增账号」并填写备注，即可保存多个同平台账号，并在云盘文件页顶部胶囊条一键切换主号。",
        ),

        // 三、网盘与登录
        FaqEntry(
            id = "login-kouling",
            category = FaqCategory.LOGIN,
            badge = "使用技巧",
            question = "UC 口令、迅雷中文口令、139 口令怎么用？",
            answer = "无需手动找链接，直接把完整口令（如迅雷「xxx资源」、UC 口令、139 的 /*xxx:/ 口令）粘贴到首页解析框即可自动识别提取并展示文件列表。",
        ),
        FaqEntry(
            id = "login-17-drives",
            category = FaqCategory.LOGIN,
            badge = "平台支持",
            question = "目前支持多少个网盘？解析会经过云取中转服务器吗？",
            answer = "当前支持 17 大网盘（夸克、UC、迅雷、百度、139、123、115、光鸭、蓝奏、蓝奏优享、小飞机、阿里云盘、天翼、微云、联通沃盘、PikPak、城通）及 HTTP/FTP/SFTP/HLS/DASH/BT/Metalink。所有解析与传输均由你的设备直连网盘，不经云取服务器中转。",
        ),

        // 四、下载与更新
        FaqEntry(
            id = "dl-resume",
            category = FaqCategory.DOWNLOAD,
            badge = "引擎特性",
            question = "下载中断或重启手机后需要重头下吗？",
            answer = "不需要。TurboDL 0.6.0 C++20 原生引擎会保存分片断点，重新打开点击「继续」会自动校验已写入字节并续传。",
        ),
        FaqEntry(
            id = "dl-update-mirror",
            category = FaqCategory.DOWNLOAD,
            badge = "更新指南",
            question = "应用内更新下不动或下载失败怎么解决？",
            answer = "默认 GitHub 源在国内部分网络易断流，在更新弹窗中切换到下方的国内镜像源即可满速下载。优先下载几 MB 的 .ygdp 增量差分包，失败时会自动回退完整安装包。",
        ),
        FaqEntry(
            id = "dl-apk-abi",
            category = FaqCategory.DOWNLOAD,
            badge = "选包指南",
            question = "Android 覆盖安装会丢数据吗？该选哪个 APK？",
            answer = "官方同签名版本覆盖安装不会丢失账号、设置和任务。现代 64 位安卓手机选 arm64-v8a 体积最小，不确定设备架构选 universal 通用包即可；Windows 日常推荐 Setup.exe 安装版，免安装选 portable.zip。",
        ),

        // 五、备份与反馈
        FaqEntry(
            id = "backup-export",
            category = FaqCategory.BACKUP,
            badge = "数据迁移",
            question = "换手机/重装系统怎么迁移网盘登录态？",
            answer = "在「设置 → 导出网盘认证」中设置密码导出加密 .yunget 文件，或启用 WebDAV 加密同步。加密口令云取服务端不会保存，请务必牢记。",
        ),
        FaqEntry(
            id = "feedback-quiz",
            category = FaqCategory.BACKUP,
            badge = "社区规则",
            question = "为什么发帖/提反馈前会有 5 秒弹窗？怎么永久免弹窗？",
            answer = "为减少大量重复提问（如平台限速、123 流量包、已修复的老问题），未通过常见问题答题认证的用户在发帖和反馈前会弹出 5 秒速查提示。点击「参加常见问题答题」从 180+ 题库随机作答 18 题并通过后，即可永久免弹窗！",
        ),
        FaqEntry(
            id = "feedback-logs",
            category = FaqCategory.BACKUP,
            badge = "高效反馈",
            question = "遇到新 Bug 怎么导出日志反馈最快解决？",
            answer = "进入「设置 → 导出日志」导出脱敏诊断报告（已自动脱敏常见 Cookie/Token，提交前请再核对），在云取社区选择「反馈（可勾选私密仅开发者可见）」附上版本号、网盘与日志即可最快定位。",
        ),
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FaqScreen(
    onBack: () -> Unit,
    quizPassed: Boolean = false,
    onStartQuiz: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    BackHandler(onBack = onBack)
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()
    var query by remember { mutableStateOf("") }
    var selectedCategory by remember { mutableStateOf(FaqCategory.ALL) }
    val expandedIds = remember { mutableStateMapOf<String, Boolean>() }

    val filtered = remember(query, selectedCategory) {
        val kw = query.trim().lowercase()
        BuiltInFaqCatalog.entries.filter { entry ->
            val catOk = selectedCategory == FaqCategory.ALL || entry.category == selectedCategory
            val kwOk = kw.isBlank() ||
                entry.question.lowercase().contains(kw) ||
                entry.answer.lowercase().contains(kw) ||
                entry.badge.lowercase().contains(kw)
            catOk && kwOk
        }
    }

    val openOnlineFaq = {
        runCatching {
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(AppLinks.FAQ_URL)))
        }.onFailure {
            SnackbarController.show("无法打开浏览器，请稍后再试")
        }
        Unit
    }

    Scaffold(
        modifier = modifier
            .fillMaxSize()
            .nestedScroll(scrollBehavior.nestedScrollConnection),
        containerColor = MaterialTheme.colorScheme.surface,
        topBar = {
            TopAppBar(
                title = { Text("常见问题汇总") },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(onClick = openOnlineFaq) {
                        Icon(Icons.Outlined.OpenInNew, contentDescription = "查看官网完整版")
                    }
                },
                scrollBehavior = scrollBehavior,
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                    scrolledContainerColor = MaterialTheme.colorScheme.surfaceContainer,
                ),
            )
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
            contentAlignment = Alignment.TopCenter,
        ) {
            LazyColumn(
                modifier = Modifier
                    .widthIn(max = 760.dp)
                    .fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // 顶部认证 / 答题快捷卡
                item(key = "quiz_banner") {
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(20.dp),
                        colors = CardDefaults.cardColors(
                            containerColor = if (quizPassed) {
                                MaterialTheme.colorScheme.tertiaryContainer
                            } else {
                                MaterialTheme.colorScheme.primaryContainer
                            },
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(16.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Icon(
                                    imageVector = if (quizPassed) Icons.Outlined.Verified else Icons.Outlined.School,
                                    contentDescription = null,
                                    tint = if (quizPassed) {
                                        MaterialTheme.colorScheme.onTertiaryContainer
                                    } else {
                                        MaterialTheme.colorScheme.onPrimaryContainer
                                    },
                                )
                                Text(
                                    text = if (quizPassed) "已通过常见问题答题认证" else "常见问题答题认证（通过后永久免弹窗）",
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = if (quizPassed) {
                                        MaterialTheme.colorScheme.onTertiaryContainer
                                    } else {
                                        MaterialTheme.colorScheme.onPrimaryContainer
                                    },
                                )
                            }
                            Text(
                                text = if (quizPassed) {
                                    "你在社区发帖和提交反馈时已享永久免 5 秒提示弹窗特权。下方汇总了全部平台硬限制与各版本已修复问题，方便随时检索。"
                                } else {
                                    "未通过答题认证前，每次发帖或提交反馈都会先弹出 5 秒常见问题提醒。通读下方汇总后参加随机 18 题挑战，通过即可永久免弹窗！"
                                },
                                style = MaterialTheme.typography.bodySmall,
                                color = if (quizPassed) {
                                    MaterialTheme.colorScheme.onTertiaryContainer
                                } else {
                                    MaterialTheme.colorScheme.onPrimaryContainer
                                },
                            )
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                if (onStartQuiz != null) {
                                    Button(onClick = onStartQuiz) {
                                        Icon(
                                            imageVector = if (quizPassed) Icons.Outlined.CheckCircle else Icons.Outlined.School,
                                            contentDescription = null,
                                            modifier = Modifier.size(16.dp),
                                        )
                                        Spacer(Modifier.width(6.dp))
                                        Text(if (quizPassed) "再次刷题练习" else "去答题免弹窗")
                                    }
                                }
                                OutlinedButton(onClick = openOnlineFaq) {
                                    Text("官网在线版")
                                }
                            }
                        }
                    }
                }

                // 搜索框
                item(key = "search_bar") {
                    OutlinedTextField(
                        value = query,
                        onValueChange = { query = it },
                        modifier = Modifier.fillMaxWidth(),
                        placeholder = { Text("搜索网盘、报错码（如 400/403/0KB）、版本号…") },
                        leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                        trailingIcon = {
                            if (query.isNotEmpty()) {
                                IconButton(onClick = { query = "" }) {
                                    Icon(Icons.Outlined.Close, contentDescription = "清空搜索")
                                }
                            }
                        },
                        singleLine = true,
                        shape = RoundedCornerShape(16.dp),
                    )
                }

                // 分类筛选条
                item(key = "categories") {
                    LazyRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        items(FaqCategory.entries, key = { it.name }) { cat ->
                            FilterChip(
                                selected = selectedCategory == cat,
                                onClick = { selectedCategory = cat },
                                label = { Text(cat.label) },
                            )
                        }
                    }
                }

                if (filtered.isEmpty()) {
                    item(key = "empty") {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 36.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                Icons.Outlined.HelpOutline,
                                contentDescription = null,
                                modifier = Modifier.size(40.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Text(
                                "没有找到与「$query」相关的常见问题",
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                } else {
                    items(filtered, key = { it.id }) { entry ->
                        val expanded = expandedIds[entry.id] ?: (query.isNotBlank())
                        Card(
                            onClick = { expandedIds[entry.id] = !expanded },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(18.dp),
                            colors = CardDefaults.cardColors(
                                containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                            ),
                        ) {
                            Column(
                                modifier = Modifier.padding(14.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Surface(
                                        shape = RoundedCornerShape(8.dp),
                                        color = when (entry.category) {
                                            FaqCategory.UNFIXABLE -> MaterialTheme.colorScheme.errorContainer
                                            FaqCategory.FIXED -> MaterialTheme.colorScheme.tertiaryContainer
                                            else -> MaterialTheme.colorScheme.secondaryContainer
                                        },
                                    ) {
                                        Text(
                                            text = entry.badge,
                                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                                            style = MaterialTheme.typography.labelSmall,
                                            color = when (entry.category) {
                                                FaqCategory.UNFIXABLE -> MaterialTheme.colorScheme.onErrorContainer
                                                FaqCategory.FIXED -> MaterialTheme.colorScheme.onTertiaryContainer
                                                else -> MaterialTheme.colorScheme.onSecondaryContainer
                                            },
                                        )
                                    }
                                    Spacer(Modifier.weight(1f))
                                    Icon(
                                        imageVector = if (expanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                        contentDescription = if (expanded) "收起" else "展开",
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                Text(
                                    text = entry.question,
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                )
                                AnimatedVisibility(visible = expanded) {
                                    Text(
                                        text = entry.answer,
                                        style = MaterialTheme.typography.bodyMedium,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                }

                item(key = "bottom_space") {
                    Spacer(Modifier.height(16.dp))
                }
            }
        }
    }
}
