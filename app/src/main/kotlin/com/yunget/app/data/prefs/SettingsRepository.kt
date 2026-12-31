package com.yunget.app.data.prefs

import android.content.Context
import com.yunget.app.data.download.EngineDefaults
import com.yunget.app.data.security.AndroidKeystoreCredentialCipher
import com.yunget.app.data.security.CredentialStore

/**
 * 应用设置（SharedPreferences 持久化）。
 */
class SettingsRepository(context: Context) {

    private val prefs = context.applicationContext
        .getSharedPreferences("yunget_settings", Context.MODE_PRIVATE)

    /**
     * 下载线程数（分片并发上限；引擎慢启动在 [4, 该值] 间动态爬升）。默认 16。
     *
     * 原生 HTTP 支持 512，兼容下载器保留 256 上限。
     * 以前这里卡在 128，白白少用一半（上游 YunX 也早已开放到更高）。
     */
    var downloadThreads: Int
        get() = prefs.getInt("download_threads", DEFAULT_DOWNLOAD_THREADS).coerceIn(1, MAX_DOWNLOAD_THREADS)
        set(value) {
            prefs.edit().putInt("download_threads", value.coerceIn(1, MAX_DOWNLOAD_THREADS)).apply()
        }

    /**
     * 指定平台的下载线程数（上游口径：各平台可分别设置，见 `DownloadPlatform`）。
     *
     * ★ 本项目的设置页只有**一个**全局线程数（[downloadThreads]），没有做「按平台分别设置」。
     *   这里保留上游的方法签名（Gopeed 内核包下载会按 GitHub 通道取线程数），
     *   内部直接返回那个全局值 —— 语义一致且不会出现「设置页显示 16、实际用了 32」的错位。
     */
    fun downloadThreadsFor(platform: String): Int = downloadThreads

    /** 设置指定平台的下载线程数；本项目只有一个全局值，故与 [downloadThreads] 同义 */
    fun setDownloadThreads(platform: String, value: Int) {
        downloadThreads = value
    }

    /** 自定义下载保存目录（SAF tree Uri，content://...）；null/空 = 系统默认 Download 目录 */
    var downloadDirUri: String?
        get() = prefs.getString("download_dir_uri", null)
        set(value) {
            prefs.edit().putString("download_dir_uri", value).apply()
        }

    /**
     * Gopeed 引擎的下载目录（**真实文件系统路径**，如 `/storage/emulated/0/Download/YunGet`）；
     * 空 = 默认目录（公共 `Download` 根目录，与内置下载器同一口径，见 `StorageDirs`）。
     *
     * 为什么不复用 [downloadDirUri]：引擎是原生核心，写不了 SAF 的 `content://` 目录，只能拿真实路径。
     * 用户在「下载引擎」页选目录时走 SAF（从 tree Uri 反解真实路径），反解不到才让他手输。
     */
    var engineDownloadDir: String
        get() = prefs.getString("engine_download_dir", "") ?: ""
        set(value) {
            prefs.edit().putString("engine_download_dir", value.trim()).apply()
        }

    /**
     * 下载引擎：`ENGINE_BUILTIN`（默认，项目自带的 Kotlin 分片下载器）
     * 或 `ENGINE_GOPEED`（内置 Gopeed 引擎，需先在「下载引擎」页导入 AAR）。
     *
     * 取值非法（手改 prefs 等）时按内置下载器处理；引擎没就绪时下载管理器也会自动回退，
     * 不会因为设置项把下载功能弄坏。
     */
    var downloadEngine: String
        get() = prefs.getString("download_engine", ENGINE_BUILTIN)?.takeIf {
            it == ENGINE_BUILTIN || it == ENGINE_GOPEED
        } ?: ENGINE_BUILTIN
        set(value) {
            prefs.edit().putString("download_engine", value).apply()
        }

    /** 最大同时下载任务数（默认 1：前台任务吃满带宽，其余排队；参考 IDM 默认单任务满速） */
    var maxConcurrentDownloads: Int
        get() = prefs.getInt("max_concurrent_downloads", DEFAULT_MAX_CONCURRENT_DOWNLOADS)
        set(value) {
            prefs.edit().putInt("max_concurrent_downloads", value.coerceIn(1, 10)).apply()
        }

    /**
     * 最大同时下载任务数（引擎侧的叫法）：**同一个值的别名**，见 [maxConcurrentDownloads]。
     *
     * 上游把「内置下载器并发闸门」与「Gopeed 引擎配置顶层的 maxRunning」都挂在同一个设置项上，
     * 引擎侧代码读的是这个名字；本项目沿用同一口径，避免出现两个并发上限各说各话。
     */
    var maxRunningTasks: Int
        get() = maxConcurrentDownloads
        set(value) {
            maxConcurrentDownloads = value
        }

    /** 下载速度限制（字节/秒；0 = 不限速） */
    var downloadSpeedLimit: Long
        get() = prefs.getLong("download_speed_limit", 0L)
        set(value) {
            prefs.edit().putLong("download_speed_limit", value.coerceAtLeast(0L)).apply()
        }

    /** 下载失败后自动重试次数（默认 3，范围 0-10） */
    var downloadRetryCount: Int
        get() = prefs.getInt("download_retry_count", DEFAULT_DOWNLOAD_RETRY_COUNT)
        set(value) {
            prefs.edit().putInt("download_retry_count", value.coerceIn(0, 10)).apply()
        }

    /** 锁屏后保持下载：开启后下载时获取 WakeLock，并可引导加入「忽略电池优化」白名单（默认开启） */
    var keepDownloadWhenLocked: Boolean
        get() = prefs.getBoolean("keep_download_when_locked", true)
        set(value) {
            prefs.edit().putBoolean("keep_download_when_locked", value).apply()
        }

    /** 电池优化「保持后台下载」弹窗是否已选择「不再提示」（默认 false） */
    var batteryGuideDismissedForever: Boolean
        get() = prefs.getBoolean("battery_guide_dismissed_forever", false)
        set(value) {
            prefs.edit().putBoolean("battery_guide_dismissed_forever", value).apply()
        }

    /** 通知栏进度样式：true=完整通知（进度条+下载速度）；false=仅显示通知（隐藏速度） */
    var notificationShowSpeed: Boolean
        get() = prefs.getBoolean("notification_show_speed", true)
        set(value) {
            prefs.edit().putBoolean("notification_show_speed", value).apply()
        }

    /** 通知栏下载进度是否显示百分比文字（默认开启；同时用于实况通知/流体云胶囊） */
    var notificationShowPercent: Boolean
        get() = prefs.getBoolean("notification_show_percent", true)
        set(value) {
            prefs.edit().putBoolean("notification_show_percent", value).apply()
        }

    /** 桌面图标样式：0=默认(多线程下载图标 icon_dl，主 Activity)，1=经典图标(icon)，2=云X图标(icon2)；切换经 activity-alias 动态生效 */
    var appIconVariant: Int
        get() = prefs.getInt("app_icon_variant", 0)
        set(value) {
            prefs.edit().putInt("app_icon_variant", value.coerceIn(0, 2)).apply()
        }

    /** 接收云端热修复补丁与云控配置（默认开启，关闭后立刻恢复本地默认）。 */
    var remoteConfigEnabled: Boolean
        get() = prefs.getBoolean("remote_config_enabled", true)
        set(value) {
            prefs.edit().putBoolean("remote_config_enabled", value).apply()
        }

    /** 忽略 SSL 证书校验（抓包调试用，隐藏菜单开启；默认关闭） */
    var ignoreSslCert: Boolean
        get() = prefs.getBoolean("ignore_ssl_cert", false)
        set(value) {
            prefs.edit().putBoolean("ignore_ssl_cert", value).apply()
        }

    /** 百度网盘大文件限速提示：是否已选择「不再显示」 */
    var baiduLimitHintDismissed: Boolean
        get() = prefs.getBoolean("baidu_limit_hint_dismissed", false)
        set(value) {
            prefs.edit().putBoolean("baidu_limit_hint_dismissed", value).apply()
        }

    /** 社区「常见问题防重复提问」18 题认证是否已通过（通过后发帖与提交反馈永久免 5 秒弹窗） */
    var faqQuizPassed: Boolean
        get() = prefs.getBoolean("faq_quiz_passed", false)
        set(value) {
            prefs.edit().putBoolean("faq_quiz_passed", value).apply()
        }

    /** 自定义 DNS over HTTPS 服务器 URL（空 = 使用系统 DNS）；例如 https://dns.google/dns-query */
    var dohUrl: String?
        get() = prefs.getString("doh_url", null)?.takeIf { it.isNotBlank() }
        set(value) {
            prefs.edit().putString("doh_url", value?.trim().orEmpty()).apply()
        }

    /**
     * 自定义 GitHub 下载镜像前缀（如 `https://gh.dpik.top/`）。
     * null/空字符串表示**用户没有自定义**；此时各调用方按自己的场景决定默认值，
     * 这两个默认值**不一样**，不要在别处假设其中之一：
     *
     *  - `KernelProvisioner.mirrorUrl`（Gopeed 内核包）：空 → 用内置默认镜像
     *    [UpdateChecker.MIRROR_PREFIX]（内核包几十 MB，走镜像是这轮移植的初衷）；
     *  - `MarketClient`（插件索引与脚本）：空 → **直连**，不套任何镜像。
     *    刻意不同：插件市场默认把所有流量过第三方 CDN 是一次信任面变化，
     *    该由用户自己显式开启，而不是悄悄发生。
     *
     * ★ 本项目设置页目前没有暴露这一项，本字段为移植 Gopeed 内核包下载
     *   （`KernelProvisioner.mirrorUrl`）而补入。
     */
    var githubMirrorPrefix: String?
        get() = prefs.getString("github_mirror_prefix", null)
        set(value) {
            prefs.edit().putString("github_mirror_prefix", value).apply()
        }

    /** 连接预热 / DNS 预解析（默认开）：下载前预建连接池，起步更快 */
    var warmUpConnections: Boolean
        get() = prefs.getBoolean("warm_up_connections", true)
        set(value) {
            prefs.edit().putBoolean("warm_up_connections", value).apply()
        }

    /**
     * 慢启动（默认关）：云取的主要任务是网盘/直链大文件，文件本身可能在下完前
     * 只有很短的可下载窗口；线程数必须先从用户设定值起跑。
     *
     * 吞吐自适应仍然默认开启，负责在服务器聚合限速时向下收敛。
     */
    var slowStart: Boolean
        get() = prefs.getBoolean("slow_start", false)
        set(value) {
            prefs.edit().putBoolean("slow_start", value).apply()
        }

    /**
     * 下载引擎 id（见 `com.yunget.app.data.download.DownloadEngine`），默认 TurboDL。
     *
     * 用途：TurboDL 出现异常时的兜底 —— 可切到内置兼容引擎（LegacyDownloadManager）。
     *
     * ⚠️ **切换后需重启 App 才生效**：管理器由 ViewModel 持有，而各业务 ViewModel
     * 在构造时已强引用它。若做热切换，旧 ViewModel 会继续指向旧管理器
     * （两套引擎同时活着、连接池重复占用），所以刻意不做。UI 必须明确提示"重启后生效"，
     * 不能让用户以为点了就立即换引擎。
     */
    var downloadEngineId: String
        get() = prefs.getString("download_engine_id", null)
            ?: DEFAULT_DOWNLOAD_ENGINE
        set(value) {
            prefs.edit().putString("download_engine_id", value).apply()
        }

    /** 深色模式：0=跟随系统，1=浅色，2=深色 */
    var darkMode: Int
        get() = prefs.getInt("dark_mode", 0)
        set(value) {
            prefs.edit().putInt("dark_mode", value.coerceIn(0, 2)).apply()
        }

    /** 主题色模式：0=动态色彩（Android12+ 壁纸取色，低版本回退默认蓝），1=默认蓝色，2=自定义种子色 */
    var themeColorMode: Int
        get() = prefs.getInt("theme_color_mode", 1)
        set(value) {
            prefs.edit().putInt("theme_color_mode", value.coerceIn(0, 2)).apply()
        }

    /** 自定义主题种子色（ARGB 值） */
    var themeSeedColor: Long
        get() = prefs.getLong("theme_seed_color", DEFAULT_SEED_COLOR)
        set(value) {
            prefs.edit().putLong("theme_seed_color", value).apply()
        }

    /** 文件名显示方式：false=单行跑马灯滚动（默认，保持原有观感），true=多行折行显示 */
    var fileNameMultiLine: Boolean
        get() = prefs.getBoolean("file_name_multi_line", false)
        set(value) {
            prefs.edit().putBoolean("file_name_multi_line", value).apply()
        }

    /**
     * 账号页网盘列表的顺序（平台 id 的列表），空 = 默认顺序。
     *
     * ★ 只存「用户排过的相对顺序」：以后新增平台不在这个列表里，由账号页按默认顺序补在末尾
     *   （见 `DriveScreen` 的排序归一化），所以加新网盘不需要迁移这个设置。
     */
    var driveAccountOrder: List<String>
        get() = prefs.getString("drive_account_order", "")
            .orEmpty()
            .split(',')
            .filter { it.isNotBlank() }
        set(value) {
            prefs.edit().putString("drive_account_order", value.joinToString(",")).apply()
        }

    /**
     * 账号页隐藏未登录的网盘（默认关）：开启后列表只保留已登录的账号。
     * 未登录的平台仍能在「排序」弹窗里看到并取消隐藏；GitHub 卡片不受影响
     * （它不是网盘，且是配置 Token 的唯一入口，见 `DriveScreen`）。
     */
    var hideUnloggedDrives: Boolean
        get() = prefs.getBoolean("hide_unlogged_drives", false)
        set(value) {
            prefs.edit().putBoolean("hide_unlogged_drives", value).apply()
        }

    /**
     * 列表缩略图：在网盘/分享文件列表里给图片显示小图（默认开启）。
     *
     * 关掉后**一个取图请求都不发**（不是加载完再隐藏）：缩略图要走各网盘接口或图床，
     * 流量与请求数都不该在用户不想看时白花。运行态见 `ThemeController.cloudThumbnails`。
     */
    var cloudThumbnails: Boolean
        get() = prefs.getBoolean("cloud_thumbnails", true)
        set(value) {
            prefs.edit().putBoolean("cloud_thumbnails", value).apply()
        }

    /** 自动识别剪贴板分享链接：关闭后完全不读取剪贴板（默认开启） */
    var clipboardSuggestEnabled: Boolean
        get() = prefs.getBoolean("clipboard_suggest_enabled", true)
        set(value) {
            prefs.edit().putBoolean("clipboard_suggest_enabled", value).apply()
        }

    // ====================================================================
    // 引擎高级参数（TurboDL 真实支持、但此前在界面上**完全没有入口**）
    //
    // 这些值以前被硬编码在 `TurboDownloadManager.buildConfig()` 里：
    // 改一次就要重新发版，用户遇到特定的服务端行为（HTTP/2 塌缩、CDN 反复 503）
    // 也没有任何自救手段。现在全部落盘，默认值**保持与旧硬编码完全一致**，
    // 所以「不碰这些开关」的用户行为不会有任何变化。
    //
    // 每一组的注释都写清「什么情况下才该动它」—— 这些是排障旋钮，不是日常选项。
    // ====================================================================

    /**
     * 强制 HTTP/1.1（默认开）。
     *
     * 关掉会允许 HTTP/2：h2 把所有分片**多路复用到同一条 TCP 连接**上，
     * 共享一个拥塞窗口 —— 开几十个线程也只有单连接速度。
     * 只有当你确认目标服务器**没有**启用 h2、或 h2 表现更好时才该关掉。
     */
    var forceHttp1: Boolean
        get() = prefs.getBoolean("force_http1", true)
        set(value) {
            prefs.edit().putBoolean("force_http1", value).apply()
        }

    /**
     * 动态分片（默认开）：把快完成的分片再切开交给空闲连接，消除慢连接长尾。
     *
     * 关掉后每个分片只下一个整块 —— 分片数固定，行为更可预测，适合排查
     * "为什么并发数上不去"。
     */
    var dynamicSegmentation: Boolean
        get() = prefs.getBoolean("dynamic_segmentation", true)
        set(value) {
            prefs.edit().putBoolean("dynamic_segmentation", value).apply()
        }

    /**
     * 每连接预分块数（默认 4）。
     *
     * 块数 = 连接数 × 本值。块越多，慢连接被窃取的机会越大；但块太小会增加
     * 建连与合并开销。**别为了"减少请求数"调大它** —— 那会让块数暴涨。
     */
    var segmentsPerConnection: Int
        get() = prefs.getInt("segments_per_connection", 4)
        set(value) {
            prefs.edit().putInt("segments_per_connection", value.coerceIn(1, 16)).apply()
        }

    /**
     * 收尾托管（默认开）：队列空但仍有分片在跑时，把最大的那个尾部让给空闲连接。
     *
     * 只在收尾阶段触发，不影响大块传输 —— 关掉一般只会让最后几秒变慢。
     */
    var tailAssist: Boolean
        get() = prefs.getBoolean("tail_assist", true)
        set(value) {
            prefs.edit().putBoolean("tail_assist", value).apply()
        }

    /**
     * 吞吐自适应（默认关）：开启后先从用户线程数起跑，再按实测总吞吐向下收敛。
     *
     * 网盘多为每连接限速，社区实测关闭后速度明显更高（3MB/s → 40MB/s 级别），
     * 因此默认关闭；仅在服务端总带宽封顶、想少开连接时手动开启。
     */
    var adaptiveConcurrency: Boolean
        get() = prefs.getBoolean("adaptive_concurrency", false)
        set(value) {
            prefs.edit().putBoolean("adaptive_concurrency", value).apply()
        }

    /**
     * 下载中预先合并（默认关）：把完成的分片立刻写进目标文件，让合并 I/O 与
     * 网络等待重叠。开启会增加磁盘写入量（每个分片写两次）。
     */
    var overlapMerge: Boolean
        get() = prefs.getBoolean("overlap_merge", false)
        set(value) {
            prefs.edit().putBoolean("overlap_merge", value).apply()
        }

    /** 分片缓冲写入（默认关）：减少 write 系统调用；开启会推迟落盘、放大中断损失。 */
    var bufferedSegmentWrite: Boolean
        get() = prefs.getBoolean("buffered_segment_write", false)
        set(value) {
            prefs.edit().putBoolean("buffered_segment_write", value).apply()
        }

    /**
     * 背压连续失败阈值（默认 3；0 = 关闭）。
     *
     * 连续 N 个分片收到 429/503 或失败时把并发减半，之后持续成功会自动恢复。
     * 关闭后，服务端限流时引擎不会降并发，迅雷等平台会在 1 秒内被 503 打满。
     */
    var backpressureFailures: Int
        get() = prefs.getInt("backpressure_failures", 3)
        set(value) {
            prefs.edit().putInt("backpressure_failures", value.coerceIn(0, 16)).apply()
        }

    /**
     * 单主机连接上限（默认 0 = 不限）。
     *
     * 单个下载的所有分片都来自同一主机，设小值会把每个下载直接限死到该值
     * （表现为"设 64 只跑 16"）。仅用于对抗明确按连接数封禁的 CDN。
     */
    var maxConnectionsPerHost: Int
        get() = prefs.getInt("max_connections_per_host", 0)
        set(value) {
            prefs.edit().putInt("max_connections_per_host", value.coerceIn(0, 256)).apply()
        }

    /**
     * 停滞多久断开该连接（毫秒，默认 30000；0 = 关闭）。
     *
     * 服务端接受连接却不发数据时，没有它就要一路等到读超时（默认 30 秒）。
     */
    var stallTimeoutMs: Long
        get() = prefs.getLong("stall_timeout_ms", 30_000L)
        set(value) {
            prefs.edit().putLong("stall_timeout_ms", value.coerceIn(0L, 300_000L)).apply()
        }

    /**
     * 弱校验器续传（默认关 = 安全）。
     *
     * 服务器只回 Content-Length、没有 ETag/Last-Modified 时，续传令牌退化为 `len=N`，
     * 检测不到"同尺寸的新文件"，旧分片会被复用 → **合并出静默损坏的文件**。
     * 只有在你确认来源内容不会变、且更在意省流量时才该打开。
     */
    var trustWeakValidator: Boolean
        get() = prefs.getBoolean("trust_weak_validator", false)
        set(value) {
            prefs.edit().putBoolean("trust_weak_validator", value).apply()
        }

    /**
     * 诊断模式：开启后 DiagnosticLog 会把网络/数据库/WebView 的结构化事件
     * 写进 filesDir/diag/ 下的滚动日志。默认关 —— 它会持续写盘。
     */
    var diagnosticMode: Boolean
        get() = prefs.getBoolean("diagnostic_mode", false)
        set(value) {
            prefs.edit().putBoolean("diagnostic_mode", value).apply()
        }

    /** 下载前跳过探测（默认开，调用方已知文件大小时）：省一个往返，起步更快。 */
    var skipProbeWhenSizeKnown: Boolean
        get() = prefs.getBoolean("skip_probe_when_size_known", true)
        set(value) {
            prefs.edit().putBoolean("skip_probe_when_size_known", value).apply()
        }

    // ====================================================================
    // 第二批引擎旋钮：分片粒度 / 超时 / UA / HTTP 版本策略
    //
    // 这 11 项此前**完全没传**给引擎，所以一直跑的是引擎默认值。
    // 默认值与原引擎默认逐项一致，因此不碰它们时行为不变。
    // 每项都对应引擎 TurboConfig 里的 require 约束，范围取的是引擎允许值。
    // ====================================================================

    /**
     * 单块大小上限（字节，默认 16MB）。
     *
     * 这是**控制大文件请求数**的正确旋钮（不是 maxSegmentsPerTask）。
     * 调小 = 切得更细、并发利用率更高，但建连与合并开销上升。
     */
    var engineBlockSizeBytes: Long
        get() = prefs.getLong("engine_block_size_bytes", EngineDefaults.BLOCK_SIZE)
        set(value) {
            prefs.edit().putLong("engine_block_size_bytes", value.coerceAtLeast(4096L)).apply()
        }

    /** 最小分片大小（字节，默认 64KB）。低于它的块不再继续切分（引擎要求 ≥4KB）。 */
    var engineMinSegmentSizeBytes: Long
        get() = prefs.getLong("engine_min_segment_size_bytes", EngineDefaults.MIN_SEGMENT_SIZE)
        set(value) {
            prefs.edit().putLong("engine_min_segment_size_bytes", value.coerceAtLeast(4096L)).apply()
        }

    /** 单任务分片总数上限（默认 0 = 不限）。 */
    var engineMaxSegmentsPerTask: Int
        get() = prefs.getInt("engine_max_segments_per_task", EngineDefaults.MAX_SEGMENTS_PER_TASK)
        set(value) {
            prefs.edit().putInt("engine_max_segments_per_task", value.coerceAtLeast(0)).apply()
        }

    /** 单个分片最多再被切几次（默认 2）。配合动态分片消除慢连接长尾。 */
    var engineMaxSplitsPerSegment: Int
        get() = prefs.getInt("engine_max_splits_per_segment", EngineDefaults.MAX_SPLITS_PER_SEGMENT)
        set(value) {
            prefs.edit().putInt("engine_max_splits_per_segment", value.coerceIn(0, 16)).apply()
        }

    /** 连接超时（毫秒，默认 15000）。 */
    var engineConnectTimeoutMs: Long
        get() = prefs.getLong("engine_connect_timeout_ms", EngineDefaults.CONNECT_TIMEOUT_MS)
        set(value) {
            prefs.edit().putLong("engine_connect_timeout_ms", value.coerceIn(1_000L, 120_000L)).apply()
        }

    /** 读超时（毫秒，默认 30000，与引擎默认值一致）。服务端接了连接却不发数据时，靠它兜底。 */
    var engineReadTimeoutMs: Long
        get() = prefs.getLong("engine_read_timeout_ms", EngineDefaults.READ_TIMEOUT_MS)
        set(value) {
            prefs.edit().putLong("engine_read_timeout_ms", value.coerceIn(5_000L, 600_000L)).apply()
        }

    /** 首字节探测超时（毫秒，默认 6000，引擎要求 ≥1000）。 */
    var engineProbeTimeoutMs: Long
        get() = prefs.getLong("engine_probe_timeout_ms", EngineDefaults.PROBE_TIMEOUT_MS)
        set(value) {
            prefs.edit().putLong("engine_probe_timeout_ms", value.coerceIn(1_000L, 60_000L)).apply()
        }

    /** 探测重试次数（默认 1）。CDN 抖动导致探测失败时多试几次，代价是首字节更慢。 */
    var engineProbeRetries: Int
        get() = prefs.getInt("engine_probe_retries", EngineDefaults.PROBE_RETRIES)
        set(value) {
            prefs.edit().putInt("engine_probe_retries", value.coerceIn(0, 5)).apply()
        }

    /**
     * 慢启动的初始并发（默认 0 = 由引擎自行决定，即 1）。
     *
     * 【这一项为什么必须暴露】「慢启动」开关只决定"是否逐步爬升"，
     * 而起点的并发数由本值决定。不设它，开关只有半截效果 ——
     * 用户以为调了慢启动，实际起点仍是引擎默认。
     */
    var engineSlowStartInitial: Int
        get() = prefs.getInt("engine_slow_start_initial", EngineDefaults.SLOW_START_INITIAL)
        set(value) {
            prefs.edit().putInt("engine_slow_start_initial", value.coerceAtLeast(0)).apply()
        }

    /**
     * 自定义 User-Agent（空 = 用引擎默认的 Chrome UA）。
     *
     * 引擎 0.2.3.0 的 UA 协商以本值为**起点**，被 403 时自动在
     * curl/aria2 等备选里降级重试。留空即可享受默认策略；
     * 只有在目标站点明确只认某个 UA 时才需要填。
     */
    var engineUserAgent: String
        get() = prefs.getString("engine_user_agent", EngineDefaults.USER_AGENT).orEmpty()
        set(value) {
            prefs.edit().putString("engine_user_agent", value.trim()).apply()
        }

    /** 0=自动，1=HTTP/1.1，2=允许 HTTP/2，3=原生核心优先 HTTP/3。 */
    var engineHttpVersionPolicy: Int
        get() = prefs.getInt("engine_http_version_policy", 0)
        set(value) {
            prefs.edit().putInt("engine_http_version_policy", value.coerceIn(0, 3)).apply()
        }

    /** 记住上次使用的 WebDAV 同步地址与用户名（不存密码/口令）。 */
    var webdavUrl: String
        get() = prefs.getString("webdav_url", "").orEmpty()
        set(value) {
            prefs.edit().putString("webdav_url", value.trim()).apply()
        }

    var webdavUser: String
        get() = prefs.getString("webdav_user", "").orEmpty()
        set(value) {
            prefs.edit().putString("webdav_user", value.trim()).apply()
        }

    /** 是否在本机加密记住 WebDAV 应用密码与备份口令（使用 Android Keystore AES-GCM，不落明文）。 */
    var webdavRememberCredentials: Boolean
        get() = prefs.getBoolean("webdav_remember_credentials", true)
        set(value) {
            prefs.edit().putBoolean("webdav_remember_credentials", value).apply()
            if (!value) {
                prefs.edit().remove(WEBDAV_SERVER_PASS_KEY).remove(WEBDAV_BACKUP_PASS_KEY).apply()
            }
        }

    var webdavServerPassword: String
        get() = readEncryptedPref(WEBDAV_SERVER_PASS_KEY, WEBDAV_SERVER_PASS_PURPOSE)
        set(value) = writeEncryptedPref(WEBDAV_SERVER_PASS_KEY, WEBDAV_SERVER_PASS_PURPOSE, value)

    var webdavBackupPassword: String
        get() = readEncryptedPref(WEBDAV_BACKUP_PASS_KEY, WEBDAV_BACKUP_PASS_PURPOSE)
        set(value) = writeEncryptedPref(WEBDAV_BACKUP_PASS_KEY, WEBDAV_BACKUP_PASS_PURPOSE, value)

    var webdavSyncAccounts: Boolean
        get() = prefs.getBoolean("webdav_sync_accounts", true)
        set(value) { prefs.edit().putBoolean("webdav_sync_accounts", value).apply() }

    var webdavSyncBookmarks: Boolean
        get() = prefs.getBoolean("webdav_sync_bookmarks", true)
        set(value) { prefs.edit().putBoolean("webdav_sync_bookmarks", value).apply() }

    var webdavSyncSettings: Boolean
        get() = prefs.getBoolean("webdav_sync_settings", true)
        set(value) { prefs.edit().putBoolean("webdav_sync_settings", value).apply() }

    private fun readEncryptedPref(key: String, purpose: String): String {
        val raw = prefs.getString(key, "").orEmpty()
        if (raw.isEmpty()) return ""
        val cipher = AndroidKeystoreCredentialCipher.shared
        if (!cipher.isEncrypted(raw)) {
            runCatching {
                prefs.edit().putString(key, cipher.encrypt(raw, purpose)).apply()
            }
            return raw
        }
        return try {
            cipher.decrypt(raw, purpose)
        } catch (error: Throwable) {
            if (CredentialStore.isKeyLost(error)) {
                prefs.edit().remove(key).apply()
            }
            ""
        }
    }

    private fun writeEncryptedPref(key: String, purpose: String, value: String) {
        if (value.isEmpty()) {
            prefs.edit().remove(key).apply()
            return
        }
        try {
            val encrypted = AndroidKeystoreCredentialCipher.shared.encrypt(value, purpose)
            prefs.edit().putString(key, encrypted).apply()
        } catch (error: Throwable) {
            if (CredentialStore.isKeyLost(error)) {
                prefs.edit().remove(key).apply()
            }
        }
    }

    /** 推送任务到局域网 PC 云取的地址（如 http://192.168.1.10:17890）与配对令牌。 */
    var pcPushEndpoint: String
        get() = prefs.getString("pc_push_endpoint", "").orEmpty()
        set(value) {
            prefs.edit().putString("pc_push_endpoint", value.trim().trimEnd('/')).apply()
        }

    var pcPushToken: String
        get() = prefs.getString("pc_push_token", "").orEmpty()
        set(value) {
            prefs.edit().putString("pc_push_token", value.trim()).apply()
        }

    /** 是否启用分网盘默认安全并发上限（仅作默认兜底，用户可随时关闭或按单网盘覆盖）。 */
    var providerSafeCapEnabled: Boolean
        get() = prefs.getBoolean("provider_safe_cap_enabled", true)
        set(value) {
            prefs.edit().putBoolean("provider_safe_cap_enabled", value).apply()
        }

    /** 按网盘自定义的并发线程覆盖表（0 = 跟随全局，>0 = 指定上限，缺省 = 使用默认安全上限）。 */
    var providerThreadOverrides: Map<String, Int>
        get() = com.yunget.app.data.download.ProviderDownloadPolicy.decodeOverrides(
            prefs.getString("provider_thread_overrides", "")
        )
        set(value) {
            prefs.edit().putString(
                "provider_thread_overrides",
                com.yunget.app.data.download.ProviderDownloadPolicy.encodeOverrides(value),
            ).apply()
        }

    /** 已读的分网盘并发策略说明弹窗版本号（升级说明变更后仅弹一次）。 */
    var providerConcurrencyNoticeAckVersion: Int
        get() = prefs.getInt("provider_concurrency_notice_ack_version", 0)
        set(value) {
            prefs.edit().putInt("provider_concurrency_notice_ack_version", value).apply()
        }

    /** 网盘与分享文件列表排序方式（name_asc / name_desc / size_asc / size_desc / time_asc / time_desc）。 */
    var cloudFileSortOption: String
        get() = prefs.getString("cloud_file_sort_option", "name_asc") ?: "name_asc"
        set(value) {
            prefs.edit().putString("cloud_file_sort_option", value).apply()
        }

    companion object {
        const val DEFAULT_DOWNLOAD_THREADS = 16

        /**
         * 512 档只用于原生 HTTP。兼容下载器保留 256 上限。
         *
         * 以前这里写死 128，等于主动放弃一半并发。注意网盘服务端普遍有风控：
         * 拉满不会更快，反而更容易被限速 —— 默认仍是 16。
         */
        const val MAX_DOWNLOAD_THREADS = 512
        const val COMPAT_DOWNLOAD_THREADS = 256
        const val DEFAULT_MAX_CONCURRENT_DOWNLOADS = 1
        const val DEFAULT_DOWNLOAD_RETRY_COUNT = 3

        /** 默认下载引擎：TurboDL 内核 */
        const val DEFAULT_DOWNLOAD_ENGINE = "turbodl"

        /** 下载引擎标识（[downloadEngine] 的取值）：内置 Kotlin 分片下载器 */
        const val ENGINE_BUILTIN = "builtin"

        /** 下载引擎标识：内置 Gopeed 引擎（gomobile 核心，需用户导入 AAR） */
        const val ENGINE_GOPEED = "gopeed"

        /** 默认主题种子色：Material Blue（与内置默认方案一致） */
        const val DEFAULT_SEED_COLOR = 0xFF1E63E9L

        const val CONFLICT_RENAME = "rename"
        const val CONFLICT_SKIP = "skip"
        const val CONFLICT_OVERWRITE = "overwrite"

        private const val SFTP_PASSWORD_KEY = "sftp_password"
        private const val SFTP_PASSWORD_PURPOSE = "sftp_password"
        private const val WEBDAV_SERVER_PASS_KEY = "webdav_server_password"
        private const val WEBDAV_SERVER_PASS_PURPOSE = "webdav_server_password"
        private const val WEBDAV_BACKUP_PASS_KEY = "webdav_backup_password"
        private const val WEBDAV_BACKUP_PASS_PURPOSE = "webdav_backup_password"
    }
    var contrastLevel: Int
        get() = prefs.getInt("contrast_level", 0)
        set(value) { prefs.edit().putInt("contrast_level", value.coerceIn(0, 2)).apply() }

    /** 界面世代：0=2.7.26 经典布局，1=2.7.27 新版分组布局。 */
    var uiStyleMode: Int
        get() = prefs.getInt("ui_style_mode", 1)
        set(value) {
            prefs.edit().putInt("ui_style_mode", value.coerceIn(0, 1)).apply()
        }

    var showSettingDescriptions: Boolean
        get() = prefs.getBoolean("show_setting_descriptions", false)
        set(value) { prefs.edit().putBoolean("show_setting_descriptions", value).apply() }

    /** 匿名统计只记录功能结果和匿名安装标识，可随时关闭；关闭后清空待发送队列。 */
    var anonymousAnalyticsEnabled: Boolean
        get() = prefs.getBoolean("anonymous_analytics_enabled", true)
        set(value) { prefs.edit().putBoolean("anonymous_analytics_enabled", value).apply() }

    /** 0 = 尚未展示匿名统计说明；版本号递增时可再次提示。 */
    var anonymousAnalyticsNoticeVersion: Int
        get() = prefs.getInt("anonymous_analytics_notice_version", 0)
        set(value) { prefs.edit().putInt("anonymous_analytics_notice_version", value).apply() }

    var acceptPrereleaseUpdate: Boolean
        get() = prefs.getBoolean("accept_prerelease_update", false)
        set(value) { prefs.edit().putBoolean("accept_prerelease_update", value).apply() }
    var downloadDebug: Boolean
        get() = prefs.getBoolean("download_debug", false)
        set(value) { prefs.edit().putBoolean("download_debug", value).apply() }

    /** 原生引擎 SFTP 默认用户名（URL 未携带 userInfo 时使用）。 */
    var sftpUsername: String
        get() = prefs.getString("sftp_username", "") ?: ""
        set(value) { prefs.edit().putString("sftp_username", value.trim()).apply() }

    /** 下载完成后按文件扩展名自动分目录保存（默认关闭，保持老用户习惯）。 */
    var autoCategorizeDownloads: Boolean
        get() = prefs.getBoolean("auto_categorize_downloads", false)
        set(value) {
            prefs.edit().putBoolean("auto_categorize_downloads", value).apply()
        }

    /** 同名文件冲突策略：`"rename"`（默认重命名）、`"skip"`（跳过保留）、`"overwrite"`（直接覆盖）。 */
    var fileConflictPolicy: String
        get() = prefs.getString("file_conflict_policy", CONFLICT_RENAME)?.takeIf {
            it == CONFLICT_RENAME || it == CONFLICT_SKIP || it == CONFLICT_OVERWRITE
        } ?: CONFLICT_RENAME
        set(value) {
            val safe = value.takeIf {
                it == CONFLICT_RENAME || it == CONFLICT_SKIP || it == CONFLICT_OVERWRITE
            } ?: CONFLICT_RENAME
            prefs.edit().putString("file_conflict_policy", safe).apply()
        }

    /** 粘贴分享链接后自动触发解析（默认关闭）。 */
    var autoResolveOnPaste: Boolean
        get() = prefs.getBoolean("auto_resolve_on_paste", false)
        set(value) {
            prefs.edit().putBoolean("auto_resolve_on_paste", value).apply()
        }

    /** 原生引擎 SFTP 默认密码（使用 CredentialCipher 加密落盘，平滑兼容旧明文读入）。 */
    var sftpPassword: String
        get() {
            val raw = prefs.getString(SFTP_PASSWORD_KEY, "").orEmpty()
            if (raw.isEmpty()) return ""
            val cipher = AndroidKeystoreCredentialCipher.shared
            if (!cipher.isEncrypted(raw)) {
                runCatching {
                    val encrypted = cipher.encrypt(raw, SFTP_PASSWORD_PURPOSE)
                    prefs.edit().putString(SFTP_PASSWORD_KEY, encrypted).apply()
                }
                return raw
            }
            return try {
                cipher.decrypt(raw, SFTP_PASSWORD_PURPOSE)
            } catch (error: Throwable) {
                if (CredentialStore.isKeyLost(error)) {
                    prefs.edit().remove(SFTP_PASSWORD_KEY).apply()
                }
                ""
            }
        }
        set(value) {
            if (value.isEmpty()) {
                prefs.edit().remove(SFTP_PASSWORD_KEY).apply()
                return
            }
            try {
                val encrypted = AndroidKeystoreCredentialCipher.shared.encrypt(value, SFTP_PASSWORD_PURPOSE)
                prefs.edit().putString(SFTP_PASSWORD_KEY, encrypted).apply()
            } catch (error: Throwable) {
                if (CredentialStore.isKeyLost(error)) {
                    prefs.edit().remove(SFTP_PASSWORD_KEY).apply()
                }
            }
        }

    /** 原生引擎 SFTP known_hosts 路径（主机密钥校验）。 */
    var sftpKnownHosts: String
        get() = prefs.getString("sftp_known_hosts", "") ?: ""
        set(value) { prefs.edit().putString("sftp_known_hosts", value.trim()).apply() }

    /** 原生引擎 SFTP 公钥路径（可选）。 */
    var sftpPublicKey: String
        get() = prefs.getString("sftp_public_key", "") ?: ""
        set(value) { prefs.edit().putString("sftp_public_key", value.trim()).apply() }

    /** 原生引擎 SFTP 私钥路径（可选）。 */
    var sftpPrivateKey: String
        get() = prefs.getString("sftp_private_key", "") ?: ""
        set(value) { prefs.edit().putString("sftp_private_key", value.trim()).apply() }

    /** 下载完成 .apk 后自动调起系统安装器（默认关闭，需用户主动开启）。 */
    var autoInstallApk: Boolean
        get() = prefs.getBoolean("auto_install_apk", false)
        set(value) { prefs.edit().putBoolean("auto_install_apk", value).apply() }

    /** 更新提醒频率：startup / daily / weekly / manual（YG-2.8.15-004）。 */
    var updateCheckFrequency: String
        get() = prefs.getString("update_check_frequency", "daily") ?: "daily"
        set(value) {
            val safe = value.takeIf { it in setOf("startup", "daily", "weekly", "manual") } ?: "daily"
            prefs.edit().putString("update_check_frequency", safe).apply()
        }

    /** 更新提醒时段：anytime / daytime / evening（YG-2.8.15-010）。 */
    var updateRemindWindow: String
        get() = prefs.getString("update_remind_window", "anytime") ?: "anytime"
        set(value) {
            val safe = value.takeIf { it in setOf("anytime", "daytime", "evening") } ?: "anytime"
            prefs.edit().putString("update_remind_window", safe).apply()
        }

    /** 用户明确跳过提示的版本号（YG-2.8.15-009）。 */
    var skippedUpdateVersion: String
        get() = prefs.getString("ignored_version", "") ?: ""
        set(value) { prefs.edit().putString("ignored_version", value.trim()).apply() }

    /** 上次自动检查更新时间戳（毫秒）。 */
    var lastUpdateCheckAtMs: Long
        get() = prefs.getLong("last_update_check_at_ms", 0L)
        set(value) { prefs.edit().putLong("last_update_check_at_ms", value.coerceAtLeast(0L)).apply() }

    /** 上次已展示「更新内容」弹窗的版本号（每版本仅自动弹出一次）。 */
    var lastSeenWhatsNewVersion: String
        get() = prefs.getString("last_seen_whats_new_version", "") ?: ""
        set(value) { prefs.edit().putString("last_seen_whats_new_version", value.trim()).apply() }

    /** 最近一次迁移批次摘要 JSON（YG-2.8.15-014）。 */
    var lastMigrationBatchJson: String
        get() = prefs.getString("last_migration_batch_json", "") ?: ""
        set(value) { prefs.edit().putString("last_migration_batch_json", value).apply() }

    /** 进行中的迁移标记；进程意外中断后再次启动可识别并提示恢复（YG-2.8.15-017）。 */
    var pendingMigrationId: String
        get() = prefs.getString("pending_migration_id", "") ?: ""
        set(value) { prefs.edit().putString("pending_migration_id", value.trim()).apply() }

    /** 已完成的迁移 ID 集合，用于幂等跳过不重复重建（YG-2.8.15-019）。 */
    var completedMigrationIds: Set<String>
        get() = prefs.getStringSet("completed_migration_ids", emptySet())?.toSet() ?: emptySet()
        set(value) { prefs.edit().putStringSet("completed_migration_ids", value.toSet()).apply() }

    /** P5 按服务灰度 PureHost 开关（默认空集，未开启的服务保留旧实现回退路径）。 */
    var pureHostOverrides: Set<String>
        get() = prefs.getStringSet("pure_host_overrides", emptySet())?.toSet() ?: emptySet()
        set(value) {
            prefs.edit().putStringSet("pure_host_overrides", value.map { it.trim().lowercase() }.filter { it.isNotEmpty() }.toSet()).apply()
        }

    fun isPureHostEnabledFor(serviceId: String): Boolean {
        val key = serviceId.trim().lowercase()
        return key.isNotEmpty() && key in pureHostOverrides
    }

    /** L2b 进程内原生实验开关（默认严格关闭，禁止插件或配置自动绕过）。 */
    var experimentalL2bEnabled: Boolean
        get() = prefs.getBoolean("experimental_l2b_enabled", false)
        set(value) {
            prefs.edit().putBoolean("experimental_l2b_enabled", value).apply()
        }

    /** AI 创作者沙箱实验开关（默认严格关闭，仅在假数据隔离夹具中试跑）。 */
    var experimentalCreatorEnabled: Boolean
        get() = prefs.getBoolean("experimental_creator_enabled", false)
        set(value) {
            prefs.edit().putBoolean("experimental_creator_enabled", value).apply()
        }

    /** 是否在解析主页展示「最近解析」记录卡片（默认开启，用户可自主隐藏） */
    var showHomeResolveHistory: Boolean
        get() = prefs.getBoolean("show_home_resolve_history", true)
        set(value) {
            prefs.edit().putBoolean("show_home_resolve_history", value).apply()
        }

    /** 白名单导出非敏感设置（严格排除所有账号凭证、SFTP 密码与令牌，YG-2.8.15-020）。 */
    fun exportSafeSettingsMap(): Map<String, Any?> = linkedMapOf(
        "download_threads" to downloadThreads,
        "max_concurrent_downloads" to maxConcurrentDownloads,
        "download_speed_limit" to downloadSpeedLimit,
        "download_retry_count" to downloadRetryCount,
        "auto_categorize_downloads" to autoCategorizeDownloads,
        "file_conflict_policy" to fileConflictPolicy,
        "auto_resolve_on_paste" to autoResolveOnPaste,
        "show_home_resolve_history" to showHomeResolveHistory,
        "auto_install_apk" to autoInstallApk,
        "warm_up_connections" to warmUpConnections,
        "slow_start" to slowStart,
        "dynamic_segmentation" to dynamicSegmentation,
        "tail_assist" to tailAssist,
        "adaptive_concurrency" to adaptiveConcurrency,
        "provider_safe_cap_enabled" to providerSafeCapEnabled,
        "engine_http_version_policy" to engineHttpVersionPolicy,
        "update_check_frequency" to updateCheckFrequency,
        "update_remind_window" to updateRemindWindow,
        "accept_prerelease_update" to acceptPrereleaseUpdate,
        "github_mirror_prefix" to (githubMirrorPrefix ?: ""),
        "doh_url" to (dohUrl ?: ""),
    )

    /** 仅恢复白名单内的非敏感设置项（YG-2.8.15-008）。 */
    fun importSafeSettingsMap(map: Map<String, Any?>): Int {
        var count = 0
        (map["download_threads"] as? Number)?.toInt()?.let { downloadThreads = it; count++ }
        (map["max_concurrent_downloads"] as? Number)?.toInt()?.let { maxConcurrentDownloads = it; count++ }
        (map["download_speed_limit"] as? Number)?.toLong()?.let { downloadSpeedLimit = it; count++ }
        (map["download_retry_count"] as? Number)?.toInt()?.let { downloadRetryCount = it; count++ }
        (map["auto_categorize_downloads"] as? Boolean)?.let { autoCategorizeDownloads = it; count++ }
        (map["file_conflict_policy"] as? String)?.let { fileConflictPolicy = it; count++ }
        (map["auto_resolve_on_paste"] as? Boolean)?.let { autoResolveOnPaste = it; count++ }
        (map["show_home_resolve_history"] as? Boolean)?.let { showHomeResolveHistory = it; count++ }
        (map["auto_install_apk"] as? Boolean)?.let { autoInstallApk = it; count++ }
        (map["warm_up_connections"] as? Boolean)?.let { warmUpConnections = it; count++ }
        (map["slow_start"] as? Boolean)?.let { slowStart = it; count++ }
        (map["dynamic_segmentation"] as? Boolean)?.let { dynamicSegmentation = it; count++ }
        (map["tail_assist"] as? Boolean)?.let { tailAssist = it; count++ }
        (map["adaptive_concurrency"] as? Boolean)?.let { adaptiveConcurrency = it; count++ }
        (map["provider_safe_cap_enabled"] as? Boolean)?.let { providerSafeCapEnabled = it; count++ }
        (map["engine_http_version_policy"] as? Number)?.toInt()?.let { engineHttpVersionPolicy = it; count++ }
        (map["update_check_frequency"] as? String)?.let { updateCheckFrequency = it; count++ }
        (map["update_remind_window"] as? String)?.let { updateRemindWindow = it; count++ }
        (map["accept_prerelease_update"] as? Boolean)?.let { acceptPrereleaseUpdate = it; count++ }
        (map["github_mirror_prefix"] as? String)?.let { githubMirrorPrefix = it.ifBlank { null }; count++ }
        (map["doh_url"] as? String)?.let { dohUrl = it.ifBlank { null }; count++ }
        return count
    }

    /** 恢复下载与更新相关设置为推荐默认值，保留网盘账号凭证不动（YG-2.8.15-008）。 */
    fun resetSafeSettingsToDefault() {
        downloadThreads = DEFAULT_DOWNLOAD_THREADS
        maxConcurrentDownloads = DEFAULT_MAX_CONCURRENT_DOWNLOADS
        downloadSpeedLimit = 0L
        downloadRetryCount = DEFAULT_DOWNLOAD_RETRY_COUNT
        autoCategorizeDownloads = false
        fileConflictPolicy = CONFLICT_RENAME
        autoResolveOnPaste = false
        showHomeResolveHistory = true
        autoInstallApk = false
        warmUpConnections = true
        slowStart = false
        dynamicSegmentation = true
        tailAssist = true
        adaptiveConcurrency = false
        providerSafeCapEnabled = true
        engineHttpVersionPolicy = 0
        updateCheckFrequency = "daily"
        updateRemindWindow = "anytime"
        skippedUpdateVersion = ""
    }
}
