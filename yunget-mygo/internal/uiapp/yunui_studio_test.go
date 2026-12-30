package uiapp

import (
	"encoding/json"
	"strings"
	"testing"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestYunUIThemeSpecV2RoundTripAndBackwardCompat(t *testing.T) {
	// 1. Backward compatibility with legacy v1 JSON (palettes only)
	v1JSON := `{
		"id": "legacy",
		"name": "旧版主题",
		"palettes": {
			"light": { "canvas": "#f8fafc", "accent": "#1d4ed8", "ink": "#0f172a" },
			"dark": { "canvas": "#0b1120", "accent": "#60a5fa", "ink": "#f8fafc" }
		}
	}`
	p1, err := ParseCustomYunUIThemeJSON(v1JSON)
	if err != nil {
		t.Fatalf("v1 parse failed: %v", err)
	}
	if p1.Name != "旧版主题" || p1.Light.Accent != (YunUIRGB{0x1d, 0x4e, 0xd8}) || p1.HasStyle {
		t.Fatalf("unexpected v1 parse result: %+v", p1)
	}

	// 2. Backward compatibility with themes[] array wrapper
	arrJSON := `{"themes":[` + v1JSON + `]}`
	if pArr, err := ParseCustomYunUIThemeJSON(arrJSON); err != nil || pArr.Name != "旧版主题" {
		t.Fatalf("themes[] parse failed: err=%v, got=%+v", err, pArr)
	}

	// 3. Full Spec v2 export & parse round-trip
	style := YunUIStyleTokens{
		CardRadius:    18,
		ButtonRadius:  12,
		BorderWidth:   1.5,
		CardStyle:     CardStyleOutlined,
		ProgressStyle: ProgressStyleSegmented,
		NavStyle:      NavStyleIndicator,
		FontScale:     1.08,
		SpacingScale:  0.85,
	}
	layout := WorkbenchTemplate("status_dashboard")
	v2 := MarshalYunUIThemeV2JSON("custom", "专业工作台", "v2 desc", YunUILightTokens, YunUIDarkTokens, style, layout)
	p2, err := ParseCustomYunUIThemeJSON(v2)
	if err != nil {
		t.Fatalf("v2 parse failed: %v", err)
	}
	if p2.Version != 2 || !p2.HasStyle || !p2.HasHomeLayout {
		t.Fatalf("expected v2 with style & homeLayout, got: %+v", p2)
	}
	if p2.Style != style {
		t.Fatalf("style mismatch: got %+v, want %+v", p2.Style, style)
	}
	if len(p2.HomeLayout) != 1 || p2.HomeLayout[0].Key != "status-hub" {
		t.Fatalf("homeLayout mismatch: %+v", p2.HomeLayout)
	}

	// 4. Preset skin + style override exports cleanly to v2 JSON
	styleBytes, _ := json.Marshal(style)
	cfg := store.Settings{
		YunUIThemeID:            "rune-obsidian",
		YunUIStyleJSON:          string(styleBytes),
		CustomHomeLayoutEnabled: true,
	}
	resolved := ResolveYunUIStyleTokens(cfg)
	if resolved != style {
		t.Fatalf("preset style override failed: got %+v, want %+v", resolved, style)
	}
	exported := ExportYunUIThemeV2FromSettings(cfg)
	if !strings.Contains(exported, `"version": 2`) || !strings.Contains(exported, `"progressStyle": "segmented"`) || !strings.Contains(exported, `"homeLayout"`) {
		t.Fatalf("exported v2 JSON missing expected fields:\n%s", exported)
	}
}

func TestGenerateSmartPalettesAndWCAGAutoFix(t *testing.T) {
	seeds := []YunUIRGB{
		{45, 101, 167},
		{220, 60, 48},
		{24, 150, 96},
		{240, 195, 30}, // bright yellow edge case
	}
	moods := []string{MoodNeutral, MoodTinted, MoodHighContrast, MoodWarm}
	for _, seed := range seeds {
		for _, mood := range moods {
			lt, dk := GenerateSmartYunUIPalettes(seed, mood)
			if r := ContrastRatio(lt.Ink, lt.SurfaceRaised); r < 4.5 {
				t.Fatalf("light ink contrast too low for seed=%v mood=%s: %.2f", seed, mood, r)
			}
			if r := ContrastRatio(lt.OnAccent, lt.Accent); r < 4.5 {
				t.Fatalf("light button contrast too low for seed=%v mood=%s: %.2f", seed, mood, r)
			}
			if r := ContrastRatio(dk.Ink, dk.SurfaceRaised); r < 4.5 {
				t.Fatalf("dark ink contrast too low for seed=%v mood=%s: %.2f", seed, mood, r)
			}
			if r := ContrastRatio(dk.OnAccent, dk.Accent); r < 4.5 {
				t.Fatalf("dark button contrast too low for seed=%v mood=%s: %.2f", seed, mood, r)
			}
		}
	}

	// Intentionally unreadable palette -> AutoFix must restore >= 4.5
	bad := YunUILightTokens
	bad.Ink = YunUIRGB{230, 232, 236}
	bad.Accent = YunUIRGB{180, 200, 220}
	bad.OnAccent = YunUIRGB{245, 248, 252}
	if ContrastRatio(bad.Ink, bad.SurfaceRaised) >= 4.5 {
		t.Fatal("test setup expected unreadable ink")
	}
	fixed := AutoFixPaletteContrast(bad, false)
	if r := ContrastRatio(fixed.Ink, fixed.SurfaceRaised); r < 4.5 {
		t.Fatalf("AutoFixPaletteContrast failed to fix ink: %.2f", r)
	}
	if r := ContrastRatio(fixed.OnAccent, fixed.Accent); r < 4.5 {
		t.Fatalf("AutoFixPaletteContrast failed to fix button contrast: %.2f", r)
	}
}

func TestDesktopThemeStudioRenderAndWorkbenchActions(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	a.tasks = []store.DownloadRecord{
		{ID: "t1", FileName: "demo.iso", TotalBytes: 1000, Downloaded: 650, SpeedBytesSec: 12000, State: turbodl.StateTransferring},
	}

	// Open Studio, exercise undo/redo & render all 4 tabs in both light and dark modes
	a.mu.Lock()
	a.openThemeStudioLocked()
	st := a.themeStudio
	st.pushUndo()
	st.draftStyle.CardStyle = CardStyleElevated
	st.draftStyle.ProgressStyle = ProgressStyleSegmented
	st.draftStyle.NavStyle = NavStylePill
	st.draftLayoutEnabled = true
	if !st.undo() || st.draftStyle.CardStyle != CardStyleOutlined {
		a.mu.Unlock()
		t.Fatalf("studio undo failed: %+v", st.draftStyle)
	}
	if !st.redo() || st.draftStyle.CardStyle != CardStyleElevated {
		a.mu.Unlock()
		t.Fatalf("studio redo failed: %+v", st.draftStyle)
	}
	st.draftStyle.CardStyle = CardStyleOutlined
	st.draftStyle.NavStyle = NavStyleIndicator
	a.mu.Unlock()

	for _, dark := range []bool{false, true} {
		for tab := 0; tab < 4; tab++ {
			a.mu.Lock()
			a.themeStudio.editingDark = dark
			a.themeStudio.activeTab = tab
			a.mu.Unlock()
			img := ui.Render(a.view, 1200, 800, 1)
			if img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 800 {
				t.Fatalf("unexpected render size for dark=%v tab=%d", dark, tab)
			}
		}
	}

	// Save Studio -> verify settings persisted & live desktop renders cleanly with custom workbench & styles
	a.mu.Lock()
	a.saveThemeStudioLocked()
	a.currentTab = TabResolve
	a.mu.Unlock()

	cfg := a.store.Settings()
	if cfg.YunUIThemeID != YunUICustomThemeID || !cfg.CustomHomeLayoutEnabled {
		t.Fatalf("saveThemeStudioLocked did not persist settings: theme=%s wb=%v", cfg.YunUIThemeID, cfg.CustomHomeLayoutEnabled)
	}
	eff := ResolveYunUIStyleTokens(cfg)
	if eff.CardStyle != CardStyleOutlined || eff.ProgressStyle != ProgressStyleSegmented || eff.NavStyle != NavStyleIndicator {
		t.Fatalf("saved style mismatch: %+v", eff)
	}
	// Render Resolve tab (with live custom workbench) & Downloads tab (with segmented progress bar)
	_ = ui.Render(a.view, 1200, 800, 1)
	a.mu.Lock()
	a.executeWorkbenchActionLocked("tab_downloads")
	if a.currentTab != TabDownload {
		a.mu.Unlock()
		t.Fatal("workbench action tab_downloads failed")
	}
	a.executeWorkbenchActionLocked("tab_drive")
	if a.currentTab != TabDrive {
		a.mu.Unlock()
		t.Fatal("workbench action tab_drive failed")
	}
	a.executeWorkbenchActionLocked("open_bookmarks")
	if !a.showBookmarks {
		a.mu.Unlock()
		t.Fatal("workbench action open_bookmarks failed")
	}
	a.showBookmarks = false
	a.executeWorkbenchActionLocked("toggle_theme")
	a.executeWorkbenchActionLocked("cycle_skin")
	a.executeWorkbenchActionLocked("open_studio")
	if !a.showThemeStudio {
		a.mu.Unlock()
		t.Fatal("workbench action open_studio failed")
	}
	a.showThemeStudio = false
	a.currentTab = TabDownload
	a.mu.Unlock()
	_ = ui.Render(a.view, 1200, 800, 1)
}

func TestDesktopThemeColorOverridesAllYunUISkins(t *testing.T) {
	seedByKey := map[string]PresetThemeSeed{}
	for _, s := range PresetThemeSeeds {
		seedByKey[s.Key] = s
	}

	skins := []string{"yunget-3", "yunget-neutral", "yunget-blue", "rune-obsidian", "editorial-ink", "yunget-paper"}
	accentKeys := []string{"teal", "purple", "orange", "red", "green", "blue"}

	for _, dark := range []bool{false, true} {
		basePal := LightPalette
		if dark {
			basePal = DarkPalette
		}
		for _, skinID := range skins {
			// 1. ThemeColor == "" follows the YunUI skin's native accent
			nativeCfg := store.Settings{
				UIStyle:      "modern",
				YunUIThemeID: skinID,
				ThemeColor:   "",
			}
			nativePal := desktopPalette(basePal, nativeCfg, SeasonalSkinNone)
			wantTok := ResolveYunUITokens(skinID, "", dark)
			wantNative := ui.RGB(wantTok.Accent.R, wantTok.Accent.G, wantTok.Accent.B)
			if nativePal.Primary != wantNative {
				t.Fatalf("skin=%s dark=%v empty ThemeColor: got Primary=%+v, want skin native %+v", skinID, dark, nativePal.Primary, wantNative)
			}

			// 2. Explicit ThemeColor overrides Primary / PrimaryContainer / OnPrimaryContainer across EVERY skin
			for _, colorKey := range accentKeys {
				cfg := store.Settings{
					UIStyle:      "modern",
					YunUIThemeID: skinID,
					ThemeColor:   colorKey,
				}
				got := desktopPalette(basePal, cfg, SeasonalSkinNone)
				seed := seedByKey[colorKey]
				wantPri := seed.LightPri
				wantCont := seed.LightCont
				wantOnC := seed.LightOnC
				if dark {
					wantPri = seed.DarkPri
					wantCont = seed.DarkCont
					wantOnC = seed.DarkOnC
				}
				if got.Primary != wantPri {
					t.Fatalf("skin=%s dark=%v ThemeColor=%s: got Primary=%+v, want %+v", skinID, dark, colorKey, got.Primary, wantPri)
				}
				if got.PrimaryContainer != wantCont || got.OnPrimaryContainer != wantOnC {
					t.Fatalf("skin=%s dark=%v ThemeColor=%s: container mismatch got=(%+v,%+v) want=(%+v,%+v)", skinID, dark, colorKey, got.PrimaryContainer, got.OnPrimaryContainer, wantCont, wantOnC)
				}
			}
		}

		// 3. Classic mode also honors explicit ThemeColor
		classicCfg := store.Settings{UIStyle: "classic", ThemeColor: "purple"}
		classicPal := desktopPalette(basePal, classicCfg, SeasonalSkinNone)
		wantClassic := seedByKey["purple"].LightPri
		if dark {
			wantClassic = seedByKey["purple"].DarkPri
		}
		if classicPal.Primary != wantClassic {
			t.Fatalf("classic dark=%v ThemeColor=purple: got Primary=%+v, want %+v", dark, classicPal.Primary, wantClassic)
		}
	}

	// 4. Studio accent edit clears ThemeColor override so custom Studio accent takes effect immediately
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.UIStyle = "modern"
		s.YunUIThemeID = "rune-obsidian"
		s.ThemeColor = "purple"
	})
	a.mu.Lock()
	a.openThemeStudioLocked()
	a.themeStudio.draftLight.Accent = YunUIRGB{0x12, 0x98, 0x76}
	a.saveThemeStudioLocked()
	a.mu.Unlock()
	cfg := a.store.Settings()
	if cfg.ThemeColor != "" {
		t.Fatalf("saveThemeStudioLocked should clear ThemeColor, got %q", cfg.ThemeColor)
	}
	gotPal := desktopPalette(LightPalette, cfg, SeasonalSkinNone)
	if gotPal.Primary != ui.RGB(0x12, 0x98, 0x76) {
		t.Fatalf("studio saved accent not reflected in desktopPalette: got %+v", gotPal.Primary)
	}
}
