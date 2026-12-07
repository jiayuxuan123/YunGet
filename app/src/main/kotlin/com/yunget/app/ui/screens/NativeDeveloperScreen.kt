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
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Analytics
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.DoneAll
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Poll
import androidx.compose.material.icons.outlined.PushPin
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.ReportProblem
import androidx.compose.material.icons.outlined.Security
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yunget.app.data.community.AdminAnalyticsReport
import com.yunget.app.data.community.AdminAnnouncementItem
import com.yunget.app.data.community.AdminAuthRequiredException
import com.yunget.app.data.community.AdminVersionPolicyItem
import com.yunget.app.data.community.AdminVersionPolicySimulateResult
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
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private enum class DevTab(val title: String, val icon: ImageVector) {
    Analytics("统计", Icons.Outlined.Analytics),
    Posts("动态", Icons.Outlined.Forum),
    Feedback("工单", Icons.Outlined.ReportProblem),
    Announcements("公告", Icons.Outlined.Campaign),
    Chat("聊天", Icons.Outlined.Shield),
    Policies("策略", Icons.Outlined.Security),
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
    var votingPostIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var deleteConfirmPost by remember { mutableStateOf<CommunityPost?>(null) }
    var deletingPost by remember { mutableStateOf(false) }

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

    // 版本策略管理
    var policyKillSwitch by remember { mutableStateOf(false) }
    var policyList by remember { mutableStateOf<List<AdminVersionPolicyItem>>(emptyList()) }
    var policiesLoading by remember { mutableStateOf(false) }
    var policyLoadedOnce by remember { mutableStateOf(false) }
    var policyKillSwitchUpdating by remember { mutableStateOf(false) }
    var editingPolicy by remember { mutableStateOf<AdminVersionPolicyItem?>(null) }
    var showNewPolicyDialog by remember { mutableStateOf(false) }
    var savingPolicy by remember { mutableStateOf(false) }
    var deleteConfirmPolicy by remember { mutableStateOf<AdminVersionPolicyItem?>(null) }
    var deletingPolicy by remember { mutableStateOf(false) }
    var simPlatform by remember { mutableStateOf("android") }
    var simVersion by remember { mutableStateOf(api.appVersion) }
    var simSeed by remember { mutableStateOf("") }
    var simLoading by remember { mutableStateOf(false) }
    var simResult by remember { mutableStateOf<AdminVersionPolicySimulateResult?>(null) }
    var simError by remember { mutableStateOf<String?>(null) }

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

    fun loadPolicies() {
        scope.launch {
            policiesLoading = true
            runCatching { api.adminFetchVersionPolicies() }
                .onSuccess { res ->
                    policyKillSwitch = res.globalKillSwitch
                    policyList = res.items
                    policyLoadedOnce = true
                }
                .onFailure(::handleAdminError)
            policiesLoading = false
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
            DevTab.Policies -> loadPolicies()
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
                DevTab.Policies -> if (!policyLoadedOnce) loadPolicies()
            }
        }
    }

    LaunchedEffect(activePost?.id) {
        val post = activePost ?: return@LaunchedEffect
        commentsLoading = true
        val postDeferred = async { runCatching { api.adminFetchPostById(post.id) } }
        val commentsDeferred = async { runCatching { api.adminFetchComments(post.id) } }
        postDeferred.await().onSuccess { refreshed ->
            if (activePost?.id == refreshed.id) activePost = refreshed
            posts = posts.map { if (it.id == refreshed.id) refreshed else it }
        }
        commentsDeferred.await()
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

    // 4. 子页面：开发者帖子详情（官方回帖 + 传图 + 置顶/锁定/隐藏/改状态/删帖/投票）
    activePost?.let { post ->
        DeveloperPostDetailPage(
            api = api,
            post = post,
            comments = activeComments,
            loadingComments = commentsLoading,
            voting = post.id in votingPostIds,
            snackbarHostState = snackbarHostState,
            onBack = { activePost = null },
            onRefreshComments = {
                scope.launch {
                    commentsLoading = true
                    val postDeferred = async { runCatching { api.adminFetchPostById(post.id) } }
                    val commentsDeferred = async { runCatching { api.adminFetchComments(post.id) } }
                    postDeferred.await().onSuccess { refreshed ->
                        if (activePost?.id == refreshed.id) activePost = refreshed
                        posts = posts.map { if (it.id == refreshed.id) refreshed else it }
                    }
                    commentsDeferred.await()
                        .onSuccess { activeComments = it }
                        .onFailure(::handleAdminError)
                    commentsLoading = false
                }
            },
            onVote = { optionId ->
                if (post.id in votingPostIds) return@DeveloperPostDetailPage
                votingPostIds = votingPostIds + post.id
                scope.launch {
                    runCatching { api.adminVotePoll(post.id, optionId) }
                        .onSuccess { updated ->
                            if (activePost?.id == updated.id) activePost = updated
                            posts = posts.map { if (it.id == updated.id) updated else it }
                            SnackbarController.show("投票已记录")
                        }
                        .onFailure(::handleAdminError)
                    votingPostIds = votingPostIds - post.id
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
            onDeleteRequest = { deleteConfirmPost = post },
            onSendReply = { text, imageIds ->
                scope.launch {
                    runCatching { api.adminCreateComment(post.id, text, null, imageIds) }
                        .onSuccess {
                            activeComments = runCatching { api.adminFetchComments(post.id) }.getOrDefault(activeComments)
                            val updated = post.copy(commentCount = post.commentCount + 1)
                            if (activePost?.id == post.id) activePost = updated
                            posts = posts.map { if (it.id == post.id) updated else it }
                            loadPosts()
                            SnackbarController.show("开发者回复已发送")
                        }.onFailure(::handleAdminError)
                }
            },
        )
        DeveloperDeletePostDialog(
            post = deleteConfirmPost,
            deleting = deletingPost,
            onDismiss = { if (!deletingPost) deleteConfirmPost = null },
            onConfirm = {
                val target = deleteConfirmPost ?: return@DeveloperDeletePostDialog
                if (deletingPost) return@DeveloperDeletePostDialog
                deletingPost = true
                scope.launch {
                    runCatching { api.adminDeletePost(target.id) }
                        .onSuccess {
                            posts = posts.filterNot { it.id == target.id }
                            if (activePost?.id == target.id) activePost = null
                            deleteConfirmPost = null
                            SnackbarController.show("帖子已删除")
                        }
                        .onFailure(::handleAdminError)
                    deletingPost = false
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
            onOpenPost = { postId ->
                scope.launch {
                    runCatching { api.adminFetchPostById(postId) }
                        .onSuccess { p ->
                            showInboxPage = false
                            activePost = p
                        }
                        .onFailure(::handleAdminError)
                }
            },
            onOpenFeedback = { fbId ->
                scope.launch {
                    runCatching { api.adminFetchFeedbackDetail(fbId) }
                        .onSuccess { (detail, replies) ->
                            showInboxPage = false
                            activeFeedback = detail
                            activeFeedbackReplies = replies
                        }
                        .onFailure(::handleAdminError)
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
                                text = { Text("版本策略管理") },
                                onClick = {
                                    menuOpen = false
                                    activeTab = DevTab.Policies
                                },
                            )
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
                        label = { Text(tab.title, maxLines = 1, softWrap = false) },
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
                DevTab.Policies -> FloatingActionButton(onClick = { showNewPolicyDialog = true }) {
                    Icon(Icons.Outlined.Add, contentDescription = "新建版本策略")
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
                    onRequestDelete = { p -> deleteConfirmPost = p },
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

                DevTab.Policies -> DeveloperVersionPoliciesTab(
                    globalKillSwitch = policyKillSwitch,
                    killSwitchUpdating = policyKillSwitchUpdating,
                    items = policyList,
                    loading = policiesLoading,
                    simPlatform = simPlatform,
                    simVersion = simVersion,
                    simSeed = simSeed,
                    simLoading = simLoading,
                    simResult = simResult,
                    simError = simError,
                    onSimPlatformChange = { simPlatform = it },
                    onSimVersionChange = { simVersion = it },
                    onSimSeedChange = { simSeed = it },
                    onRunSimulate = {
                        if (simLoading) return@DeveloperVersionPoliciesTab
                        scope.launch {
                            simLoading = true
                            simError = null
                            runCatching {
                                api.adminSimulateVersionPolicy(
                                    platform = simPlatform,
                                    version = simVersion,
                                    seed = simSeed,
                                )
                            }.onSuccess { res ->
                                simResult = res
                            }.onFailure { err ->
                                simError = err.message ?: "试跑失败"
                                handleAdminError(err)
                            }
                            simLoading = false
                        }
                    },
                    onToggleKillSwitch = { next ->
                        if (policyKillSwitchUpdating) return@DeveloperVersionPoliciesTab
                        scope.launch {
                            policyKillSwitchUpdating = true
                            runCatching { api.adminSetPolicyKillSwitch(next) }
                                .onSuccess { effective ->
                                    policyKillSwitch = effective
                                    SnackbarController.show(
                                        if (effective) "已开启全局一键放行（所有版本立即恢复正常）"
                                        else "已关闭全局放行，策略按优先级恢复生效",
                                    )
                                }
                                .onFailure(::handleAdminError)
                            policyKillSwitchUpdating = false
                        }
                    },
                    onToggleEnabled = { item ->
                        scope.launch {
                            runCatching { api.adminSaveVersionPolicy(item.copy(enabled = !item.enabled)) }
                                .onSuccess {
                                    loadPolicies()
                                    SnackbarController.show(if (!item.enabled) "策略已启用" else "策略已停用")
                                }
                                .onFailure(::handleAdminError)
                        }
                    },
                    onEdit = { editingPolicy = it },
                    onDeleteRequest = { deleteConfirmPolicy = it },
                )
            }
        }
    }

    if (showNewPolicyDialog || editingPolicy != null) {
        DeveloperVersionPolicyEditorDialog(
            initial = editingPolicy,
            saving = savingPolicy,
            onDismiss = {
                if (!savingPolicy) {
                    showNewPolicyDialog = false
                    editingPolicy = null
                }
            },
            onSave = { draft ->
                if (savingPolicy) return@DeveloperVersionPolicyEditorDialog
                scope.launch {
                    savingPolicy = true
                    runCatching { api.adminSaveVersionPolicy(draft) }
                        .onSuccess {
                            showNewPolicyDialog = false
                            editingPolicy = null
                            loadPolicies()
                            SnackbarController.show("版本策略已保存")
                        }
                        .onFailure(::handleAdminError)
                    savingPolicy = false
                }
            },
        )
    }

    deleteConfirmPolicy?.let { target ->
        AlertDialog(
            onDismissRequest = { if (!deletingPolicy) deleteConfirmPolicy = null },
            title = { Text("删除版本策略") },
            text = {
                Text("确认删除策略「${target.id}」（${target.platform} · ${target.level}）？此操作不可撤销。")
            },
            confirmButton = {
                Button(
                    enabled = !deletingPolicy,
                    onClick = {
                        scope.launch {
                            deletingPolicy = true
                            runCatching { api.adminDeleteVersionPolicy(target.id) }
                                .onSuccess {
                                    deleteConfirmPolicy = null
                                    loadPolicies()
                                    SnackbarController.show("已删除策略 ${target.id}")
                                }
                                .onFailure(::handleAdminError)
                            deletingPolicy = false
                        }
                    },
                ) {
                    Text(if (deletingPolicy) "删除中…" else "确认删除")
                }
            },
            dismissButton = {
                TextButton(
                    enabled = !deletingPolicy,
                    onClick = { deleteConfirmPolicy = null },
                ) { Text("取消") }
            },
        )
    }

    DeveloperDeletePostDialog(
        post = deleteConfirmPost,
        deleting = deletingPost,
        onDismiss = { if (!deletingPost) deleteConfirmPost = null },
        onConfirm = {
            val target = deleteConfirmPost ?: return@DeveloperDeletePostDialog
            if (deletingPost) return@DeveloperDeletePostDialog
            deletingPost = true
            scope.launch {
                runCatching { api.adminDeletePost(target.id) }
                    .onSuccess {
                        posts = posts.filterNot { it.id == target.id }
                        if (activePost?.id == target.id) activePost = null
                        deleteConfirmPost = null
                        SnackbarController.show("帖子已删除")
                    }
                    .onFailure(::handleAdminError)
                deletingPost = false
            }
        },
    )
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
            val resolveEffTotal = r.resolveSuccesses + r.resolveEffectiveFailures
            val resolveRate = r.resolveEffectiveCompletionShare?.let { "${(it * 100).toInt()}%" }
                ?: if (resolveEffTotal > 0) "${(r.resolveSuccesses * 100 / resolveEffTotal)}%" else "—"
            val dlEffTotal = r.downloadSuccesses + r.downloadEffectiveFailures
            val dlRate = r.downloadEffectiveCompletionShare?.let { "${(it * 100).toInt()}%" }
                ?: if (dlEffTotal > 0) "${(r.downloadSuccesses * 100 / dlEffTotal)}%" else "—"
            val rawDlHint = r.downloadRawCompletionShare?.let { " · 原始 ${(it * 100).toInt()}%" }.orEmpty()

            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    MetricCard("活跃设备", "${r.installs}", "启动 ${r.appOpens} 次", Modifier.weight(1f))
                    MetricCard("P0 稳定性", "${r.stabilityErrors.maxOfOrNull { it.installs } ?: 0} 台", "${r.stabilityErrors.size} 类崩溃/卡顿", Modifier.weight(1f))
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    MetricCard("有效解析率", resolveRate, "成 ${r.resolveSuccesses} / 有效败 ${r.resolveEffectiveFailures} · 鉴权 ${r.resolveRiskFailures}", Modifier.weight(1f))
                    MetricCard("有效下载率", dlRate, "成 ${r.downloadSuccesses} / 有效败 ${r.downloadEffectiveFailures}${rawDlHint}", Modifier.weight(1f))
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
                "P0 稳定性池（崩溃 / 卡顿 · ${r.stabilityErrors.size} 类）",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.error,
                modifier = Modifier.padding(top = 4.dp),
            )
        }
        if (r.stabilityErrors.isEmpty()) {
            item {
                Text("当前周期无崩溃或主线程卡顿记录。", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
            }
        } else {
            items(r.stabilityErrors.take(15)) { e ->
                DeveloperErrorPoolCard(e = e, isRiskPool = false)
            }
        }

        item {
            Text(
                "P1 引擎与传输池（排除风控与噪声 · ${r.engineNetworkErrors.size} 类）",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(top = 6.dp),
            )
        }
        if (r.engineNetworkErrors.isEmpty()) {
            item {
                Text("当前筛选范围内暂无引擎或传输故障。", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
            }
        } else {
            items(r.engineNetworkErrors.take(25)) { e ->
                DeveloperErrorPoolCard(e = e, isRiskPool = false)
            }
        }

        if (r.driveRiskErrors.isNotEmpty()) {
            item {
                Text(
                    "P2 网盘风控与鉴权池（401/403/412 · 不扣健康分 · ${r.driveRiskErrors.size} 类）",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Medium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 6.dp),
                )
            }
            items(r.driveRiskErrors.take(20)) { e ->
                DeveloperErrorPoolCard(e = e, isRiskPool = true)
            }
        }
    }
}

@Composable
private fun DeveloperErrorPoolCard(
    e: com.yunget.app.data.community.AdminAnalyticsErrorRow,
    isRiskPool: Boolean,
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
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
                    "阶段：${e.stage} · 引擎：${e.engine} · 累计 ${e.count} 次",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Surface(
                color = if (isRiskPool) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.errorContainer,
                shape = RoundedCornerShape(999.dp),
            ) {
                Text(
                    "${e.installs} 台",
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                    style = MaterialTheme.typography.labelMedium,
                    color = if (isRiskPool) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onErrorContainer,
                    fontWeight = FontWeight.SemiBold,
                )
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
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeveloperPostsTab(
    posts: List<CommunityPost>,
    loading: Boolean,
    showHidden: Boolean,
    onToggleShowHidden: (Boolean) -> Unit,
    onOpenPost: (CommunityPost) -> Unit,
    onQuickTogglePin: (CommunityPost) -> Unit,
    onQuickToggleHidden: (CommunityPost) -> Unit,
    onRequestDelete: (CommunityPost) -> Unit,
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
        } else if (!loading && posts.isEmpty()) {
            item {
                DeveloperTabEmptyState(
                    icon = Icons.Outlined.Forum,
                    title = "暂无社区动态",
                    subtitle = if (showHidden) "当前还没有任何帖子" else "当前没有公开帖子，可切换「显示已隐藏帖子」查看",
                )
            }
        }
        items(posts, key = { it.id }) { post ->
            Card(
                modifier = Modifier.fillMaxWidth().clickable { onOpenPost(post) },
                colors = CardDefaults.cardColors(
                    containerColor = if (post.hidden) MaterialTheme.colorScheme.surfaceContainerHighest else MaterialTheme.colorScheme.surfaceContainerLow,
                ),
            ) {
                Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FlowRow(
                            modifier = Modifier.weight(1f),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                            itemVerticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                post.author.nickname,
                                fontWeight = FontWeight.SemiBold,
                                style = MaterialTheme.typography.bodyMedium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (post.developer) DevBadge("开发者")
                            if (post.pinned) DevBadge("置顶")
                            if (post.hidden) DevBadge("已隐藏", error = true)
                            if (post.locked) DevBadge("已锁定")
                            if (post.poll != null) DevBadge("含投票")
                        }
                        Text(
                            devTimeLabel(post.createdAt),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }
                    Text(post.body, maxLines = 4, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                    Row(
                        Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "${post.category} · ${devStatusLabel(post.status)} · 评 ${post.commentCount} · 图 ${post.images.size}",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            TextButton(onClick = { onQuickTogglePin(post) }, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)) {
                                Text(if (post.pinned) "取消置顶" else "置顶", style = MaterialTheme.typography.labelMedium, maxLines = 1, softWrap = false)
                            }
                            TextButton(onClick = { onQuickToggleHidden(post) }, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)) {
                                Text(if (post.hidden) "恢复" else "隐藏", style = MaterialTheme.typography.labelMedium, maxLines = 1, softWrap = false)
                            }
                            TextButton(onClick = { onRequestDelete(post) }, contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)) {
                                Text("删除", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.error, maxLines = 1, softWrap = false)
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
        } else if (!loading && items.isEmpty()) {
            item {
                DeveloperTabEmptyState(
                    icon = Icons.Outlined.ReportProblem,
                    title = "暂无反馈工单",
                    subtitle = if (statusFilter == null) "当前没有收到用户反馈工单" else "该状态下暂无反馈工单，试试切换筛选条件",
                )
            }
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
        } else if (!loading && items.isEmpty()) {
            item {
                DeveloperTabEmptyState(
                    icon = Icons.Outlined.Campaign,
                    title = "暂无官方公告",
                    subtitle = "点击右下角按钮即可新建并发布公告",
                )
            }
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
        } else if (!loading && items.isEmpty()) {
            item {
                DeveloperTabEmptyState(
                    icon = Icons.Outlined.Shield,
                    title = "暂无聊天室消息",
                    subtitle = "聊天室目前还没有消息记录",
                )
            }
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
                            Text(
                                m.nickname,
                                fontWeight = FontWeight.SemiBold,
                                style = MaterialTheme.typography.bodySmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false),
                            )
                            Text(devTimeLabel(m.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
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
// 子页：开发者官方发帖（支持传图 + 发起投票）
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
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
    var enablePoll by remember { mutableStateOf(false) }
    val pollOptions = remember { mutableStateListOf("", "") }
    var pollHours by remember { mutableIntStateOf(168) }

    fun cleanupUploaded(ids: List<String>) {
        if (ids.isEmpty()) return
        scope.launch {
            withContext(NonCancellable) {
                ids.forEach { api.adminDeleteUnusedImage(it) }
            }
        }
    }

    BackHandler {
        if (publishing || uploading) {
            SnackbarController.show("正在处理，请稍候…")
        } else {
            cleanupUploaded(uploaded.map { it.first.id })
            onClose()
        }
    }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris: List<Uri> ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        val remain = (4 - uploaded.size).coerceAtLeast(0)
        scope.launch {
            uploading = true
            for (u in uris.take(remain)) {
                val preview = withContext(Dispatchers.IO) {
                    decodeSampledDevPreview(context, u, maxDim = 640)
                }
                runCatching { api.adminUploadImage(u) }
                    .onSuccess { img -> uploaded = uploaded + (img to preview) }
                    .onFailure(onError)
            }
            uploading = false
        }
    }

    val trimmedPollOptions = if (enablePoll) pollOptions.map { it.trim() }.filter { it.isNotEmpty() } else emptyList()
    val validPollOptions = trimmedPollOptions.distinct()
    val hasDuplicatePollOptions = enablePoll && trimmedPollOptions.size != validPollOptions.size
    val pollReasons = if (!enablePoll) emptyList() else buildList {
        if (body.trim().length < 2) add("请填写至少 2 字正文")
        if (hasDuplicatePollOptions) add("投票选项不能重复")
        if (validPollOptions.size < 2) add("至少填写 2 个不重复的投票选项")
    }
    val pollDisabledReason = pollReasons.distinct().joinToString("；").takeIf { it.isNotEmpty() }
    val canSubmit = body.trim().length >= 2 && !publishing && !uploading && (!enablePoll || pollDisabledReason == null)

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("以「开发者」身份发布") },
                navigationIcon = {
                    IconButton(
                        enabled = !publishing && !uploading,
                        onClick = {
                            cleanupUploaded(uploaded.map { it.first.id })
                            onClose()
                        },
                    ) { Icon(Icons.Outlined.Close, contentDescription = "关闭") }
                },
                actions = {
                    Button(
                        enabled = canSubmit,
                        onClick = {
                            scope.launch {
                                publishing = true
                                runCatching {
                                    api.adminCreatePost(
                                        body = body,
                                        category = category,
                                        imageIds = uploaded.map { it.first.id },
                                        pollOptions = if (enablePoll) validPollOptions else emptyList(),
                                        pollDurationHours = pollHours,
                                    )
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
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                listOf("discussion" to "公告/讨论", "bug" to "修复通报", "idea" to "功能预告", "question" to "答疑").forEach { (k, l) ->
                    FilterChip(
                        selected = category == k,
                        onClick = { category = k },
                        label = { Text(l, maxLines = 1, softWrap = false) },
                    )
                }
            }
            OutlinedTextField(
                value = body,
                onValueChange = { if (it.length <= 3000) body = it },
                placeholder = { Text("输入官方动态正文…") },
                modifier = Modifier.fillMaxWidth().height(200.dp),
            )
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                OutlinedButton(
                    enabled = uploaded.size < 4 && !uploading && !publishing,
                    onClick = { picker.launch("image/*") },
                ) {
                    Icon(Icons.Outlined.Image, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text(if (uploading) "上传中…" else "添加图片 (${uploaded.size}/4)", maxLines = 1, softWrap = false)
                }
                OutlinedButton(
                    enabled = !publishing,
                    onClick = { enablePoll = !enablePoll },
                ) {
                    Icon(Icons.Outlined.Poll, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text(if (enablePoll) "收起投票" else "发起投票", maxLines = 1, softWrap = false)
                }
            }
            if (uploaded.isNotEmpty()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                    uploaded.forEach { (img, bmp) ->
                        Box(Modifier.size(84.dp).clip(RoundedCornerShape(10.dp)).background(MaterialTheme.colorScheme.surfaceContainerHighest)) {
                            if (bmp != null) Image(bmp, contentDescription = null, modifier = Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
                            IconButton(
                                onClick = {
                                    uploaded = uploaded.filterNot { it.first.id == img.id }
                                    cleanupUploaded(listOf(img.id))
                                },
                                modifier = Modifier.align(Alignment.TopEnd).size(24.dp).background(MaterialTheme.colorScheme.scrim.copy(alpha = 0.6f), CircleShape),
                            ) {
                                Icon(Icons.Outlined.Close, contentDescription = "移除", tint = MaterialTheme.colorScheme.onPrimary, modifier = Modifier.size(14.dp))
                            }
                        }
                    }
                }
            }
            if (enablePoll) {
                Surface(
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("投票设置（2–6 个选项）", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            listOf(
                                24 to "1天(24h)",
                                72 to "3天(72h)",
                                168 to "7天(168h)",
                                336 to "14天(336h)",
                                720 to "30天(720h)",
                            ).forEach { (h, label) ->
                                FilterChip(
                                    selected = pollHours == h,
                                    onClick = { pollHours = h },
                                    label = { Text(label, maxLines = 1, softWrap = false) },
                                )
                            }
                        }
                        pollOptions.forEachIndexed { idx, value ->
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                OutlinedTextField(
                                    value = value,
                                    onValueChange = { if (it.length <= 60) pollOptions[idx] = it },
                                    placeholder = { Text("选项 ${idx + 1}") },
                                    singleLine = true,
                                    shape = RoundedCornerShape(12.dp),
                                    modifier = Modifier.weight(1f),
                                )
                                if (pollOptions.size > 2) {
                                    IconButton(onClick = { pollOptions.removeAt(idx) }) {
                                        Icon(Icons.Outlined.DeleteOutline, contentDescription = "删除选项")
                                    }
                                }
                            }
                        }
                        if (pollOptions.size < 6) {
                            TextButton(onClick = { pollOptions.add("") }) {
                                Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("添加选项")
                            }
                        }
                        pollDisabledReason?.let { reason ->
                            Text(
                                text = "暂不可发布：$reason",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.error,
                            )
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
    voting: Boolean,
    snackbarHostState: androidx.compose.material3.SnackbarHostState,
    onBack: () -> Unit,
    onRefreshComments: () -> Unit,
    onVote: (String) -> Unit,
    onModerate: (pinned: Boolean?, hidden: Boolean?, locked: Boolean?, status: String?) -> Unit,
    onDeleteRequest: () -> Unit,
    onSendReply: (body: String, imageIds: List<String>) -> Unit,
) {
    val scope = rememberCoroutineScope()
    var replyText by remember { mutableStateOf("") }
    var replyImages by remember { mutableStateOf<List<CommunityImage>>(emptyList()) }
    var uploading by remember { mutableStateOf(false) }
    var previewImageUrl by remember { mutableStateOf<String?>(null) }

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
                    IconButton(onClick = onDeleteRequest) {
                        Icon(Icons.Outlined.DeleteOutline, contentDescription = "删除帖子", tint = MaterialTheme.colorScheme.error)
                    }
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
                        Row(
                            Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    post.author.nickname,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                if (post.developer || post.author.developer) DevBadge("开发者")
                            }
                            Text(devTimeLabel(post.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                        }
                        if (post.body.isNotBlank()) {
                            Text(post.body, style = MaterialTheme.typography.bodyMedium)
                        }
                        if (post.images.isNotEmpty()) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.horizontalScroll(rememberScrollState()),
                            ) {
                                post.images.forEach { img ->
                                    DevRemoteImage(
                                        img = img,
                                        api = api,
                                        modifier = Modifier
                                            .size(120.dp)
                                            .clip(RoundedCornerShape(12.dp))
                                            .clickable { previewImageUrl = img.url },
                                    )
                                }
                            }
                        }
                        post.poll?.let { poll ->
                            Surface(
                                shape = RoundedCornerShape(12.dp),
                                color = MaterialTheme.colorScheme.surfaceContainer,
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    poll.options.forEach { opt ->
                                        val ratio = if (poll.total > 0) opt.votes.toFloat() / poll.total.toFloat() else 0f
                                        val picked = poll.yourVote == opt.id
                                        Column(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .clickable(enabled = !poll.closed && !voting) { onVote(opt.id) }
                                                .padding(vertical = 4.dp),
                                        ) {
                                            Row(
                                                Modifier.fillMaxWidth(),
                                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                            ) {
                                                Text(
                                                    (if (picked) "✓ " else "") + opt.label,
                                                    style = MaterialTheme.typography.bodySmall,
                                                    fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Normal,
                                                    maxLines = 2,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f),
                                                )
                                                Text(
                                                    "${opt.votes} 票",
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    maxLines = 1,
                                                )
                                            }
                                            LinearProgressIndicator(
                                                progress = { ratio },
                                                modifier = Modifier.fillMaxWidth().padding(top = 4.dp).height(6.dp).clip(RoundedCornerShape(4.dp)),
                                            )
                                        }
                                    }
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        if (voting) CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                                        Text(
                                            when {
                                                voting -> "正在提交投票…"
                                                poll.closed -> "投票已结束 · 共 ${poll.total} 票"
                                                else -> "点击选项参与投票 · 共 ${poll.total} 票"
                                            },
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            }
                        }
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
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(
                            Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    c.author.nickname,
                                    fontWeight = FontWeight.SemiBold,
                                    style = MaterialTheme.typography.bodySmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                if (c.developer) DevBadge("开发者")
                            }
                            Text(devTimeLabel(c.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                        }
                        if (c.body.isNotBlank()) {
                            Text(c.body, style = MaterialTheme.typography.bodyMedium)
                        }
                        if (c.images.isNotEmpty()) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.horizontalScroll(rememberScrollState()),
                            ) {
                                c.images.forEach { img ->
                                    DevRemoteImage(
                                        img = img,
                                        api = api,
                                        modifier = Modifier
                                            .size(96.dp)
                                            .clip(RoundedCornerShape(10.dp))
                                            .clickable { previewImageUrl = img.url },
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    DevImageLightbox(url = previewImageUrl, api = api, onDismiss = { previewImageUrl = null })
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
                        Row(
                            Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    r.nickname,
                                    fontWeight = FontWeight.SemiBold,
                                    style = MaterialTheme.typography.bodySmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                if (r.developer) DevBadge("开发者")
                            }
                            Text(devTimeLabel(r.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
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
    onOpenPost: (String) -> Unit,
    onOpenFeedback: (String) -> Unit,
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
                val canNavigate = n.postId != null || n.feedbackId != null
                Card(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = canNavigate) {
                            when {
                                n.postId != null -> onOpenPost(n.postId)
                                n.feedbackId != null -> onOpenFeedback(n.feedbackId)
                            }
                        },
                    border = if (!n.read) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)) else null,
                ) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(
                            Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                n.actorNickname ?: "社区成员",
                                fontWeight = FontWeight.SemiBold,
                                style = MaterialTheme.typography.bodySmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            Text(devTimeLabel(n.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                        }
                        Text(n.preview.ifBlank { n.kind }, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        }
    }
}

@Composable
private fun DeveloperDeletePostDialog(
    post: CommunityPost?,
    deleting: Boolean,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    if (post == null) return
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("删除帖子") },
        text = { Text("确认删除这条帖子吗？删除后将不再公开显示。") },
        confirmButton = {
            TextButton(enabled = !deleting, onClick = onConfirm) {
                Text(if (deleting) "删除中…" else "确认删除", color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = {
            TextButton(enabled = !deleting, onClick = onDismiss) {
                Text("取消")
            }
        },
    )
}

@Composable
private fun DevRemoteImage(
    img: CommunityImage,
    api: NativeCommunityClient,
    modifier: Modifier = Modifier,
) {
    var bmp by remember(img.url) { mutableStateOf<ImageBitmap?>(null) }
    var failed by remember(img.url) { mutableStateOf(false) }
    LaunchedEffect(img.url) {
        if (bmp == null) {
            failed = false
            val bytes = api.downloadMediaBytes(img.url)
            val decoded = if (bytes != null) {
                withContext(Dispatchers.IO) { decodeSampledDevBytes(bytes, maxDim = 960) }
            } else {
                null
            }
            if (decoded != null) bmp = decoded else failed = true
        }
    }
    Box(
        modifier = modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh),
        contentAlignment = Alignment.Center,
    ) {
        val loaded = bmp
        when {
            loaded != null -> Image(loaded, contentDescription = "附图", contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            failed -> Icon(Icons.Outlined.ErrorOutline, contentDescription = "加载失败", tint = MaterialTheme.colorScheme.onSurfaceVariant)
            else -> CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
        }
    }
}

@Composable
private fun DevImageLightbox(
    url: String?,
    api: NativeCommunityClient,
    onDismiss: () -> Unit,
) {
    if (url == null) return
    var bmp by remember(url) { mutableStateOf<ImageBitmap?>(null) }
    var failed by remember(url) { mutableStateOf(false) }
    LaunchedEffect(url) {
        failed = false
        bmp = null
        val bytes = api.downloadMediaBytes(url)
        val decoded = if (bytes != null) {
            withContext(Dispatchers.IO) { decodeSampledDevBytes(bytes, maxDim = 1920) }
        } else {
            null
        }
        if (decoded != null) bmp = decoded else failed = true
    }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Box(
            modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.92f)).clickable(onClick = onDismiss),
            contentAlignment = Alignment.Center,
        ) {
            val loaded = bmp
            when {
                loaded != null -> Image(loaded, contentDescription = "大图预览", contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize().padding(16.dp))
                failed -> Text("图片加载失败，轻触关闭", style = MaterialTheme.typography.bodyMedium, color = Color.White)
                else -> CircularProgressIndicator(color = Color.White)
            }
        }
    }
}

private fun decodeSampledDevBytes(bytes: ByteArray, maxDim: Int): ImageBitmap? = runCatching {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return@runCatching null
    var sample = 1
    while (bounds.outWidth / sample > maxDim || bounds.outHeight / sample > maxDim) sample *= 2
    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.asImageBitmap()
}.getOrNull()

@Composable
private fun DeveloperTabEmptyState(
    icon: ImageVector,
    title: String,
    subtitle: String,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 24.dp, vertical = 48.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(36.dp),
        )
        Text(
            text = title,
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = subtitle,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun decodeSampledDevPreview(
    context: android.content.Context,
    uri: Uri,
    maxDim: Int,
): ImageBitmap? = runCatching {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
    var sample = 1
    if (bounds.outWidth > 0 && bounds.outHeight > 0) {
        while (bounds.outWidth / sample > maxDim || bounds.outHeight / sample > maxDim) {
            sample *= 2
        }
    }
    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
    context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }?.asImageBitmap()
}.getOrNull()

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

// =========================================================================
// Tab 6: 版本策略管理
// =========================================================================
private val POLICY_PLATFORM_OPTIONS = listOf(
    "all" to "全平台",
    "android" to "Android",
    "windows" to "Windows",
)

private val POLICY_LEVEL_OPTIONS = listOf(
    "optional" to "可选更新",
    "warn" to "风险提醒",
    "restrict" to "功能受限",
    "block" to "停服阻断",
    "retire" to "彻底退役",
)

private fun policyLevelLabel(level: String): String =
    POLICY_LEVEL_OPTIONS.firstOrNull { it.first == level.lowercase() }?.second ?: level

private fun policyPlatformLabel(platform: String): String =
    POLICY_PLATFORM_OPTIONS.firstOrNull { it.first == platform.lowercase() }?.second ?: platform

@Composable
private fun DeveloperVersionPoliciesTab(
    globalKillSwitch: Boolean,
    killSwitchUpdating: Boolean,
    items: List<AdminVersionPolicyItem>,
    loading: Boolean,
    simPlatform: String,
    simVersion: String,
    simSeed: String,
    simLoading: Boolean,
    simResult: AdminVersionPolicySimulateResult?,
    simError: String?,
    onSimPlatformChange: (String) -> Unit,
    onSimVersionChange: (String) -> Unit,
    onSimSeedChange: (String) -> Unit,
    onRunSimulate: () -> Unit,
    onToggleKillSwitch: (Boolean) -> Unit,
    onToggleEnabled: (AdminVersionPolicyItem) -> Unit,
    onEdit: (AdminVersionPolicyItem) -> Unit,
    onDeleteRequest: (AdminVersionPolicyItem) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 88.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(
                    containerColor = if (globalKillSwitch) {
                        MaterialTheme.colorScheme.errorContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerLow
                    },
                ),
                border = if (globalKillSwitch) {
                    BorderStroke(1.dp, MaterialTheme.colorScheme.error)
                } else {
                    null
                },
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            "全局一键放行（紧急回滚开关）",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = if (globalKillSwitch) {
                                MaterialTheme.colorScheme.onErrorContainer
                            } else {
                                MaterialTheme.colorScheme.onSurface
                            },
                        )
                        Text(
                            if (globalKillSwitch) {
                                "已开启：所有客户端实时放行（返回 ok · TTL 300s），用于紧急回滚误伤规则。"
                            } else {
                                "未开启：客户端按下方已启用策略规则匹配执行；误拦截时可一键秒级放行。"
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = if (globalKillSwitch) {
                                MaterialTheme.colorScheme.onErrorContainer
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                        )
                    }
                    Switch(
                        checked = globalKillSwitch,
                        enabled = !killSwitchUpdating,
                        onCheckedChange = onToggleKillSwitch,
                    )
                }
            }
        }

        item {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(
                        "模拟试跑",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                    ) {
                        POLICY_PLATFORM_OPTIONS.forEach { (key, label) ->
                            FilterChip(
                                selected = simPlatform == key,
                                onClick = { onSimPlatformChange(key) },
                                label = { Text(label) },
                            )
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        OutlinedTextField(
                            value = simVersion,
                            onValueChange = onSimVersionChange,
                            modifier = Modifier.weight(1f),
                            label = { Text("版本号（SemVer）") },
                            placeholder = { Text("例如 2.7.50") },
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = simSeed,
                            onValueChange = onSimSeedChange,
                            modifier = Modifier.weight(0.8f),
                            label = { Text("Seed（可选）") },
                            placeholder = { Text("灰度分桶") },
                            singleLine = true,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Button(
                            enabled = !simLoading && simVersion.isNotBlank(),
                            onClick = onRunSimulate,
                        ) {
                            Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(4.dp))
                            Text(if (simLoading) "试跑中…" else "模拟试跑")
                        }
                    }
                    if (!simError.isNullOrBlank()) {
                        Text(
                            simError,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                    simResult?.let { res ->
                        Surface(
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            shape = RoundedCornerShape(10.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(
                                modifier = Modifier.padding(10.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Text(
                                    "命中规则：${res.matchedRuleId ?: "无命中（默认放行）"} · 裁决：${res.verdict.status.wireName}（${policyLevelLabel(res.verdict.status.wireName)}）· TTL ${res.verdict.ttlSeconds}s",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.SemiBold,
                                )
                                if (res.verdict.targetVersion.isNotBlank()) {
                                    Text(
                                        "目标版本：${res.verdict.targetVersion}",
                                        style = MaterialTheme.typography.bodySmall,
                                    )
                                }
                                if (res.verdict.title.isNotBlank() || res.verdict.message.isNotBlank()) {
                                    Text(
                                        "${res.verdict.displayTitle()}：${res.verdict.displayMessage()}",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        if (loading && items.isEmpty()) {
            item {
                Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator()
                }
            }
        } else if (!loading && items.isEmpty()) {
            item {
                DeveloperTabEmptyState(
                    icon = Icons.Outlined.Security,
                    title = "暂无版本策略规则",
                    subtitle = "点击右下角 + 新建一条版本策略规则",
                )
            }
        }

        items(items, key = { it.id }) { policy ->
            val severe = policy.level == "block" || policy.level == "retire" || policy.level == "restrict"
            val rangeText = buildString {
                val min = policy.minVersion.ifBlank { "0.0.0" }
                val max = policy.maxVersion.ifBlank { "不限" }
                append("$min ~ $max")
            }
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier.horizontalScroll(rememberScrollState()),
                            ) {
                                DevBadge(policyPlatformLabel(policy.platform))
                                DevBadge(
                                    "${policy.level} · ${policyLevelLabel(policy.level)}",
                                    error = severe,
                                )
                                DevBadge("灰度 ${policy.rolloutPercent}%")
                                if (policy.withdrawAssets) {
                                    DevBadge("已标撤包", error = true)
                                }
                            }
                            Text(
                                "区间：$rangeText · 优先级 ${policy.priority}",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                            )
                        }
                        Switch(
                            checked = policy.enabled,
                            onCheckedChange = { onToggleEnabled(policy) },
                        )
                    }

                    Text(
                        "ID：${policy.id}" + if (policy.targetVersion.isNotBlank()) " · 目标：${policy.targetVersion}" else "",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    if (policy.effectiveAt > 0L) {
                        val effectiveLabel = SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault())
                            .format(Date(policy.effectiveAt))
                        Text(
                            "生效时间：$effectiveLabel (${policy.effectiveAt})",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    if (policy.title.isNotBlank() || policy.message.isNotBlank()) {
                        Text(
                            "${policy.title.ifBlank { "默认标题" }}：${policy.message.ifBlank { "默认等级文案" }}",
                            style = MaterialTheme.typography.bodySmall,
                            maxLines = 3,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (policy.internalNote.isNotBlank()) {
                        Surface(
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            shape = RoundedCornerShape(8.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                "内部备注：${policy.internalNote}",
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                    ) {
                        TextButton(onClick = { onEdit(policy) }) {
                            Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("编辑")
                        }
                        TextButton(onClick = { onDeleteRequest(policy) }) {
                            Icon(
                                Icons.Outlined.DeleteOutline,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                                tint = MaterialTheme.colorScheme.error,
                            )
                            Spacer(Modifier.width(4.dp))
                            Text("删除", color = MaterialTheme.colorScheme.error)
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeveloperVersionPolicyEditorDialog(
    initial: AdminVersionPolicyItem?,
    saving: Boolean,
    onDismiss: () -> Unit,
    onSave: (AdminVersionPolicyItem) -> Unit,
) {
    val isEdit = initial != null
    var id by remember(initial) { mutableStateOf(initial?.id.orEmpty()) }
    var enabled by remember(initial) { mutableStateOf(initial?.enabled ?: true) }
    var platform by remember(initial) { mutableStateOf(initial?.platform ?: "android") }
    var level by remember(initial) { mutableStateOf(initial?.level ?: "warn") }
    var minVersion by remember(initial) { mutableStateOf(initial?.minVersion.orEmpty()) }
    var maxVersion by remember(initial) { mutableStateOf(initial?.maxVersion.orEmpty()) }
    var targetVersion by remember(initial) { mutableStateOf(initial?.targetVersion.orEmpty()) }
    var rolloutText by remember(initial) { mutableStateOf((initial?.rolloutPercent ?: 100).toString()) }
    var priorityText by remember(initial) { mutableStateOf((initial?.priority ?: 100).toString()) }
    var effectiveAtText by remember(initial) { mutableStateOf((initial?.effectiveAt ?: 0L).toString()) }
    var withdrawAssets by remember(initial) { mutableStateOf(initial?.withdrawAssets ?: false) }
    var title by remember(initial) { mutableStateOf(initial?.title.orEmpty()) }
    var message by remember(initial) { mutableStateOf(initial?.message.orEmpty()) }
    var downloadUrl by remember(initial) { mutableStateOf(initial?.downloadUrl.orEmpty()) }
    var internalNote by remember(initial) { mutableStateOf(initial?.internalNote.orEmpty()) }
    var validationError by remember { mutableStateOf<String?>(null) }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 24.dp),
            shape = RoundedCornerShape(24.dp),
            color = MaterialTheme.colorScheme.surfaceContainerLow,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    if (isEdit) "编辑版本策略" else "新建版本策略",
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )

                Column(
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedTextField(
                        value = id,
                        onValueChange = { if (!isEdit) id = it },
                        enabled = !isEdit,
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("策略 ID（新建留空自动生成）") },
                        singleLine = true,
                    )

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("启用该规则", modifier = Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                        Switch(checked = enabled, onCheckedChange = { enabled = it })
                    }

                    Text("目标平台", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        POLICY_PLATFORM_OPTIONS.forEach { (key, label) ->
                            FilterChip(
                                selected = platform == key,
                                onClick = { platform = key },
                                label = { Text(label) },
                            )
                        }
                    }

                    Text("裁决等级", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        POLICY_LEVEL_OPTIONS.forEach { (key, label) ->
                            FilterChip(
                                selected = level == key,
                                onClick = { level = key },
                                label = { Text("$key · $label") },
                            )
                        }
                    }

                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = minVersion,
                            onValueChange = { minVersion = it },
                            modifier = Modifier.weight(1f),
                            label = { Text("最低版本（含）") },
                            placeholder = { Text("如 2.0.0") },
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = maxVersion,
                            onValueChange = { maxVersion = it },
                            modifier = Modifier.weight(1f),
                            label = { Text("最高版本（含）") },
                            placeholder = { Text("如 2.7.50") },
                            singleLine = true,
                        )
                    }

                    OutlinedTextField(
                        value = targetVersion,
                        onValueChange = { targetVersion = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("建议升级目标版本（可选）") },
                        placeholder = { Text("如 2.8.0") },
                        singleLine = true,
                    )

                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = rolloutText,
                            onValueChange = { rolloutText = it },
                            modifier = Modifier.weight(1f),
                            label = { Text("灰度比例（0-100）") },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = priorityText,
                            onValueChange = { priorityText = it },
                            modifier = Modifier.weight(1f),
                            label = { Text("优先级（越大越优先）") },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                            singleLine = true,
                        )
                    }

                    OutlinedTextField(
                        value = effectiveAtText,
                        onValueChange = { effectiveAtText = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("生效时间戳（毫秒，0=立即）") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        singleLine = true,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        AssistChip(onClick = { effectiveAtText = "0" }, label = { Text("立即生效 (0)") })
                        AssistChip(
                            onClick = { effectiveAtText = System.currentTimeMillis().toString() },
                            label = { Text("填入当前毫秒") },
                        )
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text("撤包标记（withdraw_assets）", style = MaterialTheme.typography.bodyMedium)
                            Text(
                                "仅作后台标记与发布流水联动，不对外暴露",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Switch(checked = withdrawAssets, onCheckedChange = { withdrawAssets = it })
                    }

                    OutlinedTextField(
                        value = title,
                        onValueChange = { title = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("对外提示标题（留空用默认安全标题）") },
                        singleLine = true,
                    )
                    OutlinedTextField(
                        value = message,
                        onValueChange = { message = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("对外提示正文（留空用等级默认文案）") },
                        minLines = 2,
                        maxLines = 4,
                    )
                    OutlinedTextField(
                        value = downloadUrl,
                        onValueChange = { downloadUrl = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("升级下载页（https://，可选）") },
                        placeholder = { Text("https://yunget.yunl.us.ci/download/") },
                        singleLine = true,
                    )
                    OutlinedTextField(
                        value = internalNote,
                        onValueChange = { internalNote = it },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("内部备注（仅后台可见，绝不下发客户端）") },
                        minLines = 2,
                        maxLines = 4,
                    )
                }

                if (!validationError.isNullOrBlank()) {
                    Text(
                        validationError.orEmpty(),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TextButton(enabled = !saving, onClick = onDismiss) { Text("取消") }
                    Spacer(Modifier.width(8.dp))
                    Button(
                        enabled = !saving,
                        onClick = {
                            val rollout = rolloutText.trim().toIntOrNull()
                            val priority = priorityText.trim().toIntOrNull()
                            val effectiveAt = effectiveAtText.trim().ifBlank { "0" }.toLongOrNull()
                            when {
                                rollout == null || rollout !in 0..100 ->
                                    validationError = "灰度比例必须为 0 到 100 的整数"
                                priority == null || priority !in -10000..10000 ->
                                    validationError = "优先级必须为 -10000 到 10000 的整数"
                                effectiveAt == null || effectiveAt < 0L ->
                                    validationError = "生效时间戳必须为非负整数"
                                else -> {
                                    validationError = null
                                    onSave(
                                        AdminVersionPolicyItem(
                                            id = id.trim(),
                                            enabled = enabled,
                                            platform = platform,
                                            minVersion = minVersion.trim(),
                                            maxVersion = maxVersion.trim(),
                                            level = level,
                                            effectiveAt = effectiveAt,
                                            rolloutPercent = rollout,
                                            withdrawAssets = withdrawAssets,
                                            targetVersion = targetVersion.trim(),
                                            title = title.trim(),
                                            message = message.trim(),
                                            downloadUrl = downloadUrl.trim(),
                                            internalNote = internalNote.trim(),
                                            priority = priority,
                                        ),
                                    )
                                }
                            }
                        },
                    ) {
                        Text(if (saving) "保存中…" else "保存策略")
                    }
                }
            }
        }
    }
}
