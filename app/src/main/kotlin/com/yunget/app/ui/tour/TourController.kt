package com.yunget.app.ui.tour

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Rect
import org.json.JSONObject
import java.io.File

/**
 * 跨页可跳过交互式聚光灯引导控制器（Coach Marks）。
 *
 * - 绝不在冷启动强弹阻塞弹窗；仅通过更新日志「带我去看看 →」、设置搜索或帮助入口按需触发。
 * - 记录每个锚点的实时屏幕坐标（via `Modifier.tourAnchor(controller, id)`），支持跨页自动跳转并随时跳过。
 */
class TourController(private val stateFile: File) {

    constructor(context: Context) : this(File(context.applicationContext.filesDir, "tours_state.json"))

    data class Step(
        val id: String,
        val route: String,
        val anchorId: String,
        val title: String,
        val description: String,
    )

    data class Tour(
        val id: String,
        val title: String,
        val steps: List<Step>,
    )

    val anchors = mutableStateMapOf<String, Rect>()

    var activeTour by mutableStateOf<Tour?>(null)
        private set

    var stepIndex by mutableIntStateOf(0)
        private set

    private val completedIds = HashSet<String>()

    init {
        loadCompleted()
    }

    val currentStep: Step?
        get() = activeTour?.steps?.getOrNull(stepIndex)

    val totalSteps: Int
        get() = activeTour?.steps?.size ?: 0

    fun registerAnchor(anchorId: String, boundsInRoot: Rect) {
        anchors[anchorId] = boundsInRoot
    }

    fun unregisterAnchor(anchorId: String) {
        anchors.remove(anchorId)
    }

    fun start(tourId: String, onNavigate: ((String) -> Unit)? = null): Boolean {
        val tour = builtinTours.firstOrNull { it.id == tourId } ?: return false
        if (tour.steps.isEmpty()) return false
        activeTour = tour
        stepIndex = 0
        onNavigate?.invoke(tour.steps[0].route)
        return true
    }

    fun prev(onNavigate: ((String) -> Unit)? = null) {
        val tour = activeTour ?: return
        if (stepIndex <= 0) return
        stepIndex -= 1
        onNavigate?.invoke(tour.steps[stepIndex].route)
    }

    fun next(onNavigate: ((String) -> Unit)? = null) {
        val tour = activeTour ?: return
        val nextIdx = stepIndex + 1
        if (nextIdx >= tour.steps.size) {
            markCompleted(tour.id)
            activeTour = null
            stepIndex = 0
        } else {
            stepIndex = nextIdx
            onNavigate?.invoke(tour.steps[nextIdx].route)
        }
    }

    fun skip() {
        activeTour?.let { markCompleted(it.id) }
        activeTour = null
        stepIndex = 0
    }

    fun isCompleted(tourId: String): Boolean = tourId in completedIds

    private fun markCompleted(tourId: String) {
        completedIds.add(tourId)
        saveCompleted()
    }

    private fun loadCompleted() {
        if (!stateFile.isFile) return
        runCatching {
            val obj = JSONObject(stateFile.readText(Charsets.UTF_8))
            val keys = obj.keys()
            while (keys.hasNext()) {
                val k = keys.next()
                if (obj.optBoolean(k, false)) completedIds.add(k)
            }
        }
    }

    private fun saveCompleted() {
        runCatching {
            stateFile.parentFile?.mkdirs()
            val obj = JSONObject()
            for (id in completedIds) obj.put(id, true)
            stateFile.writeText(obj.toString(2), Charsets.UTF_8)
        }
    }

    companion object {
        val builtinTours: List<Tour> = listOf(
            Tour(
                id = "tour_v3_plugins",
                title = "3.0 装插件与整合包引导",
                steps = listOf(
                    Step(
                        "p1",
                        "plugin_market",
                        "market_quick_guide",
                        "1. 内置国内镜像源通道",
                        "云取 3.0 将全部官方网盘解耦为独立插件；这里已内置官方国内 Cloudflare Edge 加速通道，点刷新即可拉取全部官方插件（本地 Ed25519 + SHA-256 验签）。",
                    ),
                    Step(
                        "p2",
                        "plugin_market",
                        "market_batch_bar",
                        "2. 一键安装全部网盘或勾选批量下载",
                        "不必逐个点开详情：先点击列表中想装插件左侧的复选框（或直接点「一键安装全部未装网盘」），再点「批量安装所选」即可自动验签并热加载。",
                    ),
                    Step(
                        "p3",
                        "plugins",
                        "plugins_modpack_btn",
                        "3. 也可直接导入 .ygpack 整合包",
                        "在插件页底部点击「导入整合包」，从本地文件选择 .ygpack 包；确认预览里的签名、版本和插件清单后，即可一次性批量安装手机端兼容插件。",
                    ),
                    Step(
                        "p4",
                        "plugins",
                        "plugins_list",
                        "4. 按插件单独授权与配置面板",
                        "已安装插件默认最小权限，点开任意插件可按需勾选账号/存储/面板能力，并直接操作原生设置面板。",
                    ),
                ),
            ),
            Tour(
                id = "tour_v3_collections",
                title = "批量导入与云取清单补齐",
                steps = listOf(
                    Step("c1", "resolve", "resolve_input", "多条链接一次确认", "单链接走原极速路径；多条混排链接自动配对提取码并去重。"),
                    Step("c2", "collections", "collection_check_btn", "一键检查并补齐", "自动找回本地已保存或移动的文件，只下载真正缺失和新增项。"),
                ),
            ),
            Tour(
                id = "tour_github_token",
                title = "配置 GitHub 令牌",
                steps = listOf(
                    Step("g1", "settings_network", "github_token", "填写个人访问令牌", "配置 GitHub Token 可解除每小时 60 次匿名 API 限流。"),
                ),
            ),
            Tour(
                id = "tour_yunui_studio",
                title = "自定义外观与主题",
                steps = listOf(
                    Step("u1", "settings_appearance", "yunui_studio", "打开主题与外观", "支持明暗自适应以及导入社区分享的 YunUI 配色方案。"),
                ),
            ),
        )
    }
}
