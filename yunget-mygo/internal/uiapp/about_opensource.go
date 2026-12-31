package uiapp

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
)

//go:embed licenses/third_party_catalog.json licenses/project/* licenses/third_party/*
var embeddedLicensesFS embed.FS

type thirdPartyLibItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Category    string `json:"category"`
	Platform    string `json:"platform"`
	SPDX        string `json:"spdx"`
	Summary     string `json:"summary"`
	URL         string `json:"url"`
	LicenseFile string `json:"licenseFile"`
}

type projectLegalDocItem struct {
	ID          string
	Title       string
	Subtitle    string
	Badge       string
	AssetPath   string
	ExternalURL string
}

type repoContribItem struct {
	RepoLabel    string `json:"repoLabel"`
	RepoFullName string `json:"repoFullName"`
	Commits      int    `json:"commits"`
}

type contributorItem struct {
	Login              string            `json:"login"`
	AvatarURL          string            `json:"avatarUrl"`
	ProfileURL         string            `json:"profileUrl"`
	TotalContributions int               `json:"totalContributions"`
	Repos              []repoContribItem `json:"repos"`
	IsMaintainer       bool              `json:"isMaintainer"`
}

type contributorsCacheBundle struct {
	ProjectContributors  []contributorItem `json:"projectContributors"`
	UpstreamContributors []contributorItem `json:"upstreamContributors"`
	FetchedAtUnix        int64             `json:"fetchedAtUnix"`
	ETags                map[string]string `json:"etags,omitempty"`
}

var (
	thirdPartyCatalogOnce sync.Once
	thirdPartyCatalogList []thirdPartyLibItem

	licenseTextMu       sync.RWMutex
	licenseTextCache    = map[string]string{}
	licenseParagraphMap = map[string][]string{}

	projectLegalDocs = []projectLegalDocItem{
		{
			ID:          "agpl-3.0",
			Title:       "GNU AGPL-3.0 开源许可协议",
			Subtitle:    "云取（YunGet）主许可协议完整原文",
			Badge:       "AGPL-3.0",
			AssetPath:   "project/AGPL-3.0.txt",
			ExternalURL: "https://www.gnu.org/licenses/agpl-3.0.html",
		},
		{
			ID:          "notice",
			Title:       "NOTICE · 上游署名与修改说明",
			Subtitle:    "保留上游 CYQawa/YunX 版权声明与主要架构演进记录",
			Badge:       "NOTICE",
			AssetPath:   "project/NOTICE.txt",
			ExternalURL: "https://github.com/jiayuxuan123/YunGet/blob/main/NOTICE",
		},
		{
			ID:          "claude-policy",
			Title:       "CLAUDE.md · AI 协作与贡献边界",
			Subtitle:    "官方仓库贡献准入与协作政策（不改变 AGPL-3.0 授权）",
			Badge:       "POLICY",
			AssetPath:   "project/CLAUDE.md",
			ExternalURL: "https://github.com/jiayuxuan123/YunGet/blob/main/CLAUDE.md",
		},
	}
)

func loadThirdPartyCatalog() []thirdPartyLibItem {
	thirdPartyCatalogOnce.Do(func() {
		raw, err := embeddedLicensesFS.ReadFile("licenses/third_party_catalog.json")
		if err != nil {
			return
		}
		var list []thirdPartyLibItem
		if err := json.Unmarshal(raw, &list); err == nil {
			thirdPartyCatalogList = list
		}
	})
	return thirdPartyCatalogList
}

func loadEmbeddedLicenseText(rel string) string {
	licenseTextMu.RLock()
	if txt, ok := licenseTextCache[rel]; ok {
		licenseTextMu.RUnlock()
		return txt
	}
	licenseTextMu.RUnlock()

	raw, err := embeddedLicensesFS.ReadFile("licenses/" + rel)
	txt := string(raw)
	if err != nil {
		txt = "未能读取内置许可原文：licenses/" + rel
	}
	licenseTextMu.Lock()
	licenseTextCache[rel] = txt
	licenseTextMu.Unlock()
	return txt
}

func loadEmbeddedLicenseParagraphs(rel string) []string {
	licenseTextMu.RLock()
	if chunks, ok := licenseParagraphMap[rel]; ok {
		licenseTextMu.RUnlock()
		return chunks
	}
	licenseTextMu.RUnlock()
	chunks := splitLicenseParagraphs(loadEmbeddedLicenseText(rel))
	licenseTextMu.Lock()
	licenseParagraphMap[rel] = chunks
	licenseTextMu.Unlock()
	return chunks
}

func splitLicenseParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var chunks []string
	var cur []string
	for _, ln := range lines {
		cur = append(cur, ln)
		if len(cur) >= 18 {
			chunks = append(chunks, strings.Join(cur, "\n"))
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		chunks = append(chunks, strings.Join(cur, "\n"))
	}
	return chunks
}

type openSourceState struct {
	mu                 sync.RWMutex
	bundle             *contributorsCacheBundle
	loading            bool
	initialized        bool
	errMsg             string
	avatars            map[string]ui.ImageSource
	avatarFetching     map[string]bool
	showLicensesModal  bool
	licensesTab        string // "third_party" or "project"
	licensesSearch     string
	licensesSpdxFilter string
	selectedLicenseID  string
}

func (a *App) ensureOpenSourceState() *openSourceState {
	if a.openSource == nil {
		a.openSource = &openSourceState{
			avatars:            map[string]ui.ImageSource{},
			avatarFetching:     map[string]bool{},
			licensesTab:        "third_party",
			licensesSpdxFilter: "全部",
		}
	}
	return a.openSource
}

func (a *App) openLicenseBrowser(tab, initialID string) {
	st := a.ensureOpenSourceState()
	st.showLicensesModal = true
	if tab != "" {
		st.licensesTab = tab
	}
	if initialID != "" {
		st.selectedLicenseID = initialID
	} else if st.licensesTab == "project" {
		st.selectedLicenseID = projectLegalDocs[0].ID
	} else if libs := loadThirdPartyCatalog(); len(libs) > 0 && st.selectedLicenseID == "" {
		st.selectedLicenseID = libs[0].ID
	}
}

func (a *App) contributorsCachePath() string {
	return filepath.Join(a.store.DataDir(), "cache", "contributors_v1.json")
}

func (a *App) avatarCachePath(login string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, strings.ToLower(strings.TrimSpace(login)))
	return filepath.Join(a.store.DataDir(), "cache", "avatars", safe+".img")
}

func (a *App) ensureContributorsInitialized() {
	st := a.ensureOpenSourceState()
	st.mu.Lock()
	if st.initialized {
		st.mu.Unlock()
		return
	}
	st.initialized = true
	st.mu.Unlock()

	// 先同步尝试读本地缓存，瞬间展示头像与列表
	if raw, err := os.ReadFile(a.contributorsCachePath()); err == nil && len(raw) > 0 {
		var cached contributorsCacheBundle
		if err := json.Unmarshal(raw, &cached); err == nil && len(cached.ProjectContributors) > 0 {
			st.mu.Lock()
			st.bundle = &cached
			st.mu.Unlock()
			a.prefetchAvatarsAsync(&cached)
			if time.Since(time.Unix(cached.FetchedAtUnix, 0)) < 24*time.Hour {
				return
			}
		}
	}
	a.refreshContributorsAsync(false)
}

func (a *App) refreshContributorsAsync(manual bool) {
	st := a.ensureOpenSourceState()
	st.mu.Lock()
	if st.loading {
		st.mu.Unlock()
		return
	}
	st.loading = true
	st.errMsg = ""
	st.mu.Unlock()

	go func() {
		defer func() {
			st.mu.Lock()
			st.loading = false
			st.mu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		client := &http.Client{Timeout: 10 * time.Second}
		_, ghToken, _ := a.store.AccountSecret("github")
		ghToken = strings.TrimSpace(ghToken)

		st.mu.RLock()
		prevBundle := st.bundle
		prevEtags := map[string]string{}
		if prevBundle != nil {
			for k, v := range prevBundle.ETags {
				prevEtags[k] = v
			}
		}
		st.mu.RUnlock()

		var etagMu sync.Mutex
		nextEtags := map[string]string{}
		for k, v := range prevEtags {
			nextEtags[k] = v
		}
		var rateLimitedMu sync.Mutex
		rateLimited := false

		type ghRaw struct {
			Login         string `json:"login"`
			AvatarURL     string `json:"avatar_url"`
			HTMLURL       string `json:"html_url"`
			Contributions int    `json:"contributions"`
			Type          string `json:"type"`
		}
		cachedRawForRepo := func(repo string) ([]ghRaw, bool) {
			if prevBundle == nil {
				return nil, false
			}
			src := prevBundle.ProjectContributors
			if strings.EqualFold(repo, "CYQawa/YunX") {
				src = prevBundle.UpstreamContributors
			}
			var out []ghRaw
			for _, c := range src {
				for _, rc := range c.Repos {
					if strings.EqualFold(rc.RepoFullName, repo) {
						out = append(out, ghRaw{
							Login:         c.Login,
							AvatarURL:     c.AvatarURL,
							HTMLURL:       c.ProfileURL,
							Contributions: rc.Commits,
						})
						break
					}
				}
			}
			return out, len(out) > 0
		}
		fetchRepo := func(repo string) ([]ghRaw, error) {
			prevEtag := prevEtags[repo]
			rateLimitedMu.Lock()
			isRL := rateLimited
			rateLimitedMu.Unlock()
			if isRL && prevEtag == "" {
				if cached, ok := cachedRawForRepo(repo); ok {
					return cached, nil
				}
				return nil, fmt.Errorf("HTTP 403 (rate limited)")
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet,
				"https://api.github.com/repos/"+repo+"/contributors?per_page=50", nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Accept", "application/vnd.github+json")
			req.Header.Set("User-Agent", "YunGet-Desktop")
			if prevEtag != "" {
				req.Header.Set("If-None-Match", prevEtag)
			}
			if ghToken != "" {
				req.Header.Set("Authorization", "Bearer "+ghToken)
			}
			resp, err := client.Do(req)
			if err != nil {
				if cached, ok := cachedRawForRepo(repo); ok {
					return cached, nil
				}
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusNotModified {
				if cached, ok := cachedRawForRepo(repo); ok {
					return cached, nil
				}
				return nil, nil
			}
			if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
				rateLimitedMu.Lock()
				rateLimited = true
				rateLimitedMu.Unlock()
				if cached, ok := cachedRawForRepo(repo); ok {
					return cached, nil
				}
				return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				if cached, ok := cachedRawForRepo(repo); ok {
					return cached, nil
				}
				return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			if et := strings.TrimSpace(resp.Header.Get("ETag")); et != "" {
				etagMu.Lock()
				nextEtags[repo] = et
				etagMu.Unlock()
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			if err != nil {
				return nil, err
			}
			var arr []ghRaw
			if err := json.Unmarshal(body, &arr); err != nil {
				return nil, err
			}
			var filtered []ghRaw
			for _, it := range arr {
				login := strings.TrimSpace(it.Login)
				if login == "" || strings.EqualFold(it.Type, "Bot") || strings.HasSuffix(strings.ToLower(login), "[bot]") {
					continue
				}
				if it.Contributions < 1 {
					it.Contributions = 1
				}
				filtered = append(filtered, it)
			}
			return filtered, nil
		}

		projectRepos := []struct{ label, full string }{
			{"YunGet", "jiayuxuan123/YunGet"},
			{"TurboDL", "jiayuxuan123/TurboDL"},
			{"Plugins", "jiayuxuan123/YunGet-Plugins"},
		}
		type repoRes struct {
			label string
			full  string
			items []ghRaw
			err   error
		}
		resCh := make(chan repoRes, len(projectRepos)+1)
		var wg sync.WaitGroup
		for _, r := range projectRepos {
			wg.Add(1)
			go func(label, full string) {
				defer wg.Done()
				items, err := fetchRepo(full)
				resCh <- repoRes{label: label, full: full, items: items, err: err}
			}(r.label, r.full)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := fetchRepo("CYQawa/YunX")
			resCh <- repoRes{label: "YunX", full: "CYQawa/YunX", items: items, err: err}
		}()
		wg.Wait()
		close(resCh)

		type acc struct {
			login      string
			avatarURL  string
			profileURL string
			repos      []repoContribItem
		}
		merged := map[string]*acc{}
		var upstream []contributorItem
		var anyProjOK bool
		var firstErr string

		for r := range resCh {
			if r.err != nil {
				if firstErr == "" {
					firstErr = fmt.Sprintf("%s: %v", r.full, r.err)
				}
				continue
			}
			if r.full == "CYQawa/YunX" {
				limit := len(r.items)
				if limit > 12 {
					limit = 12
				}
				for _, it := range r.items[:limit] {
					upstream = append(upstream, contributorItem{
						Login:              it.Login,
						AvatarURL:          it.AvatarURL,
						ProfileURL:         it.HTMLURL,
						TotalContributions: it.Contributions,
						Repos:              []repoContribItem{{RepoLabel: "YunX", RepoFullName: r.full, Commits: it.Contributions}},
						IsMaintainer:       strings.EqualFold(it.Login, "CYQawa"),
					})
				}
				continue
			}
			anyProjOK = true
			for _, it := range r.items {
				key := strings.ToLower(it.Login)
				aItem, ok := merged[key]
				if !ok {
					aItem = &acc{login: it.Login, avatarURL: it.AvatarURL, profileURL: it.HTMLURL}
					merged[key] = aItem
				}
				if aItem.avatarURL == "" && it.AvatarURL != "" {
					aItem.avatarURL = it.AvatarURL
				}
				aItem.repos = append(aItem.repos, repoContribItem{
					RepoLabel:    r.label,
					RepoFullName: r.full,
					Commits:      it.Contributions,
				})
			}
		}

		if !anyProjOK {
			st.mu.Lock()
			if firstErr == "" {
				firstErr = "连接 GitHub 失败，请检查网络"
			}
			st.errMsg = firstErr
			st.mu.Unlock()
			return
		}

		var projectList []contributorItem
		for _, m := range merged {
			sort.Slice(m.repos, func(i, j int) bool { return m.repos[i].Commits > m.repos[j].Commits })
			total := 0
			for _, rc := range m.repos {
				total += rc.Commits
			}
			projectList = append(projectList, contributorItem{
				Login:              m.login,
				AvatarURL:          m.avatarURL,
				ProfileURL:         m.profileURL,
				TotalContributions: total,
				Repos:              m.repos,
				IsMaintainer:       strings.EqualFold(m.login, "jiayuxuan123"),
			})
		}
		sort.Slice(projectList, func(i, j int) bool {
			if projectList[i].IsMaintainer != projectList[j].IsMaintainer {
				return projectList[i].IsMaintainer
			}
			if projectList[i].TotalContributions != projectList[j].TotalContributions {
				return projectList[i].TotalContributions > projectList[j].TotalContributions
			}
			return strings.ToLower(projectList[i].Login) < strings.ToLower(projectList[j].Login)
		})

		st.mu.Lock()
		if len(upstream) == 0 && st.bundle != nil {
			upstream = st.bundle.UpstreamContributors
		}
		bundle := &contributorsCacheBundle{
			ProjectContributors:  projectList,
			UpstreamContributors: upstream,
			FetchedAtUnix:        time.Now().Unix(),
			ETags:                nextEtags,
		}
		st.bundle = bundle
		st.errMsg = ""
		st.mu.Unlock()

		if data, err := json.Marshal(bundle); err == nil {
			cachePath := a.contributorsCachePath()
			_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
			_ = os.WriteFile(cachePath, data, 0o644)
		}
		a.prefetchAvatarsAsync(bundle)
		if manual {
			a.notify("已同步最新 GitHub 贡献者列表")
		}
	}()
}

func (a *App) prefetchAvatarsAsync(bundle *contributorsCacheBundle) {
	if bundle == nil || testing.Testing() {
		return
	}
	var all []contributorItem
	all = append(all, bundle.ProjectContributors...)
	all = append(all, bundle.UpstreamContributors...)
	for _, it := range all {
		a.ensureAvatarLoadedAsync(it.Login, it.AvatarURL)
	}
}

func (a *App) ensureAvatarLoadedAsync(login, avatarURL string) {
	if login == "" || avatarURL == "" {
		return
	}
	st := a.ensureOpenSourceState()
	key := strings.ToLower(login)
	st.mu.Lock()
	if _, ok := st.avatars[key]; ok || st.avatarFetching[key] {
		st.mu.Unlock()
		return
	}
	st.avatarFetching[key] = true
	st.mu.Unlock()

	go func() {
		defer func() {
			st.mu.Lock()
			delete(st.avatarFetching, key)
			st.mu.Unlock()
		}()
		cachePath := a.avatarCachePath(login)
		if raw, err := os.ReadFile(cachePath); err == nil && len(raw) > 0 {
			if src, err := ui.DecodeImage(raw); err == nil {
				st.mu.Lock()
				st.avatars[key] = src
				st.mu.Unlock()
				return
			}
		}
		// 依次尝试直连与国内镜像，确保无代理环境也能展示 GitHub 头像
		candidates := []string{avatarURL}
		if strings.HasPrefix(avatarURL, "https://avatars.githubusercontent.com/") {
			candidates = append(candidates, "https://gh-proxy.org/"+avatarURL)
		}
		client := &http.Client{Timeout: 8 * time.Second}
		for _, u := range candidates {
			req, err := http.NewRequest(http.MethodGet, u, nil)
			if err != nil {
				continue
			}
			req.Header.Set("User-Agent", "YunGet-Desktop")
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			resp.Body.Close()
			if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || len(raw) == 0 {
				continue
			}
			if src, err := ui.DecodeImage(raw); err == nil {
				_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
				_ = os.WriteFile(cachePath, raw, 0o644)
				st.mu.Lock()
				st.avatars[key] = src
				st.mu.Unlock()
				return
			}
		}
	}()
}

func (a *App) renderContributorAvatar(c *ui.Context, p Palette, login, avatarURL string, size float32) {
	st := a.ensureOpenSourceState()
	st.mu.RLock()
	src := st.avatars[strings.ToLower(login)]
	st.mu.RUnlock()

	if src != nil {
		ui.Box(c).Width(size).Height(size).Radius(size / 2).Children(func() {
			ui.Image(c, src).Fit(ui.Cover).Width(size).Height(size)
		})
		return
	}
	initial := "?"
	if len(login) > 0 {
		initial = strings.ToUpper(login[:1])
	}
	ui.Box(c).Width(size).Height(size).Radius(size / 2).Background(p.PrimaryContainer).Center().Children(func() {
		ui.Text(c, initial).FontSize(size * 0.42).Bold().TextColor(p.OnPrimaryContainer)
	})
}

// renderAboutOpenSourceSection 在桌面端「关于云取」分组内渲染动态 GitHub 贡献者卡片与内置许可入口。
func (a *App) renderAboutOpenSourceSection(c *ui.Context, p Palette) {
	a.ensureContributorsInitialized()
	st := a.ensureOpenSourceState()
	st.mu.RLock()
	bundle := st.bundle
	loading := st.loading
	errMsg := st.errMsg
	st.mu.RUnlock()

	// 1. 动态 GitHub 贡献者区块
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "贡献者与上游致谢").FontSize(14).Bold().TextColor(p.OnSurface)
		if bundle != nil && len(bundle.ProjectContributors) > 0 {
			DesktopPillColors(c, fmt.Sprintf("GitHub 实时同步 · %d 人", len(bundle.ProjectContributors)), p.PrimaryContainer, p.OnPrimaryContainer)
		}
		ui.Box(c).Grow(1)
		refreshLabel := "刷新贡献者"
		if loading {
			refreshLabel = "同步中…"
		}
		if OutlinedBtn(c.Key("about-refresh-contrib"), p, refreshLabel).Clicked() && !loading {
			a.refreshContributorsAsync(true)
		}
	})

	if errMsg != "" {
		ui.Text(c, "同步提示："+errMsg).FontSize(11).TextColor(p.Error)
	}

	if bundle == nil || len(bundle.ProjectContributors) == 0 {
		msg := "正在从 GitHub API 同步 YunGet / TurboDL / Plugins 贡献者头像与提交记录…"
		if !loading {
			msg = "暂未获取到 GitHub 贡献者列表（离线或网络受限），联网后点击「刷新贡献者」即可加载真实头像与提交统计。"
		}
		ui.Box(c).FillWidth().Padding(12).Radius(12).Background(p.SurfaceContainerHigh).Children(func() {
			ui.Text(c, msg).FontSize(12).TextColor(p.OnSurfaceVariant)
		})
	} else {
		// 渲染可点击贡献者头像卡片
		ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
			for _, ct := range bundle.ProjectContributors {
				item := ct
				cardBg := p.SurfaceContainerHigh
				if item.IsMaintainer {
					cardBg = p.SecondaryContainer
				}
				if ui.ButtonBase(c.Key("contrib-card-"+item.Login)).Padding(10, 14, 10, 10).Radius(14).Background(cardBg).HoverBackground(p.SurfaceContainerHighest).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						a.renderContributorAvatar(c, p, item.Login, item.AvatarURL, 38)
						ui.Column(c).Gap(2).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "@"+item.Login).FontSize(13).Bold().TextColor(p.OnSurface)
								if item.IsMaintainer {
									DesktopPillColors(c, "维护者", p.Primary, p.OnPrimary)
								}
							})
							var parts []string
							parts = append(parts, fmt.Sprintf("%d 次提交", item.TotalContributions))
							for _, r := range item.Repos {
								parts = append(parts, fmt.Sprintf("%s %d", r.RepoLabel, r.Commits))
							}
							ui.Text(c, strings.Join(parts, " · ")).FontSize(11).TextColor(p.OnSurfaceVariant)
						})
					})
				}).Clicked() {
					_ = platform.OpenURL(item.ProfileURL)
				}
			}
		})

		if len(bundle.UpstreamContributors) > 0 {
			ui.Column(c).FillWidth().Gap(6).Padding(6, 0, 0, 0).Children(func() {
				ui.Text(c, "上游起源 · CYQawa/YunX（实时同步，独立维护）").FontSize(12).Bold().TextColor(p.OnSurfaceVariant)
				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					for _, up := range bundle.UpstreamContributors {
						u := up
						if ui.ButtonBase(c.Key("up-pill-"+u.Login)).Padding(4, 10, 4, 5).Radius(999).Background(p.SurfaceContainerHigh).HoverBackground(p.SurfaceContainerHighest).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								a.renderContributorAvatar(c, p, u.Login, u.AvatarURL, 22)
								ui.Text(c, u.Login).FontSize(11).TextColor(p.OnSurface)
							})
						}).Clicked() {
							_ = platform.OpenURL(u.ProfileURL)
						}
					}
				})
			})
		}
	}

	HDivider(c, p)

	// 2. 开源许可与第三方组件交互入口（全部支持应用内离线阅读全文）
	libs := loadThirdPartyCatalog()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "开源许可与第三方组件（应用内可展开与翻阅全文）").FontSize(14).Bold().TextColor(p.OnSurface)
		ui.Text(c, fmt.Sprintf("已内置 GNU AGPL-3.0、NOTICE、CLAUDE.md 及 %d 项第三方/原生组件完整许可原文，支持搜索、按协议筛选与一键复制。", len(libs))).FontSize(12).TextColor(p.OnSurfaceVariant)
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if PrimaryBtn(c.Key("about-open-thirdparty"), p, fmt.Sprintf("浏览第三方许可（%d 项）", len(libs))).Clicked() {
				a.openLicenseBrowser("third_party", "")
			}
			if TonalButton(c.Key("about-open-agpl"), p, "阅读 AGPL-3.0 全文").Clicked() {
				a.openLicenseBrowser("project", "agpl-3.0")
			}
			if OutlinedBtn(c.Key("about-open-notice"), p, "阅读 NOTICE").Clicked() {
				a.openLicenseBrowser("project", "notice")
			}
			if OutlinedBtn(c.Key("about-open-claude"), p, "阅读 CLAUDE.md").Clicked() {
				a.openLicenseBrowser("project", "claude-policy")
			}
		})
	})
}

// renderOpenSourceModal 渲染桌面端左右双栏「开源许可与第三方组件浏览器」弹窗。
func (a *App) renderOpenSourceModal(c *ui.Context, p Palette) {
	st := a.ensureOpenSourceState()
	libs := loadThirdPartyCatalog()

	scrim := ui.RGBA(8, 12, 20, 175)
	if !p.Dark {
		scrim = ui.RGBA(16, 24, 40, 108)
	}
	panelBg := p.Surface
	if p.Dark {
		panelBg = p.SurfaceContainer
	}

	vw, vh := c.Size()
	modalW := float32(900)
	if vw > 0 && vw-48 < modalW {
		modalW = max(360, vw-48)
	}
	modalH := float32(620)
	if vh > 0 && vh-48 < modalH {
		modalH = max(320, vh-48)
	}
	ui.Box(c.Key("oss-scrim")).Absolute().Fill().Background(scrim).Center().Padding(24).Children(func() {
		ui.Column(c.Key("oss-modal")).Width(modalW).Height(modalH).Padding(22).Radius(18).Background(panelBg).Gap(12).Children(func() {
			// 顶部标题与模式切换
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "开源许可与第三方组件").FontSize(20).Bold().TextColor(p.OnSurface)
				ui.Box(c).Grow(1)
				if st.licensesTab == "third_party" {
					PrimaryBtn(c.Key("oss-tab-tp"), p, fmt.Sprintf("第三方组件 (%d)", len(libs)))
				} else if OutlinedBtn(c.Key("oss-tab-tp"), p, fmt.Sprintf("第三方组件 (%d)", len(libs))).Clicked() {
					st.licensesTab = "third_party"
					if len(libs) > 0 {
						st.selectedLicenseID = libs[0].ID
					}
				}
				if st.licensesTab == "project" {
					PrimaryBtn(c.Key("oss-tab-proj"), p, fmt.Sprintf("项目协议 (%d)", len(projectLegalDocs)))
				} else if OutlinedBtn(c.Key("oss-tab-proj"), p, fmt.Sprintf("项目协议 (%d)", len(projectLegalDocs))).Clicked() {
					st.licensesTab = "project"
					st.selectedLicenseID = projectLegalDocs[0].ID
				}
				if OutlinedBtn(c.Key("oss-close-top"), p, "关闭").Clicked() {
					st.showLicensesModal = false
				}
			})

			// 第三方组件搜索与 SPDX 过滤条
			if st.licensesTab == "third_party" {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("oss-search"), &st.licensesSearch).Placeholder("搜索组件名称、作者、模块或协议…").Grow(1)
					for _, spdx := range []string{"全部", "Apache-2.0", "MIT", "BSD", "LGPL", "其他"} {
						f := spdx
						if st.licensesSpdxFilter == f {
							TonalButton(c.Key("oss-flt-"+f), p, f)
						} else if OutlinedBtn(c.Key("oss-flt-"+f), p, f).Clicked() {
							st.licensesSpdxFilter = f
						}
					}
				})
			}

			HDivider(c, p)

			// 主体左右分栏：左侧列表 + 右侧完整协议全文阅读器
			ui.Row(c).FillWidth().Grow(1).Gap(14).Children(func() {
				var activeTitle, activeSubtitle, activeBadge, activeAsset, activeURL string

				// 左侧目录栏
				ui.Scroll(c.Key("oss-list-scroll")).Width(286).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						if st.licensesTab == "project" {
							for _, doc := range projectLegalDocs {
								d := doc
								selected := st.selectedLicenseID == d.ID
								if selected {
									activeTitle, activeSubtitle, activeBadge, activeAsset, activeURL = d.Title, d.Subtitle, d.Badge, d.AssetPath, d.ExternalURL
								}
								bg := p.SurfaceContainerLow
								if selected {
									bg = p.PrimaryContainer
								}
								hoverBg := p.SurfaceContainerHigh
								if selected {
									hoverBg = p.PrimaryContainer
								}
								if ui.ButtonBase(c.Key("oss-doc-"+d.ID)).FillWidth().Padding(10, 12, 10, 12).Radius(12).Background(bg).HoverBackground(hoverBg).Children(func() {
									ui.Column(c).FillWidth().Gap(4).Children(func() {
										ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
											ui.Text(c, d.Title).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
											DesktopPillColors(c, d.Badge, p.TertiaryContainer, p.OnTertiaryContainer)
										})
										ui.Text(c, d.Subtitle).FontSize(11).TextColor(p.OnSurfaceVariant)
									})
								}).Clicked() {
									st.selectedLicenseID = d.ID
								}
							}
						} else {
							q := strings.ToLower(strings.TrimSpace(st.licensesSearch))
							var filtered []thirdPartyLibItem
							for _, lib := range libs {
								spdxLow := strings.ToLower(lib.SPDX)
								matchFlt := true
								switch st.licensesSpdxFilter {
								case "Apache-2.0":
									matchFlt = strings.Contains(spdxLow, "apache")
								case "MIT":
									matchFlt = strings.Contains(spdxLow, "mit")
								case "BSD":
									matchFlt = strings.Contains(spdxLow, "bsd")
								case "LGPL":
									matchFlt = strings.Contains(spdxLow, "lgpl") || strings.Contains(spdxLow, "gpl")
								case "其他":
									matchFlt = !strings.Contains(spdxLow, "apache") && !strings.Contains(spdxLow, "mit") && !strings.Contains(spdxLow, "bsd") && !strings.Contains(spdxLow, "lgpl")
								}
								matchQ := q == "" ||
									strings.Contains(strings.ToLower(lib.Name), q) ||
									strings.Contains(strings.ToLower(lib.Author), q) ||
									strings.Contains(spdxLow, q) ||
									strings.Contains(strings.ToLower(lib.Category), q) ||
									strings.Contains(strings.ToLower(lib.Summary), q)
								if matchFlt && matchQ {
									filtered = append(filtered, lib)
								}
							}

							foundSelected := false
							for _, lib := range filtered {
								if lib.ID == st.selectedLicenseID {
									foundSelected = true
									break
								}
							}
							if !foundSelected && len(filtered) > 0 {
								st.selectedLicenseID = filtered[0].ID
							}

							if len(filtered) == 0 {
								ui.Box(c).FillWidth().Padding(16).Radius(12).Background(p.SurfaceContainerLow).Children(func() {
									ui.Text(c, "没有匹配的开源组件").FontSize(12).TextColor(p.OnSurfaceVariant)
								})
							}
							for _, lib := range filtered {
								l := lib
								selected := st.selectedLicenseID == l.ID
								if selected {
									activeTitle = l.Name
									activeSubtitle = fmt.Sprintf("%s · v%s · %s", l.Author, l.Version, l.Category)
									activeBadge = l.SPDX
									activeAsset = l.LicenseFile
									activeURL = l.URL
								}
								bg := p.SurfaceContainerLow
								if selected {
									bg = p.PrimaryContainer
								}
								hoverBg := p.SurfaceContainerHigh
								if selected {
									hoverBg = p.PrimaryContainer
								}
								if ui.ButtonBase(c.Key("oss-lib-"+l.ID)).FillWidth().Padding(10, 12, 10, 12).Radius(12).Background(bg).HoverBackground(hoverBg).Children(func() {
									ui.Column(c).FillWidth().Gap(3).Children(func() {
										ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
											ui.Text(c, l.Name).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
											DesktopPillColors(c, l.SPDX, p.TertiaryContainer, p.OnTertiaryContainer)
										})
										ui.Text(c, fmt.Sprintf("%s · v%s", l.Author, l.Version)).FontSize(11).TextColor(p.OnSurfaceVariant)
										ui.Text(c, l.Summary).FontSize(11).TextColor(p.OnSurfaceVariant)
									})
								}).Clicked() {
									st.selectedLicenseID = l.ID
								}
							}
						}
					})
				})

				// 右侧完整许可全文阅读栏
				ui.Column(c).Grow(1).FillHeight().Padding(14).Radius(14).Background(p.SurfaceContainerLow).Gap(10).Children(func() {
					if activeAsset == "" {
						ui.Box(c).Fill().Center().Children(func() {
							ui.Text(c, "请在左侧选择任一协议或组件查看全文").FontSize(13).TextColor(p.OnSurfaceVariant)
						})
					} else {
						fullText := loadEmbeddedLicenseText(activeAsset)
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Text(c, activeTitle).FontSize(15).Bold().TextColor(p.OnSurface)
									DesktopPillColors(c, activeBadge, p.PrimaryContainer, p.OnPrimaryContainer)
								})
								ui.Text(c, activeSubtitle).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							if TonalButton(c.Key("oss-copy-full"), p, "复制全文").Clicked() {
								mygo.Clipboard.WriteText(fullText)
								a.notify("已复制许可全文到剪贴板")
							}
							if activeURL != "" && OutlinedBtn(c.Key("oss-open-url"), p, "打开主页").Clicked() {
								_ = platform.OpenURL(activeURL)
							}
						})
						HDivider(c, p)
						ui.Scroll(c.Key("oss-reader-"+activeAsset)).FillWidth().Grow(1).Children(func() {
							ui.Column(c).FillWidth().Gap(6).Children(func() {
								for i, chunk := range loadEmbeddedLicenseParagraphs(activeAsset) {
									ui.Text(c.Key(fmt.Sprintf("oss-p-%s-%d", activeAsset, i)), chunk).FontSize(11).TextColor(p.OnSurface)
								}
							})
						})
					}
				})
			})
		})
	})
}
