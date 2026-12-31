package uiapp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/collection"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/relay"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func ed25519PubPEM(t *testing.T, pub ed25519.PublicKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func TestV2612302_OfficialUpgradeMergesStorageGrantWhileCommunityStaysMinimal(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := ed25519PubPEM(t, pub)
	script := []byte(`
plugin.defineMeta({ id: "provider.demo.storage", name: "Storage Demo", version: "2.1.1" });
plugin.requires({ permissions: ["storage"], abiMajor: 2 });
plugin.registerParser({ parse(p) { return null; } });
`)
	sum := sha256.Sum256(script)
	shaHex := hex.EncodeToString(sum[:])
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, script))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(script)
	}))
	defer srv.Close()

	mgr := plugin.NewManager()
	repo, err := plugin.OpenRepository(t.TempDir(), mgr)
	if err != nil {
		t.Fatal(err)
	}
	pl := plugin.MarketPlugin{
		ID:          "provider.demo.storage",
		Name:        "Storage Demo",
		Permissions: []string{"storage"},
	}
	ver := plugin.MarketVersion{
		Version:     "2.1.1",
		DownloadURL: srv.URL + "/demo.js",
		SHA256:      shaHex,
		Signature:   sig,
		Permissions: []string{"storage"},
	}

	// Official Ed25519-verified install/upgrade must succeed and auto-approve declared storage.
	rec, err := repo.InstallFromMarketWithPublicKey(context.Background(), pl, ver, "", "", "official", pubPEM)
	if err != nil {
		t.Fatalf("expected official signed upgrade requiring storage to succeed, got %v", err)
	}
	if !hasGrant(rec.ApprovedGrants, "storage") {
		t.Fatalf("expected official record to approve storage, got %v", rec.ApprovedGrants)
	}

	// Community/untrusted install must NOT auto-approve storage and must fail minimal-grant load check.
	mgr2 := plugin.NewManager()
	repo2, err := plugin.OpenRepository(t.TempDir(), mgr2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo2.InstallFromMarketWithPublicKey(context.Background(), pl, ver, "", "", "community", pubPEM); err == nil {
		t.Fatal("expected community plugin requiring storage to be rejected without user approval")
	}
}

func TestV2612302_WasmMarketInstallAndSanitize(t *testing.T) {
	wasmPath := filepath.Join("..", "..", "..", "..", "YunGet-Plugins", "plugins", "wasm.filename-sanitizer", "plugin.wasm")
	raw, err := os.ReadFile(wasmPath)
	if err != nil {
		t.Skipf("real wasm module not found at %s: %v", wasmPath, err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := ed25519PubPEM(t, pub)
	sum := sha256.Sum256(raw)
	shaHex := hex.EncodeToString(sum[:])
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	defer srv.Close()

	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	pl := plugin.MarketPlugin{
		ID:          "wasm.filename-sanitizer",
		Name:        "文件名清洗与分卷识别",
		Description: "WASM sanitize test",
	}
	ver := plugin.MarketVersion{
		Version:     "1.0.0",
		DownloadURL: srv.URL + "/plugin.wasm",
		SHA256:      shaHex,
		Signature:   sig,
	}
	rec, err := a.pluginRepo.InstallFromMarketWithPublicKey(context.Background(), pl, ver, "", "", "official", pubPEM)
	if err != nil {
		t.Fatalf("InstallFromMarketWithPublicKey(wasm) failed: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(rec.ScriptPath), ".wasm") {
		t.Fatalf("expected .wasm saved path, got %q", rec.ScriptPath)
	}
	a.mu.Lock()
	a.reloadPluginsLocked()
	a.mu.Unlock()
	got := a.SanitizeFileNameWithWasm("CON.txt")
	if got != "_CON.txt" {
		t.Fatalf("expected SanitizeFileNameWithWasm(CON.txt)==_CON.txt, got %q", got)
	}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestV2612302_RelayBidirectionalUploadAndFetch(t *testing.T) {
	saveRoot := t.TempDir()
	pm := relay.OpenPairingManager(t.TempDir())
	ch := pm.GenerateChallenge("TestPC")
	dev, err := pm.CompletePair(ch.Code, "phone-1", "PJA110")
	if err != nil {
		t.Fatal(err)
	}

	port := freeLocalPort(t)
	var uploadedRec relay.DeliveryReceipt
	srv := relay.NewServerWithLAN(port, false, "test-lan-token", nil)
	srv.SetPairingManager(pm)
	srv.SetUploadHandler(func() string { return saveRoot }, func(rec relay.DeliveryReceipt) {
		uploadedRec = rec
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	payload := []byte("hello bidirectional lan transfer without mobile data")
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])

	base := "http://127.0.0.1:" + itoaPort(port)
	req, _ := http.NewRequest(http.MethodPost, base+"/api/v1/upload", bytes.NewReader(payload))
	req.Header.Set("X-YunGet-Token", dev.Token)
	req.Header.Set("X-YunGet-FileName", "demo%20note.txt")
	req.Header.Set("X-YunGet-SHA256", wantSHA)
	req.Header.Set("X-YunGet-Delivery-Id", "up-test-1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected upload 200, got %d", resp.StatusCode)
	}
	if uploadedRec.FileName != "demo note.txt" || uploadedRec.SHA256 != wantSHA {
		t.Fatalf("unexpected upload receipt: %+v", uploadedRec)
	}
	savedBytes, err := os.ReadFile(uploadedRec.LocalPath)
	if err != nil || !bytes.Equal(savedBytes, payload) {
		t.Fatalf("uploaded file mismatch: err=%v len=%d", err, len(savedBytes))
	}

	// Now test PC -> Phone fetch registration and authenticated GET /api/v1/fetch
	pcFile := filepath.Join(saveRoot, "from-pc.bin")
	pcBytes := []byte("desktop-to-phone-zero-data")
	if err := os.WriteFile(pcFile, pcBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	fetchRec, err := pm.RegisterLocalFileForFetch(dev.ID, pcFile)
	if err != nil {
		t.Fatal(err)
	}
	getReq, _ := http.NewRequest(http.MethodGet, base+"/api/v1/fetch?deliveryId="+fetchRec.DeliveryID, nil)
	getReq.Header.Set("X-YunGet-Token", dev.Token)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected fetch 200, got %d", getResp.StatusCode)
	}
	gotBytes, _ := io.ReadAll(getResp.Body)
	if !bytes.Equal(gotBytes, pcBytes) {
		t.Fatalf("fetched bytes mismatch: got %q", string(gotBytes))
	}
}

func itoaPort(p int) string {
	buf := [12]byte{}
	i := len(buf)
	for p > 0 {
		i--
		buf[i] = byte('0' + p%10)
		p /= 10
	}
	return string(buf[i:])
}

func TestV2612302_PairingQRAndReadableCopyFormat(t *testing.T) {
	ch := relay.PairChallenge{
		Code:            "256730",
		HostName:        "yunluo",
		LANURL:          "https://10.69.222.96:17891",
		CertFingerprint: "c6d8e0d10482f1e996b89ac3b87fc1804617282dad898ae53edf286ce3222971",
	}
	uri := buildPairingQRURI(ch)
	if !strings.HasPrefix(uri, "yunget-pair://pair?") || !strings.Contains(uri, "code=256730") || !strings.Contains(uri, "fp=c6d8e0d1") {
		t.Fatalf("unexpected pairing URI: %q", uri)
	}
	copyTxt := formatReadablePairingCopy(ch)
	if strings.HasPrefix(copyTxt, "{") || !strings.Contains(copyTxt, "6 位配对码：256730") || !strings.Contains(copyTxt, "yunget-pair://pair?") {
		t.Fatalf("unexpected readable pairing copy:\n%s", copyTxt)
	}
}

func TestV2612302_NewYearFestivePalettePreservedOverCustomThemeColor(t *testing.T) {
	cfg := store.Settings{UIStyle: "modern", ThemeColor: "blue"}
	light := desktopPalette(LightPalette, cfg, SeasonalSkinNewYear)
	wantLight := ui.RGB(NewYearFestiveLightTokens.Accent.R, NewYearFestiveLightTokens.Accent.G, NewYearFestiveLightTokens.Accent.B)
	if light.Primary != wantLight || light.ActionPrimary != wantLight {
		t.Fatalf("expected light New Year accent %+v preserved over ThemeColor=blue, got Primary=%+v ActionPrimary=%+v", wantLight, light.Primary, light.ActionPrimary)
	}
	dark := desktopPalette(DarkPalette, cfg, SeasonalSkinNewYear)
	wantDark := ui.RGB(NewYearFestiveDarkTokens.Accent.R, NewYearFestiveDarkTokens.Accent.G, NewYearFestiveDarkTokens.Accent.B)
	if dark.Primary != wantDark || dark.ActionPrimary != wantDark {
		t.Fatalf("expected dark New Year accent %+v preserved over ThemeColor=blue, got Primary=%+v ActionPrimary=%+v", wantDark, dark.Primary, dark.ActionPrimary)
	}
}

func TestV2612302_RenderAllFixedPreviews(t *testing.T) {
	dir := os.Getenv("YUNGET_V2612302_PREVIEWS")
	if dir == "" {
		t.Skip("set YUNGET_V2612302_PREVIEWS to render refreshed PNG previews")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	defer func() {
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()
	const mib = 1 << 20
	a.tasks = []store.DownloadRecord{
		{ID: "iso", FileName: "Ubuntu-24.04.2-desktop-amd64.iso", SourceLabel: "直链下载", TotalBytes: 6200 * mib, Downloaded: 3820 * mib, SpeedBytesSec: 48 * mib, ActiveConns: 16, Connections: 16, State: turbodl.StateTransferring},
		{ID: "movie", FileName: "川西旅行 · 稻城亚丁 4K 影像合集.mp4", SourceLabel: "夸克网盘", TotalBytes: 2340 * mib, Downloaded: 560 * mib, SpeedBytesSec: 12 * mib, ActiveConns: 8, Connections: 16, State: turbodl.StateTransferring},
		{ID: "audio", FileName: "暮色中的森林.flac", SourceLabel: "直链下载", TotalBytes: 36 * mib, Downloaded: 36 * mib, State: turbodl.StateCompleted},
	}
	a.toastText = ""
	a.dlDirInput = `D:\Downloads`

	// Seed installed extensions including feijipan and ctfile to verify brand icons.
	for _, spec := range []struct{ id, name, ver string }{
		{"provider.quark", "夸克网盘", "2.1.1"},
		{"provider.baidu", "百度网盘", "2.0.0"},
		{"provider.feijipan", "小飞机网盘", "2.0.0"},
		{"provider.ctfile", "城通网盘", "2.0.0"},
		{"provider.lanzou", "蓝奏云", "2.1.1"},
		{"provider.guangya", "光鸭网盘", "2.1.0"},
	} {
		js := "plugin.defineMeta({id:\"" + spec.id + "\",name:\"" + spec.name + "\",version:\"" + spec.ver + "\"});plugin.registerParser({parse(){return null;}});"
		_, _ = a.pluginRepo.InstallScript(spec.id, spec.name, spec.ver, js, "official", "https://example.com/"+spec.id+".js", "official", nil)
	}
	// Seed mock market index so Discover and Update progress bar show realistic entries.
	_ = a.pluginRepo.AddSource("官方源", "https://example.com/plugins.json", "")
	idx := &plugin.MarketIndex{
		Plugins: []plugin.MarketPlugin{
			{ID: "provider.baidu", Name: "百度网盘", Description: "支持分享解析、目录浏览与转存下载", Versions: []plugin.MarketVersion{{Version: "2.1.1"}}},
			{ID: "wasm.filename-sanitizer", Name: "文件名清洗与分卷识别", Description: "安全清理非法字符并自动分组分卷压缩包", Versions: []plugin.MarketVersion{{Version: "1.0.0", DownloadURL: "https://example.com/plugin.wasm"}}},
			{ID: "wasm.link-fingerprint", Name: "链接归一化与指纹", Description: "去除追踪参数并生成稳定去重指纹", Versions: []plugin.MarketVersion{{Version: "1.0.0", DownloadURL: "https://example.com/plugin2.wasm"}}},
			{ID: "provider.aliyun", Name: "阿里云盘", Description: "支持公开分享浏览与高速直链解析", Versions: []plugin.MarketVersion{{Version: "2.1.0"}}},
		},
	}
	a.marketIndexes = map[string]*plugin.MarketIndex{}
	for _, s := range a.pluginRepo.ListSources() {
		a.marketIndexes[s.ID] = idx
	}

	save := func(name string, w, h int, dark bool) {
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			s.ThemeMode = store.ThemeLight
			if dark {
				s.ThemeMode = store.ThemeDark
			}
			s.UIStyle = "modern"
			s.DownloadDir = `D:\Downloads`
			s.RelayEnabled = true
			s.RelayAllowLan = true
		})
		img := ui.Render(a.view, w, h, 1)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	a.currentTab = TabDrive
	save("fix_drive_wide_light", 1240, 800, false)
	save("fix_drive_narrow_light", 780, 800, false)

	a.currentTab = TabDownload
	save("fix_downloads_wide_light", 1240, 800, false)
	save("fix_downloads_compact_light", 640, 800, false)

	a.currentTab = TabResolve
	save("fix_resolve_light", 1240, 800, false)

	col := &collection.Collection{
		SchemaVersion: 1,
		ID:            "demo-col",
		Name:          "常用开发工具清单",
		TargetDir:     `D:\Downloads\Tools`,
		Items:         []collection.CollectionItem{{ID: "i1", FileName: "go1.24.zip", ProviderID: "github", ExpectedSize: 80 << 20, LocalState: collection.StateSaved}},
	}
	_ = a.collections.Upsert(col)
	a.selectedCollectionID = col.ID
	a.currentTab = TabCollections
	save("fix_collections_light", 1240, 800, false)

	a.currentTab = TabPlugins
	a.pluginModalTab = 0
	a.pluginMarketSubTab = 1
	a.marketBusy = true
	a.marketProgressDone = 5
	a.marketProgressTotal = 13
	a.marketStatus = "正在更新 6/13：百度网盘 v2.1.1…"
	save("fix_plugins_installed_progress_light", 1240, 800, false)

	a.marketBusy = false
	a.marketStatus = ""
	a.pluginMarketSubTab = 0
	save("fix_plugins_discover_light", 1240, 800, false)

	a.pluginMarketSubTab = 1
	a.pluginDetailID = "provider.baidu"
	save("fix_plugins_detail_light", 1240, 800, false)
	a.pluginDetailID = ""

	a.currentTab = TabSettings
	a.desktopSettingsFilter = "网络与扩展"
	a.ensurePairingMgrLocked()
	ch := a.pairingMgr.GenerateChallenge("yunluo")
	ch.LANURL = "https://10.69.222.96:17891"
	ch.CertFingerprint = "c6d8e0d10482f1e996b89ac3b87fc1804617282dad898ae53edf286ce3222971"
	a.pairActiveChallenge = &ch
	a.pairStatusText = "已生成 6 位配对码（5 分钟内有效，单次使用 · TLS 加密通道）"
	_, _ = a.pairingMgr.CompletePair(ch.Code, "phone-pja110", "PJA110")
	a.pairingMgr.RecordIncomingUpload("up-demo-1", "phone-pja110", "Screenshot_2026-12-30.jpg", `D:\Downloads\来自手机\Screenshot_2026-12-30.jpg`, "abcdef012345", 204800)
	a.pairActiveChallenge = &ch
	save("fix_settings_pairing_qr_light", 1240, 920, false)

	// Render the pairing card directly at 100% opacity so we visually inspect the crisp QR bitmap.
	qrImg := ui.Render(func(c *ui.Context) {
		p := desktopPalette(LightPalette, a.store.Settings(), "")
		ui.Box(c).Fill().Background(p.Background).Padding(24).Children(func() {
			a.renderDevicePairingCard(c, p)
		})
	}, 960, 560, 1)
	qf, err := os.Create(filepath.Join(dir, "fix_pairing_qr_card_light.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer qf.Close()
	if err := png.Encode(qf, qrImg); err != nil {
		t.Fatal(err)
	}

	// Do not mislabel normal UI as festive screenshots in a recovery draft.
	if startupOptionalFeaturesDisabled {
		return
	}
	// Render New Year festive theme (light & dark) to verify visual integrity even with custom ThemeColor set.
	a.currentTab = TabDownload
	a.seasonalPreviewOverride = SeasonalSkinNewYear
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeColor = "blue"
	})
	save("fix_newyear_downloads_light", 1240, 800, false)
	save("fix_newyear_downloads_dark", 1240, 800, true)
	a.seasonalPreviewOverride = ""
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.ThemeColor = ""
	})
}
