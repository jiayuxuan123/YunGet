package tour

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Step defines one spotlight coach-mark step along an interactive cross-page guided tour.
type Step struct {
	ID          string `json:"id"`
	Route       string `json:"route"`       // target tab/page/modal to navigate to before highlighting
	AnchorID    string `json:"anchorId"`    // UI widget anchor ID for spotlight cutout
	Title       string `json:"title"`
	Description string `json:"description"` // concise single sentence
}

// Tour is an ordered, skippable interactive walkthrough triggered on demand (never cold-start modal).
type Tour struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Steps []Step `json:"steps"`
}

// BuiltinTours returns the curated 3.0 interactive tours referenced by whatsnew.json & Help.
func BuiltinTours() []Tour {
	return []Tour{
		{
			ID:    "tour_v3_plugins",
			Title: "3.0 装插件与整合包引导",
			Steps: []Step{
				{ID: "p1", Route: "tab:resolve", AnchorID: "nav_plugins_entry", Title: "1. 点击左侧「插件与模组」", Description: "云取 3.0 将全部 17 家网盘解耦为独立插件；点击左侧高亮的「插件与模组」即可进入。"},
				{ID: "p2", Route: "modal:plugins", AnchorID: "plugins_add_source", Title: "2. 一键安装官方整合包（国内镜像）", Description: "直接点「一键安装全量整合包」即可通过国内 CF 镜像（本地 Ed25519 + SHA-256 验签）一次性装好全部 17 家网盘与增强插件；也可拉取源列表勾选批量安装。"},
				{ID: "p3", Route: "modal:plugins:pack", AnchorID: "plugins_modpack_import", Title: "3. 本地 .ygpack 导入与自制整合包", Description: "有社区分享的 .ygpack 文件可在此验签预览并一键导入，或把自己的配置打包导出（自动剥离凭证），并支持随时回滚。"},
				{ID: "p4", Route: "modal:plugins:installed", AnchorID: "plugins_grants", Title: "4. 已安装插件授权与配置面板", Description: "已安装插件支持按分类搜索、一键启停、逐插件单独授权，点击「配置面板」可直接调节插件策略与开关。"},
			},
		},
		{
			ID:    "tour_v3_collections",
			Title: "批量导入与云取清单补齐",
			Steps: []Step{
				{ID: "c1", Route: "tab:resolve", AnchorID: "resolve_input", Title: "粘贴多条混排链接", Description: "单链接保持原极速路径；多条链接会自动进入一次确认页并配对提取码。"},
				{ID: "c2", Route: "tab:collections", AnchorID: "collection_check_btn", Title: "一键检查并补齐", Description: "自动识别本地已保存与移动过的文件，只下载真正缺失和新增的项。"},
			},
		},
		{
			ID:    "tour_github_token",
			Title: "配置 GitHub 访问令牌",
			Steps: []Step{
				{ID: "g1", Route: "settings:网络与加速", AnchorID: "github_token", Title: "填写个人访问令牌", Description: "填入 GitHub Token 可把 API 额度提升至每小时 5000 次，避免拉取限流。"},
			},
		},
		{
			ID:    "tour_yunui_studio",
			Title: "自定义界面与主题",
			Steps: []Step{
				{ID: "u1", Route: "settings:外观与界面", AnchorID: "theme", Title: "切换配色与主题", Description: "支持明暗自适应以及导入社区分享的 YunUI 主题配置。"},
			},
		},
		{
			ID:    "tour_win_engines",
			Title: "切换下载引擎与配置方案",
			Steps: []Step{
				{ID: "e1", Route: "settings:下载与引擎", AnchorID: "engine_switch", Title: "添加或切换下载引擎", Description: "支持内置 TurboDL、同 ABI DLL，以及本机 aria2 / Gopeed / yt-dlp 引擎。"},
				{ID: "e2", Route: "modal:plugins:mod", AnchorID: "mod_profiles", Title: "用方案隔离不同插件组合", Description: "可按场景保存多套插件方案，遇到异常可一键开启安全模式。"},
			},
		},
	}
}

type persistedTours struct {
	Completed map[string]bool `json:"completed"`
}

// Controller manages active spotlight tour state and persists completed/skipped tour IDs.
type Controller struct {
	mu        sync.Mutex
	path      string
	tours     map[string]Tour
	completed map[string]bool
	active    *Tour
	stepIdx   int
}

func OpenController(dataDir string) *Controller {
	c := &Controller{
		tours:     map[string]Tour{},
		completed: map[string]bool{},
	}
	for _, t := range BuiltinTours() {
		c.tours[t.ID] = t
	}
	if dataDir != "" {
		c.path = filepath.Join(dataDir, "tours_state.json")
		if raw, err := os.ReadFile(c.path); err == nil {
			var p persistedTours
			if json.Unmarshal(raw, &p) == nil && p.Completed != nil {
				c.completed = p.Completed
			}
		}
	}
	return c
}

func (c *Controller) saveLocked() {
	if c.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.path), 0o755)
	raw, _ := json.MarshalIndent(persistedTours{Completed: c.completed}, "", "  ")
	_ = os.WriteFile(c.path, raw, 0o644)
}

func (c *Controller) Start(tourID string) (Step, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.tours[tourID]
	if !ok || len(t.Steps) == 0 {
		return Step{}, false
	}
	cp := t
	c.active = &cp
	c.stepIdx = 0
	return cp.Steps[0], true
}

func (c *Controller) Current() (tourTitle string, step Step, index int, total int, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active == nil || c.stepIdx < 0 || c.stepIdx >= len(c.active.Steps) {
		return "", Step{}, 0, 0, false
	}
	return c.active.Title, c.active.Steps[c.stepIdx], c.stepIdx, len(c.active.Steps), true
}

func (c *Controller) Next() (Step, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active == nil {
		return Step{}, false
	}
	c.stepIdx++
	if c.stepIdx >= len(c.active.Steps) {
		c.completed[c.active.ID] = true
		c.active = nil
		c.stepIdx = 0
		c.saveLocked()
		return Step{}, false
	}
	return c.active.Steps[c.stepIdx], true
}

func (c *Controller) Skip() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active != nil {
		c.completed[c.active.ID] = true
		c.active = nil
		c.stepIdx = 0
		c.saveLocked()
	}
}

func (c *Controller) IsCompleted(tourID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.completed[tourID]
}
