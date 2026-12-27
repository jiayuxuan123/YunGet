package com.yunget.app.ui.screens

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.isSystemInDarkTheme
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.Undo
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowDownward
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Restore
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.components.AppChoiceGroup
import com.yunget.app.ui.navigation.MainTab
import com.yunget.app.ui.theme.LocalUiMetrics
import com.yunget.app.ui.theme.LocalYunUiPalette
import com.yunget.app.ui.theme.LocalYunUiStyle
import com.yunget.app.ui.theme.ThemeController
import com.yunget.app.ui.theme.UiMetrics
import com.yunget.app.ui.theme.YunLayoutBlock
import com.yunget.app.ui.theme.YunUiPaletteSpec
import com.yunget.app.ui.theme.YunUiProgressBar
import com.yunget.app.ui.theme.YunUiStyleSpec
import com.yunget.app.ui.theme.YunUiThemePreset
import com.yunget.app.ui.theme.YunUiThemeRegistry
import com.yunget.app.ui.theme.buildAppTypography
import com.yunget.app.ui.theme.buildYunUiShapes
import com.yunget.app.ui.theme.yunUiButtonShape
import com.yunget.app.ui.theme.yunUiCardBorder
import com.yunget.app.ui.theme.yunUiCardContainerColor
import com.yunget.app.ui.theme.yunUiCardShadowElevation
import com.yunget.app.ui.theme.yunUiCardShape
import com.yunget.ui.render.YunAndroidHardwareProbe
import com.yunget.ui.render.YunGenUISurface
import java.util.Locale
import kotlin.math.roundToInt

private data class StudioDraft(
    val name: String,
    val description: String,
    val light: YunUiPaletteSpec,
    val dark: YunUiPaletteSpec,
    val style: YunUiStyleSpec,
    val homeEnabled: Boolean,
    val cardTitle: String,
    val blocks: List<YunLayoutBlock>,
    val layoutJson: String,
) {
    fun toPreset(): YunUiThemePreset = YunUiThemePreset(
        id = YunUiThemeRegistry.CUSTOM_THEME_ID,
        name = name.trim().ifBlank { "我的主题" },
        badge = "自定义",
        description = description.trim(),
        light = light,
        dark = dark,
        style = style.normalized(),
        homeLayoutJson = if (homeEnabled) layoutJson else null,
    )

    fun toExportedV2Json(): String = YunUiThemeRegistry.exportThemeJson(
        preset = toPreset(),
        style = style.normalized(),
        homeLayoutJson = layoutJson.takeIf { it.isNotBlank() },
    )
}

private enum class PaletteRole(
    val key: String,
    val label: String,
    val group: Int,
    val getter: (YunUiPaletteSpec) -> Color,
    val setter: (YunUiPaletteSpec, Color) -> YunUiPaletteSpec,
) {
    CANVAS("canvas", "画布底色", 0, { it.canvas }, { p, c -> p.copy(canvas = c) }),
    SURFACE("surface", "次级容器", 0, { it.surface }, { p, c -> p.copy(surface = c) }),
    SURFACE_RAISED("surfaceRaised", "卡片表面", 0, { it.surfaceRaised }, { p, c -> p.copy(surfaceRaised = c) }),
    SURFACE_SUBTLE("surfaceSubtle", "柔化底色", 0, { it.surfaceSubtle }, { p, c -> p.copy(surfaceSubtle = c) }),

    INK("ink", "主正文", 1, { it.ink }, { p, c -> p.copy(ink = c) }),
    INK_SECONDARY("inkSecondary", "辅助文字", 1, { it.inkSecondary }, { p, c -> p.copy(inkSecondary = c) }),
    BORDER("border", "常规边框", 1, { it.border }, { p, c -> p.copy(border = c) }),
    BORDER_STRONG("borderStrong", "强调边框", 1, { it.borderStrong }, { p, c -> p.copy(borderStrong = c) }),

    ACCENT("accent", "主强调色", 2, { it.accent }, { p, c -> p.copy(accent = c) }),
    ACCENT_SOFT("accentSoft", "浅强调底", 2, { it.accentSoft }, { p, c -> p.copy(accentSoft = c) }),
    ON_ACCENT("onAccent", "主色文字", 2, { it.onAccent }, { p, c -> p.copy(onAccent = c) }),
    SECONDARY("secondary", "次强调色", 2, { it.secondary }, { p, c -> p.copy(secondary = c) }),

    OK("ok", "成功状态", 3, { it.ok }, { p, c -> p.copy(ok = c) }),
    WARN("warn", "警告状态", 3, { it.warn }, { p, c -> p.copy(warn = c) }),
    RISK("risk", "危险状态", 3, { it.risk }, { p, c -> p.copy(risk = c) }),
    RISK_SOFT("riskSoft", "危险底色", 3, { it.riskSoft }, { p, c -> p.copy(riskSoft = c) }),
}

private val QUICK_SWATCHES = listOf(
    Color(0xFF1668E8), Color(0xFF1D4E89), Color(0xFF0F766E), Color(0xFF24745A),
    Color(0xFFB74C12), Color(0xFFC2185B), Color(0xFF6750A4), Color(0xFF1C1917),
    Color(0xFFFFFFFF), Color(0xFFF5F6F8), Color(0xFF16181D), Color(0xFF0B0C0E),
)

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun YunUiStudioScreen(
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val systemDark = isSystemInDarkTheme()
    BackHandler(onBack = onBack)

    val startedInDynamic = remember {
        ThemeController.colorMode == 0 && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    }
    var keepDynamicColor by rememberSaveable { mutableStateOf(startedInDynamic) }

    val initialDraft = remember {
        val activePreset = YunUiThemeRegistry.resolveActivePreset(
            ThemeController.yunUiThemeId,
            ThemeController.customYunUiThemeJson,
        )
        val (initLight, initDark, initName) = if (startedInDynamic && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            Triple(
                YunUiThemeRegistry.paletteFromColorScheme(dynamicLightColorScheme(context), dark = false),
                YunUiThemeRegistry.paletteFromColorScheme(dynamicDarkColorScheme(context), dark = true),
                "动态壁纸派生",
            )
        } else {
            Triple(activePreset.light, activePreset.dark, activePreset.name)
        }
        val rawIr = ThemeController.customHomeSurfaceJson.ifBlank { YunUiThemeRegistry.PRESET_QUICK_HUB_IR }
        val (cardTitle, blocks) = YunUiThemeRegistry.parseLayoutBlocks(rawIr)
        val initialBlocks = blocks.ifEmpty {
            YunUiThemeRegistry.parseLayoutBlocks(YunUiThemeRegistry.PRESET_QUICK_HUB_IR).second
        }
        StudioDraft(
            name = initName,
            description = activePreset.description,
            light = initLight,
            dark = initDark,
            style = ThemeController.yunUiStyle.normalized(),
            homeEnabled = ThemeController.customHomeSurfaceEnabled,
            cardTitle = cardTitle.ifBlank { "极速控制面板" },
            blocks = initialBlocks,
            layoutJson = rawIr,
        )
    }

    var draft by remember { mutableStateOf(initialDraft) }
    var undoStack by remember { mutableStateOf<List<StudioDraft>>(emptyList()) }
    var redoStack by remember { mutableStateOf<List<StudioDraft>>(emptyList()) }
    var dragSnapshot by remember { mutableStateOf<StudioDraft?>(null) }

    var editDark by rememberSaveable {
        mutableStateOf(
            when (ThemeController.darkMode) {
                1 -> false
                2 -> true
                else -> systemDark
            },
        )
    }
    var stageScene by rememberSaveable { mutableIntStateOf(0) } // 0=下载卡片 1=解析与控件 2=首页自定义布局
    var stageExpanded by rememberSaveable { mutableStateOf(true) }
    var selectedTab by rememberSaveable { mutableIntStateOf(0) } // 0=色彩 1=形体 2=布局 3=代码
    var selectedMood by rememberSaveable { mutableStateOf(YunUiThemeRegistry.MOOD_NEUTRAL) }
    var expandedRoleName by rememberSaveable { mutableStateOf<String?>(null) }

    // 代码标签页同步文本
    var codeText by remember { mutableStateOf(initialDraft.toExportedV2Json()) }
    var codeDirty by remember { mutableStateOf(false) }

    fun flushPendingDrag() {
        val pending = dragSnapshot ?: return
        if (pending != draft) {
            undoStack = (undoStack + pending).takeLast(40)
            redoStack = emptyList()
        }
        dragSnapshot = null
    }

    fun pushEdit(syncCode: Boolean = true, transform: (StudioDraft) -> StudioDraft) {
        flushPendingDrag()
        val next = transform(draft)
        if (next == draft) return
        undoStack = (undoStack + draft).takeLast(40)
        redoStack = emptyList()
        draft = next
        if (syncCode) {
            codeText = next.toExportedV2Json()
            codeDirty = false
        }
    }

    fun liveDragEdit(transform: (StudioDraft) -> StudioDraft) {
        if (dragSnapshot == null) dragSnapshot = draft
        val next = transform(draft)
        draft = next
        codeText = next.toExportedV2Json()
        codeDirty = false
    }

    fun finishDragEdit() {
        flushPendingDrag()
    }

    fun performUndo() {
        flushPendingDrag()
        if (undoStack.isEmpty()) return
        val prev = undoStack.last()
        undoStack = undoStack.dropLast(1)
        redoStack = (redoStack + draft).takeLast(40)
        draft = prev
        codeText = prev.toExportedV2Json()
        codeDirty = false
    }

    fun performRedo() {
        flushPendingDrag()
        if (redoStack.isEmpty()) return
        val next = redoStack.last()
        redoStack = redoStack.dropLast(1)
        undoStack = (undoStack + draft).takeLast(40)
        draft = next
        codeText = next.toExportedV2Json()
        codeDirty = false
    }

    val activePalette = if (editDark) draft.dark else draft.light
    val bodyRatio = remember(activePalette) {
        minOf(
            YunUiThemeRegistry.contrastRatio(activePalette.ink, activePalette.canvas),
            YunUiThemeRegistry.contrastRatio(activePalette.ink, activePalette.surfaceRaised),
        )
    }
    val subRatio = remember(activePalette) {
        minOf(
            YunUiThemeRegistry.contrastRatio(activePalette.inkSecondary, activePalette.canvas),
            YunUiThemeRegistry.contrastRatio(activePalette.inkSecondary, activePalette.surfaceRaised),
        )
    }
    val buttonRatio = remember(activePalette) {
        YunUiThemeRegistry.contrastRatio(activePalette.onAccent, activePalette.accent)
    }
    val contrastPass = bodyRatio >= 4.5f && subRatio >= 4.5f && buttonRatio >= 4.5f

    Scaffold(
        modifier = modifier.fillMaxSize(),
        containerColor = MaterialTheme.colorScheme.background,
        topBar = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surface),
            ) {
                TopAppBar(
                    title = {
                        Text(
                            text = "YunUI 工作室",
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    },
                    navigationIcon = {
                        IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                        }
                    },
                    actions = {
                        IconButton(
                            onClick = { performUndo() },
                            enabled = undoStack.isNotEmpty(),
                        ) {
                            Icon(Icons.AutoMirrored.Outlined.Undo, contentDescription = "撤销")
                        }
                        IconButton(
                            onClick = { performRedo() },
                            enabled = redoStack.isNotEmpty(),
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.Undo,
                                contentDescription = "重做",
                                modifier = Modifier.graphicsLayer { scaleX = -1f },
                            )
                        }
                        Button(
                            onClick = {
                                flushPendingDrag()
                                ThemeController.applyStudioConfig(
                                    context = context,
                                    preset = draft.toPreset(),
                                    style = draft.style,
                                    homeEnabled = draft.homeEnabled,
                                    homeLayoutJson = draft.layoutJson,
                                    preserveDynamicColor = keepDynamicColor,
                                )
                                SnackbarController.show(
                                    if (keepDynamicColor) "已应用形体与布局（保留系统动态色彩）"
                                    else "已应用 YunUI 自定义主题配置",
                                )
                            },
                            modifier = Modifier.padding(end = 10.dp).height(36.dp),
                            shape = yunUiButtonShape(draft.style),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                        ) {
                            Icon(Icons.Outlined.Check, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("应用", style = MaterialTheme.typography.labelLarge)
                        }
                    },
                    colors = TopAppBarDefaults.topAppBarColors(
                        containerColor = MaterialTheme.colorScheme.surface,
                    ),
                )

                // 明暗编辑目标 + 实时 WCAG 对比度徽章条
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Surface(
                        shape = RoundedCornerShape(99.dp),
                        color = MaterialTheme.colorScheme.surfaceContainerHigh,
                    ) {
                        Row(modifier = Modifier.padding(2.dp)) {
                            ModeTargetChip(
                                label = "浅色",
                                selected = !editDark,
                                onClick = { editDark = false },
                            )
                            ModeTargetChip(
                                label = "深色",
                                selected = editDark,
                                onClick = { editDark = true },
                            )
                        }
                    }

                    Spacer(Modifier.weight(1f))

                    val badgeBg = if (contrastPass) {
                        MaterialTheme.colorScheme.tertiaryContainer
                    } else {
                        MaterialTheme.colorScheme.errorContainer
                    }
                    val badgeFg = if (contrastPass) {
                        MaterialTheme.colorScheme.onTertiaryContainer
                    } else {
                        MaterialTheme.colorScheme.onErrorContainer
                    }
                    Surface(
                        shape = RoundedCornerShape(99.dp),
                        color = badgeBg,
                        contentColor = badgeFg,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                text = String.format(
                                    Locale.ROOT,
                                    "正文 %.1f:1 · 按钮 %.1f:1",
                                    bodyRatio,
                                    buttonRatio,
                                ),
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                            )
                            if (!contrastPass) {
                                Surface(
                                    onClick = {
                                        keepDynamicColor = false
                                        pushEdit { cur ->
                                            if (editDark) {
                                                cur.copy(dark = YunUiThemeRegistry.autoFixContrast(cur.dark, dark = true))
                                            } else {
                                                cur.copy(light = YunUiThemeRegistry.autoFixContrast(cur.light, dark = false))
                                            }
                                        }
                                        SnackbarController.show("已校正可读性至 AA 级")
                                    },
                                    shape = RoundedCornerShape(99.dp),
                                    color = MaterialTheme.colorScheme.error,
                                    contentColor = MaterialTheme.colorScheme.onError,
                                ) {
                                    Text(
                                        text = "校正",
                                        style = MaterialTheme.typography.labelSmall,
                                        fontWeight = FontWeight.Bold,
                                        modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp),
                                    )
                                }
                            }
                        }
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
            }
        },
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
        ) {
            // 顶部吸顶实时联动预览舞台
            StudioLiveStage(
                draft = draft,
                previewDark = editDark,
                scene = stageScene,
                onSceneChange = { stageScene = it },
                expanded = stageExpanded,
                onToggleExpanded = { stageExpanded = !stageExpanded },
            )

            // 4 个专业工作区标签页
            PrimaryTabRow(
                selectedTabIndex = selectedTab,
                containerColor = MaterialTheme.colorScheme.surface,
            ) {
                listOf("色彩", "形体", "布局", "代码").forEachIndexed { idx, title ->
                    Tab(
                        selected = selectedTab == idx,
                        onClick = {
                            selectedTab = idx
                            if (idx == 2) stageScene = 2
                            if (idx == 3 && !codeDirty) {
                                codeText = draft.toExportedV2Json()
                            }
                        },
                        text = {
                            Text(
                                text = title,
                                fontWeight = if (selectedTab == idx) FontWeight.SemiBold else FontWeight.Normal,
                            )
                        },
                    )
                }
            }

            Box(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                contentAlignment = Alignment.TopCenter,
            ) {
                when (selectedTab) {
                    0 -> ColorStudioTab(
                        palette = activePalette,
                        editDark = editDark,
                        dynamicColorActive = keepDynamicColor,
                        selectedMood = selectedMood,
                        onMoodChange = { selectedMood = it },
                        expandedRoleName = expandedRoleName,
                        onToggleRole = { name ->
                            expandedRoleName = if (expandedRoleName == name) null else name
                        },
                        onGenerateSmart = { mood ->
                            val exitedDynamic = keepDynamicColor
                            keepDynamicColor = false
                            val seed = activePalette.accent
                            val (genLight, genDark) = YunUiThemeRegistry.generateSmartPalettes(seed, mood)
                            pushEdit { it.copy(light = genLight, dark = genDark) }
                            SnackbarController.show(
                                if (exitedDynamic) "已派生整套色板（已切为自定义色彩）"
                                else "已按主色派生浅/深整套色板",
                            )
                        },
                        onMirrorSync = {
                            keepDynamicColor = false
                            val (genLight, genDark) = YunUiThemeRegistry.generateSmartPalettes(activePalette.accent, selectedMood)
                            pushEdit { cur ->
                                if (editDark) cur.copy(light = genLight) else cur.copy(dark = genDark)
                            }
                            SnackbarController.show(if (editDark) "已镜像同步浅色色板" else "已镜像同步深色色板")
                        },
                        onRoleColorDrag = { role, color ->
                            keepDynamicColor = false
                            liveDragEdit { cur ->
                                if (editDark) cur.copy(dark = role.setter(cur.dark, color))
                                else cur.copy(light = role.setter(cur.light, color))
                            }
                        },
                        onRoleColorCommit = { role, color ->
                            keepDynamicColor = false
                            pushEdit { cur ->
                                if (editDark) cur.copy(dark = role.setter(cur.dark, color))
                                else cur.copy(light = role.setter(cur.light, color))
                            }
                        },
                        onFinishDrag = { finishDragEdit() },
                    )

                    1 -> GeometryStudioTab(
                        style = draft.style,
                        motionLevel = ThemeController.motionLevel,
                        onStyleDrag = { nextStyle ->
                            liveDragEdit { it.copy(style = nextStyle.normalized()) }
                        },
                        onStyleDragFinish = { finishDragEdit() },
                        onStyleSelect = { nextStyle ->
                            pushEdit { it.copy(style = nextStyle.normalized()) }
                        },
                        onMotionSelect = { level ->
                            ThemeController.setMotionLevel(context, level)
                        },
                        onResetStyle = {
                            pushEdit { it.copy(style = YunUiStyleSpec()) }
                            SnackbarController.show("已重置几何参数")
                        },
                    )

                    2 -> LayoutBuilderTab(
                        homeEnabled = draft.homeEnabled,
                        cardTitle = draft.cardTitle,
                        blocks = draft.blocks,
                        onToggleHomeEnabled = { enabled ->
                            pushEdit { it.copy(homeEnabled = enabled) }
                        },
                        onCardTitleChange = { title ->
                            pushEdit { cur ->
                                val json = YunUiThemeRegistry.serializeLayoutBlocks(cur.blocks, title)
                                cur.copy(cardTitle = title, layoutJson = json)
                            }
                        },
                        onApplyPreset = { presetIr ->
                            val (title, parsedBlocks) = YunUiThemeRegistry.parseLayoutBlocks(presetIr)
                            pushEdit {
                                it.copy(
                                    homeEnabled = true,
                                    cardTitle = title,
                                    blocks = parsedBlocks,
                                    layoutJson = presetIr,
                                )
                            }
                            stageScene = 2
                            SnackbarController.show("已套用布局模板")
                        },
                        onBlocksChange = { nextBlocks ->
                            pushEdit { cur ->
                                val json = YunUiThemeRegistry.serializeLayoutBlocks(nextBlocks, cur.cardTitle)
                                cur.copy(blocks = nextBlocks, layoutJson = json)
                            }
                        },
                    )

                    3 -> CodeStudioTab(
                        name = draft.name,
                        description = draft.description,
                        codeText = codeText,
                        onNameChange = { v -> pushEdit { it.copy(name = v) } },
                        onDescriptionChange = { v -> pushEdit { it.copy(description = v) } },
                        onClonePreset = { preset ->
                            keepDynamicColor = false
                            pushEdit { cur ->
                                cur.copy(
                                    name = "${preset.name} 定制",
                                    description = preset.description,
                                    light = preset.light,
                                    dark = preset.dark,
                                )
                            }
                            SnackbarController.show("已克隆「${preset.name}」为底稿")
                        },
                        onCodeChange = { nextCode ->
                            codeText = nextCode
                            codeDirty = true
                        },
                        onCopyCode = {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                            cm?.setPrimaryClip(ClipData.newPlainText("yunui-theme-v2", codeText))
                            SnackbarController.show("已复制 v2 JSON")
                        },
                        onPasteCode = {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                            val clip = cm?.primaryClip?.getItemAt(0)?.coerceToText(context)?.toString().orEmpty()
                            if (clip.isBlank()) {
                                SnackbarController.show("剪贴板为空")
                            } else {
                                codeText = clip
                                codeDirty = true
                            }
                        },
                        onApplyCodeToDraft = {
                            val parsed = YunUiThemeRegistry.parseCustomThemeJson(codeText)
                            parsed.onSuccess { p ->
                                keepDynamicColor = false
                                val importedIr = p.homeLayoutJson?.takeIf {
                                    YunUiThemeRegistry.parseRenderIr(it).isSuccess
                                }
                                val (nextTitle, nextBlocks) = if (importedIr != null) {
                                    YunUiThemeRegistry.parseLayoutBlocks(importedIr)
                                } else {
                                    draft.cardTitle to draft.blocks
                                }
                                pushEdit { cur ->
                                    cur.copy(
                                        name = p.name,
                                        description = p.description,
                                        light = p.light,
                                        dark = p.dark,
                                        style = p.style.normalized(),
                                        homeEnabled = if (importedIr != null) true else cur.homeEnabled,
                                        cardTitle = nextTitle.ifBlank { cur.cardTitle },
                                        blocks = nextBlocks.ifEmpty { cur.blocks },
                                        layoutJson = importedIr ?: cur.layoutJson,
                                    )
                                }
                                SnackbarController.show("已载入 v2 JSON 到工作区")
                            }.onFailure { err ->
                                SnackbarController.show("校验失败：${err.message ?: "格式错误"}")
                            }
                        },
                        onRestoreDefault = {
                            val def = YunUiThemeRegistry.findPreset(YunUiThemeRegistry.DEFAULT_THEME_ID)
                            val (t, b) = YunUiThemeRegistry.parseLayoutBlocks(YunUiThemeRegistry.PRESET_QUICK_HUB_IR)
                            pushEdit {
                                StudioDraft(
                                    name = def.name,
                                    description = def.description,
                                    light = def.light,
                                    dark = def.dark,
                                    style = YunUiStyleSpec(),
                                    homeEnabled = false,
                                    cardTitle = t,
                                    blocks = b,
                                    layoutJson = YunUiThemeRegistry.PRESET_QUICK_HUB_IR,
                                )
                            }
                            SnackbarController.show("已恢复默认配置")
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun ModeTargetChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(99.dp),
        color = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent,
        contentColor = if (selected) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurfaceVariant,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.padding(horizontal = 11.dp, vertical = 5.dp),
        )
    }
}

// =============================================================================
// 顶部吸顶实时联动预览舞台（Live Interactive Stage）
// =============================================================================

@Composable
private fun StudioLiveStage(
    draft: StudioDraft,
    previewDark: Boolean,
    scene: Int,
    onSceneChange: (Int) -> Unit,
    expanded: Boolean,
    onToggleExpanded: () -> Unit,
) {
    val context = LocalContext.current
    val previewScheme = remember(draft.light, draft.dark, previewDark) {
        YunUiThemeRegistry.paletteToColorScheme(draft.light, draft.dark, isDark = previewDark)
    }
    val previewPalette = if (previewDark) draft.dark else draft.light
    val previewShapes = remember(draft.style.cardRadiusDp, draft.style.buttonRadiusDp) {
        buildYunUiShapes(draft.style)
    }
    val previewTypography = remember(draft.style.fontScale) {
        buildAppTypography(draft.style.fontScale)
    }
    var previewDownloading by remember { mutableStateOf(true) }
    var previewNavTab by remember { mutableStateOf(MainTab.Resolve) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.surfaceContainerLowest),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf("下载卡片", "解析与控件", "首页布局").forEachIndexed { idx, label ->
                FilterChip(
                    selected = scene == idx,
                    onClick = {
                        onSceneChange(idx)
                        if (!expanded) onToggleExpanded()
                    },
                    label = { Text(label, style = MaterialTheme.typography.labelSmall) },
                    modifier = Modifier.height(30.dp),
                )
            }
            Spacer(Modifier.weight(1f))
            IconButton(onClick = onToggleExpanded, modifier = Modifier.size(32.dp)) {
                Icon(
                    imageVector = if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                    contentDescription = if (expanded) "收起预览" else "展开预览",
                    modifier = Modifier.size(18.dp),
                )
            }
        }

        AnimatedVisibility(visible = expanded) {
            MaterialTheme(
                colorScheme = previewScheme,
                shapes = previewShapes,
                typography = previewTypography,
            ) {
                CompositionLocalProvider(
                    LocalYunUiStyle provides draft.style,
                    LocalYunUiPalette provides previewPalette,
                    LocalUiMetrics provides UiMetrics(draft.style.fontScale, draft.style.spacingScale),
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(previewPalette.canvas)
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                    ) {
                        when (scene) {
                            0 -> StageDownloadCardPreview(
                                downloading = previewDownloading,
                                onToggleDownloading = { previewDownloading = !previewDownloading },
                            )
                            1 -> StageControlsAndNavPreview(
                                palette = previewPalette,
                                style = draft.style,
                                activeTab = previewNavTab,
                                onSelectTab = { previewNavTab = it },
                            )
                            else -> {
                                val nodes = remember(draft.layoutJson) {
                                    YunUiThemeRegistry.parseRenderIr(draft.layoutJson).getOrNull()
                                }
                                val policy = remember(context) { YunAndroidHardwareProbe.resolvePolicy(context) }
                                if (nodes != null && nodes.isNotEmpty()) {
                                    YunGenUISurface(
                                        nodes = nodes,
                                        policy = policy,
                                        onAction = { actionId, _, _ ->
                                            SnackbarController.show("预览触发：$actionId")
                                        },
                                    )
                                } else {
                                    Surface(
                                        modifier = Modifier.fillMaxWidth(),
                                        shape = yunUiCardShape(),
                                        color = yunUiCardContainerColor(),
                                        border = yunUiCardBorder(),
                                    ) {
                                        Text(
                                            text = "RenderIR 为空或格式有误，请在「布局」添加积木",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.error,
                                            modifier = Modifier.padding(12.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f))
    }
}

@Composable
private fun StageDownloadCardPreview(
    downloading: Boolean,
    onToggleDownloading: () -> Unit,
) {
    val ui = LocalUiMetrics.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = yunUiCardShape(),
        color = yunUiCardContainerColor(),
        border = yunUiCardBorder(),
        shadowElevation = yunUiCardShadowElevation(),
    ) {
        Column(
            modifier = Modifier.padding(ui.space(12.dp)),
            verticalArrangement = Arrangement.spacedBy(ui.space(8.dp)),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Surface(
                    shape = yunUiButtonShape(),
                    color = MaterialTheme.colorScheme.primaryContainer,
                    modifier = Modifier.size(36.dp),
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Text(
                            text = "APK",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.primary,
                        )
                    }
                }
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        text = "TurboDL-2.9-Release.apk",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = if (downloading) "下载中 · 86.4 MB / 128.0 MB" else "已暂停 · 68%",
                        style = MaterialTheme.typography.labelSmall,
                        color = if (downloading) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                FilledTonalIconButton(
                    onClick = onToggleDownloading,
                    modifier = Modifier.size(38.dp),
                    shape = yunUiButtonShape(),
                ) {
                    Icon(
                        imageVector = if (downloading) Icons.Outlined.Pause else Icons.Outlined.PlayArrow,
                        contentDescription = if (downloading) "暂停预览" else "继续预览",
                        modifier = Modifier.size(18.dp),
                    )
                }
            }

            YunUiProgressBar(
                progress = { 0.68f },
                modifier = Modifier.fillMaxWidth(),
                color = if (downloading) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline,
                trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                waving = downloading,
            )

            Row(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                StagePill(text = if (downloading) "48.2 MB/s" else "0 B/s", accent = true)
                StagePill(text = "16 连接", accent = false)
                StagePill(text = "68%", accent = false)
            }
        }
    }
}

@Composable
private fun StagePill(text: String, accent: Boolean) {
    Surface(
        shape = RoundedCornerShape(99.dp),
        color = if (accent) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant,
        contentColor = if (accent) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
        )
    }
}

@Composable
private fun StageControlsAndNavPreview(
    palette: YunUiPaletteSpec,
    style: YunUiStyleSpec,
    activeTab: MainTab,
    onSelectTab: (MainTab) -> Unit,
) {
    val ui = LocalUiMetrics.current
    Column(verticalArrangement = Arrangement.spacedBy(ui.space(8.dp))) {
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = yunUiCardShape(),
            color = yunUiCardContainerColor(),
            border = yunUiCardBorder(),
            shadowElevation = yunUiCardShadowElevation(),
        ) {
            Column(
                modifier = Modifier.padding(ui.space(10.dp)),
                verticalArrangement = Arrangement.spacedBy(ui.space(8.dp)),
            ) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = yunUiButtonShape(),
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    border = BorderStroke(
                        maxOf(style.borderWidthDp, 0.5f).dp,
                        MaterialTheme.colorScheme.outlineVariant,
                    ),
                ) {
                    Text(
                        text = "https://pan.quark.cn/s/yunui",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Button(
                        onClick = {},
                        modifier = Modifier.weight(1f).height(36.dp),
                        shape = yunUiButtonShape(),
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    ) { Text("主按钮", style = MaterialTheme.typography.labelMedium) }
                    FilledTonalButton(
                        onClick = {},
                        modifier = Modifier.weight(1f).height(36.dp),
                        shape = yunUiButtonShape(),
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    ) { Text("色调", style = MaterialTheme.typography.labelMedium) }
                    OutlinedButton(
                        onClick = {},
                        modifier = Modifier.weight(1f).height(36.dp),
                        shape = yunUiButtonShape(),
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    ) { Text("描边", style = MaterialTheme.typography.labelMedium) }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    StatusChipPreview("成功", palette.ok)
                    StatusChipPreview("警告", palette.warn)
                    StatusChipPreview("风险", palette.risk)
                }
            }
        }

        // 微缩底部导航栏（实时响应 pill / indicator / minimal）
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = yunUiCardShape(),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(
                style.borderWidthDp.coerceIn(0.5f, 1.5f).dp,
                MaterialTheme.colorScheme.outlineVariant,
            ),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 6.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                MainTab.values().forEach { tab ->
                    val selected = tab == activeTab
                    val tint = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(10.dp))
                            .clickable { onSelectTab(tab) }
                            .padding(vertical = 2.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(99.dp))
                                .background(
                                    if (selected && style.navStyle == YunUiStyleSpec.NAV_STYLE_PILL) {
                                        MaterialTheme.colorScheme.primaryContainer
                                    } else {
                                        Color.Transparent
                                    },
                                )
                                .padding(horizontal = 12.dp, vertical = 3.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                imageVector = if (selected) tab.selectedIcon else tab.unselectedIcon,
                                contentDescription = tab.title,
                                tint = tint,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                        Text(
                            text = tab.title,
                            style = MaterialTheme.typography.labelSmall,
                            color = tint,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                        )
                        if (style.navStyle == YunUiStyleSpec.NAV_STYLE_INDICATOR) {
                            Box(
                                modifier = Modifier
                                    .width(if (selected) 20.dp else 0.dp)
                                    .height(2.5.dp)
                                    .background(
                                        color = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent,
                                        shape = RoundedCornerShape(99.dp),
                                    ),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun StatusChipPreview(label: String, color: Color) {
    Surface(
        shape = RoundedCornerShape(99.dp),
        color = color.copy(alpha = 0.14f),
        contentColor = color,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
        )
    }
}

// =============================================================================
// 标签页 1：色彩（智能派生 + 16 语义角色分组 + 内联 HSV/HEX/快捷色票编辑器）
// =============================================================================

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ColorStudioTab(
    palette: YunUiPaletteSpec,
    editDark: Boolean,
    dynamicColorActive: Boolean,
    selectedMood: String,
    onMoodChange: (String) -> Unit,
    expandedRoleName: String?,
    onToggleRole: (String) -> Unit,
    onGenerateSmart: (String) -> Unit,
    onMirrorSync: () -> Unit,
    onRoleColorDrag: (PaletteRole, Color) -> Unit,
    onRoleColorCommit: (PaletteRole, Color) -> Unit,
    onFinishDrag: () -> Unit,
) {
    val groups = remember {
        listOf(
            0 to "背景层级",
            1 to "文字与边框",
            2 to "品牌强调",
            3 to "状态语义",
        )
    }
    val moodOptions = remember {
        listOf(
            YunUiThemeRegistry.MOOD_NEUTRAL to "中性",
            YunUiThemeRegistry.MOOD_TINTED to "轻染",
            YunUiThemeRegistry.MOOD_HIGH_CONTRAST to "高对比",
            YunUiThemeRegistry.MOOD_WARM to "暖纸",
        )
    }

    LazyColumn(
        modifier = Modifier.widthIn(max = 760.dp).fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        if (dynamicColorActive) {
            item(key = "dynamic_notice") {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.72f),
                    contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
                ) {
                    Text(
                        text = "当前色彩源为系统动态取色（壁纸实时映射）。修改任意色块或派生色板将切换为自定义静态色彩；仅改「形体/布局」则保留动态取色。",
                        style = MaterialTheme.typography.labelMedium,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    )
                }
            }
        }
        item(key = "smart_generator") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(22.dp)
                                .clip(CircleShape)
                                .background(palette.accent)
                                .border(1.dp, MaterialTheme.colorScheme.outlineVariant, CircleShape),
                        )
                        Text(
                            text = "基于主色智能派生浅/深色板",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            text = YunUiThemeRegistry.colorToHexRgb(palette.accent).uppercase(Locale.ROOT),
                            style = MaterialTheme.typography.labelMedium,
                            fontFamily = FontFamily.Monospace,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    AppChoiceGroup(
                        labels = moodOptions.map { it.second },
                        selected = moodOptions.indexOfFirst { it.first == selectedMood }.coerceAtLeast(0),
                        onSelected = { idx -> onMoodChange(moodOptions[idx].first) },
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        FilledTonalButton(
                            onClick = { onGenerateSmart(selectedMood) },
                            modifier = Modifier.weight(1f).heightIn(min = 42.dp),
                            shape = RoundedCornerShape(10.dp),
                        ) {
                            Icon(Icons.Outlined.Bolt, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("一键派生浅/深", maxLines = 1)
                        }
                        OutlinedButton(
                            onClick = onMirrorSync,
                            modifier = Modifier.weight(1f).heightIn(min = 42.dp),
                            shape = RoundedCornerShape(10.dp),
                        ) {
                            Icon(Icons.Outlined.SwapHoriz, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(if (editDark) "同步到浅色" else "同步到深色", maxLines = 1)
                        }
                    }
                }
            }
        }

        groups.forEach { (groupIndex, groupTitle) ->
            val roles = PaletteRole.values().filter { it.group == groupIndex }
            val expandedRole = roles.firstOrNull { it.name == expandedRoleName }
            item(key = "color_group_$groupIndex") {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = groupTitle,
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.primary,
                    )
                    roles.chunked(2).forEach { pair ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            pair.forEach { role ->
                                val color = role.getter(palette)
                                val selected = expandedRole == role
                                ColorRoleTile(
                                    label = role.label,
                                    tokenKey = role.key,
                                    color = color,
                                    selected = selected,
                                    onClick = { onToggleRole(role.name) },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            if (pair.size == 1) Spacer(Modifier.weight(1f))
                        }
                    }
                    AnimatedVisibility(visible = expandedRole != null) {
                        expandedRole?.let { role ->
                            InlineHsvColorEditor(
                                role = role,
                                currentColor = role.getter(palette),
                                palette = palette,
                                onDragColor = { c -> onRoleColorDrag(role, c) },
                                onFinishDrag = onFinishDrag,
                                onCommitColor = { c -> onRoleColorCommit(role, c) },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ColorRoleTile(
    label: String,
    tokenKey: String,
    color: Color,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        onClick = onClick,
        modifier = modifier,
        shape = RoundedCornerShape(12.dp),
        color = if (selected) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f) else MaterialTheme.colorScheme.surface,
        border = BorderStroke(
            width = if (selected) 1.5.dp else 0.75.dp,
            color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
        ),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(28.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(color)
                    .border(0.75.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(8.dp)),
            )
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = "$tokenKey · ${YunUiThemeRegistry.colorToHexRgb(color).uppercase(Locale.ROOT)}",
                    style = MaterialTheme.typography.labelSmall,
                    fontFamily = FontFamily.Monospace,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun InlineHsvColorEditor(
    role: PaletteRole,
    currentColor: Color,
    palette: YunUiPaletteSpec,
    onDragColor: (Color) -> Unit,
    onFinishDrag: () -> Unit,
    onCommitColor: (Color) -> Unit,
) {
    val hsv = remember(currentColor) { YunUiThemeRegistry.rgbToHsv(currentColor) }
    var hue by remember(role, currentColor) { mutableFloatStateOf(hsv[0]) }
    var sat by remember(role, currentColor) { mutableFloatStateOf(hsv[1]) }
    var value by remember(role, currentColor) { mutableFloatStateOf(hsv[2]) }
    var hexText by remember(role, currentColor) {
        mutableStateOf(YunUiThemeRegistry.colorToHexRgb(currentColor).removePrefix("#").uppercase(Locale.ROOT))
    }

    val pairedBg = when (role) {
        PaletteRole.ON_ACCENT -> "主强调色" to palette.accent
        PaletteRole.INK, PaletteRole.INK_SECONDARY, PaletteRole.OK, PaletteRole.WARN, PaletteRole.RISK ->
            "卡片表面" to palette.surfaceRaised
        else -> null
    }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)),
    ) {
        Column(
            modifier = Modifier.padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = "${role.label} (${role.key})",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f),
                )
                if (pairedBg != null) {
                    val ratio = YunUiThemeRegistry.contrastRatio(currentColor, pairedBg.second)
                    Text(
                        text = String.format(Locale.ROOT, "vs %s %.1f:1", pairedBg.first, ratio),
                        style = MaterialTheme.typography.labelSmall,
                        color = if (ratio >= 4.5f) MaterialTheme.colorScheme.tertiary else MaterialTheme.colorScheme.error,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(currentColor)
                        .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(10.dp)),
                )
                OutlinedTextField(
                    value = hexText,
                    onValueChange = { raw ->
                        val filtered = raw.removePrefix("#").filter { it in "0123456789abcdefABCDEF" }.take(6).uppercase(Locale.ROOT)
                        hexText = filtered
                        if (filtered.length == 6) {
                            YunUiThemeRegistry.parseHexColor("#$filtered")?.let { parsed ->
                                val nextHsv = YunUiThemeRegistry.rgbToHsv(parsed)
                                hue = nextHsv[0]
                                sat = nextHsv[1]
                                value = nextHsv[2]
                                onCommitColor(parsed)
                            }
                        }
                    },
                    modifier = Modifier.weight(1f),
                    singleLine = true,
                    prefix = { Text("#", fontFamily = FontFamily.Monospace) },
                    textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 14.sp),
                    isError = hexText.length != 6,
                    keyboardOptions = KeyboardOptions(
                        capitalization = KeyboardCapitalization.Characters,
                        keyboardType = KeyboardType.Ascii,
                    ),
                )
            }

            HsvSliderRow("色相 H", "${hue.roundToInt()}°", hue, 0f..360f,
                onChange = { h ->
                    hue = h
                    val c = YunUiThemeRegistry.hsvToColor(h, sat, value)
                    hexText = YunUiThemeRegistry.colorToHexRgb(c).removePrefix("#").uppercase(Locale.ROOT)
                    onDragColor(c)
                },
                onFinish = onFinishDrag,
            )
            HsvSliderRow("饱和 S", "${(sat * 100).roundToInt()}%", sat, 0f..1f,
                onChange = { s ->
                    sat = s
                    val c = YunUiThemeRegistry.hsvToColor(hue, s, value)
                    hexText = YunUiThemeRegistry.colorToHexRgb(c).removePrefix("#").uppercase(Locale.ROOT)
                    onDragColor(c)
                },
                onFinish = onFinishDrag,
            )
            HsvSliderRow("明度 V", "${(value * 100).roundToInt()}%", value, 0f..1f,
                onChange = { v ->
                    value = v
                    val c = YunUiThemeRegistry.hsvToColor(hue, sat, v)
                    hexText = YunUiThemeRegistry.colorToHexRgb(c).removePrefix("#").uppercase(Locale.ROOT)
                    onDragColor(c)
                },
                onFinish = onFinishDrag,
            )

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                QUICK_SWATCHES.forEach { swatch ->
                    val isCurrent = YunUiThemeRegistry.colorToHexRgb(swatch) == YunUiThemeRegistry.colorToHexRgb(currentColor)
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(swatch)
                            .border(
                                width = if (isCurrent) 2.dp else 1.dp,
                                color = if (isCurrent) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
                                shape = CircleShape,
                            )
                            .clickable { onCommitColor(swatch) },
                        contentAlignment = Alignment.Center,
                    ) {
                        if (isCurrent) {
                            Icon(
                                Icons.Outlined.Check,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp),
                                tint = if (swatch.luminance() > 0.5f) Color.Black else Color.White,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun HsvSliderRow(
    label: String,
    valueText: String,
    value: Float,
    range: ClosedFloatingPointRange<Float>,
    onChange: (Float) -> Unit,
    onFinish: () -> Unit,
) {
    Column {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(valueText, style = MaterialTheme.typography.labelSmall, fontFamily = FontFamily.Monospace)
        }
        Slider(
            value = value,
            onValueChange = onChange,
            onValueChangeFinished = onFinish,
            valueRange = range,
            modifier = Modifier.fillMaxWidth().height(34.dp),
        )
    }
}

// =============================================================================
// 标签页 2：形体（圆角、描边、质感、进度条形态、导航栏风格、字号/间距密度、动效）
// =============================================================================

@Composable
private fun GeometryStudioTab(
    style: YunUiStyleSpec,
    motionLevel: Int,
    onStyleDrag: (YunUiStyleSpec) -> Unit,
    onStyleDragFinish: () -> Unit,
    onStyleSelect: (YunUiStyleSpec) -> Unit,
    onMotionSelect: (Int) -> Unit,
    onResetStyle: () -> Unit,
) {
    val cardStyles = remember {
        listOf(
            YunUiStyleSpec.CARD_STYLE_ELEVATED to "柔和",
            YunUiStyleSpec.CARD_STYLE_OUTLINED to "描边",
            YunUiStyleSpec.CARD_STYLE_FLAT to "扁平",
            YunUiStyleSpec.CARD_STYLE_TONAL to "色调",
        )
    }
    val progressStyles = remember {
        listOf(
            YunUiStyleSpec.PROGRESS_STYLE_WAVE to "波浪",
            YunUiStyleSpec.PROGRESS_STYLE_LINEAR to "直线",
            YunUiStyleSpec.PROGRESS_STYLE_SEGMENTED to "分段",
        )
    }
    val navStyles = remember {
        listOf(
            YunUiStyleSpec.NAV_STYLE_PILL to "胶囊",
            YunUiStyleSpec.NAV_STYLE_INDICATOR to "底条",
            YunUiStyleSpec.NAV_STYLE_MINIMAL to "极简",
        )
    }

    LazyColumn(
        modifier = Modifier.widthIn(max = 760.dp).fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(key = "geo_header") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = "几何与圆角",
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                )
                TextButton(onClick = onResetStyle) {
                    Icon(Icons.Outlined.Restore, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("重置几何参数")
                }
            }
        }

        item(key = "geo_sliders") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    StudioMetricSlider(
                        label = "卡片圆角",
                        valueText = "${style.cardRadiusDp.roundToInt()} dp",
                        value = style.cardRadiusDp,
                        range = 0f..28f,
                        steps = 27,
                        onValueChange = { onStyleDrag(style.copy(cardRadiusDp = it.roundToInt().toFloat())) },
                        onFinished = onStyleDragFinish,
                    )
                    StudioMetricSlider(
                        label = "按钮圆角",
                        valueText = "${style.buttonRadiusDp.roundToInt()} dp",
                        value = style.buttonRadiusDp,
                        range = 0f..24f,
                        steps = 23,
                        onValueChange = { onStyleDrag(style.copy(buttonRadiusDp = it.roundToInt().toFloat())) },
                        onFinished = onStyleDragFinish,
                    )
                    StudioMetricSlider(
                        label = "描边线宽",
                        valueText = String.format(Locale.ROOT, "%.2f dp", style.borderWidthDp),
                        value = style.borderWidthDp,
                        range = 0f..2f,
                        steps = 7,
                        onValueChange = {
                            val snapped = (it * 4f).roundToInt() / 4f
                            onStyleDrag(style.copy(borderWidthDp = snapped))
                        },
                        onFinished = onStyleDragFinish,
                    )
                    StudioMetricSlider(
                        label = "字号缩放",
                        valueText = "${(style.fontScale * 100f).roundToInt()}%",
                        value = style.fontScale,
                        range = 0.85f..1.15f,
                        steps = 5,
                        onValueChange = {
                            val snapped = (it * 20f).roundToInt() / 20f
                            onStyleDrag(style.copy(fontScale = snapped))
                        },
                        onFinished = onStyleDragFinish,
                    )
                    StudioMetricSlider(
                        label = "间距密度",
                        valueText = "${(style.spacingScale * 100f).roundToInt()}%",
                        value = style.spacingScale,
                        range = 0.80f..1.20f,
                        steps = 7,
                        onValueChange = {
                            val snapped = (it * 20f).roundToInt() / 20f
                            onStyleDrag(style.copy(spacingScale = snapped))
                        },
                        onFinished = onStyleDragFinish,
                    )
                }
            }
        }

        item(key = "style_controls") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    StyleChoiceBlock(
                        title = "卡片质感",
                        labels = cardStyles.map { it.second },
                        selectedIndex = cardStyles.indexOfFirst { it.first == style.cardStyle }.coerceAtLeast(0),
                        onSelect = { idx -> onStyleSelect(style.copy(cardStyle = cardStyles[idx].first)) },
                    )
                    StyleChoiceBlock(
                        title = "进度条形态",
                        labels = progressStyles.map { it.second },
                        selectedIndex = progressStyles.indexOfFirst { it.first == style.progressStyle }.coerceAtLeast(0),
                        onSelect = { idx -> onStyleSelect(style.copy(progressStyle = progressStyles[idx].first)) },
                    )
                    StyleChoiceBlock(
                        title = "导航栏风格",
                        labels = navStyles.map { it.second },
                        selectedIndex = navStyles.indexOfFirst { it.first == style.navStyle }.coerceAtLeast(0),
                        onSelect = { idx -> onStyleSelect(style.copy(navStyle = navStyles[idx].first)) },
                    )
                    StyleChoiceBlock(
                        title = "动效节奏",
                        labels = listOf("增强", "标准", "关闭"),
                        selectedIndex = motionLevel.coerceIn(0, 2),
                        onSelect = onMotionSelect,
                    )
                }
            }
        }
    }
}

@Composable
private fun StudioMetricSlider(
    label: String,
    valueText: String,
    value: Float,
    range: ClosedFloatingPointRange<Float>,
    steps: Int,
    onValueChange: (Float) -> Unit,
    onFinished: () -> Unit,
) {
    Column {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(label, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Text(
                text = valueText,
                style = MaterialTheme.typography.labelMedium,
                fontFamily = FontFamily.Monospace,
                color = MaterialTheme.colorScheme.primary,
            )
        }
        Slider(
            value = value.coerceIn(range.start, range.endInclusive),
            onValueChange = onValueChange,
            onValueChangeFinished = onFinished,
            valueRange = range,
            steps = steps,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
private fun StyleChoiceBlock(
    title: String,
    labels: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
        AppChoiceGroup(labels = labels, selected = selectedIndex, onSelected = onSelect)
    }
}

// =============================================================================
// 标签页 3：布局（可视化 RenderIR 积木搭建器）
// =============================================================================

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun LayoutBuilderTab(
    homeEnabled: Boolean,
    cardTitle: String,
    blocks: List<YunLayoutBlock>,
    onToggleHomeEnabled: (Boolean) -> Unit,
    onCardTitleChange: (String) -> Unit,
    onApplyPreset: (String) -> Unit,
    onBlocksChange: (List<YunLayoutBlock>) -> Unit,
) {
    fun moveBlock(index: Int, delta: Int) {
        val target = index + delta
        if (target !in blocks.indices) return
        val mutable = blocks.toMutableList()
        val item = mutable.removeAt(index)
        mutable.add(target, item)
        onBlocksChange(mutable)
    }

    fun updateBlock(index: Int, updated: YunLayoutBlock) {
        val mutable = blocks.toMutableList()
        mutable[index] = updated
        onBlocksChange(mutable)
    }

    fun deleteBlock(index: Int) {
        val mutable = blocks.toMutableList()
        mutable.removeAt(index)
        onBlocksChange(mutable)
    }

    fun addBlock(block: YunLayoutBlock) {
        onBlocksChange(blocks + block)
    }

    LazyColumn(
        modifier = Modifier.widthIn(max = 760.dp).fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "layout_top") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            text = "首页启用自定义卡片",
                            style = MaterialTheme.typography.titleSmall,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Switch(checked = homeEnabled, onCheckedChange = onToggleHomeEnabled)
                    }

                    FlowRow(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        OutlinedButton(onClick = { onApplyPreset(YunUiThemeRegistry.PRESET_QUICK_HUB_IR) }) {
                            Text("极速控制面板")
                        }
                        OutlinedButton(onClick = { onApplyPreset(YunUiThemeRegistry.PRESET_STATUS_CARD_IR) }) {
                            Text("工作台状态卡")
                        }
                        OutlinedButton(onClick = { onApplyPreset(YunUiThemeRegistry.PRESET_MINIMAL_BAR_IR) }) {
                            Text("极简工具条")
                        }
                    }

                    OutlinedTextField(
                        value = cardTitle,
                        onValueChange = onCardTitleChange,
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("根卡片标题") },
                        singleLine = true,
                    )
                }
            }
        }

        item(key = "layout_add_bar") {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "添加积木",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                )
                FlowRow(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    val suffix = blocks.size + 1
                    AddBlockChip("卡片标题") {
                        addBlock(YunLayoutBlock.CardTitle("title_$suffix", "新区块标题"))
                    }
                    AddBlockChip("文本说明") {
                        addBlock(YunLayoutBlock.TextNote("text_$suffix", "自定义说明内容"))
                    }
                    AddBlockChip("快捷按钮行") {
                        addBlock(
                            YunLayoutBlock.ActionRow(
                                key = "row_$suffix",
                                buttons = listOf(
                                    YunLayoutBlock.ActionButtonItem("btn_${suffix}_1", "粘贴解析", "paste_resolve"),
                                    YunLayoutBlock.ActionButtonItem("btn_${suffix}_2", "下载列表", "open_downloads"),
                                ),
                            ),
                        )
                    }
                    AddBlockChip("指标键值 KV") {
                        addBlock(YunLayoutBlock.MetricKv("kv_$suffix", "引擎状态", "TurboDL", "多线程加速"))
                    }
                    AddBlockChip("进度条") {
                        addBlock(YunLayoutBlock.ProgressBar("progress_$suffix", "任务完成度", 0.72f))
                    }
                    AddBlockChip("分割线") {
                        addBlock(YunLayoutBlock.DividerRule("rule_$suffix"))
                    }
                }
            }
        }

        blocks.forEachIndexed { index, block ->
            item(key = "block_${block.key}_$index") {
                LayoutBlockEditorCard(
                    index = index,
                    totalCount = blocks.size,
                    block = block,
                    onMoveUp = { moveBlock(index, -1) },
                    onMoveDown = { moveBlock(index, +1) },
                    onDelete = { deleteBlock(index) },
                    onUpdate = { updated -> updateBlock(index, updated) },
                )
            }
        }
    }
}

@Composable
private fun AddBlockChip(label: String, onClick: () -> Unit) {
    FilledTonalButton(
        onClick = onClick,
        modifier = Modifier.height(34.dp),
        shape = RoundedCornerShape(10.dp),
        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
    ) {
        Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(15.dp))
        Spacer(Modifier.width(3.dp))
        Text(label, style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
private fun LayoutBlockEditorCard(
    index: Int,
    totalCount: Int,
    block: YunLayoutBlock,
    onMoveUp: () -> Unit,
    onMoveDown: () -> Unit,
    onDelete: () -> Unit,
    onUpdate: (YunLayoutBlock) -> Unit,
) {
    val typeName = when (block) {
        is YunLayoutBlock.CardTitle -> "卡片标题"
        is YunLayoutBlock.TextNote -> "文本说明"
        is YunLayoutBlock.ActionRow -> "快捷按钮行"
        is YunLayoutBlock.MetricKv -> "指标键值 KV"
        is YunLayoutBlock.ProgressBar -> "进度条"
        is YunLayoutBlock.DividerRule -> "分割线"
    }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(0.75.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier.padding(10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "${index + 1}. $typeName",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.weight(1f),
                )
                IconButton(onClick = onMoveUp, enabled = index > 0, modifier = Modifier.size(34.dp)) {
                    Icon(Icons.Outlined.ArrowUpward, contentDescription = "上移", modifier = Modifier.size(18.dp))
                }
                IconButton(onClick = onMoveDown, enabled = index < totalCount - 1, modifier = Modifier.size(34.dp)) {
                    Icon(Icons.Outlined.ArrowDownward, contentDescription = "下移", modifier = Modifier.size(18.dp))
                }
                IconButton(onClick = onDelete, modifier = Modifier.size(34.dp)) {
                    Icon(
                        Icons.Outlined.Delete,
                        contentDescription = "删除",
                        tint = MaterialTheme.colorScheme.error,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }

            when (block) {
                is YunLayoutBlock.CardTitle -> {
                    OutlinedTextField(
                        value = block.title,
                        onValueChange = { onUpdate(block.copy(title = it)) },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("标题文案") },
                        singleLine = true,
                    )
                }
                is YunLayoutBlock.TextNote -> {
                    OutlinedTextField(
                        value = block.text,
                        onValueChange = { onUpdate(block.copy(text = it)) },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("说明文本") },
                        maxLines = 3,
                    )
                }
                is YunLayoutBlock.MetricKv -> {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = block.label,
                            onValueChange = { onUpdate(block.copy(label = it)) },
                            modifier = Modifier.weight(1f),
                            label = { Text("标签") },
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = block.value,
                            onValueChange = { onUpdate(block.copy(value = it)) },
                            modifier = Modifier.weight(1f),
                            label = { Text("数值") },
                            singleLine = true,
                        )
                    }
                    OutlinedTextField(
                        value = block.detail,
                        onValueChange = { onUpdate(block.copy(detail = it)) },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("补充说明（可选）") },
                        singleLine = true,
                    )
                }
                is YunLayoutBlock.ProgressBar -> {
                    OutlinedTextField(
                        value = block.label,
                        onValueChange = { onUpdate(block.copy(label = it)) },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("进度标签") },
                        singleLine = true,
                    )
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("进度值", style = MaterialTheme.typography.labelSmall)
                        Text(
                            text = "${(block.value * 100f).roundToInt()}%",
                            style = MaterialTheme.typography.labelSmall,
                            fontFamily = FontFamily.Monospace,
                        )
                    }
                    Slider(
                        value = block.value.coerceIn(0f, 1f),
                        onValueChange = { onUpdate(block.copy(value = it)) },
                        valueRange = 0f..1f,
                    )
                }
                is YunLayoutBlock.DividerRule -> {
                    HorizontalDivider(
                        modifier = Modifier.padding(vertical = 4.dp),
                        color = MaterialTheme.colorScheme.outlineVariant,
                    )
                }
                is YunLayoutBlock.ActionRow -> {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        block.buttons.forEachIndexed { bIdx, btn ->
                            var actionMenuExpanded by remember(btn.key, bIdx) { mutableStateOf(false) }
                            val currentActionLabel = YunUiThemeRegistry.layoutActionOptions
                                .firstOrNull { it.actionId == btn.actionId }?.label ?: btn.actionId
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                OutlinedTextField(
                                    value = btn.label,
                                    onValueChange = { label ->
                                        val nextBtns = block.buttons.toMutableList()
                                        nextBtns[bIdx] = btn.copy(label = label)
                                        onUpdate(block.copy(buttons = nextBtns))
                                    },
                                    modifier = Modifier.weight(1f),
                                    label = { Text("文案") },
                                    singleLine = true,
                                )
                                Box(modifier = Modifier.weight(1.1f)) {
                                    OutlinedButton(
                                        onClick = { actionMenuExpanded = true },
                                        modifier = Modifier.fillMaxWidth().height(54.dp),
                                        shape = RoundedCornerShape(8.dp),
                                        contentPadding = PaddingValues(horizontal = 8.dp),
                                    ) {
                                        Text(
                                            text = currentActionLabel,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            style = MaterialTheme.typography.labelMedium,
                                        )
                                    }
                                    DropdownMenu(
                                        expanded = actionMenuExpanded,
                                        onDismissRequest = { actionMenuExpanded = false },
                                    ) {
                                        YunUiThemeRegistry.layoutActionOptions.forEach { opt ->
                                            DropdownMenuItem(
                                                text = {
                                                    Column {
                                                        Text(opt.label, style = MaterialTheme.typography.bodyMedium)
                                                        Text(
                                                            opt.actionId,
                                                            style = MaterialTheme.typography.labelSmall,
                                                            fontFamily = FontFamily.Monospace,
                                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                        )
                                                    }
                                                },
                                                onClick = {
                                                    actionMenuExpanded = false
                                                    val nextBtns = block.buttons.toMutableList()
                                                    nextBtns[bIdx] = btn.copy(actionId = opt.actionId)
                                                    onUpdate(block.copy(buttons = nextBtns))
                                                },
                                            )
                                        }
                                    }
                                }
                                IconButton(
                                    onClick = {
                                        val nextBtns = block.buttons.toMutableList()
                                        nextBtns.removeAt(bIdx)
                                        onUpdate(block.copy(buttons = nextBtns))
                                    },
                                    enabled = block.buttons.size > 1,
                                    modifier = Modifier.size(34.dp),
                                ) {
                                    Icon(
                                        Icons.Outlined.Delete,
                                        contentDescription = "删除按钮",
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                        TextButton(
                            onClick = {
                                val nextIdx = block.buttons.size + 1
                                val nextBtns = block.buttons + YunLayoutBlock.ActionButtonItem(
                                    key = "${block.key}_btn_$nextIdx",
                                    label = "新按钮",
                                    actionId = "open_downloads",
                                )
                                onUpdate(block.copy(buttons = nextBtns))
                            },
                        ) {
                            Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("添加按钮")
                        }
                    }
                }
            }
        }
    }
}

// =============================================================================
// 标签页 4：代码（内置皮肤一键克隆 + 实时校验 v2 JSON 编辑器）
// =============================================================================

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CodeStudioTab(
    name: String,
    description: String,
    codeText: String,
    onNameChange: (String) -> Unit,
    onDescriptionChange: (String) -> Unit,
    onClonePreset: (YunUiThemePreset) -> Unit,
    onCodeChange: (String) -> Unit,
    onCopyCode: () -> Unit,
    onPasteCode: () -> Unit,
    onApplyCodeToDraft: () -> Unit,
    onRestoreDefault: () -> Unit,
) {
    val validation = remember(codeText) { YunUiThemeRegistry.parseCustomThemeJson(codeText) }
    LazyColumn(
        modifier = Modifier.widthIn(max = 760.dp).fillMaxSize(),
        contentPadding = PaddingValues(14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "code_meta") {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = name,
                    onValueChange = onNameChange,
                    modifier = Modifier.weight(1f),
                    label = { Text("主题名称") },
                    singleLine = true,
                )
                OutlinedTextField(
                    value = description,
                    onValueChange = onDescriptionChange,
                    modifier = Modifier.weight(1.2f),
                    label = { Text("简短说明") },
                    singleLine = true,
                )
            }
        }

        item(key = "code_clone") {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "克隆内置皮肤作为底稿",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                )
                FlowRow(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    YunUiThemeRegistry.presets.forEach { preset ->
                        FilterChip(
                            selected = false,
                            onClick = { onClonePreset(preset) },
                            label = { Text(preset.name) },
                            leadingIcon = {
                                Box(
                                    modifier = Modifier
                                        .size(12.dp)
                                        .clip(CircleShape)
                                        .background(preset.light.accent),
                                )
                            },
                        )
                    }
                }
            }
        }

        item(key = "code_toolbar") {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Surface(
                    shape = RoundedCornerShape(99.dp),
                    color = if (validation.isSuccess) MaterialTheme.colorScheme.tertiaryContainer else MaterialTheme.colorScheme.errorContainer,
                    contentColor = if (validation.isSuccess) MaterialTheme.colorScheme.onTertiaryContainer else MaterialTheme.colorScheme.onErrorContainer,
                ) {
                    Text(
                        text = if (validation.isSuccess) "v2 JSON 有效" else "格式错误",
                        style = MaterialTheme.typography.labelSmall,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                    )
                }
                Spacer(Modifier.weight(1f))
                TextButton(onClick = onCopyCode) {
                    Icon(Icons.Outlined.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("复制")
                }
                TextButton(onClick = onPasteCode) {
                    Icon(Icons.Outlined.ContentPaste, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("粘贴")
                }
                TextButton(onClick = onRestoreDefault) {
                    Text("恢复默认")
                }
            }
        }

        item(key = "code_editor") {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = codeText,
                    onValueChange = onCodeChange,
                    modifier = Modifier.fillMaxWidth(),
                    minLines = 10,
                    maxLines = 22,
                    textStyle = TextStyle(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp,
                        lineHeight = 17.sp,
                    ),
                    isError = validation.isFailure,
                    label = { Text("YunUI Theme Spec v2 JSON") },
                )
                validation.exceptionOrNull()?.let { err ->
                    Text(
                        text = err.message ?: "JSON 语法错误",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
                FilledTonalButton(
                    onClick = onApplyCodeToDraft,
                    enabled = validation.isSuccess,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    Text("同步代码到可视化工作区")
                }
            }
        }
    }
}
