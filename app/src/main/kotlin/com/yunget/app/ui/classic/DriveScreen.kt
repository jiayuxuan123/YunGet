package com.yunget.app.ui.classic

import com.yunget.app.ui.login.externalDrives
import com.yunget.app.ui.screens.*

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.ui.platform.LocalContext
import androidx.compose.material3.TextButton
import androidx.compose.material3.Switch
import com.yunget.app.data.prefs.SettingsRepository
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.yunget.app.data.db.BaiduAccountEntity
import com.yunget.app.data.db.C139AccountEntity
import com.yunget.app.data.db.GuangYaAccountEntity
import com.yunget.app.data.db.ILanzouAccountEntity
import com.yunget.app.data.db.LanzouAccountEntity
import com.yunget.app.data.db.Pan115AccountEntity
import com.yunget.app.data.db.Pan123AccountEntity
import com.yunget.app.data.db.QuarkAccountEntity
import com.yunget.app.data.db.UCAccountEntity
import com.yunget.app.data.db.XunleiAccountEntity
import com.yunget.app.data.network.model.QuotaInfo
import com.yunget.app.ui.viewmodel.BaiduCloudViewModel
import com.yunget.app.ui.viewmodel.C139CloudViewModel
import com.yunget.app.ui.viewmodel.DriveQuotaViewModel
import com.yunget.app.ui.viewmodel.GuangYaCloudViewModel
import com.yunget.app.ui.viewmodel.ILanzouCloudViewModel
import com.yunget.app.ui.viewmodel.LanzouCloudViewModel
import com.yunget.app.ui.viewmodel.Pan115CloudViewModel
import com.yunget.app.ui.viewmodel.Pan123CloudViewModel
import com.yunget.app.ui.viewmodel.QuarkCloudViewModel
import com.yunget.app.ui.viewmodel.UCCoudViewModel
import com.yunget.app.ui.viewmodel.XunleiCloudViewModel
import com.yunget.app.ui.theme.effectsDefault
import com.yunget.app.ui.theme.effectsFast
import androidx.compose.material3.Card
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.layout.ContentScale
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.material.icons.outlined.ManageAccounts
import androidx.compose.material.icons.outlined.ChevronRight

/** 网盘账号展示模型，登录态均由各平台真实账号实体驱动。 */
/**
 * 账号副标题：**备注优先**，没有备注才用平台昵称。
 *
 * 平台昵称往往是一串数字或与账号无关的网名，同一个人有多个账号时完全分不出谁是谁。
 * 备注是用户自己起的名字，优先显示它才有意义。
 */
private fun displayName(remark: String?, nickname: String?): String? =
    remark?.takeIf { it.isNotBlank() } ?: nickname?.takeIf { it.isNotBlank() }

private fun formatDriveSubtitle(
    remark: String?,
    nickname: String?,
    accountCount: Int,
    fallback: String,
    mask: Boolean = false,
): String {
    val base = displayName(remark, nickname)?.let { if (mask) maskAccount(it) else it } ?: return fallback
    return if (accountCount > 1) "$base · 共 $accountCount 个账号" else base
}

private data class DriveAccount(
    val id: String,
    val name: String,
    val description: String,
    val avatarText: String,
    val isLoggedIn: Boolean = false
)

/**
 * 网盘页列表里的一项：账号信息 + 已登录/未登录各自该做的事。
 *
 * [onClick] 是已登录时点卡片的动作（进浏览页），[onLogin] 是未登录时的动作（进登录页）。
 * 分开而不是在调用点写 `if (isLoggedIn) A else B`，是因为分组后列表要按登录态拆成两段，
 * 拆的时候不该再重新判断一次"这一项该干嘛"。
 */
private data class DriveEntry(
    val account: DriveAccount,
    val quota: QuotaInfo?,
    val onClick: () -> Unit,
    val onMoreClick: (() -> Unit)?,
    val onLogin: () -> Unit
)

/** 网盘分组标题（「已登录」/「未登录」）。 */
@Composable
private fun DriveGroupLabel(text: String) {
    // 分组标题用**次级文字色**，不是强调色。
    // 满屏蓝色的"已登录/未登录"是 Material 的做法；iOS 的分组标题是灰的，
    // 强调色留给真正的可操作项（比如右侧的「去登录」）。
    Text(
        text = text,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(top = 4.dp, bottom = 0.dp)
    )
}

/**
 * 网盘页：
 * - 夸克未登录：点击进入登录页；
 * - 夸克已登录：副标题显示昵称，点击弹出账号信息底部弹窗（可查看 Cookie / 退出登录）。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DriveScreen(
    scrollBehavior: TopAppBarScrollBehavior,
    quarkAccount: QuarkAccountEntity?,
    ucAccount: UCAccountEntity?,
    xunleiAccount: XunleiAccountEntity?,
    baiduAccount: BaiduAccountEntity?,
    c139Account: C139AccountEntity?,
    pan123Account: Pan123AccountEntity?,
    /** 115 网盘账号（MainScreen 接线后传入；默认 null 时卡片按未接线状态展示） */
    pan115Account: Pan115AccountEntity? = null,
    /** 光鸭云盘账号（同上） */
    guangyaAccount: GuangYaAccountEntity? = null,
    /** 蓝奏云优享版账号（同上） */
    ilanzouAccount: ILanzouAccountEntity? = null,
    /** 蓝奏云账号（同上） */
    lanzouAccount: LanzouAccountEntity? = null,
    /** 夸克云盘浏览 ViewModel（网盘 Tab 内切换展示，非全屏） */
    quarkCloudViewModel: QuarkCloudViewModel,
    /** UC 网盘云盘浏览 ViewModel */
    ucCloudViewModel: UCCoudViewModel,
    /** 迅雷网盘云盘浏览 ViewModel */
    xunleiCloudViewModel: XunleiCloudViewModel,
    /** 百度网盘云盘浏览 ViewModel */
    baiduCloudViewModel: BaiduCloudViewModel,
    /** 139 网盘云盘浏览 ViewModel */
    c139CloudViewModel: C139CloudViewModel,
    /** 123 云盘浏览 ViewModel */
    pan123CloudViewModel: Pan123CloudViewModel,
    /** 115 网盘浏览 ViewModel（MainScreen 尚未接线时为 null：卡片不进入浏览页，点击退回账号弹窗） */
    pan115CloudViewModel: Pan115CloudViewModel? = null,
    /** 光鸭云盘浏览 ViewModel（同上） */
    guangyaCloudViewModel: GuangYaCloudViewModel? = null,
    /** 蓝奏云优享版浏览 ViewModel（同上） */
    ilanzouCloudViewModel: ILanzouCloudViewModel? = null,
    /** 蓝奏云浏览 ViewModel（同上） */
    lanzouCloudViewModel: LanzouCloudViewModel? = null,
    /** 网盘空间详情 ViewModel（顶部空间总览） */
    driveQuotaViewModel: DriveQuotaViewModel,
    onQuarkLogin: () -> Unit,
    onQuarkLogout: () -> Unit,
    /** 修改夸克账号备注（空串 = 清除）。 */
    onQuarkUpdateRemark: ((String) -> Unit)? = null,
    /** 夸克的全部账号（多账号列表）。 */
    quarkAllAccounts: List<com.yunget.app.ui.items.MultiAccountRow> = emptyList(),
    onQuarkSelectPrimary: ((String) -> Unit)? = null,
    onQuarkDeleteAccount: ((String) -> Unit)? = null,
    /** 打开「账号管理」页（全平台多账号）。 */
    onManageAccounts: (() -> Unit)? = null,
    /** 夸克云盘下载入队后切换到「下载」Tab */
    onDownloadStarted: () -> Unit = {},
    onUCLogin: () -> Unit,
    onUCLogout: () -> Unit,
    onXunleiLogin: () -> Unit,
    onXunleiLogout: () -> Unit,
    onBaiduLogin: () -> Unit,
    onBaiduLogout: () -> Unit,
    onC139Login: () -> Unit,
    onC139Logout: () -> Unit,
    onPan123Login: () -> Unit,
    onPan123Logout: () -> Unit,
    /** 115 网盘登录/退出（MainScreen 接线后接管，默认空实现保证旧调用点仍可编译） */
    onPan115Login: () -> Unit = {},
    onPan115Logout: () -> Unit = {},
    /** 光鸭云盘登录/退出 */
    onGuangYaLogin: () -> Unit = {},
    onGuangYaLogout: () -> Unit = {},
    /** 蓝奏云优享版登录/退出 */
    onILanzouLogin: () -> Unit = {},
    onILanzouLogout: () -> Unit = {},
    /** 蓝奏云登录/退出 */
    onLanzouLogin: () -> Unit = {},
    onLanzouLogout: () -> Unit = {},
    externalAccountLabels: Map<String, String?> = emptyMap(),
    onOpenExternalDrive: (String) -> Unit = {},
    onLoginExternalDrive: (String) -> Unit = {},
    platformAccounts: Map<String, List<com.yunget.app.ui.items.MultiAccountRow>> = emptyMap(),
    onSelectPlatformPrimary: (String, String) -> Unit = { _, _ -> },
    onAddPlatformAccount: (String) -> Unit = {},
    modifier: Modifier = Modifier
) {
    val orderContext = LocalContext.current
    val orderSettings = remember(orderContext) { SettingsRepository(orderContext) }
    var accountOrder by remember { mutableStateOf(orderSettings.driveAccountOrder) }
    var hideUnlogged by remember { mutableStateOf(orderSettings.hideUnloggedDrives) }
    var showOrder by rememberSaveable { mutableStateOf(false) }
    val orderItems = listOf(
        "quark" to "夸克网盘", "uc" to "UC 网盘", "xunlei" to "迅雷网盘",
        "baidu" to "百度网盘", "c139" to "139 网盘", "pan123" to "123 云盘",
        "pan115" to "115 网盘", "guangya" to "光鸭云盘", "ilanzou" to "蓝奏云优享版", "lanzou" to "蓝奏云"
    ) + externalDrives.map { (id, drive) -> id to drive.title }
    if (showOrder) DriveOrderDialog(
        items = orderItems, order = accountOrder,
        onChange = { accountOrder = it; orderSettings.driveAccountOrder = it },
        onDismiss = { showOrder = false }
    )
    var showQuarkSheet by remember { mutableStateOf(false) }
    var showUCSheet by remember { mutableStateOf(false) }
    var showXunleiSheet by remember { mutableStateOf(false) }
    var showBaiduSheet by remember { mutableStateOf(false) }
    var showC139Sheet by remember { mutableStateOf(false) }
    var showPan123Sheet by remember { mutableStateOf(false) }
    var showPan115Sheet by remember { mutableStateOf(false) }
    var showGuangYaSheet by remember { mutableStateOf(false) }
    var showILanzouSheet by remember { mutableStateOf(false) }
    var showLanzouSheet by remember { mutableStateOf(false) }
    // 夸克云盘浏览：网盘 Tab 内切换（非全屏），切 Tab 再回来仍保留
    var showCloud by rememberSaveable { mutableStateOf(false) }
    // UC 网盘云盘浏览：网盘 Tab 内切换（非全屏）
    var showUCCloud by rememberSaveable { mutableStateOf(false) }
    // 迅雷网盘云盘浏览：网盘 Tab 内切换（非全屏）
    var showXunleiCloud by rememberSaveable { mutableStateOf(false) }
    // 百度网盘云盘浏览：网盘 Tab 内切换（非全屏）
    var showBaiduCloud by rememberSaveable { mutableStateOf(false) }
    // 139 网盘云盘浏览：网盘 Tab 内切换（非全屏）
    var showC139Cloud by rememberSaveable { mutableStateOf(false) }
    // 123 云盘浏览：网盘 Tab 内切换（非全屏）
    var showPan123Cloud by rememberSaveable { mutableStateOf(false) }
    // 115 网盘浏览：网盘 Tab 内切换（非全屏）
    var showPan115Cloud by rememberSaveable { mutableStateOf(false) }
    // 光鸭云盘浏览：网盘 Tab 内切换（非全屏）
    var showGuangYaCloud by rememberSaveable { mutableStateOf(false) }
    // 蓝奏云优享版浏览：网盘 Tab 内切换（非全屏）
    var showILanzouCloud by rememberSaveable { mutableStateOf(false) }
    // 蓝奏云浏览：网盘 Tab 内切换（非全屏）
    var showLanzouCloud by rememberSaveable { mutableStateOf(false) }

    // 夸克：登录态由数据库驱动；已登录则副标题显示昵称
    val quark = DriveAccount(
        id = "quark",
        name = "夸克网盘",
        description = formatDriveSubtitle(quarkAccount?.remark, quarkAccount?.nickname, platformAccounts["quark"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "夸",
        isLoggedIn = quarkAccount != null
    )
    val uc = DriveAccount(
        id = "uc",
        name = "UC网盘",
        description = formatDriveSubtitle(ucAccount?.remark, ucAccount?.nickname, platformAccounts["uc"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "UC",
        isLoggedIn = ucAccount != null
    )
    val xunlei = DriveAccount(
        id = "xunlei",
        name = "迅雷网盘",
        description = formatDriveSubtitle(xunleiAccount?.remark, xunleiAccount?.nickname, platformAccounts["xunlei"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "迅",
        isLoggedIn = xunleiAccount != null
    )
    val baidu = DriveAccount(
        id = "baidu",
        name = "百度网盘",
        description = formatDriveSubtitle(baiduAccount?.remark, baiduAccount?.nickname, platformAccounts["baidu"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "度",
        isLoggedIn = baiduAccount != null
    )
    val c139 = DriveAccount(
        id = "c139",
        name = "139网盘",
        description = formatDriveSubtitle(c139Account?.remark, c139Account?.nickname, platformAccounts["c139"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "139",
        isLoggedIn = c139Account != null
    )
    val pan123 = DriveAccount(
        id = "pan123",
        name = "123云盘",
        description = formatDriveSubtitle(pan123Account?.remark, pan123Account?.nickname, platformAccounts["pan123"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "123",
        isLoggedIn = pan123Account != null
    )
    val pan115 = DriveAccount(
        id = "pan115",
        name = "115网盘",
        description = formatDriveSubtitle(pan115Account?.remark, pan115Account?.nickname, platformAccounts["pan115"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "115",
        isLoggedIn = pan115Account != null
    )
    val guangya = DriveAccount(
        id = "guangya",
        name = "光鸭云盘",
        description = formatDriveSubtitle(guangyaAccount?.remark, guangyaAccount?.nickname, platformAccounts["guangya"].orEmpty().size, "点击登录，支持解析下载"),
        avatarText = "光",
        isLoggedIn = guangyaAccount != null
    )
    val ilanzou = DriveAccount(
        id = "ilanzou",
        name = "蓝奏云优享版",
        description = formatDriveSubtitle(ilanzouAccount?.remark, ilanzouAccount?.nickname, platformAccounts["ilanzou"].orEmpty().size, "点击登录，支持解析下载", mask = true),
        avatarText = "蓝优",
        isLoggedIn = ilanzouAccount != null
    )
    val lanzou = DriveAccount(
        id = "lanzou",
        name = "蓝奏云",
        description = formatDriveSubtitle(lanzouAccount?.remark, lanzouAccount?.nickname, platformAccounts["lanzou"].orEmpty().size, "点击登录，支持解析下载", mask = true),
        avatarText = "蓝",
        isLoggedIn = lanzouAccount != null
    )
    val others = remember {
        emptyList<DriveAccount>()
    }

    // 进入网盘页加载空间详情（仅已登录平台）
    LaunchedEffect(Unit) {
        driveQuotaViewModel.loadAll(includeBaidu = false)
    }
    // 下拉刷新状态：绑定空间配额加载中状态
    val isRefreshing by driveQuotaViewModel.loading.collectAsState()
    // 各平台配额：在 LazyColumn 外读出来（列表内容 lambda 不是 composable，不能在里面 collectAsState）
    val quarkQuota by driveQuotaViewModel.quarkQuota.collectAsState()
    val ucQuota by driveQuotaViewModel.ucQuota.collectAsState()
    val xunleiQuota by driveQuotaViewModel.xunleiQuota.collectAsState()
    val baiduQuota by driveQuotaViewModel.baiduQuota.collectAsState()
    val c139Quota by driveQuotaViewModel.c139Quota.collectAsState()
    val pan123Quota by driveQuotaViewModel.pan123Quota.collectAsState()

    // 账号列表 ↔ 夸克云盘 ↔ UC 云盘 ↔ 迅雷云盘 ↔ 百度云盘 ↔ 139 云盘 ↔ 123 云盘 ↔ 115 云盘 ↔ 光鸭云盘 ↔ 蓝奏云优享版 ↔ 蓝奏云：平滑过渡（淡入 + 轻微缩放，不僵硬）
    AnimatedContent(
        targetState = when {
            showCloud -> 1
            showUCCloud -> 2
            showXunleiCloud -> 3
            showBaiduCloud -> 4
            showC139Cloud -> 5
            showPan123Cloud -> 6
            // 新平台浏览页需要对应 ViewModel 已接线，否则停留在账号列表（避免进入空白页）
            showPan115Cloud && pan115CloudViewModel != null -> 7
            showGuangYaCloud && guangyaCloudViewModel != null -> 8
            showILanzouCloud && ilanzouCloudViewModel != null -> 9
            showLanzouCloud && lanzouCloudViewModel != null -> 10
            else -> 0
        },
        transitionSpec = {
            (fadeIn(effectsDefault()) + scaleIn(tween(220), initialScale = 0.98f))
                .togetherWith(fadeOut(effectsFast()) + scaleOut(tween(150), targetScale = 0.98f))
        },
        label = "driveContent"
    ) { target ->
        when (target) {
            1 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "quark",
                accounts = platformAccounts["quark"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("quark", it) },
                onAddAccount = { onAddPlatformAccount("quark") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { quarkCloudViewModel.loadRoot() },
            ) {
                CloudDriveScreen(
                    viewModel = quarkCloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showCloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            2 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "uc",
                accounts = platformAccounts["uc"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("uc", it) },
                onAddAccount = { onAddPlatformAccount("uc") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { ucCloudViewModel.loadRoot() },
            ) {
                UCCoudScreen(
                    viewModel = ucCloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showUCCloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            3 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "xunlei",
                accounts = platformAccounts["xunlei"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("xunlei", it) },
                onAddAccount = { onAddPlatformAccount("xunlei") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { xunleiCloudViewModel.loadRoot() },
            ) {
                XunleiCloudScreen(
                    viewModel = xunleiCloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showXunleiCloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            4 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "baidu",
                accounts = platformAccounts["baidu"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("baidu", it) },
                onAddAccount = { onAddPlatformAccount("baidu") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { baiduCloudViewModel.loadRoot() },
            ) {
                BaiduCloudScreen(
                    viewModel = baiduCloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showBaiduCloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            5 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "c139",
                accounts = platformAccounts["c139"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("c139", it) },
                onAddAccount = { onAddPlatformAccount("c139") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { c139CloudViewModel.loadRoot() },
            ) {
                C139CloudScreen(
                    viewModel = c139CloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showC139Cloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            6 -> com.yunget.app.ui.components.CloudAccountSwitchHost(
                platformKey = "pan123",
                accounts = platformAccounts["pan123"].orEmpty(),
                onSelectPrimary = { onSelectPlatformPrimary("pan123", it) },
                onAddAccount = { onAddPlatformAccount("pan123") },
                onManageAccounts = onManageAccounts,
                onReloadRoot = { pan123CloudViewModel.loadRoot() },
            ) {
                Pan123CloudScreen(
                    viewModel = pan123CloudViewModel,
                    scrollBehavior = scrollBehavior,
                    onExit = { showPan123Cloud = false },
                    onDownloadStarted = onDownloadStarted
                )
            }
            7 -> pan115CloudViewModel?.let { vm ->
                com.yunget.app.ui.components.CloudAccountSwitchHost(
                    platformKey = "pan115",
                    accounts = platformAccounts["pan115"].orEmpty(),
                    onSelectPrimary = { onSelectPlatformPrimary("pan115", it) },
                    onAddAccount = { onAddPlatformAccount("pan115") },
                    onManageAccounts = onManageAccounts,
                    onReloadRoot = { vm.loadRoot() },
                ) {
                    Pan115CloudScreen(
                        viewModel = vm,
                        scrollBehavior = scrollBehavior,
                        onExit = { showPan115Cloud = false },
                        onDownloadStarted = onDownloadStarted
                    )
                }
            }
            8 -> guangyaCloudViewModel?.let { vm ->
                com.yunget.app.ui.components.CloudAccountSwitchHost(
                    platformKey = "guangya",
                    accounts = platformAccounts["guangya"].orEmpty(),
                    onSelectPrimary = { onSelectPlatformPrimary("guangya", it) },
                    onAddAccount = { onAddPlatformAccount("guangya") },
                    onManageAccounts = onManageAccounts,
                    onReloadRoot = { vm.loadRoot() },
                ) {
                    GuangYaCloudScreen(
                        viewModel = vm,
                        scrollBehavior = scrollBehavior,
                        onExit = { showGuangYaCloud = false },
                        onDownloadStarted = onDownloadStarted
                    )
                }
            }
            9 -> ilanzouCloudViewModel?.let { vm ->
                com.yunget.app.ui.components.CloudAccountSwitchHost(
                    platformKey = "ilanzou",
                    accounts = platformAccounts["ilanzou"].orEmpty(),
                    onSelectPrimary = { onSelectPlatformPrimary("ilanzou", it) },
                    onAddAccount = { onAddPlatformAccount("ilanzou") },
                    onManageAccounts = onManageAccounts,
                    onReloadRoot = { vm.loadRoot() },
                ) {
                    ILanzouCloudScreen(
                        viewModel = vm,
                        scrollBehavior = scrollBehavior,
                        onExit = { showILanzouCloud = false },
                        onDownloadStarted = onDownloadStarted
                    )
                }
            }
            10 -> lanzouCloudViewModel?.let { vm ->
                com.yunget.app.ui.components.CloudAccountSwitchHost(
                    platformKey = "lanzou",
                    accounts = platformAccounts["lanzou"].orEmpty(),
                    onSelectPrimary = { onSelectPlatformPrimary("lanzou", it) },
                    onAddAccount = { onAddPlatformAccount("lanzou") },
                    onManageAccounts = onManageAccounts,
                    onReloadRoot = { vm.loadRoot() },
                ) {
                    LanzouCloudScreen(
                        viewModel = vm,
                        scrollBehavior = scrollBehavior,
                        onExit = { showLanzouCloud = false },
                        onDownloadStarted = onDownloadStarted
                    )
                }
            }
            else -> PullToRefreshBox(
                isRefreshing = isRefreshing,
                onRefresh = { driveQuotaViewModel.loadAll() },
                modifier = Modifier.fillMaxSize()
            ) {
                LazyColumn(
                modifier = modifier
                    .fillMaxSize()
                    .nestedScroll(scrollBehavior.nestedScrollConnection),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 已登录的排在前面、未登录的排后面，中间用分组标题分开。
                //
                // 【为什么分组】10 个网盘平铺一列时，常用的那一两个混在八个"点击登录"里，
                // 每次都要从头往下找。分完组，"我有哪些盘能用"和"还能加哪些盘"一眼分得开。
                // 一个都没登录时整屏都是未登录，此时标题写「全部网盘」而不是「未登录」——
                // 满屏"未登录"读起来像出了错。
                // 账号管理入口：只在确实存在账号时显示。
                // 没有任何账号时这一行是干扰 —— 用户该做的是先登录。
                if (onManageAccounts != null &&
                    listOfNotNull(
                        quarkAccount, ucAccount, xunleiAccount, baiduAccount, c139Account,
                        pan123Account, pan115Account, guangyaAccount, ilanzouAccount, lanzouAccount,
                    ).isNotEmpty()
                ) {
                    item(key = "manage_accounts") {
                        Card(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(onClick = onManageAccounts),
                            shape = MaterialTheme.shapes.large,
                            colors = CardDefaults.cardColors(
                                containerColor = MaterialTheme.colorScheme.secondaryContainer,
                            ),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.ManageAccounts,
                                    contentDescription = null,
                                    modifier = Modifier.size(20.dp),
                                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                                Spacer(Modifier.width(10.dp))
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = "账号管理",
                                        style = MaterialTheme.typography.titleSmall,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                                    )
                                    Text(
                                        text = "查看各平台的全部账号，切换主账号或删除",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                                    )
                                }
                                Icon(
                                    imageVector = Icons.Outlined.ChevronRight,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                                )
                            }
                        }
                    }
                }

                val entries = listOf(
                    DriveEntry(quark, quarkQuota, { showCloud = true }, { showQuarkSheet = true }, onQuarkLogin),
                    DriveEntry(uc, ucQuota, { showUCCloud = true }, { showUCSheet = true }, onUCLogin),
                    DriveEntry(xunlei, xunleiQuota, { showXunleiCloud = true }, { showXunleiSheet = true }, onXunleiLogin),
                    DriveEntry(baidu, baiduQuota, { showBaiduCloud = true }, { showBaiduSheet = true }, onBaiduLogin),
                    DriveEntry(c139, c139Quota, { showC139Cloud = true }, { showC139Sheet = true }, onC139Login),
                    DriveEntry(pan123, pan123Quota, { showPan123Cloud = true }, { showPan123Sheet = true }, onPan123Login),
                    // 以下 4 个平台暂未接入空间配额（DriveQuotaViewModel 只有 6 个平台），故 quota 为 null。
                    // 浏览 ViewModel 未接线时点击退回账号信息弹窗，避免进入空白页。
                    DriveEntry(
                        pan115, null,
                        when {
                            pan115CloudViewModel != null -> ({ showPan115Cloud = true })
                            else -> ({ showPan115Sheet = true })
                        },
                        { showPan115Sheet = true }, onPan115Login
                    ),
                    DriveEntry(
                        guangya, null,
                        when {
                            guangyaCloudViewModel != null -> ({ showGuangYaCloud = true })
                            else -> ({ showGuangYaSheet = true })
                        },
                        { showGuangYaSheet = true }, onGuangYaLogin
                    ),
                    DriveEntry(
                        ilanzou, null,
                        when {
                            ilanzouCloudViewModel != null -> ({ showILanzouCloud = true })
                            else -> ({ showILanzouSheet = true })
                        },
                        { showILanzouSheet = true }, onILanzouLogin
                    ),
                    DriveEntry(
                        lanzou, null,
                        when {
                            lanzouCloudViewModel != null -> ({ showLanzouCloud = true })
                            else -> ({ showLanzouSheet = true })
                        },
                        { showLanzouSheet = true }, onLanzouLogin
                    ),
                ) + externalDrives.map { (id, drive) ->
                    val label = externalAccountLabels[id]
                    val saved = label != null
                    DriveEntry(
                        DriveAccount(
                            id = id,
                            name = drive.title,
                            description = when {
                                saved && label.isNotBlank() && label != drive.title -> label
                                drive.url == null -> "登录后浏览个人文件与下载"
                                saved -> "网页入口已保存"
                                else -> "使用官网登录、浏览文件与下载"
                            },
                            avatarText = drive.avatar,
                            isLoggedIn = saved,
                        ),
                        quota = null,
                        onClick = { onOpenExternalDrive(id) },
                        onMoreClick = if (saved) ({ onLoginExternalDrive(id) }) else null,
                        onLogin = { onLoginExternalDrive(id) },
                    )
                }
                item(key = "account_order") {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        TextButton(onClick = { showOrder = true }) { Text("账号排序") }
                        Spacer(Modifier.weight(1f))
                        Text("隐藏未登录", style = MaterialTheme.typography.labelMedium)
                        Switch(checked = hideUnlogged, onCheckedChange = {
                            hideUnlogged = it; orderSettings.hideUnloggedDrives = it
                        })
                    }
                }
                val orderedEntries = entries.sortedBy { entry ->
                    accountOrder.indexOf(entry.account.id).takeIf { it >= 0 } ?: Int.MAX_VALUE
                }
                val loggedIn = if (accountOrder.isEmpty()) orderedEntries.filter { it.account.isLoggedIn }
                    else orderedEntries.filter { !hideUnlogged || it.account.isLoggedIn }
                val loggedOut = if (hideUnlogged || accountOrder.isNotEmpty()) emptyList() else orderedEntries.filterNot { it.account.isLoggedIn }

                if (loggedIn.isEmpty()) {
                    item(key = "hint_not_logged_in") {
                        Text(
                            text = "登录后即可自动携带凭证解析与下载",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(bottom = 4.dp)
                        )
                    }
                } else {
                    item(key = "header_logged_in") { DriveGroupLabel(if (accountOrder.isEmpty()) "已登录" else "网盘账号") }
                    items(loggedIn, key = { it.account.id }) { entry ->
                        DriveAccountCard(
                            account = entry.account,
                            quota = entry.quota,
                            onClick = if (entry.account.isLoggedIn) entry.onClick else entry.onLogin,
                            onMoreClick = entry.onMoreClick.takeIf { entry.account.isLoggedIn }
                        )
                    }
                }

                if (loggedOut.isNotEmpty()) {
                    item(key = "header_logged_out") {
                        DriveGroupLabel(if (loggedIn.isEmpty()) "全部网盘" else "未登录")
                    }
                    items(loggedOut, key = { it.account.id }) { entry ->
                        DriveAccountCard(
                            account = entry.account,
                            quota = entry.quota,
                            onClick = entry.onLogin,
                            onMoreClick = null
                        )
                    }
                }

                items(others, key = { it.id }) { account ->
                    DriveAccountCard(account = account)
                }
            }
            }
        }
    }

    // 已登录夸克：点击卡片弹出账号信息底部弹窗
    if (showQuarkSheet && quarkAccount != null) {
        QuarkAccountSheet(
            account = quarkAccount,
            onLogout = {
                onQuarkLogout()
                showQuarkSheet = false
            },
            onDismiss = { showQuarkSheet = false },
            onUpdateRemark = onQuarkUpdateRemark,
            allAccounts = quarkAllAccounts,
            onSelectPrimary = onQuarkSelectPrimary,
            onDeleteAccount = onQuarkDeleteAccount,
        )
    }

    // 已登录 UC：点击卡片弹出账号信息底部弹窗
    if (showUCSheet && ucAccount != null) {
        UCAccountSheet(
            account = ucAccount,
            onLogout = {
                onUCLogout()
                showUCSheet = false
            },
            onDismiss = { showUCSheet = false }
        )
    }

    // 已登录迅雷：点击卡片弹出账号信息底部弹窗
    if (showXunleiSheet && xunleiAccount != null) {
        XunleiAccountSheet(
            account = xunleiAccount,
            onLogout = {
                onXunleiLogout()
                showXunleiSheet = false
            },
            onDismiss = { showXunleiSheet = false }
        )
    }

    // 已登录百度：点击卡片弹出账号信息底部弹窗
    if (showBaiduSheet && baiduAccount != null) {
        BaiduAccountSheet(
            account = baiduAccount,
            onLogout = {
                onBaiduLogout()
                showBaiduSheet = false
            },
            onDismiss = { showBaiduSheet = false }
        )
    }

    // 已登录 139：点击卡片弹出账号信息底部弹窗
    if (showC139Sheet && c139Account != null) {
        C139AccountSheet(
            account = c139Account,
            onLogout = {
                onC139Logout()
                showC139Sheet = false
            },
            onDismiss = { showC139Sheet = false }
        )
    }

    // 已登录 123：点击卡片弹出账号信息底部弹窗
    if (showPan123Sheet && pan123Account != null) {
        Pan123AccountSheet(
            account = pan123Account,
            onLogout = {
                onPan123Logout()
                showPan123Sheet = false
            },
            onDismiss = { showPan123Sheet = false }
        )
    }

    // 已登录 115：点击卡片弹出账号信息底部弹窗
    if (showPan115Sheet && pan115Account != null) {
        Pan115AccountSheet(
            account = pan115Account,
            onLogout = {
                onPan115Logout()
                showPan115Sheet = false
            },
            onDismiss = { showPan115Sheet = false }
        )
    }

    // 已登录光鸭：点击卡片弹出账号信息底部弹窗
    if (showGuangYaSheet && guangyaAccount != null) {
        GuangYaAccountSheet(
            account = guangyaAccount,
            onLogout = {
                onGuangYaLogout()
                showGuangYaSheet = false
            },
            onDismiss = { showGuangYaSheet = false }
        )
    }

    // 已登录蓝奏云优享版：点击卡片弹出账号信息底部弹窗
    if (showILanzouSheet && ilanzouAccount != null) {
        ILanzouAccountSheet(
            account = ilanzouAccount,
            onLogout = {
                onILanzouLogout()
                showILanzouSheet = false
            },
            onDismiss = { showILanzouSheet = false }
        )
    }

    // 已登录蓝奏云：点击卡片弹出账号信息底部弹窗
    if (showLanzouSheet && lanzouAccount != null) {
        LanzouAccountSheet(
            account = lanzouAccount,
            onLogout = {
                onLanzouLogout()
                showLanzouSheet = false
            },
            onDismiss = { showLanzouSheet = false }
        )
    }
}

@Composable
private fun DriveAccountCard(
    account: DriveAccount,
    /** 网盘空间详情（已登录且有数据时在卡片内显示进度条）；null 不显示 */
    quota: QuotaInfo? = null,
    onClick: (() -> Unit)? = null,
    /** 已登录时右侧「三个点」更多按钮（打开账号弹窗）；null 则不显示 */
    onMoreClick: (() -> Unit)? = null
) {
    val cardShape = MaterialTheme.shapes.large
    val cardColors = CardDefaults.cardColors(
        containerColor = MaterialTheme.colorScheme.surfaceContainerLow
    )
    val content: @Composable () -> Unit = {
        DriveAccountCardContent(
            account = account,
            quota = quota,
            clickable = onClick != null,
            onMoreClick = onMoreClick
        )
    }

    if (onClick != null) {
        Card(
            onClick = onClick,
            modifier = Modifier.fillMaxWidth(),
            shape = cardShape,
            colors = cardColors
        ) { content() }
    } else {
        Card(
            modifier = Modifier.fillMaxWidth(),
            shape = cardShape,
            colors = cardColors
        ) { content() }
    }
}

@Composable
private fun DriveAccountCardContent(
    account: DriveAccount,
    quota: QuotaInfo? = null,
    clickable: Boolean,
    onMoreClick: (() -> Unit)? = null
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(16.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 品牌图标（真实 logo），取不到时回落到文字首字母。
        //
        // 【为什么不一律用首字母】"夸"/"蓝"/"度"这类单字在列表里几乎认不出是哪个网盘，
        // 而正版 logo 一眼就能分辨 —— 这是用户最直接的识别依据，比配色重要。
        //
        // 【不裁圆、不加底色】这批图标有两种：自带底色的圆角方块、透明背景的图形。
        // 统一裁圆会把前者的四角切掉；加统一底色会给后者糊一圈假色。
        // 所以直接按原样画，只用 size 控制尺寸。
        //
        // 未登录状态用 45% 透明度表示 —— 而不是换成别的图形：
        // 位置和形状保持稳定，用户扫一眼就知道"这个没登录"。
        val logoRes = com.yunget.app.ui.items.platformLogoRes(account.id)
        if (logoRes != null) {
            Image(
                painter = painterResource(logoRes),
                contentDescription = account.name,
                modifier = Modifier
                    .size(44.dp)
                    .alpha(if (account.isLoggedIn) 1f else 0.45f),
                contentScale = ContentScale.Fit,
            )
        } else {
            Surface(
                modifier = Modifier.size(44.dp),
                shape = CircleShape,
                color = MaterialTheme.colorScheme.surfaceContainerHighest
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Text(
                        text = account.avatarText,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface
                    )
                }
            }
        }

        Column(
            modifier = Modifier
                .weight(1f)
                .padding(horizontal = 16.dp)
        ) {
            Text(
                text = account.name,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Medium
            )
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = account.description,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            // 已登录且有空间数据：卡片内展示剩余空间进度条（出现时淡入 + 纵向展开，避免突兀）
            AnimatedVisibility(
                visible = account.isLoggedIn && quota != null,
                enter = fadeIn(effectsDefault()) + expandVertically(
                    expandFrom = Alignment.Top,
                    animationSpec = tween(300)
                ),
                exit = fadeOut(effectsFast()) + shrinkVertically(animationSpec = tween(200))
            ) {
                Column {
                    Spacer(modifier = Modifier.height(8.dp))
                    quota?.let { QuotaInlineBar(it) }
                }
            }
        }

        when {
            account.isLoggedIn && onMoreClick != null -> IconButton(onClick = onMoreClick) {
                Icon(
                    imageVector = Icons.Outlined.MoreVert,
                    contentDescription = "更多",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            account.isLoggedIn -> LoginBadge(isLoggedIn = true)
            clickable -> Text(
                text = "去登录",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary
            )
            else -> LoginBadge(isLoggedIn = false)
        }
    }
}

/** 网盘卡片内空间进度条：已用 / 总容量 + 细进度条 */
@Composable
private fun QuotaInlineBar(quota: QuotaInfo) {
    val ratio = if (quota.total > 0) {
        (quota.used.toFloat() / quota.total.toFloat()).coerceIn(0f, 1f)
    } else {
        0f
    }
    Column {
        Text(
            text = "已用 ${formatBytes(quota.used)} / ${formatBytes(quota.total)}",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(modifier = Modifier.height(4.dp))
        LinearProgressIndicator(
            progress = { ratio },
            modifier = Modifier
                .fillMaxWidth()
                .height(4.dp),
            color = MaterialTheme.colorScheme.primary,
            trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
        )
    }
}

@Composable
private fun LoginBadge(isLoggedIn: Boolean) {
    val (label, color) = if (isLoggedIn) {
        "已登录" to MaterialTheme.colorScheme.primary
    } else {
        "未登录" to MaterialTheme.colorScheme.outline
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(
            modifier = Modifier
                .size(8.dp)
                .background(color = color, shape = CircleShape)
        )
        Spacer(modifier = Modifier.width(6.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

/** 字节数格式化：B / KB / MB / GB / TB */
private fun formatBytes(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var unit = 0
    while (value >= 1024 && unit < units.size - 1) {
        value /= 1024
        unit++
    }
    return if (unit == 0) "${bytes} B"
    else String.format("%.1f %s", value, units[unit])
}
