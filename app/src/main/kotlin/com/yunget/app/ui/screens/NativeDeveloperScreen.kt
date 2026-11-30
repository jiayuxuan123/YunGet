package com.yunget.app.ui.screens

import android.annotation.SuppressLint
import android.graphics.BitmapFactory
import android.net.Uri
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Analytics
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.DoneAll
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.ReportProblem
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import com.yunget.app.data.community.AdminAnalyticsReport
import com.yunget.app.data.community.AdminAnnouncementItem
import com.yunget.app.data.community.AdminAuthRequiredException
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.community.CommunityChatMessage
import com.yunget.app.data.community.CommunityComment
import com.yunget.app.data.community.CommunityFeedbackItem
import com.yunget.app.data.community.CommunityFeedbackReply
import com.yunget.app.data.community.CommunityImage
import com.yunget.app.data.community.CommunityInbox
import com.yunget.app.data.community.CommunityPost
import com.yunget.app.data.community.NativeCommunityClient
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.rememberGlobalSnackbarHostState
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private enum class DevTab(val title: String, val icon: ImageVector) {
    Analytics("统计", Icons.Outlined.Analytics),
    Posts("动态", Icons.Outlined.Forum),
    Feedback("工单", Icons.Outlined.ReportProblem),
    Announcements("公告", Icons.Outlined.Campaign),
    Chat("聊天", Icons.Outlined.Shield),
}

private val DEV_STATUS_OPTIONS = listOf(
    "new" to "新提交",
    "planned" to "已规划",
    "working" to "修复中",
    "resolved" to "已解决",
    "closed" to "已关闭",
)

private fun devStatusLabel(status: String): String =
    DEV_STATUS_OPTIONS.firstOrNull { it.first == status }?.second ?: status

private fun devTimeLabel(epochSec: Long): String {
    if (epochSec <= 0L) return ""
    return SimpleDateFormat("MM-dd HH:mm", Locale.getDefault()).format(Date(epochSec * 1000L))
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NativeDeveloperScreen(
    onBack: () -> Unit,
    onOpenWebFallback: () -> Unit,
    onUnreadChanged: () -> Unit = {},
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = remember(context) { NativeCommunityClient(context) }
    val snackbarHostState = rememberGlobalSnackbarHostState()

    var authChecking by remember { mutableStateOf(true) }
    var authenticated by remember { mutableStateOf(false) }
    var showCfAuthWebView by remember { mutableStateOf(false) }

    var activeTab by remember { mutableStateOf(DevTab.Analytics) }
    var menuOpen by remember { mutableStateOf(false) }

    // 开发者通知中心
    var inbox by remember { mutableStateOf<CommunityInbox?>(null) }
    var showInboxPage by remember { mutableStateOf(false) }

    // 统计看板
    var analyticsDays by remember { mutableStateOf(7) }
    var analyticsVersion by remember { mutableStateOf<String?>(null) }
    var analytics by remember { mutableStateOf<AdminAnalyticsReport?>(null) }
    var analyticsLoading by remember { mutableStateOf(false) }
    var analyticsError by remember { mutableStateOf<String?>(null) }

    // 动态管理
    var posts by remember { mutableStateOf<List<CommunityPost>>(emptyList()) }
    var postsLoading by remember { mutableStateOf(false) }
    var showHiddenPosts by remember { mutableStateOf(true) }
    var showComposer by remember { mutableStateOf(false) }
    var activePost by remember { mutableStateOf<CommunityPost?>(null) }
    var activeComments by remember { mutableStateOf<List<CommunityComment>>(emptyList()) }
    var commentsLoading by remember { mutableStateOf(false) }

    // 工单管理
    var feedbackList by remember { mutableStateOf<List<CommunityFeedbackItem>>(emptyList()) }
    var feedbackLoading by remember { mutableStateOf(false) }
    var feedbackStatusFilter by remember { mutableStateOf<String?>(null) }
    var activeFeedback by remember { mutableStateOf<CommunityFeedbackItem?>(null) }
    var activeFeedbackReplies by remember { mutableStateOf<List<CommunityFeedbackReply>>(emptyList()) }

    // 公告管理
    var announcements by remember { mutableStateOf<List<AdminAnnouncementItem>>(emptyList()) }
    var announcementsLoading by remember { mutableStateOf(false) }
    var editingAnnouncement by remember { mutableStateOf<AdminAnnouncementItem?>(null) }
    var showNewAnnouncement by remember { mutableStateOf(false) }

    // 聊天审核
    var chatMessages by remember { mutableStateOf<List<CommunityChatMessage>>(emptyList()) }
    var chatLoading by remember { mutableStateOf(false) }

    fun handleAdminError(err: Throwable) {
        if (err is AdminAuthRequiredException) {
            authenticated = false
            showCfAuthWebView = true
            SnackbarController.show(err.message ?: "请重新完成开发者验证")
        } else {
            SnackbarController.show(err.message ?: "操作失败")
        }
    }

    fun loadAnalytics(days: Int = analyticsDays, ver: String? = analyticsVersion) {
        scope.launch {
            analyticsLoading = true
            analyticsError = null
            runCatching { api.adminFetchAnalytics(days = days, version = ver) }
                .onSuccess { analytics = it }
                .onFailure {
                    analyticsError = it.message
                    handleAdminError(it)
                }
            analyticsLoading = false
        }
    }

    fun loadPosts() {
        scope.launch {
            postsLoading = true
            runCatching { api.adminFetchPosts(includeHidden = showHiddenPosts) }
                .onSuccess { posts = it }
                .onFailure(::handleAdminError)
            postsLoading = false
        }
    }

    fun loadFeedback() {
        scope.launch {
            feedbackLoading = true
            runCatching { api.adminFetchFeedback(status = feedbackStatusFilter) }
                .onSuccess { feedbackList = it }
                .onFailure(::handleAdminError)
            feedbackLoading = false
        }
    }

    fun loadAnnouncements() {
        scope.launch {
            announcementsLoading = true
            runCatching { api.adminFetchAnnouncements() }
                .onSuccess { announcements = it }
                .onFailure(::handleAdminError)
            announcementsLoading = false
        }
    }

    fun loadChat() {
        scope.launch {
            chatLoading = true
            runCatching { api.adminFetchChat() }
                .onSuccess { chatMessages = it }
                .onFailure(::handleAdminError)
            chatLoading = false
        }
    }

    fun loadInbox() {
        scope.launch {
            runCatching { api.adminFetchInbox() }
                .onSuccess { inbox = it }
        }
    }

    fun refreshActiveTab() {
        loadInbox()
        when (activeTab) {
            DevTab.Analytics -> loadAnalytics()
            DevTab.Posts -> loadPosts()
            DevTab.Feedback -> loadFeedback()
            DevTab.Announcements -> loadAnnouncements()
            DevTab.Chat -> loadChat()
        }
    }

    LaunchedEffect(Unit) {
        authChecking = true
        val ok = api.adminCheckSession()
        authenticated = ok
        showCfAuthWebView = !ok
        authChecking = false
        if (ok) {
            loadInbox()
            loadAnalytics()
        }
    }

    LaunchedEffect(authenticated, activeTab) {
        if (authenticated) {
            when (activeTab) {
                DevTab.Analytics -> if (analytics == null) loadAnalytics()
                DevTab.Posts -> if (posts.isEmpty()) loadPosts()
                DevTab.Feedback -> if (feedbackList.isEmpty()) loadFeedback()
                DevTab.Announcements -> if (announcements.isEmpty()) loadAnnouncements()
                DevTab.Chat -> if (chatMessages.isEmpty()) loadChat()
            }
        }
    }

    LaunchedEffect(activePost?.id) {
        val post = activePost ?: return@LaunchedEffect
        commentsLoading = true
        runCatching { api.adminFetchComments(post.id) }
            .onSuccess { activeComments = it }
            .onFailure(::handleAdminError)
        commentsLoading = false
    }

    BackHandler {
        when {
            showComposer -> showComposer = false
            editingAnnouncement != null || showNewAnnouncement -> {
                editingAnnouncement = null
                showNewAnnouncement = false
            }
            activePost != null -> activePost = null
            activeFeedback != null -> activeFeedback = null
            showInboxPage -> {
                showInboxPage = false
                onUnreadChanged()
            }
            else -> {
                onUnreadChanged()
                onBack()
            }
        }
    }

    // 1. Cloudflare Access 一次性鉴权门禁（验证通过自动关闭并进入原生后台）
    if (authChecking) {
        Scaffold(
            snackbarHost = { SnackbarHost(snackbarHostState) },
            topBar = {
                TopAppBar(
                    title = { Text("开发者后台") },
                    navigationIcon = {
                        IconButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                        }
                    },
                )
            },
        ) { padding ->
            Box(Modifier.fillMaxSize().padding(padding), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    CircularProgressIndicator()
                    Text("正在校验开发者 Cloudflare Access 会话…", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        return
    }

    if (!authenticated || showCfAuthWebView) {
        DeveloperCloudflareAuthGate(
            api = api,
            snackbarHostState = snackbarHostState,
            onBack = onBack,
            onOpenWebFallback = onOpenWebFallback,
            onAuthenticated = {
                authenticated = true
                showCfAuthWebView = false
                loadInbox()
                loadAnalytics()
                SnackbarController.show("开发者身份验证成功，已进入原生后台")
            },
        )
        return
    }

    // 2. 子页面：开发者发帖（支持官方身份 + 传图）
    if (showComposer) {
        DeveloperPostComposerPage(
            api = api,
            snackbarHostState = snackbarHostState,
            onClose = { showComposer = false },
            onPublished = {
                showComposer = false
                activeTab = DevTab.Posts
                loadPosts()
                SnackbarController.show("已以「开发者」官方身份发布动态")
            },
            onError = ::handleAdminError,
        )
        return
    }

    // 3. 子页面：新建 / 编辑公告
    if (showNewAnnouncement || editingAnnouncement != null) {
        DeveloperAnnouncementEditorPage(
            initial = editingAnnouncement,
            snackbarHostState = snackbarHostState,
            onClose = {
                showNewAnnouncement = false
                editingAnnouncement = null
            },
            onSave = { id, title, body, date, pinned, important, published ->
                scope.launch {
                    runCatching {
                        api.adminSaveAnnouncement(id, title, body, date, pinned, important, published)
                    }.onSuccess {
                        showNewAnnouncement = false
                        editingAnnouncement = null
                        loadAnnouncements()
                        SnackbarController.show("公告已保存")
                    }.onFailure(::handleAdminError)
                }
            },
        )
        return
    }

    // 4. 子页面：开发者帖子详情（官方回帖 + 传图 + 置顶/锁定/隐藏/改状态）
    activePost?.let { post ->
        DeveloperPostDetailPage(
            api = api,
            post = post,
            comments = activeComments,
            loadingComments = commentsLoading,
            snackbarHostState = snackbarHostState,
            onBack = { activePost = null },
            onRefreshComments = {
                scope.launch {
                    commentsLoading = true
                    runCatching { api.adminFetchComments(post.id) }
                        .onSuccess { activeComments = it }
                        .onFailure(::handleAdminError)
                    commentsLoading = false
                }
            },
            onModerate = { pinned, hidden, locked, status ->
                scope.launch {
                    runCatching { api.adminModeratePost(post.id, pinned, hidden, locked, status) }
                        .onSuccess {
                            val updated = post.copy(
                                pinned = pinned ?: post.pinned,
                                hidden = hidden ?: post.hidden,
                                locked = locked ?: post.locked,
                                status = status ?: post.status,
                            )
                            activePost = updated
                            posts = posts.map { if (it.id == post.id) updated else it }
                            SnackbarController.show("帖子管理状态已更新")
                        }.onFailure(::handleAdminError)
                }
            },
            onSendReply = { text, imageIds ->
                scope.launch {
                    runCatching { api.adminCreateComment(post.id, text, null, imageIds) }
                        .onSuccess {
                            activeComments = runCatching { api.adminFetchComments(post.id) }.getOrDefault(activeComments)
                            loadPosts()
                            SnackbarController.show("开发者回复已发送")
                        }.onFailure(::handleAdminError)
                }
            },
        )
        return
    }

    // 5. 子页面：开发者工单详情（含状态流转、隐藏与官方回复）
    activeFeedback?.let { fb ->
        DeveloperFeedbackDetailPage(
            item = fb,
            replies = activeFeedbackReplies,
            snackbarHostState = snackbarHostState,
            onBack = { activeFeedback = null },
            onUpdate = { status, hidden ->
                scope.launch {
                    runCatching { api.adminUpdateFeedback(fb.id, status, hidden) }
                        .onSuccess {
                            val updated = fb.copy(status = status ?: fb.status, hidden = hidden ?: fb.hidden)
                            activeFeedback = updated
                            feedbackList = feedbackList.map { if (it.id == fb.id) updated else it }
                            SnackbarController.show("工单状态已更新")
                        }.onFailure(::handleAdminError)
                }
            },
            onReply = { body ->
                scope.launch {
                    runCatching { api.adminReplyFeedback(fb.id, body) }
                        .onSuccess {
                            runCatching { api.adminFetchFeedbackDetail(fb.id) }.onSuccess { (i, r) ->
                                activeFeedback = i
                                activeFeedbackReplies = r
                            }
                            loadFeedback()
                            SnackbarController.show("开发者工单回复已发送")
                        }.onFailure(::handleAdminError)
                }
            },
        )
        return
    }

    // 6. 子页面：开发者通知中心
    if (showInboxPage) {
        DeveloperInboxPage(
            inbox = inbox,
            snackbarHostState = snackbarHostState,
            onBack = {
                showInboxPage = false
                onUnreadChanged()
            },
            onRefresh = ::loadInbox,
            onMarkAllRead = {
                val cur = inbox ?: return@DeveloperInboxPage
                scope.launch {
                    runCatching { api.adminMarkInboxRead(cur) }
                        .onSuccess {
                            inbox = cur.copy(items = cur.items.map { it.copy(read = true) }, announcements = emptyList(), unread = 0)
                            onUnreadChanged()
                            SnackbarController.show("开发者通知已全部标为已读")
                        }.onFailure(::handleAdminError)
                }
            },
        )
        return
    }

    // =========================================================================
    // 主开发者控制台
    // =========================================================================
    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("开发者后台", fontWeight = FontWeight.SemiBold)
                        Surface(
                            color = MaterialTheme.colorScheme.primaryContainer,
                            shape = RoundedCornerShape(999.dp),
                        ) {
                            Text(
                                "原生",
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                    }
                },
                navigationIcon = {
                    IconButton(onClick = { onUnreadChanged(); onBack() }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(onClick = { loadInbox(); showInboxPage = true }) {
                        val unread = inbox?.unread ?: 0
                        BadgedBox(badge = { if (unread > 0) Badge { Text(if (unread > 99) "99+" else "$unread") } }) {
                            Icon(Icons.Outlined.Notifications, contentDescription = "开发者通知")
                        }
                    }
                    IconButton(onClick = ::refreshActiveTab) {
                        Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
                    }
                    Box {
                        IconButton(onClick = { menuOpen = true }) {
                            Icon(Icons.Outlined.MoreVert, contentDescription = "更多")
                        }
                        DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                            DropdownMenuItem(
                                text = { Text("重新校验 Cloudflare Access") },
                                onClick = {
                                    menuOpen = false
                                    showCfAuthWebView = true
                                },
                            )
                            DropdownMenuItem(
                                text = { Text("切换旧版网页后台") },
                                onClick = {
                                    menuOpen = false
                                    onOpenWebFallback()
                                },
                            )
                        }
                    }
                },
            )
        },
        bottomBar = {
            NavigationBar {
                DevTab.entries.forEach { tab ->
                    NavigationBarItem(
                        selected = activeTab == tab,
                        onClick = { activeTab = tab },
                        icon = { Icon(tab.icon, contentDescription = tab.title) },
                        label = { Text(tab.title) },
                    )
                }
            }
        },
        floatingActionButton = {
            when (activeTab) {
                DevTab.Posts -> FloatingActionButton(onClick = { showComposer = true }) {
                    Icon(Icons.Outlined.Add, contentDescription = "开发者发帖")
                }
                DevTab.Announcements -> FloatingActionButton(onClick = { showNewAnnouncement = true }) {
                    Icon(Icons.Outlined.Add, contentDescription = "新建公告")
                }
                else -> Unit
            }
        },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            when (activeTab) {
                DevTab.Analytics -> DeveloperAnalyticsTab(
                    report = analytics,
                    loading = analyticsLoading,
                    error = analyticsError,
                    selectedDays = analyticsDays,
                    selectedVersion = analyticsVersion,
                    onSelectDays = { d ->
                        analyticsDays = d
                        loadAnalytics(days = d, ver = analyticsVersion)
                    },
                    onSelectVersion = { v ->
                        analyticsVersion = v
                        loadAnalytics(days = analyticsDays, ver = v)
                    },
                )

                DevTab.Posts -> DeveloperPostsTab(
                    posts = posts,
                    loading = postsLoading,
                    showHidden = showHiddenPosts,
                    onToggleShowHidden = {
                        showHiddenPosts = it
                        loadPosts()
                    },
                    onOpenPost = { activePost = it },
                    onQuickTogglePin = { p ->
                        scope.launch {
                            runCatching { api.adminModeratePost(p.id, pinned = !p.pinned) }
                                .onSuccess { loadPosts(); SnackbarController.show(if (!p.pinned) "已置顶" else "已取消置顶") }
                                .onFailure(::handleAdminError)
                        }
                    },
                    onQuickToggleHidden = { p ->
                        scope.launch {
                            runCatching { api.adminModeratePost(p.id, hidden = !p.hidden) }
                                .onSuccess { loadPosts(); SnackbarController.show(if (!p.hidden) "已隐藏" else "已恢复显示") }
                                .onFailure(::handleAdminError)
                        }
                    },
                )

                DevTab.Feedback -> DeveloperFeedbackTab(
                    items = feedbackList,
                    loading = feedbackLoading,
                    statusFilter = feedbackStatusFilter,
                    onSelectStatus = { s ->
                        feedbackStatusFilter = s
                        loadFeedback()
                    },
                    onOpenFeedback = { item ->
                        scope.launch {
                            runCatching { api.adminFetchFeedbackDetail(item.id) }
                                .onSuccess { (detail, replies) ->
                                    activeFeedback = detail
                                    activeFeedbackReplies = replies
                                }.onFailure(::handleAdminError)
                        }
                    },
                )

                DevTab.Announcements -> DeveloperAnnouncementsTab(
                    items = announcements,
                    loading = announcementsLoading,
                    onEdit = { editingAnnouncement = it },
                )

                DevTab.Chat -> DeveloperChatTab(
                    items = chatMessages,
                    loading = chatLoading,
                    onToggleHidden = { msg ->
                        scope.launch {
                            runCatching { api.adminSetChatHidden(msg.id, !msg.hidden) }
                                .onSuccess {
                                    chatMessages = chatMessages.map { if (it.id == msg.id) it.copy(hidden = !msg.hidden) else it }
                                    SnackbarController.show(if (!msg.hidden) "已隐藏该条发言" else "已恢复显示")
                                }.onFailure(::handleAdminError)
                        }
                    },
                )
            }
        }
    }
}

// =========================================================================
// 一次性 Cloudflare Access 验证页（拿到 CF_Authorization 后自动切回原生后台）
// =========================================================================
@SuppressLint("SetJavaScriptEnabled")
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperCloudflareAuthGate(
    api: NativeCommunityClient,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onBack: () -> Unit,
    onOpenWebFallback: () -> Unit,
    onAuthenticated: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var checking by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        while (true) {
            delay(2_200)
            if (!checking && api.adminWebCookieHeader() != null) {
                checking = true
                val ok = api.adminCheckSession()
                checking = false
                if (ok) {
                    onAuthenticated()
                    return@LaunchedEffect
                }
            }
        }
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("开发者身份验证") },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    TextButton(
                        enabled = !checking,
                        onClick = {
                            scope.launch {
                                checking = true
                                CookieManager.getInstance().flush()
                                val ok = api.adminCheckSession()
                                checking = false
                                if (ok) onAuthenticated()
                                else SnackbarController.show("尚未检测到有效 Cloudflare Access 登录态，请先完成邮箱验证码登录")
                            }
                        },
                    ) {
                        Text(if (checking) "校验中…" else "进入原生后台")
                    }
                    TextButton(onClick = onOpenWebFallback) { Text("网页版") }
                },
            )
        },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding)) {
            Surface(
                color = MaterialTheme.colorScheme.secondaryContainer,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    "完成一次 Cloudflare Access 验证后将自动切换至 100% 原生开发者后台（统计看板 / 帖子 / 工单 / 公告）。",
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSecondaryContainer,
                )
            }
            AndroidView(
                modifier = Modifier.fillMaxSize(),
                factory = { ctx ->
                    WebView(ctx).apply {
                        layoutParams = ViewGroup.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT,
                            ViewGroup.LayoutParams.MATCH_PARENT,
                        )
                        settings.javaScriptEnabled = true
                        settings.domStorageEnabled = true
                        CookieManager.getInstance().setAcceptCookie(true)
                        CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
                        webChromeClient = WebChromeClient()
                        webViewClient = object : WebViewClient() {
                            override fun onPageFinished(view: WebView?, url: String?) {
                                CookieManager.getInstance().flush()
                                if (url.orEmpty().startsWith(CommunityApi.BASE_URL) && api.adminWebCookieHeader() != null) {
                                    scope.launch {
                                        if (api.adminCheckSession()) onAuthenticated()
                                    }
                                }
                            }
                        }
                        loadUrl(CommunityApi.developerUrl)
                    }
                },
            )
        }
    }
}

// =========================================================================
// Tab 1: 原生匿名统计看板
// =========================================================================
@Composable
private fun DeveloperAnalyticsTab(
    report: AdminAnalyticsReport?,
    loading: Boolean,
    error: String?,
    selectedDays: Int,
    selectedVersion: String?,
    onSelectDays: (Int) -> Unit,
    onSelectVersion: (String?) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                listOf(1 to "今天", 7 to "近 7 天", 14 to "近 14 天", 30 to "近 30 天").forEach { (d, label) ->
                    FilterChip(
                        selected = selectedDays == d,
                        onClick = { onSelectDays(d) },
                        label = { Text(label) },
                    )
                }
            }
        }

        if (selectedVersion != null) {
            item {
                AssistChip(
                    onClick = { onSelectVersion(null) },
                    label = { Text("当前筛选版本：v$selectedVersion（点击清除）") },
                    trailingIcon = { Icon(Icons.Outlined.Close, contentDescription = null, modifier = Modifier.size(16.dp)) },
                )
            }
        }

        if (loading && report == null) {
            item {
                Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator()
                }
            }
            return@LazyColumn
        }

        if (error != null && report == null) {
            item {
                Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer)) {
                    Text(error, modifier = Modifier.padding(16.dp), color = MaterialTheme.colorScheme.onErrorContainer)
                }
            }
            return@LazyColumn
        }

        val r = report ?: return@LazyColumn

        item {
            if (loading) LinearProgressIndicator(Modifier.fillMaxWidth())
            val resolveTotal = r.resolveSuccesses + r.resolveFailures
            val resolveRate = if (resolveTotal > 0) "${(r.resolveSuccesses * 100 / resolveTotal)}%" else "—"
            val dlTotal = r.downloadSuccesses + r.downloadFailures
            val dlRate = if (dlTotal > 0) "${(r.downloadSuccesses * 100 / dlTotal)}%" else "—"

            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    MetricCard("活跃设备", "${r.installs}", "启动 ${r.appOpens} 次", Modifier.weight(1f))
                    MetricCard("上报事件", "${r.events}", r.provider, Modifier.weight(1f))
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    MetricCard("解析成功率", resolveRate, "成 ${r.resolveSuccesses} / 败 ${r.resolveFailures}", Modifier.weight(1f))
                    MetricCard("下载完成率", dlRate, "成 ${r.downloadSuccesses} / 败 ${r.downloadFailures}", Modifier.weight(1f))
                }
            }
        }

        if (r.platforms.isNotEmpty()) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("平台分布", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                        val totalPlat = r.platforms.sumOf { it.installs }.coerceAtLeast(1)
                        r.platforms.forEach { p ->
                            val pct = (p.installs * 100f / totalPlat).toInt()
                            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                    Text(p.platform.uppercase(), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Medium)
                                    Text("${p.installs} 台（$pct%）", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                LinearProgressIndicator(
                                    progress = { p.installs.toFloat() / totalPlat.toFloat() },
                                    modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(3.dp)),
                                )
                            }
                        }
                    }
                }
            }
        }

        if (r.versions.isNotEmpty()) {
            item {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("版本分布（点击版本可下钻筛选）", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                        r.versions.take(12).forEach { v ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { onSelectVersion(if (selectedVersion == v.version) null else v.version) }
                                    .padding(horizontal = 8.dp, vertical = 6.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    "v${v.version}",
                                    fontWeight = if (selectedVersion == v.version) FontWeight.Bold else FontWeight.Medium,
                                    color = if (selectedVersion == v.version) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                                )
                                Text("${v.installs} 台", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                }
            }
        }

        item {
            Text(
                "错误明细 Top ${r.errors.size}",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(top = 4.dp),
            )
        }

        if (r.errors.isEmpty()) {
            item {
                Text("当前筛选范围内暂无报错记录。", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
            }
        } else {
            items(r.errors.take(30)) { e ->
                Card(modifier = Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                    Row(
                        Modifier.fillMaxWidth().padding(12.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                "${e.source} · ${e.event} · ${e.error}" + (e.httpStatus?.let { " (HTTP $it)" } ?: ""),
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium,
                            )
                            Text(
                                "阶段：${e.stage} · 引擎：${e.engine} · 影响 ${e.installs} 台",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Surface(
                            color = MaterialTheme.colorScheme.errorContainer,
                            shape = RoundedCornerShape(999.dp),
                        ) {
                            Text(
                                "${e.count} 次",
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onErrorContainer,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun MetricCard(title: String, value: String, subtitle: String, modifier: Modifier = Modifier) {
    Card(modifier = modifier, colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(title, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(value, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
            Text(subtitle, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

// =========================================================================
// Tab 2: 开发者动态列表
// =========================================================================
@Composable
private fun DeveloperPostsTab(
    posts: List<CommunityPost>,
    loading: Boolean,
    showHidden: Boolean,
    onToggleShowHidden: (Boolean) -> Unit,
    onOpenPost: (CommunityPost) -> Unit,
    onQuickTogglePin: (CommunityPost) -> Unit,
    onQuickToggleHidden: (CommunityPost) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text("显示已隐藏帖子", style = MaterialTheme.typography.bodyMedium)
                Switch(checked = showHidden, onCheckedChange = onToggleShowHidden)
            }
        }
        if (loading && posts.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() } }
        }
        items(posts, key = { it.id }) { post ->
            Card(
                modifier = Modifier.fillMaxWidth().clickable { onOpenPost(post) },
                colors = CardDefaults.cardColors(
                    containerColor = if (post.hidden) MaterialTheme.colorScheme.surfaceContainerHighest else MaterialTheme.colorScheme.surfaceContainerLow,
                ),
            ) {
                Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(post.author.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodyMedium)
                            if (post.developer) DevBadge("开发者")
                            if (post.pinned) DevBadge("置顶")
                            if (post.hidden) DevBadge("已隐藏", error = true)
                            if (post.locked) DevBadge("已锁定")
                        }
                        Text(devTimeLabel(post.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Text(post.body, maxLines = 4, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            "${post.category} · ${devStatusLabel(post.status)} · 评 ${post.commentCount} · 图 ${post.images.size}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            TextButton(onClick = { onQuickTogglePin(post) }, contentPadding = PaddingValues(horizontal = 8.dp)) {
                                Text(if (post.pinned) "取消置顶" else "置顶", style = MaterialTheme.typography.labelMedium)
                            }
                            TextButton(onClick = { onQuickToggleHidden(post) }, contentPadding = PaddingValues(horizontal = 8.dp)) {
                                Text(if (post.hidden) "恢复" else "隐藏", style = MaterialTheme.typography.labelMedium)
                            }
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(72.dp)) }
    }
}

// =========================================================================
// Tab 3: 开发者反馈工单列表（含私密工单）
// =========================================================================
@Composable
private fun DeveloperFeedbackTab(
    items: List<CommunityFeedbackItem>,
    loading: Boolean,
    statusFilter: String?,
    onSelectStatus: (String?) -> Unit,
    onOpenFeedback: (CommunityFeedbackItem) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                FilterChip(selected = statusFilter == null, onClick = { onSelectStatus(null) }, label = { Text("全部") })
                DEV_STATUS_OPTIONS.forEach { (key, label) ->
                    FilterChip(selected = statusFilter == key, onClick = { onSelectStatus(key) }, label = { Text(label) })
                }
            }
        }
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() } }
        }
        items(items, key = { it.id }) { fb ->
            Card(
                modifier = Modifier.fillMaxWidth().clickable { onOpenFeedback(fb) },
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                            DevBadge(devStatusLabel(fb.status))
                            if (fb.isPrivate) DevBadge("私密", error = true)
                            if (fb.hidden) DevBadge("已隐藏", error = true)
                        }
                        Text(devTimeLabel(fb.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Text(fb.title, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.titleSmall)
                    Text(fb.body, maxLines = 3, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(
                        "${fb.nickname} · ${fb.category}" + (if (fb.appVersion.isNotBlank()) " · v${fb.appVersion}" else ""),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

// =========================================================================
// Tab 4: 公告列表
// =========================================================================
@Composable
private fun DeveloperAnnouncementsTab(
    items: List<AdminAnnouncementItem>,
    loading: Boolean,
    onEdit: (AdminAnnouncementItem) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() } }
        }
        items(items, key = { it.id }) { ann ->
            Card(
                modifier = Modifier.fillMaxWidth().clickable { onEdit(ann) },
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            if (ann.pinned) DevBadge("置顶")
                            if (ann.important) DevBadge("重要", error = true)
                            if (!ann.published) DevBadge("草稿")
                        }
                        Text(ann.date, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Text(ann.title, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.titleSmall)
                    Text(ann.body, maxLines = 3, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        item { Spacer(Modifier.height(72.dp)) }
    }
}

// =========================================================================
// Tab 5: 聊天室审核
// =========================================================================
@Composable
private fun DeveloperChatTab(
    items: List<CommunityChatMessage>,
    loading: Boolean,
    onToggleHidden: (CommunityChatMessage) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (loading && items.isEmpty()) {
            item { Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() } }
        }
        items(items, key = { it.id }) { m ->
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(
                    containerColor = if (m.hidden) MaterialTheme.colorScheme.surfaceContainerHighest else MaterialTheme.colorScheme.surfaceContainerLow,
                ),
            ) {
                Row(Modifier.fillMaxWidth().padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(m.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodySmall)
                            Text(devTimeLabel(m.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            if (m.hidden) DevBadge("已隐藏", error = true)
                        }
                        Text(m.body, style = MaterialTheme.typography.bodyMedium)
                    }
                    TextButton(onClick = { onToggleHidden(m) }) {
                        Text(if (m.hidden) "恢复" else "隐藏")
                    }
                }
            }
        }
    }
}

// =========================================================================
// 子页：开发者官方发帖（支持传图）
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperPostComposerPage(
    api: NativeCommunityClient,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onClose: () -> Unit,
    onPublished: () -> Unit,
    onError: (Throwable) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var category by remember { mutableStateOf("discussion") }
    var body by remember { mutableStateOf("") }
    var uploaded by remember { mutableStateOf<List<Pair<CommunityImage, ImageBitmap?>>>(emptyList()) }
    var uploading by remember { mutableStateOf(false) }
    var publishing by remember { mutableStateOf(false) }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris: List<Uri> ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        val remain = (4 - uploaded.size).coerceAtLeast(0)
        scope.launch {
            uploading = true
            for (u in uris.take(remain)) {
                val preview = runCatching {
                    context.contentResolver.openInputStream(u)?.use { BitmapFactory.decodeStream(it)?.asImageBitmap() }
                }.getOrNull()
                runCatching { api.adminUploadImage(u) }
                    .onSuccess { img -> uploaded = uploaded + (img to preview) }
                    .onFailure(onError)
            }
            uploading = false
        }
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("以「开发者」身份发布") },
                navigationIcon = {
                    IconButton(onClick = onClose) { Icon(Icons.Outlined.Close, contentDescription = "关闭") }
                },
                actions = {
                    Button(
                        enabled = body.trim().length >= 2 && !publishing && !uploading,
                        onClick = {
                            scope.launch {
                                publishing = true
                                runCatching {
                                    api.adminCreatePost(body = body, category = category, imageIds = uploaded.map { it.first.id })
                                }.onSuccess { onPublished() }.onFailure(onError)
                                publishing = false
                            }
                        },
                        modifier = Modifier.padding(end = 8.dp),
                    ) {
                        Text(if (publishing) "发布中…" else "发布")
                    }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("discussion" to "公告/讨论", "bug" to "修复通报", "idea" to "功能预告", "question" to "答疑").forEach { (k, l) ->
                    FilterChip(selected = category == k, onClick = { category = k }, label = { Text(l) })
                }
            }
            OutlinedTextField(
                value = body,
                onValueChange = { if (it.length <= 3000) body = it },
                placeholder = { Text("输入官方动态正文…") },
                modifier = Modifier.fillMaxWidth().height(220.dp),
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedButton(
                    enabled = uploaded.size < 4 && !uploading,
                    onClick = { picker.launch("image/*") },
                ) {
                    Icon(Icons.Outlined.Image, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text(if (uploading) "上传中…" else "添加图片 (${uploaded.size}/4)")
                }
            }
            if (uploaded.isNotEmpty()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                    uploaded.forEach { (img, bmp) ->
                        Box(Modifier.size(84.dp).clip(RoundedCornerShape(10.dp)).background(MaterialTheme.colorScheme.surfaceContainerHighest)) {
                            if (bmp != null) Image(bmp, contentDescription = null, modifier = Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
                            IconButton(
                                onClick = { uploaded = uploaded.filterNot { it.first.id == img.id } },
                                modifier = Modifier.align(Alignment.TopEnd).size(24.dp).background(MaterialTheme.colorScheme.scrim.copy(alpha = 0.6f), CircleShape),
                            ) {
                                Icon(Icons.Outlined.Close, contentDescription = "移除", tint = MaterialTheme.colorScheme.onPrimary, modifier = Modifier.size(14.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

// =========================================================================
// 子页：开发者帖子详情 + 管理 + 官方回帖
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperPostDetailPage(
    api: NativeCommunityClient,
    post: CommunityPost,
    comments: List<CommunityComment>,
    loadingComments: Boolean,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onBack: () -> Unit,
    onRefreshComments: () -> Unit,
    onModerate: (pinned: Boolean?, hidden: Boolean?, locked: Boolean?, status: String?) -> Unit,
    onSendReply: (body: String, imageIds: List<String>) -> Unit,
) {
    val scope = rememberCoroutineScope()
    var replyText by remember { mutableStateOf("") }
    var replyImages by remember { mutableStateOf<List<CommunityImage>>(emptyList()) }
    var uploading by remember { mutableStateOf(false) }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        scope.launch {
            uploading = true
            for (u in uris.take((2 - replyImages.size).coerceAtLeast(0))) {
                runCatching { api.adminUploadImage(u) }
                    .onSuccess { replyImages = replyImages + it }
                    .onFailure { SnackbarController.show(it.message ?: "上传失败") }
            }
            uploading = false
        }
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("帖子管理与官方回复") },
                navigationIcon = {
                    IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") }
                },
                actions = {
                    IconButton(onClick = onRefreshComments) { Icon(Icons.Outlined.Refresh, contentDescription = "刷新") }
                },
            )
        },
        bottomBar = {
            Surface(tonalElevation = 3.dp) {
                Column(Modifier.fillMaxWidth().padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (replyImages.isNotEmpty()) {
                        Text("已附带 ${replyImages.size} 张图（点击发送随评论一起发出）", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        IconButton(enabled = !uploading && replyImages.size < 2, onClick = { picker.launch("image/*") }) {
                            Icon(Icons.Outlined.Image, contentDescription = "附带图片")
                        }
                        OutlinedTextField(
                            value = replyText,
                            onValueChange = { replyText = it },
                            placeholder = { Text("以「开发者」身份回复…") },
                            modifier = Modifier.weight(1f),
                            maxLines = 3,
                        )
                        IconButton(
                            enabled = replyText.trim().isNotEmpty() && !uploading,
                            onClick = {
                                val text = replyText.trim()
                                val ids = replyImages.map { it.id }
                                replyText = ""
                                replyImages = emptyList()
                                onSendReply(text, ids)
                            },
                        ) {
                            Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                        }
                    }
                }
            }
        },
    ) { padding ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(padding),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text(post.author.nickname, fontWeight = FontWeight.SemiBold)
                            Text(devTimeLabel(post.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(post.body, style = MaterialTheme.typography.bodyMedium)
                        HorizontalDivider()
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                            FilterChip(
                                selected = post.pinned,
                                onClick = { onModerate(!post.pinned, null, null, null) },
                                label = { Text("置顶") },
                                leadingIcon = { Icon(Icons.Outlined.PushPin, null, Modifier.size(16.dp)) },
                            )
                            FilterChip(
                                selected = post.locked,
                                onClick = { onModerate(null, null, !post.locked, null) },
                                label = { Text("锁定") },
                                leadingIcon = { Icon(Icons.Outlined.Lock, null, Modifier.size(16.dp)) },
                            )
                            FilterChip(
                                selected = post.hidden,
                                onClick = { onModerate(null, !post.hidden, null, null) },
                                label = { Text("隐藏") },
                                leadingIcon = { Icon(Icons.Outlined.VisibilityOff, null, Modifier.size(16.dp)) },
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                            DEV_STATUS_OPTIONS.forEach { (k, label) ->
                                FilterChip(
                                    selected = post.status == k,
                                    onClick = { onModerate(null, null, null, k) },
                                    label = { Text(label) },
                                )
                            }
                        }
                    }
                }
            }
            item {
                Text("全部评论 (${comments.size})", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
            }
            if (loadingComments) {
                item { Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() } }
            }
            items(comments, key = { it.id }) { c ->
                Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text(c.author.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodySmall)
                                if (c.developer) DevBadge("开发者")
                            }
                            Text(devTimeLabel(c.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(c.body, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

// =========================================================================
// 子页：开发者工单详情
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperFeedbackDetailPage(
    item: CommunityFeedbackItem,
    replies: List<CommunityFeedbackReply>,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onBack: () -> Unit,
    onUpdate: (status: String?, hidden: Boolean?) -> Unit,
    onReply: (String) -> Unit,
) {
    var replyText by remember { mutableStateOf("") }
    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("工单处理") },
                navigationIcon = {
                    IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") }
                },
            )
        },
        bottomBar = {
            Surface(tonalElevation = 3.dp) {
                Row(Modifier.fillMaxWidth().padding(10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = replyText,
                        onValueChange = { replyText = it },
                        placeholder = { Text("以「开发者」身份回复工单…") },
                        modifier = Modifier.weight(1f),
                        maxLines = 3,
                    )
                    IconButton(
                        enabled = replyText.trim().isNotEmpty(),
                        onClick = {
                            val t = replyText.trim()
                            replyText = ""
                            onReply(t)
                        },
                    ) {
                        Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                    }
                }
            }
        },
    ) { padding ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(padding),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(item.title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                        Text(
                            "${item.nickname} · ${item.category}" + (if (item.appVersion.isNotBlank()) " · v${item.appVersion}" else "") + " · ${devTimeLabel(item.createdAt)}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(item.body, style = MaterialTheme.typography.bodyMedium)
                        HorizontalDivider()
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                            DEV_STATUS_OPTIONS.forEach { (k, label) ->
                                FilterChip(selected = item.status == k, onClick = { onUpdate(k, null) }, label = { Text(label) })
                            }
                            FilterChip(selected = item.hidden, onClick = { onUpdate(null, !item.hidden) }, label = { Text("隐藏") })
                        }
                    }
                }
            }
            items(replies, key = { it.id }) { r ->
                Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text(r.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodySmall)
                                if (r.developer) DevBadge("开发者")
                            }
                            Text(devTimeLabel(r.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(r.body, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

// =========================================================================
// 子页：新建 / 编辑公告
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperAnnouncementEditorPage(
    initial: AdminAnnouncementItem?,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onClose: () -> Unit,
    onSave: (id: String?, title: String, body: String, date: String, pinned: Boolean, important: Boolean, published: Boolean) -> Unit,
) {
    val today = remember { SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date()) }
    var title by remember(initial) { mutableStateOf(initial?.title.orEmpty()) }
    var body by remember(initial) { mutableStateOf(initial?.body.orEmpty()) }
    var date by remember(initial) { mutableStateOf(initial?.date?.ifBlank { today } ?: today) }
    var pinned by remember(initial) { mutableStateOf(initial?.pinned ?: false) }
    var important by remember(initial) { mutableStateOf(initial?.important ?: false) }
    var published by remember(initial) { mutableStateOf(initial?.published ?: true) }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text(if (initial == null) "新建官方公告" else "编辑官方公告") },
                navigationIcon = { IconButton(onClick = onClose) { Icon(Icons.Outlined.Close, contentDescription = "关闭") } },
                actions = {
                    Button(
                        enabled = title.trim().isNotEmpty() && body.trim().isNotEmpty(),
                        onClick = { onSave(initial?.id, title, body, date, pinned, important, published) },
                        modifier = Modifier.padding(end = 8.dp),
                    ) { Text("保存") }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OutlinedTextField(value = title, onValueChange = { title = it }, label = { Text("公告标题") }, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(value = date, onValueChange = { date = it }, label = { Text("日期 (YYYY-MM-DD)") }, modifier = Modifier.fillMaxWidth())
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text("置顶显示"); Switch(checked = pinned, onCheckedChange = { pinned = it })
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text("标记重要"); Switch(checked = important, onCheckedChange = { important = it })
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text("公开发布"); Switch(checked = published, onCheckedChange = { published = it })
            }
            OutlinedTextField(
                value = body,
                onValueChange = { body = it },
                label = { Text("公告正文（支持 Markdown）") },
                modifier = Modifier.fillMaxWidth().height(260.dp),
            )
        }
    }
}

// =========================================================================
// 子页：开发者通知中心
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeveloperInboxPage(
    inbox: CommunityInbox?,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onMarkAllRead: () -> Unit,
) {
    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("开发者消息通知") },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回") } },
                actions = {
                    if ((inbox?.unread ?: 0) > 0) {
                        FilledTonalButton(onClick = onMarkAllRead, modifier = Modifier.padding(end = 6.dp)) {
                            Icon(Icons.Outlined.DoneAll, null, Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("全部已读")
                        }
                    }
                    IconButton(onClick = onRefresh) { Icon(Icons.Outlined.Refresh, contentDescription = "刷新") }
                },
            )
        },
    ) { padding ->
        val items = inbox?.items.orEmpty()
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(padding),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (items.isEmpty() && inbox?.announcements.orEmpty().isEmpty()) {
                item { Text("暂无开发者未读消息。", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            }
            items(items, key = { it.id }) { n ->
                Card(
                    Modifier.fillMaxWidth(),
                    border = if (!n.read) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
                ) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text(n.actorNickname ?: "社区成员", fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodySmall)
                            Text(devTimeLabel(n.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text(n.preview.ifBlank { n.kind }, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

@Composable
private fun DevBadge(text: String, error: Boolean = false) {
    Surface(
        color = if (error) MaterialTheme.colorScheme.errorContainer else MaterialTheme.colorScheme.secondaryContainer,
        shape = RoundedCornerShape(999.dp),
    ) {
        Text(
            text = text,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
            style = MaterialTheme.typography.labelSmall,
            color = if (error) MaterialTheme.colorScheme.onErrorContainer else MaterialTheme.colorScheme.onSecondaryContainer,
            fontWeight = FontWeight.Medium,
        )
    }
}
