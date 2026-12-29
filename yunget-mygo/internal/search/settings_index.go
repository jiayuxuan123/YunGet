package search

import (
	"sort"
	"strings"
)

// Entry describes one searchable setting, subpage, modal, or feature anchor.
type Entry struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Section        string   `json:"section"`
	Route          string   `json:"route"`          // target tab/filter/modal key
	TargetKey      string   `json:"targetKey"`      // highlight target anchor ID
	Keywords       []string `json:"keywords"`
	PinyinInitials string   `json:"pinyinInitials"`
	TourID         string   `json:"tourId,omitempty"`
}

type Hit struct {
	Entry Entry `json:"entry"`
	Score int   `json:"score"`
}

// DefaultEntries covers all Windows & cross-platform settings, modals, and 3.0 features.
func DefaultEntries() []Entry {
	return []Entry{
		{ID: "dl_threads", Title: "并发线程数", Section: "下载与引擎", Route: "settings:下载与引擎", TargetKey: "threads", Keywords: []string{"线程", "并发", "连接数", "速度", "threads"}, PinyinInitials: "bfxcs"},
		{ID: "dl_speed_limit", Title: "全局下载限速", Section: "下载与引擎", Route: "settings:下载与引擎", TargetKey: "speed_limit", Keywords: []string{"限速", "带宽", "speed", "limit"}, PinyinInitials: "qjxzxs"},
		{ID: "dl_dir", Title: "默认下载目录", Section: "下载与引擎", Route: "settings:下载与引擎", TargetKey: "dl_dir", Keywords: []string{"目录", "路径", "保存", "文件夹", "dir"}, PinyinInitials: "mrxzml"},
		{ID: "dl_engine", Title: "下载引擎切换与外部引擎", Section: "下载与引擎", Route: "settings:下载与引擎", TargetKey: "engine_switch", Keywords: []string{"引擎", "turbodl", "aria2", "gopeed", "yt-dlp", "dll", "外部引擎"}, PinyinInitials: "xzyqqh", TourID: "tour_win_engines"},
		{ID: "net_proxy", Title: "网络代理与 DoH", Section: "网络与加速", Route: "settings:网络与加速", TargetKey: "proxy", Keywords: []string{"代理", "proxy", "socks", "doh", "dns"}, PinyinInitials: "wldlydoh"},
		{ID: "net_github_token", Title: "GitHub 访问令牌", Section: "网络与加速", Route: "settings:网络与加速", TargetKey: "github_token", Keywords: []string{"github", "token", "ghp", "令牌", "限流", "rate limit"}, PinyinInitials: "githubfwlp", TourID: "tour_github_token"},
		{ID: "net_github_mirror", Title: "GitHub 镜像加速", Section: "网络与加速", Route: "settings:网络与加速", TargetKey: "github_mirror", Keywords: []string{"镜像", "mirror", "github", "加速"}, PinyinInitials: "githubjxjs"},
		{ID: "plugin_market", Title: "插件与模组（插件源 / 市场 / 权限）", Section: "插件与扩展", Route: "modal:plugins", TargetKey: "plugins_market", Keywords: []string{"插件", "插件源", "plugin", "油猴", "权限", "回滚"}, PinyinInitials: "cjymz", TourID: "tour_v3_plugins"},
		{ID: "plugin_load_order", Title: "加载顺序、配置方案与安全模式", Section: "插件与扩展", Route: "modal:plugins:mod", TargetKey: "plugins_modmgr", Keywords: []string{"加载顺序", "配置方案", "安全模式", "模组", "mod", "依赖", "冲突", "profile"}, PinyinInitials: "jzsxpzfaaqms", TourID: "tour_v3_plugins"},
		{ID: "plugin_modpack", Title: "整合包制作、验签导入与回滚 (.ygpack)", Section: "插件与扩展", Route: "modal:plugins:pack", TargetKey: "modpack", Keywords: []string{"整合包", "ygpack", "modpack", "打包", "制作整合包", "导入", "导出", "回滚"}, PinyinInitials: "zhbdrydc", TourID: "tour_v3_plugins"},
		{ID: "plugin_author", Title: "插件与模组制作工坊（模板 / 沙盒试跑 / 导出）", Section: "插件与扩展", Route: "modal:plugins:author", TargetKey: "plugins_author", Keywords: []string{"制作插件", "制作模组", "开发插件", "写插件", "mod制作", "模板", "沙盒试跑", "工坊"}, PinyinInitials: "zzcjzzmzgf", TourID: "tour_v3_plugins"},
		{ID: "plugin_mcp", Title: "本机 AI / MCP Server 开关与开发文档", Section: "插件与扩展", Route: "modal:plugins:mcp", TargetKey: "plugins_mcp", Keywords: []string{"mcp", "ai", "cli", "claude", "cursor", "文档", "开发文档"}, PinyinInitials: "bjaimcpfwkg"},
		{ID: "collection_home", Title: "云取清单与检查补齐", Section: "清单与追更", Route: "tab:collections", TargetKey: "collections", Keywords: []string{"清单", "追更", "补齐", "整理", "索引", "collection", "课程"}, PinyinInitials: "yqqdyjcbq", TourID: "tour_v3_collections"},
		{ID: "device_relay", Title: "跨设备配对与手机推送", Section: "跨设备协作", Route: "settings:高级与协作", TargetKey: "relay_pairing", Keywords: []string{"配对", "跨设备", "推送", "扫码", "手机", "回执", "取回", "relay"}, PinyinInitials: "ksbpdyts"},
		{ID: "ui_theme", Title: "外观主题与 YunUI 工作室", Section: "外观与界面", Route: "settings:外观与界面", TargetKey: "theme", Keywords: []string{"主题", "深色", "浅色", "外观", "配色", "yunui", "工作室", "旧界面"}, PinyinInitials: "wgztyyunuigzs", TourID: "tour_yunui_studio"},
		{ID: "help_tours", Title: "功能引导与更新亮点", Section: "关于与帮助", Route: "modal:whatsnew", TargetKey: "whats_new", Keywords: []string{"引导", "教程", "帮助", "更新日志", "关于", "guide", "tour"}, PinyinInitials: "gnydygxld"},
		{ID: "diag_logs", Title: "诊断日志与问题排查", Section: "关于与帮助", Route: "settings:备份与迁移", TargetKey: "diag_log", Keywords: []string{"日志", "诊断", "报错", "黑匣子", "log"}, PinyinInitials: "zdrzywtpc"},
	}
}

func Search(query string, entries []Entry) []Hit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	if len(entries) == 0 {
		entries = DefaultEntries()
	}
	tokens := strings.Fields(q)
	var hits []Hit
	for _, e := range entries {
		score := 0
		titleLow := strings.ToLower(e.Title)
		secLow := strings.ToLower(e.Section)
		pinLow := strings.ToLower(e.PinyinInitials)
		allMatched := true
		for _, tok := range tokens {
			tokScore := 0
			if titleLow == tok && tokScore < 100 {
				tokScore = 100
			}
			if strings.HasPrefix(titleLow, tok) && tokScore < 85 {
				tokScore = 85
			}
			if strings.Contains(titleLow, tok) && tokScore < 70 {
				tokScore = 70
			}
			if containsExactFold(e.Keywords, tok) && tokScore < 75 {
				tokScore = 75
			}
			if containsSubFold(e.Keywords, tok) && tokScore < 50 {
				tokScore = 50
			}
			if pinLow != "" && strings.Contains(pinLow, tok) && tokScore < 45 {
				tokScore = 45
			}
			if strings.Contains(secLow, tok) && tokScore < 30 {
				tokScore = 30
			}
			if strings.Contains(titleLow, tok) && containsExactFold(e.Keywords, tok) {
				tokScore += 15
			}
			if tokScore == 0 {
				allMatched = false
			}
			score += tokScore
		}
		if allMatched && score > 0 {
			hits = append(hits, Hit{Entry: e, Score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Entry.Title < hits[j].Entry.Title
	})
	return hits
}

func containsExactFold(list []string, tok string) bool {
	for _, s := range list {
		if strings.ToLower(s) == tok {
			return true
		}
	}
	return false
}

func containsSubFold(list []string, tok string) bool {
	for _, s := range list {
		if strings.Contains(strings.ToLower(s), tok) {
			return true
		}
	}
	return false
}
