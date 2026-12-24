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
    /** 发帖/反馈前 5 秒弹窗精选必看条目（聚焦不可修复的平台限制、反馈规范与近期高频修复）。 */
    val prePostHighlights: List<Pair<String, String>> = listOf(
        "为什么下载慢 / 为什么实际连接数低于全局设置？" to "限速来自网盘服务端出口，客户端无法突破硬上限；为防 403/412/429 风控，客户端默认按网盘设置安全并发上限（如百度 4、迅雷 8、115 默认 16 且遵守 URL c=<N>、夸克 32），可在「分网盘并发策略」自由调整或设为跟随全局。",
        "123 云盘提示「流量包不足 / 限流」怎么办？" to "这是 123 服务端对该账号/IP 的每日免费流量配额限制，任何客户端都无法绕过。可在云盘页多账号管理中切换备用号、切换网络、等待次日刷新或官方购包。",
        "为什么不改包名？锁屏密码修改后掉登录怎么办？" to "改包名（com.yunget.app）会破坏覆盖升级与增量更新，正式版不会改包名；修改锁屏密码/指纹会触发 Android Keystore 销毁旧密钥，建议提前使用 WebDAV 加密同步或导出 .yunget 备份。",
        "报错 Disk operation failed 或保存/打开异常？" to "Disk operation failed 属于本地目录权限、磁盘空间或文件占用错误（非源端问题），请检查保存目录；.7z.zip 双扩展名、Android 16/17 流体云与视频「打开方式缺失」、电池弹窗重复弹出均已在最新版修复。",
        "提交 Bug 请发到「问题反馈」板块并带脱敏日志" to "请勿把 Bug 发在动态广场或聊天室！在「设置 → 实时日志与脱敏诊断导出」复制脱敏摘要，附带版本号、平台与复现步骤发到「问题反馈」（可勾选私密仅开发者可见），无日志问题无法盲修。",
        "更新下不动、卡住或需要调整提醒频率？" to "GitHub 官方源易丢包，请在更新弹窗切换下方「国内镜像源」重试；可在「升级迁移与更新」中自定义更新提醒频率、时段或导出无凭证本地快照。",
    )

    val entries: List<FaqEntry> = listOf(
        // 一、平台硬限制（修不了）
        FaqEntry(
            id = "speed-limit",
            category = FaqCategory.UNFIXABLE,
            badge = "平台限制",
            question = "为什么用了云取，百度/夸克/115/123 等下载速度还是很慢？",
            answer = "限速发生在网盘服务器出口：百度非会员、123 流量受限后、夸克/UC 高峰期普通账号等均受服务端硬上限约束，客户端只能尽量跑满可用连接，无法突破平台硬限速。另外，把线程盲目拉到 512 并同时下多个大文件会打满本地 Socket 并触发 429/503 风控，反而变慢或拖垮解析，日常建议保持默认分网盘安全并发或在 16~64 之间微调。",
        ),
        FaqEntry(
            id = "provider-safe-cap",
            category = FaqCategory.UNFIXABLE,
            badge = "并发策略",
            question = "为什么设了 256/512 线程，某些网盘实际连接数却更少（如 115 / 迅雷 / 百度）？",
            answer = "为防止全局高并发在强风控网盘触发 403/412/429/503 断链，云取默认按网盘设置安全并发上限（百度 4、迅雷/阿里/PikPak/城通 8、115/UC 16 且 115 自动遵循直链 c=<N> 参数、夸克/123/139 32）。你随时可以在设置页「分网盘并发策略」中为单个网盘调高/调低、设为「跟随全局」或关闭兜底。",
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
            answer = "这是 Android Keystore 硬件安全机制：设备锁屏安全凭据变更后，系统会自动作废旧加密密钥以防数据泄露（已下载的本地文件不受影响）。请平时提前用「设置 → 导出网盘认证」或 WebDAV 加密同步做好备份，遇到后重新导入或登录即可。",
        ),
        FaqEntry(
            id = "custom-dir-perm",
            category = FaqCategory.UNFIXABLE,
            badge = "系统权限",
            question = "Android 11+ 自定义目录保存失败，或提示 Disk operation failed？",
            answer = "Android 11+ 使用默认公共 Download 目录无需额外授权；若改到其他自定义公共目录，需通过 SAF 正确授权或授予「所有文件访问」权限。Disk operation failed 属于本地目录无权限、磁盘空间不足或文件被占用的本地磁盘错误（非源端故障），请检查目录权限与剩余空间。",
        ),
        FaqEntry(
            id = "http-403-412",
            category = FaqCategory.UNFIXABLE,
            badge = "平台风控",
            question = "下载遇到 HTTP 400 / 401 / 403 / 410 / 412 / 429 怎么办？",
            answer = "401/403/410（以及迅雷 400、夸克/UC 412）通常是签名直链过期或网络切换导致，双端会自动尝试原号换链并保留断点续传，也支持在详情页手动「原位换链」；429/503 属于频率限流，请适当调低该网盘并发并稍候重试。",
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
            id = "fix-double-ext-open",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "夸克等网盘下载 .7z/.rar 变成 .7z.zip，或视频「打开方式缺失」？",
            answer = "已在最新版本彻底修复！保存文件时已按扩展名精准映射标准 MIME 类型（不再误套 application/zip 导致系统拼双后缀）；外部打开 Intent 已改为精准 MIME + 三级兜底，并在已完成详情页与内置预览顶栏均新增「用其他应用打开」按钮。",
        ),
        FaqEntry(
            id = "fix-fluid-cloud-battery",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "Android 16/17 流体云不生效、想看通知栏百分比、或每次下载弹电池优化弹窗？",
            answer = "已在最新版本全部解决！1）Android 16/17 已切换独立静音高优先级实况渠道并接入系统 Promoted Live Updates（ProgressStyle + 胶囊短文本），设置页提供直达系统流体云授权入口；2）新增「通知栏显示百分比进度」独立开关；3）「保持后台下载」电池弹窗已新增「不再提示」持久化记忆。",
        ),
        FaqEntry(
            id = "fix-c139-html-perm",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "移动云盘（139）链接下成了几 KB 网页，或下载提示「没有权限」？",
            answer = "已在最新版本修复！补全了 caiyun.139.com / sharewap / /m/s/ 等各类分享链接格式识别，并新增未识别网盘分享页域名拦截防止误下 HTML 网页；外链直下无权限时会自动降级转存临时目录后清理。",
        ),
        FaqEntry(
            id = "fix-webdav-bookmarks",
            category = FaqCategory.FIXED,
            badge = "已增强",
            question = "WebDAV 每次都要重输密码/口令？收藏夹能二次编辑名称和标签吗？",
            answer = "已全部上线！WebDAV 同步支持本机 Keystore 硬件加密记住应用密码与备份口令，并支持自由勾选同步「网盘账号 / 收藏夹与主页快捷方式 / 下载设置」；收藏夹卡片右侧与长按菜单均已提供「编辑收藏」入口，可随时修改名称、链接、提取码与分类。",
        ),
        FaqEntry(
            id = "fix-resume-xunlei-quark",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "大文件换链断点校验失败、迅雷 HTTP 400 或夸克卡在 0 B/s？",
            answer = "已彻底修复。原生引擎已透传稳定资源标识并升级零屏障 .tdj 断点日志，双端统一将迅雷 400/401 与夸克/UC 412 纳入自动换链，并内置零进度停滞自愈。",
        ),
        FaqEntry(
            id = "fix-tianyi-pan123-lanzou",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "123 平板登录白屏、天翼登录页显示不全或蓝奏加密单文件 0 KB？",
            answer = "均已修复。123 新增「账号密码登录」标签并在 WebView 崩溃时自动切换；天翼等外置桌面登录页优化自适应缩放；蓝奏加密分享在解析阶段即实测提取码并还原真实体积与文件名。",
        ),
        FaqEntry(
            id = "fix-desktop-pr26",
            category = FaqCategory.FIXED,
            badge = "已修复",
            question = "Windows 端删掉最后一个任务重启又复活，或磁盘报错被显示成「源端」？",
            answer = "已合并社区 PR #26 修复删空任务列表未持久化的问题；同时将 Disk operation failed 等本地磁盘/权限故障准确归类为「本地」错误并在提交任务前预检目录权限。",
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
            answer = "不需要。内置 TurboDL C++20 原生引擎持续写入零屏障 .tdj 断点日志，重新打开点击「继续」会自动校验已写入字节并续传。",
        ),
        FaqEntry(
            id = "dl-update-mirror",
            category = FaqCategory.DOWNLOAD,
            badge = "更新指南",
            question = "应用内更新下不动、或觉得更新弹窗太频繁怎么办？",
            answer = "默认 GitHub 源在国内部分网络易断流，在更新弹窗切换到下方国内镜像源即可高速下载（支持 .ygdp 差分包与校验失败自动回退完整包）。如需减少提醒，可在「设置 → 升级迁移与更新」调整提醒频率与允许时段。",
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
            question = "换手机/重装系统怎么迁移网盘登录态、收藏与设置？",
            answer = "在「设置 → 网盘认证备份与 WebDAV 同步」中可导出加密 .yunget 文件，或启用 WebDAV 加密同步（支持记住密码口令并自选同步账号、收藏夹与主页快捷方式、下载设置）；若只迁设置与任务清单不含登录凭据，可使用「升级迁移与更新」里的无凭证本地快照。",
        ),
        FaqEntry(
            id = "feedback-quiz",
            category = FaqCategory.BACKUP,
            badge = "社区规则",
            question = "为什么发帖/提反馈前会有 5 秒弹窗？怎么永久免弹窗？",
            answer = "为减少大量重复提问（如平台限速、123 流量包、已修复的老问题），未通过常见问题答题认证的用户在发帖和反馈前会弹出 5 秒速查提示。点击「去答题免弹窗」从持续更新的 220+ 题库随机作答 18 题并通过（答对 15 题）后，即可永久免弹窗！",
        ),
        FaqEntry(
            id = "feedback-logs",
            category = FaqCategory.BACKUP,
            badge = "高效反馈",
            question = "遇到新 Bug 应该发到哪个板块、怎么附带日志最快解决？",
            answer = "所有 Bug 请统一发到社区「问题反馈」板块（支持勾选仅开发者可见），不要发在动态广场或聊天室。提交前请在「设置 → 实时日志与脱敏诊断导出」复制脱敏诊断摘要，附上版本号、系统平台、具体网盘与复现步骤，无日志的模糊反馈无法盲修。",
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
