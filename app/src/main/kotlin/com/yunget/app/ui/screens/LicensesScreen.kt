/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 */

package com.yunget.app.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.SnackbarHost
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
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yunget.app.data.about.OpenSourceRepository
import com.yunget.app.data.about.ProjectLegalDoc
import com.yunget.app.data.about.ThirdPartyLibrary
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.rememberGlobalSnackbarHostState

enum class LicensesTab {
    THIRD_PARTY,
    PROJECT,
}

data class LicenseReaderRequest(
    val title: String,
    val subtitle: String,
    val badge: String,
    val assetPath: String,
    val externalUrl: String,
)

/**
 * 完整的开源许可与第三方组件浏览器（支持实时搜索、SPDX 协议筛选、卡片平滑展开与全屏可选择/可复制全文阅读）。
 * 所有许可文本均打包自真实协议原文，离线可用。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LicensesScreen(
    onBack: () -> Unit,
    initialTab: LicensesTab = LicensesTab.THIRD_PARTY,
    initialDocId: String? = null,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val snackbarHostState = rememberGlobalSnackbarHostState()
    val scrollBehavior = TopAppBarDefaults.pinnedScrollBehavior()

    var activeTab by remember(initialTab) { mutableStateOf(initialTab) }
    var libraries by remember { mutableStateOf<List<ThirdPartyLibrary>>(emptyList()) }
    var query by remember { mutableStateOf("") }
    var selectedSpdxFilter by remember { mutableStateOf("全部") }
    var expandedId by remember { mutableStateOf<String?>(null) }
    var readerRequest by remember(initialDocId) {
        mutableStateOf(
            initialDocId?.let { id ->
                OpenSourceRepository.projectDocs.firstOrNull { it.id == id }?.toReaderRequest()
            }
        )
    }

    LaunchedEffect(Unit) {
        libraries = OpenSourceRepository.loadThirdPartyCatalog(context)
    }

    BackHandler(enabled = true) {
        if (readerRequest != null && initialDocId == null) {
            readerRequest = null
        } else {
            onBack()
        }
    }

    val openLink: (String) -> Unit = { url ->
        runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
            .onFailure { SnackbarController.show("无法打开链接，请检查是否已安装浏览器") }
    }

    val activeReader = readerRequest
    if (activeReader != null) {
        LicenseFullTextReader(
            request = activeReader,
            onBack = {
                if (initialDocId != null) onBack() else readerRequest = null
            },
            onOpenExternal = { openLink(activeReader.externalUrl) },
            modifier = modifier,
        )
        return
    }

    val spdxFilters = remember { listOf("全部", "Apache-2.0", "MIT", "BSD", "LGPL", "其他") }
    val filteredLibraries = remember(libraries, query, selectedSpdxFilter) {
        val q = query.trim().lowercase()
        libraries.filter { lib ->
            val matchFilter = when (selectedSpdxFilter) {
                "全部" -> true
                "Apache-2.0" -> lib.spdx.contains("Apache", ignoreCase = true)
                "MIT" -> lib.spdx.contains("MIT", ignoreCase = true)
                "BSD" -> lib.spdx.contains("BSD", ignoreCase = true)
                "LGPL" -> lib.spdx.contains("LGPL", ignoreCase = true) || lib.spdx.contains("GPL", ignoreCase = true)
                else -> !lib.spdx.contains("Apache", ignoreCase = true) &&
                    !lib.spdx.contains("MIT", ignoreCase = true) &&
                    !lib.spdx.contains("BSD", ignoreCase = true) &&
                    !lib.spdx.contains("LGPL", ignoreCase = true)
            }
            val matchQuery = q.isEmpty() ||
                lib.name.lowercase().contains(q) ||
                lib.author.lowercase().contains(q) ||
                lib.spdx.lowercase().contains(q) ||
                lib.category.lowercase().contains(q) ||
                lib.summary.lowercase().contains(q)
            matchFilter && matchQuery
        }
    }

    Scaffold(
        modifier = modifier.fillMaxSize().nestedScroll(scrollBehavior.nestedScrollConnection),
        containerColor = MaterialTheme.colorScheme.surface,
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("开源许可与组件") },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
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
            modifier = Modifier.fillMaxSize().padding(innerPadding),
            contentAlignment = Alignment.TopCenter,
        ) {
            LazyColumn(
                modifier = Modifier.widthIn(max = 720.dp).fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 28.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item(key = "segmented_tabs") {
                    SingleChoiceSegmentedButtonRow(modifier = Modifier.fillMaxWidth()) {
                        SegmentedButton(
                            selected = activeTab == LicensesTab.THIRD_PARTY,
                            onClick = { activeTab = LicensesTab.THIRD_PARTY },
                            shape = SegmentedButtonDefaults.itemShape(index = 0, count = 2),
                        ) {
                            Text("第三方组件 (${libraries.size})")
                        }
                        SegmentedButton(
                            selected = activeTab == LicensesTab.PROJECT,
                            onClick = { activeTab = LicensesTab.PROJECT },
                            shape = SegmentedButtonDefaults.itemShape(index = 1, count = 2),
                        ) {
                            Text("项目协议 (${OpenSourceRepository.projectDocs.size})")
                        }
                    }
                }

                if (activeTab == LicensesTab.PROJECT) {
                    item(key = "project_summary") {
                        Card(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(22.dp),
                            colors = CardDefaults.cardColors(
                                containerColor = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.55f),
                            ),
                        ) {
                            Column(
                                modifier = Modifier.padding(16.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Text(
                                    "完整协议原文已离线内置",
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = MaterialTheme.colorScheme.onSurface,
                                )
                                Text(
                                    "云取依据 GNU AGPL-3.0 开源发布。点击下方任意文档即可在应用内直接翻阅、检索与复制完整协议正文，无需依赖外部网页。",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                    items(
                        items = OpenSourceRepository.projectDocs,
                        key = { "doc_${it.id}" },
                    ) { doc ->
                        Card(
                            onClick = { readerRequest = doc.toReaderRequest() },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(22.dp),
                            colors = CardDefaults.cardColors(
                                containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                            ),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(16.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(14.dp),
                            ) {
                                Surface(
                                    shape = RoundedCornerShape(14.dp),
                                    color = MaterialTheme.colorScheme.primaryContainer,
                                    modifier = Modifier.size(44.dp),
                                ) {
                                    Box(contentAlignment = Alignment.Center) {
                                        Icon(
                                            if (doc.id == "claude-policy") Icons.Outlined.Shield else Icons.Outlined.Description,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.onPrimaryContainer,
                                        )
                                    }
                                }
                                Column(
                                    modifier = Modifier.weight(1f),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        Text(
                                            doc.title,
                                            style = MaterialTheme.typography.titleSmall,
                                            fontWeight = FontWeight.SemiBold,
                                            modifier = Modifier.weight(1f, fill = false),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        LicenseSpdxBadge(doc.badge)
                                    }
                                    Text(
                                        doc.subtitle,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                Icon(
                                    Icons.Outlined.ExpandMore,
                                    contentDescription = "阅读全文",
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                } else {
                    item(key = "search_and_filters") {
                        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            OutlinedTextField(
                                value = query,
                                onValueChange = { query = it },
                                modifier = Modifier.fillMaxWidth(),
                                placeholder = { Text("搜索组件名、作者、分类或协议…") },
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
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState()),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                spdxFilters.forEach { label ->
                                    FilterChip(
                                        selected = selectedSpdxFilter == label,
                                        onClick = { selectedSpdxFilter = label },
                                        label = { Text(label) },
                                    )
                                }
                            }
                            Text(
                                "共匹配 ${filteredLibraries.size} / ${libraries.size} 项开源组件 · 点击条目可展开并阅读完整许可全文",
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 4.dp),
                            )
                        }
                    }

                    if (filteredLibraries.isEmpty()) {
                        item(key = "empty_filter") {
                            Card(
                                modifier = Modifier.fillMaxWidth(),
                                shape = RoundedCornerShape(22.dp),
                                colors = CardDefaults.cardColors(
                                    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                                ),
                            ) {
                                Column(
                                    modifier = Modifier.fillMaxWidth().padding(24.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Text("未找到匹配的开源组件", style = MaterialTheme.typography.titleSmall)
                                    OutlinedButton(onClick = {
                                        query = ""
                                        selectedSpdxFilter = "全部"
                                    }) {
                                        Text("重置筛选")
                                    }
                                }
                            }
                        }
                    } else {
                        items(
                            items = filteredLibraries,
                            key = { "lib_${it.id}" },
                        ) { lib ->
                            val isExpanded = expandedId == lib.id
                            ThirdPartyLibraryCard(
                                lib = lib,
                                expanded = isExpanded,
                                onToggleExpand = {
                                    expandedId = if (isExpanded) null else lib.id
                                },
                                onOpenFullLicense = {
                                    readerRequest = LicenseReaderRequest(
                                        title = lib.name,
                                        subtitle = "${lib.author} · v${lib.version} · ${lib.category}",
                                        badge = lib.spdx,
                                        assetPath = lib.licenseFile,
                                        externalUrl = lib.url,
                                    )
                                },
                                onOpenHomepage = { openLink(lib.url) },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ThirdPartyLibraryCard(
    lib: ThirdPartyLibrary,
    expanded: Boolean,
    onToggleExpand: () -> Unit,
    onOpenFullLicense: () -> Unit,
    onOpenHomepage: () -> Unit,
) {
    Card(
        onClick = onToggleExpand,
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
        ),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(15.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    Text(
                        text = lib.name,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = "${lib.author} · v${lib.version}",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                LicenseSpdxBadge(lib.spdx)
                Icon(
                    imageVector = if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                    contentDescription = if (expanded) "收起" else "展开",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Text(
                text = lib.summary,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            AnimatedVisibility(
                visible = expanded,
                enter = expandVertically() + fadeIn(),
                exit = shrinkVertically() + fadeOut(),
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            "所属模块：${lib.category}",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            when (lib.platform) {
                                "android" -> "Android"
                                "windows" -> "Windows"
                                else -> "双端共享"
                            },
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.primary,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        FilledTonalButton(
                            onClick = onOpenFullLicense,
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Outlined.Description, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.size(6.dp))
                            Text("查看完整许可")
                        }
                        OutlinedButton(
                            onClick = onOpenHomepage,
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Outlined.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.size(6.dp))
                            Text("项目主页")
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun LicenseFullTextReader(
    request: LicenseReaderRequest,
    onBack: () -> Unit,
    onOpenExternal: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val snackbarHostState = rememberGlobalSnackbarHostState()
    var content by remember(request.assetPath) { mutableStateOf<String?>(null) }

    LaunchedEffect(request.assetPath) {
        content = OpenSourceRepository.loadLicenseText(context, request.assetPath)
    }

    Scaffold(
        modifier = modifier.fillMaxSize(),
        containerColor = MaterialTheme.colorScheme.surface,
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text(
                            request.title,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Text(
                            request.subtitle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                },
                navigationIcon = {
                    IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                actions = {
                    IconButton(
                        enabled = !content.isNullOrEmpty(),
                        onClick = {
                            val text = content ?: return@IconButton
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                            cm?.setPrimaryClip(ClipData.newPlainText(request.title, text))
                            SnackbarController.show("已复制许可全文")
                        },
                    ) {
                        Icon(Icons.Outlined.ContentCopy, contentDescription = "复制全文")
                    }
                    if (request.externalUrl.isNotBlank()) {
                        IconButton(onClick = onOpenExternal) {
                            Icon(Icons.Outlined.OpenInNew, contentDescription = "在浏览器打开")
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                    scrolledContainerColor = MaterialTheme.colorScheme.surfaceContainer,
                ),
            )
        },
    ) { innerPadding ->
        Box(
            modifier = Modifier.fillMaxSize().padding(innerPadding),
            contentAlignment = Alignment.TopCenter,
        ) {
            val loaded = content
            if (loaded == null) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator()
                }
            } else {
                Column(
                    modifier = Modifier
                        .widthIn(max = 760.dp)
                        .fillMaxSize()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        LicenseSpdxBadge(request.badge)
                        Text(
                            "离线完整原文 · 长按可自由划词复制",
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(18.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerLow,
                    ) {
                        SelectionContainer {
                            Text(
                                text = loaded,
                                modifier = Modifier.padding(16.dp),
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontFamily = FontFamily.Monospace,
                                    lineHeight = 19.sp,
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }
                    Spacer(Modifier.height(16.dp))
                }
            }
        }
    }
}

@Composable
private fun LicenseSpdxBadge(spdx: String) {
    Surface(
        shape = RoundedCornerShape(999.dp),
        color = MaterialTheme.colorScheme.tertiaryContainer,
    ) {
        Text(
            text = spdx,
            modifier = Modifier.padding(horizontal = 9.dp, vertical = 3.dp),
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onTertiaryContainer,
            maxLines = 1,
        )
    }
}

private fun ProjectLegalDoc.toReaderRequest(): LicenseReaderRequest = LicenseReaderRequest(
    title = title,
    subtitle = subtitle,
    badge = badge,
    assetPath = assetPath,
    externalUrl = externalUrl,
)
