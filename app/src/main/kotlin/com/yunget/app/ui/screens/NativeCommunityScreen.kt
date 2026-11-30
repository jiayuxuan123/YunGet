package com.yunget.app.ui.screens

import android.graphics.BitmapFactory
import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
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
import com.yunget.app.data.community.CommunityNotificationItem
import com.yunget.app.data.community.CommunityPost
import com.yunget.app.data.community.CommunitySession
import com.yunget.app.data.community.NativeCommunityClient
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.components.YunGetLoading
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private val categoryChips = listOf(
    null to "全部",
    "discussion" to "讨论",
    "bug" to "报错",
    "idea" to "建议",
    "question" to "提问",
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

/**
 * 原生 Material 3 社区页面：直接调用 Cloudflare Worker JSON API，
 * 取代内置网页壳，零 WebView 内存占用，完美适配浅色/深色动态配色。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NativeCommunityScreen(
    openNotificationsInitially: Boolean = false,
    onBack: () -> Unit,
    onOpenWebFallback: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current
    val api = remember(context) { NativeCommunityClient(context) }

    var selectedTab by remember { mutableIntStateOf(0) } // 0=动态, 1=反馈, 2=聊天
    var session by remember { mutableStateOf<CommunitySession?>(null) }
    var menuOpen by remember { mutableStateOf(false) }

    // 动态列表状态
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
    var showNotificationsDialog by remember { mutableStateOf(openNotificationsInitially) }
    var notifications by remember { mutableStateOf<List<CommunityNotificationItem>>(emptyList()) }
    var showComposerDialog by remember { mutableStateOf(false) }
    var showFeedbackDialog by remember { mutableStateOf(false) }
    var previewImageUrl by remember { mutableStateOf<String?>(null) }

    // 图片内存缓存
    val imageCache = remember { mutableStateMapOf<String, ImageBitmap>() }

    fun ensureSignedIn(onReady: () -> Unit) {
        if (session?.uid != null) onReady()
        else {
            SnackbarController.show("请先设置一个社区昵称")
            showIdentityDialog = true
        }
    }

    LaunchedEffect(Unit) {
        runCatching { api.fetchSession() }.onSuccess { session = it }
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

    LaunchedEffect(showNotificationsDialog) {
        if (showNotificationsDialog && session?.uid != null) {
            runCatching { api.fetchNotifications() }.onSuccess { notifications = it }
        }
    }

    LaunchedEffect(activePost?.id) {
        val target = activePost ?: return@LaunchedEffect
        commentsLoading = true
        replyTarget = null
        commentDraft = ""
        runCatching { api.fetchComments(target.id) }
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
            activePost != null -> activePost = null
            activeFeedback != null -> activeFeedback = null
            else -> onBack()
        }
    }

    // 帖子详情全屏视图
    val detailPost = activePost
    if (detailPost != null) {
        Scaffold(
            modifier = modifier.fillMaxSize(),
            topBar = {
                TopAppBar(
                    title = { Text("帖子详情") },
                    navigationIcon = {
                        IconButton(onClick = { activePost = null }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                        }
                    },
                    actions = {
                        IconButton(onClick = {
                            scope.launch {
                                commentsLoading = true
                                runCatching { api.fetchComments(detailPost.id) }.onSuccess { postComments = it }
                                commentsLoading = false
                            }
                        }) { Icon(Icons.Outlined.Refresh, contentDescription = "刷新评论") }
                    },
                )
            },
            bottomBar = {
                if (!detailPost.locked) {
                    Surface(tonalElevation = 4.dp) {
                        Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp)) {
                            replyTarget?.let { target ->
                                Row(
                                    modifier = Modifier.fillMaxWidth().padding(bottom = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Text(
                                        "回复 @${target.author.nickname}",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = MaterialTheme.colorScheme.primary,
                                    )
                                    IconButton(onClick = { replyTarget = null }, modifier = Modifier.size(24.dp)) {
                                        Icon(Icons.Filled.Close, contentDescription = "取消回复", modifier = Modifier.size(16.dp))
                                    }
                                }
                            }
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                OutlinedTextField(
                                    value = commentDraft,
                                    onValueChange = { commentDraft = it },
                                    placeholder = { Text(if (session?.uid != null) "写下你的评论…" else "点击右上角设置昵称后评论") },
                                    maxLines = 3,
                                    modifier = Modifier.weight(1f),
                                )
                                IconButton(
                                    enabled = commentDraft.isNotBlank() && !commentSubmitting,
                                    onClick = {
                                        ensureSignedIn {
                                            commentSubmitting = true
                                            scope.launch {
                                                runCatching { api.createComment(detailPost.id, commentDraft, replyTarget?.id) }
                                                    .onSuccess {
                                                        commentDraft = ""
                                                        replyTarget = null
                                                        SnackbarController.show("评论已发送")
                                                        runCatching { api.fetchComments(detailPost.id) }.onSuccess { postComments = it }
                                                        posts = posts.map {
                                                            if (it.id == detailPost.id) it.copy(commentCount = it.commentCount + 1) else it
                                                        }
                                                    }
                                                    .onFailure { SnackbarController.show(it.message ?: "评论发送失败") }
                                                commentSubmitting = false
                                            }
                                        }
                                    },
                                ) {
                                    if (commentSubmitting) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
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
                        onVote = { optId ->
                            ensureSignedIn {
                                scope.launch {
                                    runCatching { api.votePoll(detailPost.id, optId) }
                                        .onSuccess { updated ->
                                            activePost = updated
                                            posts = posts.map { if (it.id == updated.id) updated else it }
                                        }
                                        .onFailure { SnackbarController.show(it.message ?: "投票失败") }
                                }
                            }
                        },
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
                    item { Text("暂无评论，快来抢沙发吧", color = MaterialTheme.colorScheme.onSurfaceVariant) }
                } else {
                    items(postComments, key = { it.id }) { comment ->
                        Card(
                            modifier = Modifier.fillMaxWidth().clickable { replyTarget = comment },
                            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                        ) {
                            Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(comment.author.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodyMedium)
                                    if (comment.developer || comment.author.developer) {
                                        DeveloperBadge()
                                    }
                                    Spacer(Modifier.weight(1f))
                                    Text(formatCommunityTime(comment.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                comment.parent?.let { p ->
                                    Surface(
                                        color = MaterialTheme.colorScheme.surfaceContainerHighest,
                                        shape = RoundedCornerShape(8.dp),
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Text(
                                            "回复 @${p.nickname}：${p.preview.orEmpty()}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                        )
                                    }
                                }
                                if (comment.body.isNotBlank()) {
                                    Text(comment.body, style = MaterialTheme.typography.bodyMedium)
                                }
                                if (comment.images.isNotEmpty()) {
                                    CommunityImagesRow(comment.images, api, imageCache) { previewImageUrl = it }
                                }
                            }
                        }
                    }
                }
            }
        }
        ImageLightbox(previewImageUrl, api, imageCache) { previewImageUrl = null }
        return
    }

    // 反馈详情全屏视图
    val detailFb = activeFeedback
    if (detailFb != null) {
        Scaffold(
            modifier = modifier.fillMaxSize(),
            topBar = {
                TopAppBar(
                    title = { Text("反馈详情") },
                    navigationIcon = {
                        IconButton(onClick = { activeFeedback = null }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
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
                            modifier = Modifier.weight(1f),
                        )
                        IconButton(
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
                            if (feedbackReplyBusy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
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
                    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                        Column(Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                TagPill(categoryLabel(detailFb.category), MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer)
                                statusLabel(detailFb.status)?.let {
                                    TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                                }
                                if (detailFb.appVersion.isNotBlank()) {
                                    Text("v${detailFb.appVersion}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                            Text(detailFb.title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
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
                    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                        Column(Modifier.fillMaxWidth().padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text(rep.nickname, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodyMedium)
                                if (rep.developer) DeveloperBadge()
                                Spacer(Modifier.weight(1f))
                                Text(formatCommunityTime(rep.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Text(rep.body, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            }
        }
        return
    }

    // 主社区页面
    Scaffold(
        modifier = modifier.fillMaxSize(),
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text("云取社区")
                        Text(
                            text = session?.nickname?.let { "当前身份：$it" } ?: "原生 API · 点击右上角设置昵称",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(onClick = { showNotificationsDialog = true }) {
                        Icon(Icons.Outlined.Notifications, contentDescription = "通知")
                    }
                    IconButton(onClick = { showIdentityDialog = true }) {
                        Icon(Icons.Outlined.Person, contentDescription = "社区身份")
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
                        })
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
                FloatingActionButton(
                    onClick = {
                        ensureSignedIn {
                            if (selectedTab == 0) showComposerDialog = true else showFeedbackDialog = true
                        }
                    },
                ) {
                    Icon(Icons.Filled.Add, contentDescription = if (selectedTab == 0) "发帖" else "提交反馈")
                }
            }
        },
    ) { innerPadding ->
        Column(Modifier.fillMaxSize().padding(innerPadding)) {
            PrimaryTabRow(selectedTabIndex = selectedTab) {
                Tab(selected = selectedTab == 0, onClick = { selectedTab = 0 }, text = { Text("动态广场") })
                Tab(selected = selectedTab == 1, onClick = { selectedTab = 1 }, text = { Text("问题反馈") })
                Tab(selected = selectedTab == 2, onClick = { selectedTab = 2 }, text = { Text("聊天室") })
            }

            when (selectedTab) {
                0 -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        categoryChips.forEach { (cat, label) ->
                            FilterChip(
                                selected = selectedCategory == cat,
                                onClick = { selectedCategory = cat },
                                label = { Text(label) },
                            )
                        }
                    }
                    PullToRefreshBox(
                        isRefreshing = postsLoading,
                        onRefresh = { postReload++ },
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
                            else -> LazyColumn(
                                modifier = Modifier.fillMaxSize(),
                                contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 4.dp, bottom = 88.dp),
                                verticalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                items(posts, key = { it.id }) { post ->
                                    PostCard(
                                        post = post,
                                        api = api,
                                        imageCache = imageCache,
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
                                        onVote = { optId ->
                                            ensureSignedIn {
                                                scope.launch {
                                                    runCatching { api.votePoll(post.id, optId) }
                                                        .onSuccess { updated -> posts = posts.map { if (it.id == updated.id) updated else it } }
                                                        .onFailure { SnackbarController.show(it.message ?: "投票失败") }
                                                }
                                            }
                                        },
                                    )
                                }
                                if (nextCursor != null) {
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
                                            ) { Text(if (loadingMore) "加载中…" else "加载更多") }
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
                            else -> LazyColumn(
                                modifier = Modifier.fillMaxSize(),
                                contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 10.dp, bottom = 88.dp),
                                verticalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                items(feedbacks, key = { it.id }) { fb ->
                                    Card(
                                        modifier = Modifier.fillMaxWidth().clickable { activeFeedback = fb },
                                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                                    ) {
                                        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                                TagPill(categoryLabel(fb.category), MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer)
                                                statusLabel(fb.status)?.let {
                                                    TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                                                }
                                                Spacer(Modifier.weight(1f))
                                                Text(formatCommunityTime(fb.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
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
                                contentPadding = PaddingValues(12.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(chatMessages, key = { it.id }) { msg ->
                                    Surface(
                                        shape = RoundedCornerShape(12.dp),
                                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                                        modifier = Modifier.fillMaxWidth(),
                                    ) {
                                        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                            Row(horizontalArrangement = Arrangement.SpaceBetween, modifier = Modifier.fillMaxWidth()) {
                                                Text(msg.nickname, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
                                                Text(formatCommunityTime(msg.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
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
                                    modifier = Modifier.weight(1f),
                                )
                                IconButton(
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
                                    if (chatSending) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                                    else Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送")
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // 发帖弹窗
    if (showComposerDialog) {
        var bodyText by remember { mutableStateOf("") }
        var postCategory by remember { mutableStateOf("discussion") }
        var submitting by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { if (!submitting) showComposerDialog = false },
            title = { Text("发布社区动态") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
                        listOf("discussion" to "讨论", "bug" to "报错", "idea" to "建议", "question" to "提问").forEach { (k, l) ->
                            FilterChip(selected = postCategory == k, onClick = { postCategory = k }, label = { Text(l) })
                        }
                    }
                    OutlinedTextField(
                        value = bodyText,
                        onValueChange = { bodyText = it },
                        placeholder = { Text("分享使用体验、提出建议或反馈问题…") },
                        minLines = 4,
                        maxLines = 8,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    enabled = bodyText.isNotBlank() && !submitting,
                    onClick = {
                        submitting = true
                        scope.launch {
                            runCatching { api.createPost(bodyText, postCategory) }
                                .onSuccess {
                                    showComposerDialog = false
                                    SnackbarController.show("动态发布成功")
                                    postReload++
                                }
                                .onFailure { SnackbarController.show(it.message ?: "发布失败") }
                            submitting = false
                        }
                    },
                ) { Text(if (submitting) "发布中…" else "发布") }
            },
            dismissButton = {
                TextButton(onClick = { showComposerDialog = false }, enabled = !submitting) { Text("取消") }
            },
        )
    }

    // 提交反馈弹窗
    if (showFeedbackDialog) {
        var fbCat by remember { mutableStateOf("bug") }
        var fbTitle by remember { mutableStateOf("") }
        var fbBody by remember { mutableStateOf("") }
        var submitting by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { if (!submitting) showFeedbackDialog = false },
            title = { Text("提交问题反馈") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf("bug" to "问题", "idea" to "建议", "question" to "咨询").forEach { (k, l) ->
                            FilterChip(selected = fbCat == k, onClick = { fbCat = k }, label = { Text(l) })
                        }
                    }
                    OutlinedTextField(value = fbTitle, onValueChange = { fbTitle = it }, label = { Text("标题（3–100字）") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = fbBody, onValueChange = { fbBody = it }, label = { Text("详细描述（至少5字）") }, minLines = 3, maxLines = 6, modifier = Modifier.fillMaxWidth())
                }
            },
            confirmButton = {
                Button(
                    enabled = fbTitle.trim().length >= 3 && fbBody.trim().length >= 5 && !submitting,
                    onClick = {
                        submitting = true
                        scope.launch {
                            runCatching { api.submitFeedback(fbCat, fbTitle, fbBody) }
                                .onSuccess {
                                    showFeedbackDialog = false
                                    SnackbarController.show("反馈已提交")
                                    runCatching { api.fetchFeedback(0) }.onSuccess { feedbacks = it }
                                }
                                .onFailure { SnackbarController.show(it.message ?: "提交失败") }
                            submitting = false
                        }
                    },
                ) { Text(if (submitting) "提交中…" else "提交") }
            },
            dismissButton = {
                TextButton(onClick = { showFeedbackDialog = false }, enabled = !submitting) { Text("取消") }
            },
        )
    }

    // 社区身份弹窗（设置昵称 / 恢复找回码）
    if (showIdentityDialog) {
        var nickInput by remember(session) { mutableStateOf(session?.nickname.orEmpty()) }
        var recoverInput by remember { mutableStateOf("") }
        var busy by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { if (!busy) showIdentityDialog = false },
            title = { Text("社区身份") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    session?.uid?.let { uid ->
                        Text("UID：$uid", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    OutlinedTextField(
                        value = nickInput,
                        onValueChange = { nickInput = it },
                        label = { Text(if (session?.uid != null) "修改昵称" else "设置昵称") },
                        singleLine = true,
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
                                        session = it
                                        SnackbarController.show("社区昵称已保存")
                                    }
                                    .onFailure { SnackbarController.show(it.message ?: "保存失败") }
                                busy = false
                            }
                        },
                    ) { Text(if (session?.uid != null) "更新昵称" else "创建社区身份") }

                    session?.recoveryCode?.let { code ->
                        Surface(color = MaterialTheme.colorScheme.surfaceContainerHigh, shape = RoundedCornerShape(8.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text("找回码已保存（点击复制）", style = MaterialTheme.typography.bodySmall)
                                TextButton(onClick = {
                                    clipboard.setText(AnnotatedString(code))
                                    SnackbarController.show("找回码已复制，请妥善保存")
                                }) { Text("复制") }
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
                                        session = it
                                        recoverInput = ""
                                        SnackbarController.show("已恢复社区身份：${it.nickname}")
                                    }
                                    .onFailure { SnackbarController.show(it.message ?: "找回失败") }
                                busy = false
                            }
                        },
                    ) { Text("通过找回码恢复") }
                }
            },
            confirmButton = { TextButton(onClick = { showIdentityDialog = false }) { Text("完成") } },
        )
    }

    // 通知弹窗
    if (showNotificationsDialog) {
        AlertDialog(
            onDismissRequest = { showNotificationsDialog = false },
            title = { Text("消息通知") },
            text = {
                Column(
                    modifier = Modifier.fillMaxWidth().heightIn(max = 360.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (session?.uid == null) {
                        Text("设置社区昵称后即可接收评论与回复通知。", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    } else if (notifications.isEmpty()) {
                        Text("暂时没有新通知。", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    } else {
                        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            items(notifications, key = { it.id }) { n ->
                                Surface(
                                    color = if (n.read) MaterialTheme.colorScheme.surfaceContainerLow else MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.4f),
                                    shape = RoundedCornerShape(10.dp),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Column(Modifier.padding(10.dp)) {
                                        Text(n.preview.ifBlank { "收到一条新互动" }, style = MaterialTheme.typography.bodySmall, maxLines = 3)
                                        Text(formatCommunityTime(n.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                }
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    scope.launch { api.markAllNotificationsRead() }
                    showNotificationsDialog = false
                }) { Text("全部已读") }
            },
        )
    }

    ImageLightbox(previewImageUrl, api, imageCache) { previewImageUrl = null }
}

@Composable
private fun PostCard(
    post: CommunityPost,
    api: NativeCommunityClient,
    imageCache: MutableMap<String, ImageBitmap>,
    onOpenDetail: () -> Unit,
    onPreviewImage: (String) -> Unit,
    onToggleLike: (Boolean) -> Unit,
    onVote: (String) -> Unit,
) {
    Card(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onOpenDetail),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Box(
                    modifier = Modifier.size(28.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        post.author.nickname.take(1).ifBlank { "云" },
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                        fontWeight = FontWeight.Bold,
                    )
                }
                Text(post.author.nickname, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold)
                if (post.developer || post.author.developer) DeveloperBadge()
                if (post.pinned) {
                    Icon(Icons.Filled.PushPin, contentDescription = "置顶", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(15.dp))
                }
                Spacer(Modifier.weight(1f))
                TagPill(categoryLabel(post.category), MaterialTheme.colorScheme.surfaceContainerHigh, MaterialTheme.colorScheme.onSurfaceVariant)
                statusLabel(post.status)?.let {
                    TagPill(it, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
                }
            }

            if (post.body.isNotBlank()) {
                Text(post.body, style = MaterialTheme.typography.bodyMedium)
            }

            if (post.images.isNotEmpty()) {
                CommunityImagesRow(post.images, api, imageCache, onPreviewImage)
            }

            post.poll?.let { poll ->
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = MaterialTheme.colorScheme.surfaceContainer,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        poll.options.forEach { opt ->
                            val ratio = if (poll.total > 0) opt.votes.toFloat() / poll.total.toFloat() else 0f
                            val picked = poll.yourVote == opt.id
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable(enabled = !poll.closed) { onVote(opt.id) }
                                    .padding(vertical = 4.dp),
                            ) {
                                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                    Text(
                                        (if (picked) "✓ " else "") + opt.label,
                                        style = MaterialTheme.typography.bodySmall,
                                        fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Normal,
                                    )
                                    Text("${opt.votes} 票", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                LinearProgressIndicator(
                                    progress = { ratio },
                                    modifier = Modifier.fillMaxWidth().padding(top = 3.dp).height(5.dp).clip(RoundedCornerShape(4.dp)),
                                )
                            }
                        }
                        Text(
                            if (poll.closed) "投票已结束 · 共 ${poll.total} 票" else "点击选项投票 · 共 ${poll.total} 票",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                Text(formatCommunityTime(post.createdAt), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Spacer(Modifier.weight(1f))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier.clickable { onToggleLike(!post.liked) }.padding(4.dp),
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
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier.clickable(onClick = onOpenDetail).padding(4.dp),
                ) {
                    Icon(Icons.Outlined.ChatBubbleOutline, contentDescription = "评论", tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(18.dp))
                    Text("${post.commentCount}", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

@Composable
private fun CommunityImagesRow(
    images: List<CommunityImage>,
    api: NativeCommunityClient,
    cache: MutableMap<String, ImageBitmap>,
    onPreview: (String) -> Unit,
) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
        images.forEach { img ->
            val bmp = cache[img.url]
            LaunchedEffect(img.url) {
                if (cache[img.url] == null) {
                    val bytes = api.downloadMediaBytes(img.url)
                    if (bytes != null) {
                        val decoded = runCatching {
                            BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap()
                        }.getOrNull()
                        if (decoded != null) cache[img.url] = decoded
                    }
                }
            }
            Box(
                modifier = Modifier
                    .size(116.dp)
                    .clip(RoundedCornerShape(10.dp))
                    .background(MaterialTheme.colorScheme.surfaceContainerHigh)
                    .clickable { onPreview(img.url) },
                contentAlignment = Alignment.Center,
            ) {
                if (bmp != null) {
                    Image(bmp, contentDescription = "附图", contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                } else {
                    CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                }
            }
        }
    }
}

@Composable
private fun ImageLightbox(
    url: String?,
    api: NativeCommunityClient,
    cache: MutableMap<String, ImageBitmap>,
    onDismiss: () -> Unit,
) {
    if (url == null) return
    val bmp = cache[url]
    LaunchedEffect(url) {
        if (cache[url] == null) {
            val bytes = api.downloadMediaBytes(url)
            if (bytes != null) {
                runCatching { BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap() }
                    .getOrNull()?.let { cache[url] = it }
            }
        }
    }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Box(
            modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.92f)).clickable(onClick = onDismiss),
            contentAlignment = Alignment.Center,
        ) {
            if (bmp != null) {
                Image(bmp, contentDescription = "大图预览", contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize().padding(16.dp))
            } else {
                CircularProgressIndicator(color = Color.White)
            }
        }
    }
}

@Composable
private fun DeveloperBadge() {
    TagPill("开发者", MaterialTheme.colorScheme.primary, MaterialTheme.colorScheme.onPrimary)
}

@Composable
private fun TagPill(text: String, bg: Color, fg: Color) {
    Surface(color = bg, shape = RoundedCornerShape(6.dp)) {
        Text(
            text = text,
            color = fg,
            style = MaterialTheme.typography.labelSmall,
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
        )
    }
}
