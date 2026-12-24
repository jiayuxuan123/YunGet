package com.yunget.app.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.DialogProperties
import com.yunget.app.data.community.FaqQuizExam
import com.yunget.app.data.community.FaqQuizResult
import com.yunget.app.data.community.NativeCommunityClient
import com.yunget.app.ui.SnackbarController
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 发帖 / 提交反馈前 5 秒必看常见问题弹窗：
 * - 未通过常见问题答题认证的用户每次点击「发动态」或「提反馈」均先弹出 5 秒速查提醒；
 * - 可直接点「去答题免弹窗」参加持续更新的 220+ 题库随机 18 题认证，通过后永久免弹窗。
 */
@Composable
fun PreComposeFaqGateDialog(
    actionLabel: String,
    onDismiss: () -> Unit,
    onContinue: () -> Unit,
    onStartQuiz: () -> Unit,
) {
    var secondsLeft by remember { mutableIntStateOf(5) }
    LaunchedEffect(Unit) {
        while (secondsLeft > 0) {
            delay(1_000L)
            secondsLeft -= 1
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp),
        icon = { Icon(Icons.Outlined.Info, contentDescription = null) },
        title = { Text("${actionLabel}前必看 · 常见问题速查") },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 420.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = "以下均为网盘平台硬限制或近期版本已修复的高频重复问题，请先核对 5 秒。通过 18 题常见问题认证即可永久免弹窗！",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                BuiltInFaqCatalog.prePostHighlights.forEach { (title, body) ->
                    Card(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(14.dp),
                        colors = CardDefaults.cardColors(
                            containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            Text(
                                text = title,
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Text(
                                text = body,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedButton(onClick = onStartQuiz) {
                    Icon(Icons.Outlined.School, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("去答题免弹窗")
                }
                Button(
                    onClick = onContinue,
                    enabled = secondsLeft <= 0,
                ) {
                    Text(if (secondsLeft > 0) "请先阅读 (${secondsLeft}s)" else "已知晓，继续")
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("返回") }
        },
    )
}

/**
 * 原生「常见问题防重复提问」18 题互动答题认证弹窗：
 * - 调用服务端 `GET /api/faq-quiz/start` 从持续更新的 220+ 题库随机抽取 18 题（同主题最多 2 题、零重复、选项随机打乱）；
 * - 提交至 `POST /api/faq-quiz/submit` 验签判分（15/18 及格），及格后同步写入云端账号与本地配置，永久免 5 秒弹窗。
 */
@Composable
fun NativeFaqQuizDialog(
    api: NativeCommunityClient,
    onDismiss: () -> Unit,
    onPassed: () -> Unit,
    onContinueAfterPass: (() -> Unit)? = null,
) {
    val scope = rememberCoroutineScope()
    var loading by remember { mutableStateOf(true) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var exam by remember { mutableStateOf<FaqQuizExam?>(null) }
    var submitting by remember { mutableStateOf(false) }
    var result by remember { mutableStateOf<FaqQuizResult?>(null) }
    var reloadSeed by remember { mutableIntStateOf(0) }
    val selectedAnswers = remember(reloadSeed) { mutableStateMapOf<String, Int>() }

    LaunchedEffect(reloadSeed) {
        loading = true
        loadError = null
        result = null
        runCatching { api.startFaqQuiz() }
            .onSuccess { exam = it }
            .onFailure { loadError = it.message ?: "题库加载失败，请检查网络" }
        loading = false
    }

    AlertDialog(
        onDismissRequest = { if (!submitting) onDismiss() },
        properties = DialogProperties(usePlatformDefaultWidth = false),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp),
        icon = {
            Icon(
                imageVector = when {
                    result?.passed == true -> Icons.Outlined.CheckCircle
                    result != null -> Icons.Outlined.Warning
                    else -> Icons.Outlined.School
                },
                contentDescription = null,
            )
        },
        title = {
            Text(
                when {
                    result?.passed == true -> "恭喜通过常见问题认证"
                    result != null -> "暂未通过，可查看解析再试"
                    else -> "常见问题答题认证（免弹窗）"
                },
            )
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 480.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                when {
                    loading -> {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 32.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                CircularProgressIndicator(modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                                Text("正在从最新题库随机抽取 18 题…", style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }

                    loadError != null -> {
                        Text(
                            text = loadError.orEmpty(),
                            color = MaterialTheme.colorScheme.error,
                            style = MaterialTheme.typography.bodyMedium,
                        )
                    }

                    result != null -> {
                        val r = result!!
                        Card(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(14.dp),
                            colors = CardDefaults.cardColors(
                                containerColor = if (r.passed) {
                                    MaterialTheme.colorScheme.tertiaryContainer
                                } else {
                                    MaterialTheme.colorScheme.errorContainer
                                },
                            ),
                        ) {
                            Column(
                                modifier = Modifier.padding(14.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Text(
                                    text = "本次得分：${r.score} / ${r.total}（及格线 ${r.passScore} 题）",
                                    style = MaterialTheme.typography.titleSmall,
                                    fontWeight = FontWeight.Bold,
                                )
                                Text(
                                    text = if (r.passed) {
                                        "认证已生效！今后在社区发帖和提交反馈将永久免 5 秒弹窗。"
                                    } else {
                                        "核对下方错题解析后，可立即重新随机抽题再次挑战。"
                                    },
                                    style = MaterialTheme.typography.bodySmall,
                                )
                            }
                        }
                        if (r.wrongItems.isNotEmpty()) {
                            Text(
                                text = "错题解析（${r.wrongItems.size} 题）",
                                style = MaterialTheme.typography.labelLarge,
                                fontWeight = FontWeight.SemiBold,
                            )
                            r.wrongItems.forEachIndexed { idx, w ->
                                Card(
                                    modifier = Modifier.fillMaxWidth(),
                                    shape = RoundedCornerShape(12.dp),
                                    colors = CardDefaults.cardColors(
                                        containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                                    ),
                                ) {
                                    Column(
                                        modifier = Modifier.padding(12.dp),
                                        verticalArrangement = Arrangement.spacedBy(4.dp),
                                    ) {
                                        Text(
                                            text = "${idx + 1}. ${w.prompt}",
                                            style = MaterialTheme.typography.bodyMedium,
                                            fontWeight = FontWeight.Medium,
                                        )
                                        Text(
                                            text = "你的选择：${w.yourOption}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.error,
                                        )
                                        Text(
                                            text = "正确答案：${w.correctOption}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.primary,
                                        )
                                        Text(
                                            text = "解析：${w.explanation}",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                            }
                        }
                    }

                    exam != null -> {
                        val currentExam = exam!!
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 12.dp, vertical = 8.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = "题库 ${currentExam.bankSize} 题 · 答对 ${currentExam.passScore}/${currentExam.total} 即通过",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Text(
                                    text = "已答 ${selectedAnswers.size}/${currentExam.questions.size}",
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.SemiBold,
                                    color = MaterialTheme.colorScheme.primary,
                                )
                            }
                        }
                        currentExam.questions.forEachIndexed { idx, q ->
                            Card(
                                modifier = Modifier.fillMaxWidth(),
                                shape = RoundedCornerShape(14.dp),
                                colors = CardDefaults.cardColors(
                                    containerColor = MaterialTheme.colorScheme.surfaceContainerLow,
                                ),
                            ) {
                                Column(
                                    modifier = Modifier.padding(12.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Text(
                                            text = "${idx + 1}. ${q.prompt}",
                                            style = MaterialTheme.typography.bodyMedium,
                                            fontWeight = FontWeight.Medium,
                                            modifier = Modifier.weight(1f),
                                        )
                                        if (q.timely) {
                                            Surface(
                                                shape = RoundedCornerShape(8.dp),
                                                color = MaterialTheme.colorScheme.secondaryContainer,
                                            ) {
                                                Text(
                                                    text = "版本时效",
                                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                                    style = MaterialTheme.typography.labelSmall,
                                                    color = MaterialTheme.colorScheme.onSecondaryContainer,
                                                )
                                            }
                                        }
                                    }
                                    Spacer(Modifier.height(2.dp))
                                    q.options.forEachIndexed { optIdx, optText ->
                                        val selected = selectedAnswers[q.id] == optIdx
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clickable(enabled = !submitting) { selectedAnswers[q.id] = optIdx }
                                                .padding(vertical = 3.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                        ) {
                                            RadioButton(
                                                selected = selected,
                                                onClick = { if (!submitting) selectedAnswers[q.id] = optIdx },
                                            )
                                            Text(
                                                text = "${('A' + optIdx)}. $optText",
                                                style = MaterialTheme.typography.bodySmall,
                                                color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                                            )
                                        }
                                    }
                                }
                            }
                            if (idx < currentExam.questions.lastIndex) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            when {
                loadError != null -> {
                    Button(onClick = { reloadSeed++ }) { Text("重新加载") }
                }

                result != null -> {
                    if (result!!.passed) {
                        Button(
                            onClick = {
                                onDismiss()
                                onContinueAfterPass?.invoke()
                            },
                        ) {
                            Text(if (onContinueAfterPass != null) "继续刚才的操作" else "完成")
                        }
                    } else {
                        Button(onClick = { reloadSeed++ }) { Text("重新随机抽题") }
                    }
                }

                exam != null -> {
                    val currentExam = exam!!
                    val allAnswered = selectedAnswers.size >= currentExam.questions.size
                    Button(
                        enabled = !submitting && allAnswered,
                        onClick = {
                            submitting = true
                            scope.launch {
                                runCatching {
                                    api.submitFaqQuiz(currentExam.examToken, selectedAnswers.toMap())
                                }.onSuccess { graded ->
                                    result = graded
                                    if (graded.passed) {
                                        onPassed()
                                        SnackbarController.show("常见问题答题认证通过！今后永久免弹窗")
                                    }
                                }.onFailure { err ->
                                    SnackbarController.show(err.message ?: "提交答卷失败")
                                }
                                submitting = false
                            }
                        },
                    ) {
                        if (submitting) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                        } else {
                            Text(if (allAnswered) "提交答卷" else "还差 ${currentExam.questions.size - selectedAnswers.size} 题")
                        }
                    }
                }
            }
        },
        dismissButton = {
            TextButton(onClick = { if (!submitting) onDismiss() }, enabled = !submitting) {
                Text("关闭")
            }
        },
    )
}
