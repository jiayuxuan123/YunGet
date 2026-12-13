package com.yunget.app.ui.screens

import android.graphics.BitmapFactory
import android.net.Uri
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.outlined.BugReport
import androidx.compose.material.icons.outlined.Campaign
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Create
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.HelpOutline
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Lightbulb
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Poll
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Verified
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
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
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
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yunget.app.data.community.CommunityChatMessage
import com.yunget.app.data.community.CommunityComment
import com.yunget.app.data.community.CommunityFeedbackItem
import com.yunget.app.data.community.CommunityFeedbackReply
import com.yunget.app.data.community.CommunityImage
import com.yunget.app.data.community.CommunityInbox
import com.yunget.app.data.community.CommunityPost
import com.yunget.app.data.community.CommunitySession
import com.yunget.app.data.community.NativeCommunityClient
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.components.YunGetLoading
import com.yunget.app.ui.rememberGlobalSnackbarHostState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private data class CategorySpec(
    val key: String,
    val label: String,
    val icon: ImageVector,
    val hint: String,
)

private val postCategories = listOf(
    CategorySpec("discussion", "讨论", Icons.Outlined.Forum, "分享使用体验、高速配置心得或日常交流…"),
    CategorySpec("bug", "报错", Icons.Outlined.BugReport, "描述遇到的报错信息、使用的网盘与版本，欢迎附上截图…"),
    CategorySpec("idea", "建议", Icons.Outlined.Lightbulb, "希望云取新增哪些实用功能或界面改进？"),
    CategorySpec("question", "提问", Icons.Outlined.HelpOutline, "写下你遇到的使用疑问，大家和开发者会来帮忙…"),
)

private val feedbackCategories = listOf(
    CategorySpec("bug", "问题报错", Icons.Outlined.BugReport, "请尽量说明网盘名称、具体现象与触发步骤…"),
    CategorySpec("idea", "功能建议", Icons.Outlined.Lightbulb, "描述你想增加的功能与使用场景…"),
    CategorySpec("question", "使用咨询", Icons.Outlined.HelpOutline, "描述需要解答的问题…"),
)

private fun categoryLabel(raw: String): String = when (raw) {
    "bug" -> "报错"
    "idea" -> "建议"
    "question" -> "提问"
    "discussion" -> "讨论"
    else -> raw
}

private fun statusLabel(raw: String): String? = when (raw) {
    "resolved" -> "已解决"
    "working" -> "处理中"
    "planned" -> "已规划"
    "closed" -> "已关闭"
    else -> null
}

private fun formatCommunityTime(epochSec: Long): String {
    if (epochSec <= 0L) return ""
    val now = System.currentTimeMillis() / 1000L
    val diff = now - epochSec
    return when {
        diff < 60 -> "刚刚"
        diff < 3600 -> "${diff / 60} 分钟前"
        diff < 86400 -> "${diff / 3600} 小时前"
        diff < 7 * 86400 -> "${diff / 86400} 天前"
        else -> SimpleDateFormat("MM-dd HH:mm", Locale.CHINA).format(Date(epochSec * 1000L))
    }
}

private data class PickedLocalImage(
    val uri: Uri,
    val preview: ImageBitmap?,
    val uploadedId: String? = null,
)

private sealed interface CommunityDeleteTarget {
    data class Post(val post: CommunityPost) : CommunityDeleteTarget
    data class Comment(val postId: String, val comment: CommunityComment) : CommunityDeleteTarget
    data class Feedback(val feedback: CommunityFeedbackItem) : CommunityDeleteTarget
}

private sealed interface CommunitySubPage {
    data object None : CommunitySubPage
    data object ComposePost : CommunitySubPage
    data object ComposeFeedback : CommunitySubPage
    data object Notifications : CommunitySubPage
}

/**
 * 原生 Material 3 社区页面：直接对接 Cloudflare Worker JSON API，
 * 具备沉浸式发帖（支持选图上传 + 投票）、沉浸式反馈、带图评论、全屏通知中心（同步消除未读公告与互动通知）。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NativeCommunityScreen(
    openNotificationsInitially: Boolean = false,
    openQuizInitially: Boolean = false,
    onOpenFaq: (() -> Unit)? = null,
    onBack: () -> Unit,
    onOpenWebFallback: () -> Unit,
    onUnreadChanged: () -> Unit = {},
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current
    val api = remember(context) { NativeCommunityClient(context) }
    val settings = remember(context) { com.yunget.app.data.prefs.SettingsRepository(context) }

    var selectedTab by remember { mutableIntStateOf(0) } // 0=动态, 1=反馈, 2=聊天
    var subPage by remember {
        mutableStateOf<CommunitySubPage>(
            if (openNotificationsInitially) CommunitySubPage.Notifications else CommunitySubPage.None,
        )
    }
    var session by remember { mutableStateOf<CommunitySession?>(null) }
    var inbox by remember { mutableStateOf<CommunityInbox?>(null) }
    var inboxLoading by remember { mutableStateOf(false) }
    var menuOpen by remember { mutableStateOf(false) }

    // 动态列表
    var selectedCategory by remember { mutableStateOf<String?>(null) }
    var posts by remember { mutableStateOf<List<CommunityPost>>(emptyList()) }
    var nextCursor by remember { mutableStateOf<String?>(null) }
    var postsLoading by remember { mutableStateOf(true) }
    var postsError by remember { mutableStateOf<String?>(null) }
    var loadingMore by remember { mutableStateOf(false) }
    var postReload by remember { mutableIntStateOf(0) }

    // 帖子详情
    var activePost by remember { mutableStateOf<CommunityPost?>(null) }
    var postComments by remember { mutableStateOf<List<CommunityComment>>(emptyList()) }
    var commentsLoading by remember { mutableStateOf(false) }
    var replyTarget by remember { mutableStateOf<CommunityComment?>(null) }
    var commentDraft by remember { mutableStateOf("") }
    var commentSubmitting by remember { mutableStateOf(false) }
    val commentImages = remember { mutableStateListOf<PickedLocalImage>() }

    // 反馈列表与详情
    var feedbacks by remember { mutableStateOf<List<CommunityFeedbackItem>>(emptyList()) }
    var feedbackLoading by remember { mutableStateOf(false) }
    var feedbackError by remember { mutableStateOf<String?>(null) }
    var activeFeedback by remember { mutableStateOf<CommunityFeedbackItem?>(null) }
    var feedbackReplies by remember { mutableStateOf<List<CommunityFeedbackReply>>(emptyList()) }
    var feedbackReplyDraft by remember { mutableStateOf("") }
    var feedbackReplyBusy by remember { mutableStateOf(false) }

    // 聊天室
    var chatMessages by remember { mutableStateOf<List<CommunityChatMessage>>(emptyList()) }
    var chatLoading by remember { mutableStateOf(false) }
    var chatDraft by remember { mutableStateOf("") }
    var chatSending by remember { mutableStateOf(false) }

    // 弹窗状态
    var showIdentityDialog by remember { mutableStateOf(false) }
    var faqQuizPassed by remember { mutableStateOf(settings.faqQuizPassed) }
    var pendingGatedAction by remember { mutableStateOf<CommunitySubPage?>(null) }
    var quizContinueTarget by remember { mutableStateOf<CommunitySubPage?>(null) }
    var showFaqQuizDialog by remember { mutableStateOf(false) }
    var showSearchBar by remember { mutableStateOf(false) }
    var searchQuery by remember { mutableStateOf("") }
    var previewImageUrl by remember { mutableStateOf<String?>(null) }
    var votingPostIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var deleteTarget by remember { mutableStateOf<CommunityDeleteTarget?>(null) }
    var deletingTarget by remember { mutableStateOf(false) }

    // 图片内存缓存（LRU 容量与字节上限，避免长列表/大图预览 OOM）
    val imageCache = remember { BoundedCommunityImageCache() }

    fun cleanupUnusedImages(ids: List<String>) {
        val valid = ids.filter { it.isNotBlank() }
        if (valid.isEmpty()) return
        scope.launch {
            withContext(NonCancellable) {
                valid.forEach { api.deleteUnusedImage(it) }
            }
        }
    }

    fun ensureSignedIn(onReady: () -> Unit) {
        if (session?.uid != null) onReady()
        else {
            SnackbarController.show("请先设置社区昵称")
            showIdentityDialog = true
        }
    }

    fun voteOnPost(post: CommunityPost, optId: String) {
        ensureSignedIn {
            if (post.id in votingPostIds) return@ensureSignedIn
            votingPostIds = votingPostIds + post.id
            scope.launch {
                runCatching { api.votePoll(post.id, optId) }
                    .onSuccess { updated ->
                        if (activePost?.id == updated.id) activePost = updated
                        posts = posts.map { if (it.id == updated.id) updated else it }
                        SnackbarController.show("投票已记录")
                    }
                    .onFailure { SnackbarController.show(it.message ?: "投票失败") }
                votingPostIds = votingPostIds - post.id
            }
        }
    }

    fun confirmDeleteTarget() {
        val target = deleteTarget ?: return
        if (deletingTarget) return
        deletingTarget = true
        scope.launch {
            when (target) {
                is CommunityDeleteTarget.Post -> {
                    runCatching { api.deleteMyPost(target.post.id) }
                        .onSuccess {
                            posts = posts.filterNot { it.id == target.post.id }
                            if (activePost?.id == target.post.id) activePost = null
                            deleteTarget = null
                            SnackbarController.show("动态已删除")
                        }
                        .onFailure { SnackbarController.show(it.message ?: "删除失败") }
                }
                is CommunityDeleteTarget.Comment -> {
                    runCatching { api.deleteMyComment(target.postId, target.comment.id) }
                        .onSuccess {
                            postComments = postComments.filterNot { it.id == target.comment.id }
                            if (activePost?.id == target.postId) {
                                activePost = activePost?.let { it.copy(commentCount = (it.commentCount - 1).coerceAtLeast(0)) }
                            }
                            posts = posts.map {
                                if (it.id == target.postId) it.copy(commentCount = (it.commentCount - 1).coerceAtLeast(0)) else it
                            }
                            deleteTarget = null
                            SnackbarController.show("评论已删除")
                        }
                        .onFailure { SnackbarController.show(it.message ?: "删除失败") }
                }
                is CommunityDeleteTarget.Feedback -> {
                    runCatching { api.deleteMyFeedback(target.feedback.id) }
                        .onSuccess {
                            feedbacks = feedbacks.filterNot { it.id == target.feedback.id }
                            if (activeFeedback?.id == target.feedback.id) activeFeedback = null
                            deleteTarget = null
                            SnackbarController.show("反馈已删除")
                        }
                        .onFailure { SnackbarController.show(it.message ?: "删除失败") }
                }
            }
            deletingTarget = false
        }
    }

    val commentImagePicker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        val remain = (2 - commentImages.size).coerceAtLeast(0)
        if (remain <= 0) {
            SnackbarController.show("评论最多附带 2 张图片")
            return@rememberLauncherForActivityResult
        }
        scope.launch {
            val loaded = withContext(Dispatchers.IO) {
                uris.take(remain).map { uri -> PickedLocalImage(uri, decodeSmallPreview(context, uri)) }
            }
            commentImages.addAll(loaded)
        }
    }

    fun refreshInbox() {
        scope.launch {
            inboxLoading = true
            runCatching { api.fetchInbox() }.onSuccess { inbox = it }
            inboxLoading = false
        }
    }

    LaunchedEffect(Unit) {
        runCatching { api.fetchSession() }.onSuccess { s ->
            session = s
            if (s.faqQuizPassed) {
                faqQuizPassed = true
                settings.faqQuizPassed = true
            }
            if (s.uid != null) {
                runCatching { api.fetchInbox() }.onSuccess { inbox = it }
            }
            if (openQuizInitially) {
                if (s.uid != null) {
                    showFaqQuizDialog = true
                } else {
                    SnackbarController.show("请先设置社区昵称，再参加常见问题答题认证")
                    showIdentityDialog = true
                }
            }
        }
    }

    LaunchedEffect(selectedCategory, postReload) {
        postsLoading = true
        postsError = null
        runCatching { api.fetchPosts(category = selectedCategory, cursor = null, limit = 25) }
            .onSuccess { (items, next) ->
                posts = items
                nextCursor = next
            }
            .onFailure { postsError = it.message ?: "加载动态失败" }
        postsLoading = false
    }

    LaunchedEffect(selectedTab) {
        if (selectedTab == 1 && feedbacks.isEmpty()) {
            feedbackLoading = true
            feedbackError = null
            runCatching { api.fetchFeedback(0) }
                .onSuccess { feedbacks = it }
                .onFailure { feedbackError = it.message ?: "加载反馈失败" }
            feedbackLoading = false
        } else if (selectedTab == 2 && chatMessages.isEmpty()) {
            chatLoading = true
            runCatching { api.fetchChat(0) }.onSuccess { chatMessages = it }
            chatLoading = false
        }
    }

    LaunchedEffect(subPage) {
        if (subPage == CommunitySubPage.Notifications && session?.uid != null) {
            refreshInbox()
        }
    }

    LaunchedEffect(activePost?.id) {
        val target = activePost ?: return@LaunchedEffect
        commentsLoading = true
        replyTarget = null
        commentDraft = ""
        cleanupUnusedImages(commentImages.mapNotNull { it.uploadedId })
        commentImages.clear()
        val postDeferred = async { runCatching { api.fetchPostById(target.id) } }
        val commentsDeferred = async { runCatching { api.fetchComments(target.id) } }
        postDeferred.await().onSuccess { refreshed ->
            if (activePost?.id == refreshed.id) activePost = refreshed
            posts = posts.map { if (it.id == refreshed.id) refreshed else it }
        }
        commentsDeferred.await()
            .onSuccess { postComments = it }
            .onFailure { SnackbarController.show(it.message ?: "加载评论失败") }
        commentsLoading = false
    }

    LaunchedEffect(activeFeedback?.id) {
        val target = activeFeedback ?: return@LaunchedEffect
        feedbackReplyDraft = ""
        runCatching { api.fetchFeedbackDetail(target.id) }
            .onSuccess { (item, replies) ->
                activeFeedback = item
                feedbackReplies = replies
            }
    }

    BackHandler {
        when {
            previewImageUrl != null -> previewImageUrl = null
            subPage != CommunitySubPage.None -> subPage = CommunitySubPage.None
            activePost != null -> {
                cleanupUnusedImages(commentImages.mapNotNull { it.uploadedId })
                commentImages.clear()
                activePost = null
            }
            activeFeedback != null -> activeFeedback = null
            else -> {
                onUnreadChanged()
                onBack()
            }
        }
    }

    // =========================================================================
    // 1. 沉浸式全屏「发布动态」页（支持分类卡片 + 多图上传 + 投票编辑器）
    // =========================================================================
    if (subPage == CommunitySubPage.ComposePost) {
        CommunityPostComposerPage(
            api = api,
            onCancel = { subPage = CommunitySubPage.None },
            onCleanupUnusedImages = ::cleanupUnusedImages,
            onPublished = {
                subPage = CommunitySubPage.None
                selectedCategory = null
                postReload++
            },
            modifier = modifier,
        )
        return
    }

    // =========================================================================
    // 2. 沉浸式全屏「提交问题反馈」页
    // =========================================================================
    if (subPage == CommunitySubPage.ComposeFeedback) {
        CommunityFeedbackComposerPage(
            api = api,
            onCancel = { subPage = CommunitySubPage.None },
            onSubmitted = {
                subPage = CommunitySubPage.None
                selectedTab = 1
                scope.launch {
                    feedbackLoading = true
                    runCatching { api.fetchFeedback(0) }.onSuccess { feedbacks = it }
                    feedbackLoading = false
                }
            },
            modifier = modifier,
        )
        return
    }

    // =========================================================================
    // 3. 全屏「消息通知中心」（含未读官方公告 + 互动提醒 + 彻底清除未读）
    // =========================================================================
    if (subPage == CommunitySubPage.Notifications) {
        CommunityNotificationsPage(
            session = session,
            inbox = inbox,
            loading = inboxLoading,
            onBack = {
                subPage = CommunitySubPage.None
                onUnreadChanged()
            },
            onRefresh = ::refreshInbox,
            onSetupIdentity = { showIdentityDialog = true },
            onMarkAllRead = {
                val current = inbox ?: return@CommunityNotificationsPage
                scope.launch {
                    runCatching { api.markInboxRead(current) }
                        .onSuccess {
                            inbox = current.copy(
                                items = current.items.map { it.copy(read = true) },
                                announcements = emptyList(),
                                unread = 0,
                            )
                            onUnreadChanged()
                            SnackbarController.show("全部通知与公告已标为已读")
                        }
                        .onFailure { SnackbarController.show(it.message ?: "标记已读失败") }
                }
            },
            onOpenPost = { postId ->
                scope.launch {
                    runCatching { api.fetchPostById(postId) }
                        .onSuccess { p ->
                            subPage = CommunitySubPage.None
                            activePost = p
                        }
                        .onFailure { SnackbarController.show(it.message ?: "无法打开该帖子") }
                }
            },
            onOpenFeedback = { fbId ->
                scope.launch {
                    runCatching { api.fetchFeedbackDetail(fbId) }
                        .onSuccess { (item, replies) ->
                            subPage = CommunitySubPage.None
                            activeFeedback = item
                            feedbackReplies = replies
                        }
                        .onFailure { SnackbarController.show(it.message ?: "无法打开该反馈") }
                }
            },
            modifier = modifier,
        )
        if (showIdentityDialog) {
            CommunityIdentityDialog(
                session = session,
                api = api,
                onDismiss = { showIdentityDialog = false },
                onUpdated = { s ->
                    session = s
                    refreshInbox()
                    onUnreadChanged()
                },
                onCopyCode = { code ->
                    clipboard.setText(AnnotatedString(code))
                    SnackbarController.show("找回码已复制，请妥善保存")
                },
            )
        }
        return
    }

    // =========================================================================
    // 4. 帖子详情全屏视图（支持选图发图评论 + 楼层回复）
    // =========================================================================
    val detailPost = activePost
    if (detailPost != null) {
        Scaffold(
            modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).imePadding(),
            snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
            containerColor = MaterialTheme.colorScheme.background,
            topBar = {
                TopAppBar(
                    title = { Text("帖子详情") },
                    navigationIcon = {
                        IconButton(onClick = {
                            cleanupUnusedImages(commentImages.mapNotNull { it.uploadedId })
                            commentImages.clear()
                            activePost = null
                        }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                        }
                    },
                    actions = {
                        if (detailPost.mine) {
                            IconButton(onClick = { deleteTarget = CommunityDeleteTarget.Post(detailPost) }) {
                                Icon(Icons.Outlined.DeleteOutline, contentDescription = "删除动态", tint = MaterialTheme.colorScheme.error)
                            }
                        }
                        IconButton(onClick = {
                            scope.launch {
                                commentsLoading = true
                                val postDeferred = async { runCatching { api.fetchPostById(detailPost.id) } }
                                val commentsDeferred = async { runCatching { api.fetchComments(detailPost.id) } }
                                postDeferred.await().onSuccess { refreshed ->
                                    if (activePost?.id == refreshed.id) activePost = refreshed
                                    posts = posts.map { if (it.id == refreshed.id) refreshed else it }
                                }
                                commentsDeferred.await().onSuccess { postComments = it }
                                commentsLoading = false
                            }
                        }) { Icon(Icons.Outlined.Refresh, contentDescription = "刷新评论") }
                    },
                )
            },
            bottomBar = {
                if (!detailPost.locked) {
                    Surface(tonalElevation = 4.dp, shadowElevation = 6.dp) {
                        Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp)) {
                            replyTarget?.let { target ->
                                Surface(
                                    color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.6f),
                                    shape = RoundedCornerShape(10.dp),
                                    modifier = Modifier.fillMaxWidth().padding(bottom = 6.dp),
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        Text(
                                            "回复 @${target.author.nickname}",
                                            style = MaterialTheme.typography.labelMedium,
                                            color = MaterialTheme.colorScheme.onSecondaryContainer,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f),
                                        )
                                        IconButton(onClick = { replyTarget = null }, modifier = Modifier.size(22.dp)) {
                                            Icon(Icons.Filled.Close, contentDescription = "取消回复", modifier = Modifier.size(16.dp))
                                        }
                                    }
                                }
                            }
                            if (commentImages.isNotEmpty()) {
                                Row(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp),
                                ) {
                                    commentImages.forEachIndexed { idx, img ->
                                        PickedImageThumb(
                                            preview = img.preview,
                                            sizeDp = 56,
                                            onRemove = {
                                                val removed = commentImages.removeAt(idx)
                                                removed.uploadedId?.let { cleanupUnusedImages(listOf(it)) }
                                            },
                                        )
                                    }
                                }
                            }
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                IconButton(
                                    enabled = !commentSubmitting && commentImages.size < 2,
                                    onClick = { commentImagePicker.launch("image/*") },
                                ) {
                                    Icon(
                                        Icons.Outlined.Image,
                                        contentDescription = "添加评论图片",
                                        tint = if (commentImages.size < 2) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                OutlinedTextField(
                                    value = commentDraft,
                                    onValueChange = { commentDraft = it },
                                    placeholder = { Text(if (session?.uid != null) "写评论或附截图…" else "设置昵称后参与评论") },
                                    maxLines = 4,
                                    shape = RoundedCornerShape(22.dp),
                                    modifier = Modifier.weight(1f),
                                )
                                FilledTonalIconButton(
                                    enabled = (commentDraft.isNotBlank() || commentImages.isNotEmpty()) && !commentSubmitting,
                                    onClick = {
                                        ensureSignedIn {
                                            commentSubmitting = true
                                            scope.launch {
                                                runCatching {
                                                    val uploadedIds = mutableListOf<String>()
                                                    for (idx in commentImages.indices) {
                                                        val item = commentImages[idx]
                                                        val id = item.uploadedId ?: api.uploadImage(item.uri).id.also { newId ->
                                                            commentImages[idx] = item.copy(uploadedId = newId)
                                                        }
                                                        uploadedIds += id
                                                    }
                                                    api.createComment(detailPost.id, commentDraft, replyTarget?.id, uploadedIds)
                                                }.onSuccess {
                                                    commentDraft = ""
                                                    replyTarget = null
                                                    commentImages.clear()
                                                    SnackbarController.show("评论已发送")
                                                    val nextCount = (activePost?.commentCount ?: detailPost.commentCount) + 1
                                                    if (activePost?.id == detailPost.id) {
                                                        activePost = activePost?.copy(commentCount = nextCount)
                                                    }
                                                    posts = posts.map {
                                                        if (it.id == detailPost.id) it.copy(commentCount = nextCount) else it
                                                    }
                                                    runCatching { api.fetchComments(detailPost.id) }.onSuccess { postComments = it }
                                                }.onFailure { SnackbarController.show(it.message ?: "评论发送失败") }
                                                commentSubmitting = false
                                            }
                                        }
                                    },
                                ) {
                                    if (commentSubmitting) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                                    else Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                                }
                            }
                        }
                    }
                }
            },
        ) { inner ->
            LazyColumn(
                modifier = Modifier.fillMaxSize().padding(inner),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item {
                    PostCard(
                        post = detailPost,
                        api = api,
                        imageCache = imageCache,
                        voting = detailPost.id in votingPostIds,
                        onOpenDetail = {},
                        onPreviewImage = { previewImageUrl = it },
                        onToggleLike = { liked ->
                            ensureSignedIn {
                                scope.launch {
                                    runCatching { api.toggleLike(detailPost.id, liked) }
                                        .onSuccess { updated ->
                                            activePost = updated
                                            posts = posts.map { if (it.id == updated.id) updated else it }
                                        }
                                        .onFailure { SnackbarController.show(it.message ?: "点赞失败") }
                                }
                            }
                        },
                        onVote = { optId -> voteOnPost(detailPost, optId) },
                        onDelete = if (detailPost.mine) { { deleteTarget = CommunityDeleteTarget.Post(detailPost) } } else null,
                    )
                }
                item {
                    Text(
                        "全部评论（${postComments.size}）",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
                if (commentsLoading) {
                    item { Box(Modifier.fillMaxWidth().padding(20.dp), contentAlignment = Alignment.Center) { YunGetLoading() } }
                } else if (postComments.isEmpty()) {
                    item { Text("暂无评论，快来发表你的看法吧", color = MaterialTheme.colorScheme.onSurfaceVariant) }
                } else {
                    items(postComments, key = { it.id }) { comment ->
                        Card(
                            modifier = Modifier.fillMaxWidth().clickable { replyTarget = comment },
                            shape = RoundedCornerShape(16.dp),
                            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                        ) {
                            Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Row(
                                        modifier = Modifier.weight(1f),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        AuthorAvatar(comment.author.nickname, sizeDp = 24)
                                        Text(
                                            comment.author.nickname,
                                            fontWeight = FontWeight.SemiBold,
                                            style = MaterialTheme.typography.bodyMedium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false),
                                        )
                                        if (comment.developer || comment.author.developer) DeveloperBadge()
                                    }
                                    Text(
                                        formatCommunityTime(comment.createdAt),
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                    )
                                    if (comment.mine) {
                                        IconButton(
                                            onClick = { deleteTarget = CommunityDeleteTarget.Comment(detailPost.id, comment) },
                                            modifier = Modifier.size(24.dp),
                                        ) {
                                            Icon(
                                                Icons.Outlined.DeleteOutline,
                                                contentDescription = "删除评论",
                                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                                modifier = Modifier.size(16.dp),
                                            )
                                        }
                                    }
                                }
                                comment.parent?.let { p ->
                                    Surface(
                                        color = MaterialTheme.colorScheme.surfaceContainerHighest,
                                        shape = RoundedCornerShape(10.dp),
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Text(
                                            "回复 @${p.nickname}：${p.preview.orEmpty()}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                        )
                                    }
                                }
                                if (comment.body.isNotBlank()) {
                                    Text(comment.body, style = MaterialTheme.typography.bodyMedium)
                                }
                                if (comment.images.isNotEmpty()) {
                                    CommunityImagesGrid(comment.images, api, imageCache) { previewImageUrl = it }
                                }
                            }
                        }
                    }
                }
            }
        }
        ImageLightbox(previewImageUrl, api, imageCache) { previewImageUrl = null }
        CommunityDeleteConfirmDialog(
            target = deleteTarget,
            deleting = deletingTarget,
            onDismiss = { if (!deletingTarget) deleteTarget = null },
            onConfirm = ::confirmDeleteTarget,
        )
        return
    }

    // =========================================================================
    // 5. 反馈详情全屏视图
    // =========================================================================
    val detailFb = activeFeedback
    if (detailFb != null) {
        Scaffold(
            modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).imePadding(),
            snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
            containerColor = MaterialTheme.colorScheme.background,
            topBar = {
                TopAppBar(
                    title = { Text("反馈详情") },
                    navigationIcon = {
                        IconButton(onClick = { activeFeedback = null }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                        }
                    },
                    actions = {
                        if (detailFb.mine) {
                            IconButton(onClick = { deleteTarget = CommunityDeleteTarget.Feedback(detailFb) }) {
                                Icon(Icons.Outlined.DeleteOutline, contentDescription = "删除反馈", tint = MaterialTheme.colorScheme.error)
                            }
                        }
                    },
                )
            },
            bottomBar = {
                Surface(tonalElevation = 4.dp) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedTextField(
                            value = feedbackReplyDraft,
                            onValueChange = { feedbackReplyDraft = it },
                            placeholder = { Text("补充说明或跟进回复…") },
                            maxLines = 3,
                            shape = RoundedCornerShape(22.dp),
                            modifier = Modifier.weight(1f),
                        )
                        FilledTonalIconButton(
                            enabled = feedbackReplyDraft.isNotBlank() && !feedbackReplyBusy,
                            onClick = {
                                ensureSignedIn {
                                    feedbackReplyBusy = true
                                    scope.launch {
                                        runCatching { api.replyFeedback(detailFb.id, feedbackReplyDraft) }
                                            .onSuccess {
                                                feedbackReplyDraft = ""
                                                SnackbarController.show("回复已提交")
                                                runCatching { api.fetchFeedbackDetail(detailFb.id) }
                                                    .onSuccess { (i, r) -> activeFeedback = i; feedbackReplies = r }
                                            }
                                            .onFailure { SnackbarController.show(it.message ?: "回复失败") }
                                        feedbackReplyBusy = false
                                    }
                                }
                            },
                        ) {
                            if (feedbackReplyBusy) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                            else Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                        }
                    }
                }
            },
        ) { inner ->
            LazyColumn(
                modifier = Modifier.fillMaxSize().padding(inner),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item {
                    Card(
                        shape = RoundedCornerShape(18.dp),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                    ) {
                        Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            @OptIn(ExperimentalLayoutApi::class)
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                TagPill(categoryLabel(detailFb.category), MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer)
                                statusLabel(detailFb.status)?.let {
                                    TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                                }
                                if (detailFb.appVersion.isNotBlank()) {
                                    TagPill("v${detailFb.appVersion}", MaterialTheme.colorScheme.surfaceContainerHigh, MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                            Text(detailFb.title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                            Text(detailFb.body, style = MaterialTheme.typography.bodyMedium)
                            Text(
                                "${detailFb.nickname} · ${formatCommunityTime(detailFb.createdAt)}",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
                item { Text("跟进回复（${feedbackReplies.size}）", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold) }
                items(feedbackReplies, key = { it.id }) { rep ->
                    Card(
                        shape = RoundedCornerShape(16.dp),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                    ) {
                        Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Row(
                                    modifier = Modifier.weight(1f),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    AuthorAvatar(rep.nickname, sizeDp = 24)
                                    Text(
                                        rep.nickname,
                                        fontWeight = FontWeight.SemiBold,
                                        style = MaterialTheme.typography.bodyMedium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false),
                                    )
                                    if (rep.developer) DeveloperBadge()
                                }
                                Text(
                                    formatCommunityTime(rep.createdAt),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                )
                            }
                            Text(rep.body, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            }
        }
        CommunityDeleteConfirmDialog(
            target = deleteTarget,
            deleting = deletingTarget,
            onDismiss = { if (!deletingTarget) deleteTarget = null },
            onConfirm = ::confirmDeleteTarget,
        )
        return
    }

    // =========================================================================
    // 6. 主社区页面（动态广场 / 问题反馈 / 聊天室）
    // =========================================================================
    val unreadCount = inbox?.unread ?: 0
    Scaffold(
        modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).imePadding(),
        snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            TopAppBar(
                title = { Text("云取社区", fontWeight = FontWeight.SemiBold) },
                navigationIcon = {
                    IconButton(onClick = { onUnreadChanged(); onBack() }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    if (selectedTab == 0 || selectedTab == 1) {
                        IconButton(onClick = {
                            showSearchBar = !showSearchBar
                            if (!showSearchBar) searchQuery = ""
                        }) {
                            Icon(
                                imageVector = if (showSearchBar) Icons.Filled.Close else Icons.Outlined.Search,
                                contentDescription = if (showSearchBar) "关闭搜索" else "搜索社区",
                            )
                        }
                    }
                    Surface(
                        onClick = { showIdentityDialog = true },
                        shape = RoundedCornerShape(20.dp),
                        color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.7f),
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            AuthorAvatar(session?.nickname ?: "客", sizeDp = 20)
                            Text(
                                text = session?.nickname ?: "设置昵称",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSecondaryContainer,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.widthIn(max = 120.dp),
                            )
                        }
                    }
                    IconButton(onClick = { subPage = CommunitySubPage.Notifications }) {
                        BadgedBox(
                            badge = {
                                if (unreadCount > 0) {
                                    Badge { Text(if (unreadCount > 99) "99+" else "$unreadCount") }
                                }
                            },
                        ) {
                            Icon(Icons.Outlined.Notifications, contentDescription = "消息通知")
                        }
                    }
                    IconButton(onClick = { menuOpen = true }) {
                        Icon(Icons.Default.MoreVert, contentDescription = "更多")
                    }
                    DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                        DropdownMenuItem(text = { Text("刷新当前页") }, onClick = {
                            menuOpen = false
                            when (selectedTab) {
                                0 -> postReload++
                                1 -> scope.launch {
                                    feedbackLoading = true
                                    runCatching { api.fetchFeedback(0) }.onSuccess { feedbacks = it }
                                    feedbackLoading = false
                                }
                                2 -> scope.launch {
                                    chatLoading = true
                                    runCatching { api.fetchChat(0) }.onSuccess { chatMessages = it }
                                    chatLoading = false
                                }
                            }
                            refreshInbox()
                        })
                        DropdownMenuItem(
                            text = { Text(if (faqQuizPassed) "常见问题答题（已认证）" else "常见问题答题（免弹窗）") },
                            onClick = {
                                menuOpen = false
                                ensureSignedIn {
                                    quizContinueTarget = null
                                    showFaqQuizDialog = true
                                }
                            },
                        )
                        if (onOpenFaq != null) {
                            DropdownMenuItem(text = { Text("常见问题汇总") }, onClick = {
                                menuOpen = false
                                onOpenFaq()
                            })
                        }
                        DropdownMenuItem(text = { Text("使用网页版打开") }, onClick = {
                            menuOpen = false
                            onOpenWebFallback()
                        })
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.surface),
            )
        },
        floatingActionButton = {
            if (selectedTab == 0 || selectedTab == 1) {
                ExtendedFloatingActionButton(
                    onClick = {
                        val target = if (selectedTab == 0) CommunitySubPage.ComposePost else CommunitySubPage.ComposeFeedback
                        ensureSignedIn {
                            if (faqQuizPassed) subPage = target
                            else pendingGatedAction = target
                        }
                    },
                    icon = { Icon(Icons.Outlined.Create, contentDescription = null) },
                    text = { Text(if (selectedTab == 0) "发动态" else "提反馈") },
                )
            }
        },
    ) { innerPadding ->
        Column(Modifier.fillMaxSize().padding(innerPadding)) {
            PrimaryTabRow(selectedTabIndex = selectedTab) {
                Tab(selected = selectedTab == 0, onClick = { selectedTab = 0 }, text = { Text("动态广场") })
                Tab(selected = selectedTab == 1, onClick = { selectedTab = 1 }, text = { Text("问题反馈") })
                Tab(selected = selectedTab == 2, onClick = { selectedTab = 2 }, text = { Text("聊天室") })
            }
            if (showSearchBar && (selectedTab == 0 || selectedTab == 1)) {
                OutlinedTextField(
                    value = searchQuery,
                    onValueChange = { searchQuery = it },
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    placeholder = { Text(if (selectedTab == 0) "搜索动态内容或昵称…" else "搜索反馈标题、内容、版本或昵称…") },
                    leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                    trailingIcon = {
                        if (searchQuery.isNotEmpty()) {
                            IconButton(onClick = { searchQuery = "" }) {
                                Icon(Icons.Filled.Close, contentDescription = "清空")
                            }
                        }
                    },
                    singleLine = true,
                    shape = RoundedCornerShape(16.dp),
                )
            }

            when (selectedTab) {
                0 -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        FilterChip(
                            selected = selectedCategory == null,
                            onClick = { selectedCategory = null },
                            label = { Text("全部") },
                        )
                        postCategories.forEach { spec ->
                            FilterChip(
                                selected = selectedCategory == spec.key,
                                onClick = { selectedCategory = spec.key },
                                leadingIcon = { Icon(spec.icon, contentDescription = null, modifier = Modifier.size(16.dp)) },
                                label = { Text(spec.label) },
                            )
                        }
                    }
                    PullToRefreshBox(
                        isRefreshing = postsLoading,
                        onRefresh = { postReload++; refreshInbox() },
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        when {
                            postsLoading && posts.isEmpty() -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { YunGetLoading() }
                            postsError != null && posts.isEmpty() -> Column(
                                Modifier.fillMaxSize().padding(24.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.Center,
                            ) {
                                Text(postsError.orEmpty(), color = MaterialTheme.colorScheme.error)
                                Spacer(Modifier.height(12.dp))
                                Button(onClick = { postReload++ }) { Text("重新加载") }
                            }
                            else -> {
                                val kw = searchQuery.trim().lowercase()
                                val visiblePosts = if (kw.isBlank()) posts else posts.filter { p ->
                                    p.body.lowercase().contains(kw) ||
                                        p.author.nickname.lowercase().contains(kw) ||
                                        categoryLabel(p.category).lowercase().contains(kw)
                                }
                                LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 2.dp, bottom = 92.dp),
                                    verticalArrangement = Arrangement.spacedBy(12.dp),
                                ) {
                                    if (visiblePosts.isEmpty() && kw.isNotBlank()) {
                                        item(key = "empty_search_posts") {
                                            Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                                                Text("未找到包含「$searchQuery」的动态", color = MaterialTheme.colorScheme.onSurfaceVariant)
                                            }
                                        }
                                    }
                                    items(visiblePosts, key = { it.id }) { post ->
                                    PostCard(
                                        post = post,
                                        api = api,
                                        imageCache = imageCache,
                                        voting = post.id in votingPostIds,
                                        onOpenDetail = { activePost = post },
                                        onPreviewImage = { previewImageUrl = it },
                                        onToggleLike = { liked ->
                                            ensureSignedIn {
                                                scope.launch {
                                                    runCatching { api.toggleLike(post.id, liked) }
                                                        .onSuccess { updated -> posts = posts.map { if (it.id == updated.id) updated else it } }
                                                        .onFailure { SnackbarController.show(it.message ?: "点赞失败") }
                                                }
                                            }
                                        },
                                        onVote = { optId -> voteOnPost(post, optId) },
                                        onDelete = if (post.mine) { { deleteTarget = CommunityDeleteTarget.Post(post) } } else null,
                                    )
                                }
                                if (nextCursor != null && kw.isBlank()) {
                                    item {
                                        Box(Modifier.fillMaxWidth().padding(vertical = 8.dp), contentAlignment = Alignment.Center) {
                                            OutlinedButton(
                                                enabled = !loadingMore,
                                                onClick = {
                                                    val cursor = nextCursor ?: return@OutlinedButton
                                                    loadingMore = true
                                                    scope.launch {
                                                        runCatching { api.fetchPosts(selectedCategory, cursor, 25) }
                                                            .onSuccess { (more, nxt) ->
                                                                posts = (posts + more).distinctBy { it.id }
                                                                nextCursor = nxt
                                                            }
                                                        loadingMore = false
                                                    }
                                                },
                                            ) { Text(if (loadingMore) "加载中…" else "加载更多动态") }
                                        }
                                    }
                                }
                            }
                            }
                        }
                    }
                }

                1 -> {
                    PullToRefreshBox(
                        isRefreshing = feedbackLoading,
                        onRefresh = {
                            scope.launch {
                                feedbackLoading = true
                                feedbackError = null
                                runCatching { api.fetchFeedback(0) }
                                    .onSuccess { feedbacks = it }
                                    .onFailure { feedbackError = it.message ?: "加载失败" }
                                feedbackLoading = false
                            }
                        },
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        when {
                            feedbackLoading && feedbacks.isEmpty() -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { YunGetLoading() }
                            feedbackError != null && feedbacks.isEmpty() -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                Text(feedbackError.orEmpty(), color = MaterialTheme.colorScheme.error)
                            }
                            else -> {
                                val kw = searchQuery.trim().lowercase()
                                val visibleFeedbacks = if (kw.isBlank()) feedbacks else feedbacks.filter { fb ->
                                    fb.title.lowercase().contains(kw) ||
                                        fb.body.lowercase().contains(kw) ||
                                        fb.nickname.lowercase().contains(kw) ||
                                        fb.appVersion.lowercase().contains(kw)
                                }
                                LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 12.dp, bottom = 92.dp),
                                    verticalArrangement = Arrangement.spacedBy(10.dp),
                                ) {
                                    item(key = "faq_quiz_card") {
                                        Card(
                                            modifier = Modifier.fillMaxWidth(),
                                            shape = RoundedCornerShape(16.dp),
                                            colors = CardDefaults.cardColors(
                                                containerColor = if (faqQuizPassed) {
                                                    MaterialTheme.colorScheme.tertiaryContainer
                                                } else {
                                                    MaterialTheme.colorScheme.secondaryContainer
                                                },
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
                                                    Icon(
                                                        imageVector = if (faqQuizPassed) Icons.Outlined.Verified else Icons.Outlined.School,
                                                        contentDescription = null,
                                                        modifier = Modifier.size(20.dp),
                                                    )
                                                    Text(
                                                        text = if (faqQuizPassed) "已通过常见问题认证（免 5 秒弹窗）" else "反馈前先看常见问题 · 答题永久免弹窗",
                                                        style = MaterialTheme.typography.titleSmall,
                                                        fontWeight = FontWeight.SemiBold,
                                                    )
                                                }
                                                Text(
                                                    text = if (faqQuizPassed) {
                                                        "平台硬限制与近期已修复清单可在常见问题汇总中随时检索。"
                                                    } else {
                                                        "网盘限速、123 流量包、已修复旧 Bug 均已汇总。从 180+ 题库随机答对 15/18 题即可永久免发帖/反馈弹窗！"
                                                    },
                                                    style = MaterialTheme.typography.bodySmall,
                                                )
                                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                    if (!faqQuizPassed) {
                                                        Button(onClick = {
                                                            ensureSignedIn {
                                                                quizContinueTarget = null
                                                                showFaqQuizDialog = true
                                                            }
                                                        }) { Text("去答题免弹窗") }
                                                    }
                                                    if (onOpenFaq != null) {
                                                        OutlinedButton(onClick = onOpenFaq) { Text("常见问题汇总") }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                    if (visibleFeedbacks.isEmpty() && kw.isNotBlank()) {
                                        item(key = "empty_search_fb") {
                                            Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                                                Text("未找到包含「$searchQuery」的反馈", color = MaterialTheme.colorScheme.onSurfaceVariant)
                                            }
                                        }
                                    }
                                    items(visibleFeedbacks, key = { it.id }) { fb ->
                                    Card(
                                        modifier = Modifier.fillMaxWidth().clickable { activeFeedback = fb },
                                        shape = RoundedCornerShape(16.dp),
                                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                                    ) {
                                        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                @OptIn(ExperimentalLayoutApi::class)
                                                FlowRow(
                                                    modifier = Modifier.weight(1f),
                                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                                ) {
                                                    TagPill(categoryLabel(fb.category), MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer)
                                                    statusLabel(fb.status)?.let {
                                                        TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                                                    }
                                                }
                                                Text(
                                                    formatCommunityTime(fb.createdAt),
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    maxLines = 1,
                                                )
                                                if (fb.mine) {
                                                    IconButton(
                                                        onClick = { deleteTarget = CommunityDeleteTarget.Feedback(fb) },
                                                        modifier = Modifier.size(24.dp),
                                                    ) {
                                                        Icon(
                                                            Icons.Outlined.DeleteOutline,
                                                            contentDescription = "删除反馈",
                                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                                            modifier = Modifier.size(16.dp),
                                                        )
                                                    }
                                                }
                                            }
                                            Text(fb.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                            Text(fb.body, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                            Text(
                                                fb.nickname + if (fb.appVersion.isNotBlank()) " · v${fb.appVersion}" else "",
                                                style = MaterialTheme.typography.labelSmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                    }
                                }
                            }
                            }
                        }
                    }
                }

                2 -> {
                    Column(Modifier.fillMaxSize()) {
                        PullToRefreshBox(
                            isRefreshing = chatLoading,
                            onRefresh = {
                                scope.launch {
                                    chatLoading = true
                                    runCatching { api.fetchChat(0) }.onSuccess { chatMessages = it }
                                    chatLoading = false
                                }
                            },
                            modifier = Modifier.weight(1f).fillMaxWidth(),
                        ) {
                            LazyColumn(
                                modifier = Modifier.fillMaxSize(),
                                contentPadding = PaddingValues(14.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(chatMessages, key = { it.id }) { msg ->
                                    Surface(
                                        shape = RoundedCornerShape(14.dp),
                                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                Row(
                                                    modifier = Modifier.weight(1f),
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                                ) {
                                                    AuthorAvatar(msg.nickname, sizeDp = 20)
                                                    Text(
                                                        msg.nickname,
                                                        style = MaterialTheme.typography.labelMedium,
                                                        fontWeight = FontWeight.SemiBold,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        modifier = Modifier.weight(1f, fill = false),
                                                    )
                                                }
                                                Text(
                                                    formatCommunityTime(msg.createdAt),
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    maxLines = 1,
                                                )
                                            }
                                            Text(msg.body, style = MaterialTheme.typography.bodyMedium)
                                        }
                                    }
                                }
                            }
                        }
                        Surface(tonalElevation = 3.dp) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                OutlinedTextField(
                                    value = chatDraft,
                                    onValueChange = { chatDraft = it },
                                    placeholder = { Text("在聊天室说点什么…") },
                                    singleLine = true,
                                    shape = RoundedCornerShape(22.dp),
                                    modifier = Modifier.weight(1f),
                                )
                                FilledTonalIconButton(
                                    enabled = chatDraft.isNotBlank() && !chatSending,
                                    onClick = {
                                        ensureSignedIn {
                                            chatSending = true
                                            scope.launch {
                                                runCatching { api.sendChat(chatDraft) }
                                                    .onSuccess {
                                                        chatDraft = ""
                                                        runCatching { api.fetchChat(0) }.onSuccess { chatMessages = it }
                                                    }
                                                    .onFailure { SnackbarController.show(it.message ?: "发送失败") }
                                                chatSending = false
                                            }
                                        }
                                    },
                                ) {
                                    if (chatSending) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                                    else Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showIdentityDialog) {
        CommunityIdentityDialog(
            session = session,
            api = api,
            onDismiss = { showIdentityDialog = false },
            onUpdated = { s ->
                session = s
                if (s.faqQuizPassed) {
                    faqQuizPassed = true
                    settings.faqQuizPassed = true
                }
                refreshInbox()
                onUnreadChanged()
            },
            onCopyCode = { code ->
                clipboard.setText(AnnotatedString(code))
                SnackbarController.show("找回码已复制，请妥善保存")
            },
        )
    }

    pendingGatedAction?.let { targetAction ->
        PreComposeFaqGateDialog(
            actionLabel = if (targetAction == CommunitySubPage.ComposePost) "发布动态" else "提交反馈",
            onDismiss = { pendingGatedAction = null },
            onContinue = {
                pendingGatedAction = null
                subPage = targetAction
            },
            onStartQuiz = {
                pendingGatedAction = null
                quizContinueTarget = targetAction
                showFaqQuizDialog = true
            },
        )
    }

    if (showFaqQuizDialog) {
        NativeFaqQuizDialog(
            api = api,
            onDismiss = {
                showFaqQuizDialog = false
                quizContinueTarget = null
            },
            onPassed = {
                faqQuizPassed = true
                settings.faqQuizPassed = true
                session = session?.copy(faqQuizPassed = true)
            },
            onContinueAfterPass = quizContinueTarget?.let { target ->
                { subPage = target }
            },
        )
    }

    ImageLightbox(previewImageUrl, api, imageCache) { previewImageUrl = null }
    CommunityDeleteConfirmDialog(
        target = deleteTarget,
        deleting = deletingTarget,
        onDismiss = { if (!deletingTarget) deleteTarget = null },
        onConfirm = ::confirmDeleteTarget,
    )
}

// =========================================================================
// 沉浸式全屏「发布动态」页
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
private fun CommunityPostComposerPage(
    api: NativeCommunityClient,
    onCancel: () -> Unit,
    onCleanupUnusedImages: (List<String>) -> Unit,
    onPublished: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var selectedCategory by remember { mutableStateOf("discussion") }
    var bodyText by remember { mutableStateOf("") }
    val pickedImages = remember { mutableStateListOf<PickedLocalImage>() }
    var enablePoll by remember { mutableStateOf(false) }
    val pollOptions = remember { mutableStateListOf("", "") }
    var pollHours by remember { mutableIntStateOf(168) }
    var submitting by remember { mutableStateOf(false) }
    var progressHint by remember { mutableStateOf("") }

    BackHandler {
        if (submitting) {
            SnackbarController.show("正在发布动态，请稍候…")
        } else {
            onCleanupUnusedImages(pickedImages.mapNotNull { it.uploadedId })
            onCancel()
        }
    }

    val imagePicker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        val remain = (4 - pickedImages.size).coerceAtLeast(0)
        if (remain <= 0) {
            SnackbarController.show("最多添加 4 张图片")
            return@rememberLauncherForActivityResult
        }
        scope.launch {
            val loaded = withContext(Dispatchers.IO) {
                uris.take(remain).map { uri -> PickedLocalImage(uri, decodeSmallPreview(context, uri)) }
            }
            pickedImages.addAll(loaded)
        }
    }

    val activeSpec = postCategories.first { it.key == selectedCategory }
    val trimmedPollOptions = if (enablePoll) pollOptions.map { it.trim() }.filter { it.isNotEmpty() } else emptyList()
    val validPollOptions = trimmedPollOptions.distinct()
    val hasDuplicatePollOptions = enablePoll && trimmedPollOptions.size != validPollOptions.size
    val pollReasons = if (!enablePoll) emptyList() else buildList {
        if (bodyText.isBlank()) add("请填写帖子正文")
        if (hasDuplicatePollOptions) add("投票选项不能重复")
        if (validPollOptions.size < 2) add("至少填写 2 个不重复的投票选项")
    }
    val pollDisabledReason = pollReasons.distinct().joinToString("；").takeIf { it.isNotEmpty() }
    val canSubmit = !submitting &&
        (bodyText.isNotBlank() || pickedImages.isNotEmpty()) &&
        (!enablePoll || pollDisabledReason == null)

    Scaffold(
        modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).imePadding(),
        snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
        containerColor = MaterialTheme.colorScheme.surface,
        topBar = {
            TopAppBar(
                title = { Text("发布动态", fontWeight = FontWeight.SemiBold) },
                navigationIcon = {
                    IconButton(
                        onClick = {
                            onCleanupUnusedImages(pickedImages.mapNotNull { it.uploadedId })
                            onCancel()
                        },
                        enabled = !submitting,
                    ) {
                        Icon(Icons.Filled.Close, contentDescription = "取消")
                    }
                },
                actions = {
                    Button(
                        enabled = canSubmit,
                        shape = RoundedCornerShape(20.dp),
                        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp),
                        modifier = Modifier.padding(end = 10.dp),
                        onClick = {
                            submitting = true
                            scope.launch {
                                runCatching {
                                    val uploadedIds = mutableListOf<String>()
                                    for (idx in pickedImages.indices) {
                                        val item = pickedImages[idx]
                                        val id = item.uploadedId ?: run {
                                            progressHint = "正在上传第 ${idx + 1}/${pickedImages.size} 张图片…"
                                            api.uploadImage(item.uri).id.also { newId ->
                                                pickedImages[idx] = item.copy(uploadedId = newId)
                                            }
                                        }
                                        uploadedIds += id
                                    }
                                    progressHint = "正在发布动态…"
                                    api.createPost(
                                        body = bodyText,
                                        category = selectedCategory,
                                        product = "yunget",
                                        imageIds = uploadedIds,
                                        pollOptions = validPollOptions,
                                        pollDurationHours = pollHours,
                                    )
                                }.onSuccess {
                                    SnackbarController.show("动态发布成功")
                                    onPublished()
                                }.onFailure {
                                    SnackbarController.show(it.message ?: "发布失败，请重试")
                                }
                                progressHint = ""
                                submitting = false
                            }
                        },
                    ) {
                        if (submitting) {
                            CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                            Spacer(Modifier.width(6.dp))
                            Text("发布中")
                        } else {
                            Text("发布")
                        }
                    }
                },
            )
        },
        bottomBar = {
            Surface(tonalElevation = 3.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    FlowRow(
                        modifier = Modifier.weight(1f),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        FilledTonalButton(
                            enabled = !submitting && pickedImages.size < 4,
                            onClick = { imagePicker.launch("image/*") },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Icon(Icons.Outlined.Image, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("图片 ${pickedImages.size}/4", style = MaterialTheme.typography.labelMedium, maxLines = 1, softWrap = false)
                        }
                        FilledTonalButton(
                            enabled = !submitting,
                            onClick = { enablePoll = !enablePoll },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Icon(Icons.Outlined.Poll, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text(if (enablePoll) "收起投票" else "发起投票", style = MaterialTheme.typography.labelMedium, maxLines = 1, softWrap = false)
                        }
                    }
                    Text(
                        "${bodyText.length}/3000",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        softWrap = false,
                    )
                }
            }
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            if (progressHint.isNotBlank()) {
                LinearProgressIndicator(Modifier.fillMaxWidth())
                Text(progressHint, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
            }

            // 分类选择卡片行
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                postCategories.forEach { spec ->
                    val active = selectedCategory == spec.key
                    Surface(
                        onClick = { selectedCategory = spec.key },
                        shape = RoundedCornerShape(14.dp),
                        color = if (active) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerLow,
                        border = BorderStroke(
                            1.dp,
                            if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
                        ),
                        modifier = Modifier.weight(1f),
                    ) {
                        Column(
                            modifier = Modifier.padding(vertical = 10.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                spec.icon,
                                contentDescription = null,
                                tint = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(20.dp),
                            )
                            Text(
                                spec.label,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }

            if (selectedCategory == "bug" || selectedCategory == "question") {
                FlowRow(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                    itemVerticalAlignment = Alignment.CenterVertically,
                ) {
                    AssistChip(
                        enabled = !submitting,
                        onClick = {
                            if (bodyText.contains(NativeCommunityClient.DIAG_SUMMARY_MARKER)) {
                                SnackbarController.show("正文中已附带诊断摘要")
                            } else {
                                scope.launch {
                                    val summary = withContext(Dispatchers.IO) { api.buildDiagnosticSummary() }
                                    val nextBody = if (bodyText.isBlank()) summary else "${bodyText.trimEnd()}\n\n$summary"
                                    if (nextBody.length > 3000) {
                                        SnackbarController.show("正文剩余字数不足，请精简后再附带诊断摘要")
                                    } else {
                                        bodyText = nextBody
                                        SnackbarController.show("已附带脱敏设备环境与错误摘要")
                                    }
                                }
                            }
                        },
                        leadingIcon = { Icon(Icons.Outlined.BugReport, contentDescription = null, modifier = Modifier.size(16.dp)) },
                        label = { Text("附带诊断摘要", maxLines = 1, softWrap = false) },
                    )
                    Text(
                        "仅含版本/机型/脱敏报错，不含 Cookie/Token",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            // 无边框沉浸式正文编辑器
            TextField(
                value = bodyText,
                onValueChange = { if (it.length <= 3000) bodyText = it },
                placeholder = { Text(activeSpec.hint, color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)) },
                minLines = 6,
                colors = TextFieldDefaults.colors(
                    focusedContainerColor = Color.Transparent,
                    unfocusedContainerColor = Color.Transparent,
                    focusedIndicatorColor = Color.Transparent,
                    unfocusedIndicatorColor = Color.Transparent,
                ),
                modifier = Modifier.fillMaxWidth(),
            )

            // 已选图片缩略图网格
            if (pickedImages.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("已选图片（自动 WebP 压缩上传）", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                    ) {
                        pickedImages.forEachIndexed { idx, img ->
                            PickedImageThumb(
                                preview = img.preview,
                                sizeDp = 96,
                                onRemove = {
                                    val removed = pickedImages.removeAt(idx)
                                    removed.uploadedId?.let { onCleanupUnusedImages(listOf(it)) }
                                },
                            )
                        }
                        if (pickedImages.size < 4) {
                            Surface(
                                onClick = { imagePicker.launch("image/*") },
                                shape = RoundedCornerShape(14.dp),
                                color = MaterialTheme.colorScheme.surfaceContainerLow,
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                                modifier = Modifier.size(96.dp),
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(Icons.Filled.Add, contentDescription = "继续加图", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                        }
                    }
                }
            }

            // 投票编辑器卡片
            if (enablePoll) {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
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
                                Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(16.dp))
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
// 沉浸式全屏「提交问题反馈」页
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CommunityFeedbackComposerPage(
    api: NativeCommunityClient,
    onCancel: () -> Unit,
    onSubmitted: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val scope = rememberCoroutineScope()
    var fbCat by remember { mutableStateOf("bug") }
    var fbTitle by remember { mutableStateOf("") }
    var fbBody by remember { mutableStateOf("") }
    var submitting by remember { mutableStateOf(false) }
    var attachDiag by remember { mutableStateOf(true) }
    var showDiagPreview by remember { mutableStateOf(false) }
    var diagSummary by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        diagSummary = withContext(Dispatchers.IO) { api.buildDiagnosticSummary() }
    }

    BackHandler(enabled = submitting) {
        SnackbarController.show("正在提交反馈，请稍候…")
    }

    val activeSpec = feedbackCategories.first { it.key == fbCat }
    val canSubmit = !submitting && fbTitle.trim().length >= 3 && fbBody.trim().length >= 5

    Scaffold(
        modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).imePadding(),
        snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
        containerColor = MaterialTheme.colorScheme.surface,
        topBar = {
            TopAppBar(
                title = { Text("提交反馈", fontWeight = FontWeight.SemiBold) },
                navigationIcon = {
                    IconButton(onClick = onCancel, enabled = !submitting) {
                        Icon(Icons.Filled.Close, contentDescription = "取消")
                    }
                },
                actions = {
                    Button(
                        enabled = canSubmit,
                        shape = RoundedCornerShape(20.dp),
                        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp),
                        modifier = Modifier.padding(end = 10.dp),
                        onClick = {
                            submitting = true
                            scope.launch {
                                runCatching {
                                    val finalBody = if (attachDiag) {
                                        val summary = diagSummary ?: withContext(Dispatchers.IO) { api.buildDiagnosticSummary() }
                                        val maxUserLen = (6000 - summary.length - 2).coerceAtLeast(5)
                                        val userPart = fbBody.trim().take(maxUserLen)
                                        if (userPart.contains(NativeCommunityClient.DIAG_SUMMARY_MARKER)) userPart else "$userPart\n\n$summary"
                                    } else {
                                        fbBody
                                    }
                                    api.submitFeedback(fbCat, fbTitle, finalBody)
                                }
                                    .onSuccess {
                                        SnackbarController.show("反馈已提交，感谢支持")
                                        onSubmitted()
                                    }
                                    .onFailure { SnackbarController.show(it.message ?: "提交失败") }
                                submitting = false
                            }
                        },
                    ) { Text(if (submitting) "提交中…" else "提交") }
                },
            )
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                feedbackCategories.forEach { spec ->
                    val active = fbCat == spec.key
                    Surface(
                        onClick = { fbCat = spec.key },
                        shape = RoundedCornerShape(14.dp),
                        color = if (active) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerLow,
                        border = BorderStroke(
                            1.dp,
                            if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
                        ),
                        modifier = Modifier.weight(1f),
                    ) {
                        Column(
                            modifier = Modifier.padding(vertical = 12.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Icon(
                                spec.icon,
                                contentDescription = null,
                                tint = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(20.dp),
                            )
                            Text(
                                spec.label,
                                style = MaterialTheme.typography.labelMedium,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }

            Surface(
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)),
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                "自动附带设备环境与脱敏日志",
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Text(
                                "仅含应用版本、系统/机型、下载引擎及已脱敏报错摘要，不含账号 Cookie 或 Token",
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Switch(checked = attachDiag, onCheckedChange = { attachDiag = it })
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        TagPill("云取 v${api.appVersion} · Android", MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer)
                        Spacer(Modifier.weight(1f))
                        TextButton(
                            onClick = { showDiagPreview = !showDiagPreview },
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                        ) {
                            Text(if (showDiagPreview) "收起预览" else "预览摘要", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                    if (showDiagPreview) {
                        Surface(
                            shape = RoundedCornerShape(10.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = diagSummary ?: "正在读取脱敏摘要…",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(10.dp),
                            )
                        }
                    }
                }
            }

            OutlinedTextField(
                value = fbTitle,
                onValueChange = { if (it.length <= 100) fbTitle = it },
                label = { Text("简短标题（3–100 字）") },
                placeholder = { Text("例如：某网盘解析失败 / 希望增加某项快捷操作") },
                singleLine = true,
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth(),
            )

            OutlinedTextField(
                value = fbBody,
                onValueChange = { if (it.length <= 6000) fbBody = it },
                label = { Text("详细说明（至少 5 字）") },
                placeholder = { Text(activeSpec.hint) },
                minLines = 7,
                maxLines = 14,
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

// =========================================================================
// 全屏「消息通知中心」（未读公告 + 互动提醒 + 一键同步清空）
// =========================================================================
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CommunityNotificationsPage(
    session: CommunitySession?,
    inbox: CommunityInbox?,
    loading: Boolean,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onSetupIdentity: () -> Unit,
    onMarkAllRead: () -> Unit,
    onOpenPost: (String) -> Unit,
    onOpenFeedback: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier.fillMaxSize(),
        snackbarHost = { SnackbarHost(rememberGlobalSnackbarHostState()) },
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            TopAppBar(
                title = {
                    val unread = inbox?.unread ?: 0
                    Text(if (unread > 0) "消息通知（$unread 未读）" else "消息通知", fontWeight = FontWeight.SemiBold)
                },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    if (session?.uid != null && (inbox?.unread ?: 0) > 0) {
                        TextButton(onClick = onMarkAllRead) {
                            Icon(Icons.Filled.DoneAll, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("全部已读")
                        }
                    }
                    IconButton(onClick = onRefresh, enabled = !loading) {
                        Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
                    }
                },
            )
        },
    ) { padding ->
        if (session?.uid == null) {
            Column(
                modifier = Modifier.fillMaxSize().padding(padding).padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text("设置社区昵称后即可查看评论、回复与官方公告提醒。", color = MaterialTheme.colorScheme.onSurfaceVariant)
                Spacer(Modifier.height(14.dp))
                Button(onClick = onSetupIdentity) { Text("设置社区昵称") }
            }
            return@Scaffold
        }

        PullToRefreshBox(
            isRefreshing = loading,
            onRefresh = onRefresh,
            modifier = Modifier.fillMaxSize().padding(padding),
        ) {
            val announcements = inbox?.announcements.orEmpty()
            val items = inbox?.items.orEmpty()
            if (!loading && announcements.isEmpty() && items.isEmpty()) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    Text("暂时没有新的互动或公告提醒", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    if (announcements.isNotEmpty()) {
                        item {
                            Text(
                                "未读官方公告（${announcements.size}）",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.primary,
                            )
                        }
                        items(announcements, key = { "ann-${it.id}" }) { ann ->
                            Card(
                                shape = RoundedCornerShape(16.dp),
                                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)),
                            ) {
                                Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        Icon(Icons.Outlined.Campaign, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                                        Text(ann.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                                        Text(ann.date, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    Text(ann.body, style = MaterialTheme.typography.bodySmall, maxLines = 4, overflow = TextOverflow.Ellipsis)
                                }
                            }
                        }
                    }

                    if (items.isNotEmpty()) {
                        item {
                            Text(
                                "互动提醒（${items.size}）",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier.padding(top = if (announcements.isNotEmpty()) 6.dp else 0.dp),
                            )
                        }
                        items(items, key = { "notif-${it.id}" }) { n ->
                            Card(
                                modifier = Modifier.fillMaxWidth().clickable {
                                    when {
                                        n.postId != null -> onOpenPost(n.postId)
                                        n.feedbackId != null -> onOpenFeedback(n.feedbackId)
                                    }
                                },
                                shape = RoundedCornerShape(16.dp),
                                colors = CardDefaults.cardColors(
                                    containerColor = if (n.read) MaterialTheme.colorScheme.surfaceContainerLow
                                    else MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.45f),
                                ),
                            ) {
                                Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        if (!n.read) {
                                            Box(Modifier.size(8.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary))
                                        }
                                        val actor = n.actorNickname?.let { "$it " } ?: ""
                                        val actionText = when (n.kind) {
                                            "reply" -> "${actor}回复了你"
                                            "comment" -> "${actor}评论了你的帖子"
                                            "feedback_reply" -> "${actor}回复了你的反馈"
                                            else -> "${actor}发来一条新互动"
                                        }
                                        Text(actionText, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                                        Text(formatCommunityTime(n.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    if (n.preview.isNotBlank()) {
                                        Text(n.preview, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CommunityIdentityDialog(
    session: CommunitySession?,
    api: NativeCommunityClient,
    onDismiss: () -> Unit,
    onUpdated: (CommunitySession) -> Unit,
    onCopyCode: (String) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val snackbarHostState = remember { SnackbarHostState() }
    var nickInput by remember(session) { mutableStateOf(session?.nickname.orEmpty()) }
    var recoverInput by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("社区身份") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                session?.uid?.let { uid ->
                    Text("UID：$uid（已自动同步原生与网页会话）", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                OutlinedTextField(
                    value = nickInput,
                    onValueChange = { nickInput = it },
                    label = { Text(if (session?.uid != null) "修改昵称" else "设置昵称") },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth(),
                )
                Button(
                    enabled = nickInput.trim().isNotEmpty() && !busy,
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching { api.registerOrRename(nickInput) }
                                .onSuccess {
                                    onUpdated(it)
                                    snackbarHostState.showSnackbar("社区昵称已保存")
                                }
                                .onFailure { snackbarHostState.showSnackbar(it.message ?: "保存失败") }
                            busy = false
                        }
                    },
                ) { Text(if (session?.uid != null) "更新昵称" else "创建社区身份") }

                session?.recoveryCode?.let { code ->
                    Surface(color = MaterialTheme.colorScheme.surfaceContainerHigh, shape = RoundedCornerShape(10.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text("找回码已保存", style = MaterialTheme.typography.bodySmall)
                            TextButton(onClick = {
                                onCopyCode(code)
                                scope.launch { snackbarHostState.showSnackbar("找回码已复制，请妥善保存") }
                            }) { Text("复制找回码") }
                        }
                    }
                }

                HorizontalDivider()
                OutlinedTextField(
                    value = recoverInput,
                    onValueChange = { recoverInput = it },
                    label = { Text("使用已有找回码登录") },
                    placeholder = { Text("uid.secret") },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedButton(
                    enabled = recoverInput.trim().contains('.') && !busy,
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        busy = true
                        scope.launch {
                            runCatching { api.recoverAccount(recoverInput) }
                                .onSuccess {
                                    recoverInput = ""
                                    onUpdated(it)
                                    snackbarHostState.showSnackbar("已恢复社区身份：${it.nickname}")
                                }
                                .onFailure { snackbarHostState.showSnackbar(it.message ?: "找回失败") }
                            busy = false
                        }
                    },
                ) { Text("通过找回码恢复") }

                SnackbarHost(hostState = snackbarHostState)
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("完成") } },
    )
}

@Composable
private fun PostCard(
    post: CommunityPost,
    api: NativeCommunityClient,
    imageCache: BoundedCommunityImageCache,
    voting: Boolean = false,
    onOpenDetail: () -> Unit,
    onPreviewImage: (String) -> Unit,
    onToggleLike: (Boolean) -> Unit,
    onVote: (String) -> Unit,
    onDelete: (() -> Unit)? = null,
) {
    Card(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onOpenDetail),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                AuthorAvatar(post.author.nickname, sizeDp = 32)
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            post.author.nickname,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        if (post.developer || post.author.developer) DeveloperBadge()
                        if (post.pinned) {
                            Icon(Icons.Filled.PushPin, contentDescription = "置顶", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(14.dp))
                        }
                    }
                    Text(formatCommunityTime(post.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                TagPill(categoryLabel(post.category), MaterialTheme.colorScheme.surfaceContainerHigh, MaterialTheme.colorScheme.onSurfaceVariant)
                statusLabel(post.status)?.let {
                    TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                }
            }

            if (post.body.isNotBlank()) {
                Text(post.body, style = MaterialTheme.typography.bodyMedium)
            }

            if (post.images.isNotEmpty()) {
                CommunityImagesGrid(post.images, api, imageCache, onPreviewImage)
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
                            if (voting) {
                                CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                            }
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

            HorizontalDivider(thickness = 0.5.dp, color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(20.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.clip(RoundedCornerShape(10.dp)).clickable { onToggleLike(!post.liked) }.padding(horizontal = 6.dp, vertical = 4.dp),
                ) {
                    Icon(
                        if (post.liked) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = "点赞",
                        tint = if (post.liked) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(18.dp),
                    )
                    Text("${post.likeCount}", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.clip(RoundedCornerShape(10.dp)).clickable(onClick = onOpenDetail).padding(horizontal = 6.dp, vertical = 4.dp),
                ) {
                    Icon(Icons.Outlined.ChatBubbleOutline, contentDescription = "评论", tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(18.dp))
                    Text("${post.commentCount}", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (onDelete != null) {
                    Spacer(Modifier.weight(1f))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.clip(RoundedCornerShape(10.dp)).clickable(onClick = onDelete).padding(horizontal = 6.dp, vertical = 4.dp),
                    ) {
                        Icon(
                            Icons.Outlined.DeleteOutline,
                            contentDescription = "删除",
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(17.dp),
                        )
                        Text("删除", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}

@Composable
private fun CommunityDeleteConfirmDialog(
    target: CommunityDeleteTarget?,
    deleting: Boolean,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    if (target == null) return
    val (title, body) = when (target) {
        is CommunityDeleteTarget.Post -> "删除动态" to "确认删除这条动态吗？删除后将不再公开显示。"
        is CommunityDeleteTarget.Comment -> "删除评论" to "确认删除这条评论吗？删除后将不再显示。"
        is CommunityDeleteTarget.Feedback -> "删除反馈" to "确认删除这条反馈吗？删除后将不再显示。"
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { Text(body) },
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

private class BoundedCommunityImageCache(
    private val maxEntries: Int = 36,
    private val maxBytes: Long = 24L * 1024L * 1024L,
) {
    private val map = LinkedHashMap<String, ImageBitmap>(16, 0.75f, true)
    private var totalBytes = 0L

    @Synchronized
    fun get(key: String): ImageBitmap? = map[key]

    @Synchronized
    fun put(key: String, bmp: ImageBitmap) {
        val prev = map.remove(key)
        if (prev != null) totalBytes -= bitmapBytes(prev)
        val size = bitmapBytes(bmp)
        if (size > maxBytes) return
        map[key] = bmp
        totalBytes += size
        val iter = map.entries.iterator()
        while ((map.size > maxEntries || totalBytes > maxBytes) && iter.hasNext()) {
            val eldest = iter.next()
            totalBytes -= bitmapBytes(eldest.value)
            iter.remove()
        }
    }

    private fun bitmapBytes(bmp: ImageBitmap): Long =
        bmp.width.toLong() * bmp.height.toLong() * 4L
}

private fun calculateInSampleSize(width: Int, height: Int, maxDim: Int): Int {
    var sample = 1
    while (width / sample > maxDim || height / sample > maxDim) {
        sample *= 2
    }
    return sample
}

private fun decodeSampledBytes(bytes: ByteArray, maxDim: Int): ImageBitmap? = runCatching {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return@runCatching null
    val opts = BitmapFactory.Options().apply {
        inSampleSize = calculateInSampleSize(bounds.outWidth, bounds.outHeight, maxDim)
    }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.asImageBitmap()
}.getOrNull()

@Composable
private fun CommunityImagesGrid(
    images: List<CommunityImage>,
    api: NativeCommunityClient,
    cache: BoundedCommunityImageCache,
    onPreview: (String) -> Unit,
) {
    if (images.size == 1) {
        val img = images[0]
        RemoteCommunityImage(
            img = img,
            api = api,
            cache = cache,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 140.dp, max = 240.dp)
                .clip(RoundedCornerShape(14.dp))
                .clickable { onPreview(img.url) },
        )
    } else {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
            images.forEach { img ->
                RemoteCommunityImage(
                    img = img,
                    api = api,
                    cache = cache,
                    modifier = Modifier
                        .size(124.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .clickable { onPreview(img.url) },
                )
            }
        }
    }
}

@Composable
private fun RemoteCommunityImage(
    img: CommunityImage,
    api: NativeCommunityClient,
    cache: BoundedCommunityImageCache,
    modifier: Modifier,
) {
    val cacheKey = "thumb:${img.url}"
    var bmp by remember(img.url) { mutableStateOf(cache.get(cacheKey)) }
    var failed by remember(img.url) { mutableStateOf(false) }
    LaunchedEffect(img.url) {
        if (bmp == null) {
            failed = false
            val bytes = api.downloadMediaBytes(img.url)
            val decoded = if (bytes != null) {
                withContext(Dispatchers.IO) { decodeSampledBytes(bytes, maxDim = 960) }
            } else {
                null
            }
            if (decoded != null) {
                cache.put(cacheKey, decoded)
                bmp = decoded
            } else {
                failed = true
            }
        }
    }
    Box(
        modifier = modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh),
        contentAlignment = Alignment.Center,
    ) {
        val loaded = bmp
        when {
            loaded != null -> Image(
                loaded,
                contentDescription = "附图",
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
            failed -> Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Icon(
                    Icons.Outlined.ErrorOutline,
                    contentDescription = "图片加载失败",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.size(22.dp),
                )
                Text(
                    "加载失败",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            else -> CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
        }
    }
}

@Composable
private fun PickedImageThumb(
    preview: ImageBitmap?,
    sizeDp: Int,
    onRemove: () -> Unit,
) {
    Box(modifier = Modifier.size(sizeDp.dp)) {
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
            modifier = Modifier.fillMaxSize(),
        ) {
            if (preview != null) {
                Image(preview, contentDescription = "已选图片", contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            } else {
                Box(contentAlignment = Alignment.Center) {
                    Icon(Icons.Outlined.Image, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        Surface(
            onClick = onRemove,
            shape = CircleShape,
            color = Color.Black.copy(alpha = 0.65f),
            modifier = Modifier.align(Alignment.TopEnd).padding(4.dp).size(20.dp),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(Icons.Filled.Close, contentDescription = "移除图片", tint = Color.White, modifier = Modifier.size(13.dp))
            }
        }
    }
}

private fun decodeSmallPreview(context: android.content.Context, uri: Uri): ImageBitmap? = runCatching {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
    val sample = if (bounds.outWidth > 0 && bounds.outHeight > 0) {
        calculateInSampleSize(bounds.outWidth, bounds.outHeight, maxDim = 480)
    } else {
        4
    }
    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
    context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }?.asImageBitmap()
}.getOrNull()

@Composable
private fun ImageLightbox(
    url: String?,
    api: NativeCommunityClient,
    cache: BoundedCommunityImageCache,
    onDismiss: () -> Unit,
) {
    if (url == null) return
    val cacheKey = "full:$url"
    var bmp by remember(url) { mutableStateOf(cache.get(cacheKey)) }
    var failed by remember(url) { mutableStateOf(false) }
    LaunchedEffect(url) {
        if (bmp == null) {
            failed = false
            val bytes = api.downloadMediaBytes(url)
            val decoded = if (bytes != null) {
                withContext(Dispatchers.IO) { decodeSampledBytes(bytes, maxDim = 1920) }
            } else {
                null
            }
            if (decoded != null) {
                cache.put(cacheKey, decoded)
                bmp = decoded
            } else {
                failed = true
            }
        }
    }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Box(
            modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.92f)).clickable(onClick = onDismiss),
            contentAlignment = Alignment.Center,
        ) {
            val loaded = bmp
            when {
                loaded != null -> Image(
                    loaded,
                    contentDescription = "大图预览",
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxSize().padding(16.dp),
                )
                failed -> Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = Color.White, modifier = Modifier.size(32.dp))
                    Text("图片加载失败，轻触关闭", style = MaterialTheme.typography.bodyMedium, color = Color.White)
                }
                else -> CircularProgressIndicator(color = Color.White)
            }
        }
    }
}

@Composable
private fun AuthorAvatar(nickname: String, sizeDp: Int) {
    Box(
        modifier = Modifier.size(sizeDp.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            nickname.take(1).ifBlank { "云" },
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onPrimaryContainer,
            fontWeight = FontWeight.Bold,
        )
    }
}

@Composable
private fun DeveloperBadge() {
    TagPill("开发者", MaterialTheme.colorScheme.primary, MaterialTheme.colorScheme.onPrimary)
}

@Composable
private fun TagPill(text: String, bg: Color, fg: Color) {
    Surface(color = bg, shape = RoundedCornerShape(8.dp)) {
        Text(
            text = text,
            color = fg,
            style = MaterialTheme.typography.labelSmall,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
        )
    }
}
