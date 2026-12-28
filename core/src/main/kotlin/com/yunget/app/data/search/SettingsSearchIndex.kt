package com.yunget.app.data.search

/**
 * 全局设置搜索引擎（支持中文、英文、口语别名与拼音首字母匹配，点击跨页直达并 1.5s 脉冲高亮目标项）。
 */
object SettingsSearchIndex {

    data class Entry(
        val id: String,
        val title: String,
        val section: String,
        val route: String,      // target page / tab key
        val targetKey: String,  // highlight & scroll target key
        val keywords: List<String>,
        val pinyinInitials: String = "",
        val tourId: String = "", // optional linked spotlight tour
    )

    data class Hit(
        val entry: Entry,
        val score: Int,
    )

    val defaultEntries: List<Entry> = listOf(
        Entry("dl_threads", "并发线程数", "下载与引擎", "settings_download", "threads",
            listOf("线程", "并发", "连接数", "速度", "threads", "connections"), "bfxcs"),
        Entry("dl_speed_limit", "全局下载限速", "下载与引擎", "settings_download", "speed_limit",
            listOf("限速", "带宽", "speed", "limit"), "qjxzxs"),
        Entry("dl_dir", "默认保存目录", "下载与引擎", "settings_download", "save_dir",
            listOf("目录", "路径", "保存", "文件夹", "saf", "storage"), "mrbcml"),
        Entry("dl_engine", "下载引擎切换", "下载与引擎", "settings_download", "engine_switch",
            listOf("引擎", "turbodl", "aria2", "gopeed", "yt-dlp", "dll", "外部引擎"), "xzyqqh"),
        Entry("net_proxy", "网络代理与 DoH", "网络与加速", "settings_network", "proxy",
            listOf("代理", "proxy", "http", "socks", "doh", "dns", "翻墙"), "wldlydoh"),
        Entry("net_github_token", "GitHub 访问令牌", "网络与加速", "settings_network", "github_token",
            listOf("github", "token", "ghp", "令牌", "限流", "api", "rate limit"), "githubfwlp",
            tourId = "tour_github_token"),
        Entry("net_github_mirror", "GitHub 镜像加速", "网络与加速", "settings_network", "github_mirror",
            listOf("镜像", "mirror", "github", "加速", "ghproxy"), "githubjxjs"),
        Entry("plugin_manage", "插件管理与权限授权", "插件与扩展", "plugins", "plugins_list",
            listOf("插件", "plugin", "网盘插件", "权限", "脚本", "js", "油猴", "userscript"), "cjglyqxsq",
            tourId = "tour_v3_plugins"),
        Entry("plugin_market", "插件市场与插件源", "插件与扩展", "plugin_market", "plugin_sources",
            listOf("插件源", "市场", "商店", "source", "plugins.json", "安装插件"), "cjscycjy",
            tourId = "tour_v3_plugins"),
        Entry("plugin_modpack", "整合包导入与导出", "插件与扩展", "plugins", "modpack_import",
            listOf("整合包", "ygpack", "modpack", "打包", "导入", "回滚"), "zhbdrydc",
            tourId = "tour_v3_plugins"),
        Entry("collection_home", "云取清单与检查补齐", "清单与追更", "collections", "collection_list",
            listOf("清单", "追更", "补齐", "整理", "索引", "collection", "manifest", "课程"), "yqqdyjcbq",
            tourId = "tour_v3_collections"),
        Entry("collection_watch", "定期追更条件", "清单与追更", "collections", "watch_policy",
            listOf("追更", "定时", "wifi", "充电", "电量", "空间预算", "watch"), "dqzgtj"),
        Entry("device_relay", "跨设备配对与推送", "跨设备协作", "settings_relay", "device_pairing",
            listOf("配对", "跨设备", "推送", "扫码", "电脑", "回执", "取回", "relay"), "ksbpdyts"),
        Entry("ui_theme", "界面主题与 YunUI 工作室", "外观与界面", "settings_appearance", "yunui_studio",
            listOf("主题", "深色", "浅色", "外观", "配色", "yunui", "工作室", "旧界面", "经典"), "jmztyyunuigzs",
            tourId = "tour_yunui_studio"),
        Entry("help_tours", "功能引导与更新亮点", "关于与帮助", "settings_about", "whats_new",
            listOf("引导", "教程", "帮助", "更新日志", "关于", "guide", "tour", "whatsnew"), "gnydygxld"),
        Entry("diag_logs", "诊断日志与黑匣子", "诊断与维护", "settings_about", "diag_log",
            listOf("日志", "诊断", "报错", "反馈", "导出日志", "log", "crash"), "zdrzyhxz"),
    )

    fun search(query: String, entries: List<Entry> = defaultEntries): List<Hit> {
        val q = query.trim().lowercase()
        if (q.isEmpty()) return emptyList()
        val tokens = q.split(Regex("\\s+")).filter { it.isNotEmpty() }

        val hits = ArrayList<Hit>()
        for (e in entries) {
            var score = 0
            val titleLow = e.title.lowercase()
            val secLow = e.section.lowercase()
            val pinLow = e.pinyinInitials.lowercase()
            val kws = e.keywords.map { it.lowercase() }

            var allMatched = true
            for (tok in tokens) {
                var tokScore = 0
                if (titleLow == tok) tokScore = maxOf(tokScore, 100)
                if (titleLow.startsWith(tok)) tokScore = maxOf(tokScore, 85)
                if (titleLow.contains(tok)) tokScore = maxOf(tokScore, 70)
                if (kws.any { it == tok }) tokScore = maxOf(tokScore, 75)
                if (kws.any { it.contains(tok) }) tokScore = maxOf(tokScore, 50)
                if (pinLow.isNotEmpty() && pinLow.contains(tok)) tokScore = maxOf(tokScore, 45)
                if (secLow.contains(tok)) tokScore = maxOf(tokScore, 30)
                // Bonus when BOTH title and keyword match
                if (titleLow.contains(tok) && kws.any { it == tok }) tokScore += 15
                if (tokScore == 0) allMatched = false
                score += tokScore
            }
            if (allMatched && score > 0) {
                hits.add(Hit(e, score))
            }
        }
        return hits.sortedWith(compareByDescending<Hit> { it.score }.thenBy { it.entry.title })
    }
}
