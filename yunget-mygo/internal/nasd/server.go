package nasd

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Config configures a headless yungetd daemon instance.
type Config struct {
	DataDir      string
	TargetVolume string
	KeyConfig    KeyConfig
	// Optional clock hook for deterministic schedule window tests.
	NowFn func() time.Time
	// Optional volume probe hook for simulating read-only/offline volumes in cross-platform tests.
	VolumeCheckFn func(volume string) error
}

// DeliverRequest submits a download URL with mandatory idempotency deliveryId.
type DeliverRequest struct {
	DeliveryID string `json:"deliveryId"`
	URL        string `json:"url"`
	FileName   string `json:"fileName,omitempty"`
}

// DeliverResponse returns a consistent idempotent receipt.
type DeliverResponse struct {
	TaskID     string `json:"taskId"`
	DeliveryID string `json:"deliveryId"`
	State      string `json:"state"`
	Duplicate  bool   `json:"duplicate"`
	Error      string `json:"error,omitempty"`
}

// Daemon is the zero-GUI headless NAS/Docker service backed by pure Go stdlib HTTP.
type Daemon struct {
	mu           sync.Mutex
	cfg          Config
	masterKey    *MasterKey
	state        *State
	volumeCheck  func(string) error
	nowFn        func() time.Time
	mux          *http.ServeMux
}

// Open initializes the headless daemon, loads/generates the 0600 master key, and restores persisted state.
func Open(cfg Config) (*Daemon, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("nasd: DataDir is required")
	}
	kc := cfg.KeyConfig
	if kc.DataDir == "" {
		kc.DataDir = cfg.DataDir
	}
	mk, err := LoadMasterKey(kc)
	if err != nil {
		return nil, err
	}
	st, err := loadState(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	vCheck := cfg.VolumeCheckFn
	if vCheck == nil {
		vCheck = CheckVolumeWritable
	}
	nowFn := cfg.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	d := &Daemon{
		cfg:         cfg,
		masterKey:   mk,
		state:       st,
		volumeCheck: vCheck,
		nowFn:       nowFn,
		mux:         http.NewServeMux(),
	}
	d.registerRoutes()
	return d, nil
}

func (d *Daemon) Handler() http.Handler { return d.mux }
func (d *Daemon) MasterKeySource() string { return d.masterKey.Source() }

// PairDevice creates a new paired device, encrypts its bearer token with AES-256-GCM, and persists immediately.
func (d *Daemon) PairDevice(name string) (*PairedDevice, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	idSuffix, err := randomHex(6)
	if err != nil {
		return nil, "", err
	}
	token, err := randomHex(24)
	if err != nil {
		return nil, "", err
	}
	id := "dev-" + idSuffix
	enc, err := d.masterKey.Seal([]byte(token), "device:"+id)
	if err != nil {
		return nil, "", err
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = "配对设备"
	}
	dev := &PairedDevice{
		ID:        id,
		Name:      cleanName,
		TokenHash: hashToken(token),
		TokenEnc:  enc,
		CreatedAt: d.nowFn().Unix(),
	}
	d.state.Devices[id] = dev
	if err := saveStateAtomic(d.cfg.DataDir, d.state); err != nil {
		delete(d.state.Devices, id)
		return nil, "", err
	}
	cp := *dev
	return &cp, token, nil
}

// RevokeDevice marks a device revoked in memory and atomically persists to disk immediately.
func (d *Daemon) RevokeDevice(deviceID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	dev, ok := d.state.Devices[strings.TrimSpace(deviceID)]
	if !ok {
		return fmt.Errorf("nasd: device %q not found", deviceID)
	}
	if dev.Revoked {
		return nil
	}
	dev.Revoked = true
	dev.RevokedAt = d.nowFn().Unix()
	return saveStateAtomic(d.cfg.DataDir, d.state)
}

// StoreCredential encrypts a platform secret at rest with AES-256-GCM.
func (d *Daemon) StoreCredential(id, platform, label, secret string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	cid := strings.TrimSpace(id)
	if cid == "" {
		return errors.New("nasd: credential id is required")
	}
	enc, err := d.masterKey.Seal([]byte(secret), "cred:"+cid)
	if err != nil {
		return err
	}
	d.state.Credentials[cid] = &StoredCredential{
		ID:        cid,
		Platform:  strings.TrimSpace(platform),
		Label:     strings.TrimSpace(label),
		SecretEnc: enc,
		UpdatedAt: d.nowFn().Unix(),
	}
	return saveStateAtomic(d.cfg.DataDir, d.state)
}

// ReadCredential decrypts a stored credential using the headless master key.
func (d *Daemon) ReadCredential(id string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rec, ok := d.state.Credentials[strings.TrimSpace(id)]
	if !ok {
		return "", errors.New("nasd: credential not found")
	}
	pt, err := d.masterKey.Open(rec.SecretEnc, "cred:"+rec.ID)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// SetSchedule updates the night/scheduled queue window and persists it.
func (d *Daemon) SetSchedule(win ScheduleWindow) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.Schedule = win
	return saveStateAtomic(d.cfg.DataDir, d.state)
}

// Deliver submits a task idempotently by deliveryId and enforces volume & schedule checks.
func (d *Daemon) Deliver(req DeliverRequest) (*DeliverResponse, error) {
	did := strings.TrimSpace(req.DeliveryID)
	rawURL := strings.TrimSpace(req.URL)
	if did == "" || rawURL == "" {
		return nil, errors.New("nasd: deliveryId and url are required")
	}
	if !strings.HasPrefix(strings.ToLower(rawURL), "http://") && !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
		return nil, errors.New("nasd: only http/https urls are supported")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if existing, ok := d.state.Receipts[did]; ok {
		return &DeliverResponse{
			TaskID:     existing.TaskID,
			DeliveryID: existing.DeliveryID,
			State:      existing.State,
			Duplicate:  true,
			Error:      existing.Error,
		}, nil
	}

	idSuffix, err := randomHex(6)
	if err != nil {
		return nil, err
	}
	now := d.nowFn()
	taskID := "task-" + idSuffix
	state := TaskStateQueued
	taskErr := ""

	if verr := d.volumeCheck(d.cfg.TargetVolume); verr != nil {
		// NEVER fall back to system root disk! Explicitly pause/reject the task.
		state = TaskStatePausedVolumeError
		taskErr = verr.Error()
	} else if !d.state.Schedule.InWindow(now) {
		state = TaskStateScheduled
	}

	fname := strings.TrimSpace(req.FileName)
	if fname == "" {
		fname = guessBaseName(rawURL)
	}
	task := &QueueTask{
		ID:           taskID,
		DeliveryID:   did,
		URL:          rawURL,
		FileName:     fname,
		TargetVolume: d.cfg.TargetVolume,
		State:        state,
		Error:        taskErr,
		CreatedAt:    now.Unix(),
		UpdatedAt:    now.Unix(),
	}
	receipt := &DeliveryReceipt{
		DeliveryID: did,
		TaskID:     taskID,
		State:      state,
		Error:      taskErr,
		CreatedAt:  now.Unix(),
	}
	d.state.Tasks = append(d.state.Tasks, task)
	d.state.Receipts[did] = receipt
	if err := saveStateAtomic(d.cfg.DataDir, d.state); err != nil {
		d.state.Tasks = d.state.Tasks[:len(d.state.Tasks)-1]
		delete(d.state.Receipts, did)
		return nil, err
	}
	return &DeliverResponse{
		TaskID:     receipt.TaskID,
		DeliveryID: receipt.DeliveryID,
		State:      receipt.State,
		Duplicate:  false,
		Error:      receipt.Error,
	}, nil
}

func (d *Daemon) authenticate(r *http.Request) (*PairedDevice, bool) {
	raw := strings.TrimSpace(r.Header.Get("X-YunGet-Token"))
	if raw == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			raw = strings.TrimSpace(auth[7:])
		}
	}
	if raw == "" {
		return nil, false
	}
	gotHash := hashToken(raw)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, dev := range d.state.Devices {
		if subtle.ConstantTimeCompare([]byte(dev.TokenHash), []byte(gotHash)) == 1 {
			if dev.Revoked {
				return nil, false
			}
			dev.LastSeenAt = d.nowFn().Unix()
			cp := *dev
			return &cp, true
		}
	}
	return nil, false
}

func (d *Daemon) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := d.authenticate(r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized_or_revoked_device"})
			return
		}
		next(w, r)
	}
}

func (d *Daemon) registerRoutes() {
	d.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		volErr := d.volumeCheck(d.cfg.TargetVolume)
		status := "ok"
		if volErr != nil {
			status = "volume_degraded"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":      status,
			"volumeReady": volErr == nil,
			"volumeError": errString(volErr),
		})
	})
	d.mux.HandleFunc("/", d.handleWebUI)
	d.mux.HandleFunc("/api/v1/status", d.requireAuth(d.handleStatus))
	d.mux.HandleFunc("/api/v1/tasks", d.requireAuth(d.handleTasks))
	d.mux.HandleFunc("/api/v1/deliver", d.requireAuth(d.handleDeliver))
	d.mux.HandleFunc("/api/v1/devices", d.requireAuth(d.handleDevices))
	d.mux.HandleFunc("/api/v1/devices/revoke", d.requireAuth(d.handleRevokeDevice))
	d.mux.HandleFunc("/api/v1/schedule", d.requireAuth(d.handleSchedule))
	d.mux.HandleFunc("/api/v1/credentials", d.requireAuth(d.handleCredentials))
}

func (d *Daemon) handleStatus(w http.ResponseWriter, r *http.Request) {
	volErr := d.volumeCheck(d.cfg.TargetVolume)
	d.mu.Lock()
	taskCount := len(d.state.Tasks)
	activeDevices := 0
	for _, dev := range d.state.Devices {
		if !dev.Revoked {
			activeDevices++
		}
	}
	sched := d.state.Schedule
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"targetVolume":    d.cfg.TargetVolume,
		"volumeWritable":  volErr == nil,
		"volumeError":     errString(volErr),
		"taskCount":       taskCount,
		"activeDevices":   activeDevices,
		"masterKeySource": d.masterKey.Source(),
		"schedule":        sched,
		"inScheduleNow":   sched.InWindow(d.nowFn()),
	})
}

func (d *Daemon) handleTasks(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	tasks := make([]*QueueTask, 0, len(d.state.Tasks))
	for _, t := range d.state.Tasks {
		cp := *t
		tasks = append(tasks, &cp)
	}
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (d *Daemon) handleDeliver(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var req DeliverRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	resp, err := d.Deliver(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	code := http.StatusOK
	if resp.State == TaskStatePausedVolumeError && !resp.Duplicate {
		code = http.StatusInsufficientStorage
	}
	writeJSON(w, code, resp)
}

func (d *Daemon) handleDevices(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	list := make([]map[string]any, 0, len(d.state.Devices))
	for _, dev := range d.state.Devices {
		list = append(list, map[string]any{
			"id":        dev.ID,
			"name":      dev.Name,
			"createdAt": dev.CreatedAt,
			"revoked":   dev.Revoked,
			"revokedAt": dev.RevokedAt,
		})
	}
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"devices": list})
}

func (d *Daemon) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var req struct {
		DeviceID string `json:"deviceId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if err := d.RevokeDevice(req.DeviceID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "deviceId": req.DeviceID})
}

func (d *Daemon) handleSchedule(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		d.mu.Lock()
		sched := d.state.Schedule
		d.mu.Unlock()
		writeJSON(w, http.StatusOK, sched)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var win ScheduleWindow
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&win); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if err := d.SetSchedule(win); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, win)
}

func (d *Daemon) handleCredentials(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		d.mu.Lock()
		out := make([]map[string]any, 0, len(d.state.Credentials))
		for _, c := range d.state.Credentials {
			out = append(out, map[string]any{
				"id":        c.ID,
				"platform":  c.Platform,
				"label":     c.Label,
				"updatedAt": c.UpdatedAt,
			})
		}
		d.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"credentials": out})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var req struct {
		ID       string `json:"id"`
		Platform string `json:"platform"`
		Label    string `json:"label"`
		Secret   string `json:"secret"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if err := d.StoreCredential(req.ID, req.Platform, req.Label, req.Secret); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stored": true, "id": req.ID})
}

func (d *Daemon) handleWebUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	volErr := d.volumeCheck(d.cfg.TargetVolume)
	d.mu.Lock()
	taskCount := len(d.state.Tasks)
	sched := d.state.Schedule
	rows := strings.Builder{}
	for i := len(d.state.Tasks) - 1; i >= 0 && i >= len(d.state.Tasks)-50; i-- {
		t := d.state.Tasks[i]
		rows.WriteString("<tr><td>" + html.EscapeString(t.FileName) + "</td><td>" + html.EscapeString(t.State) + "</td><td>" + html.EscapeString(t.Error) + "</td></tr>")
	}
	d.mu.Unlock()
	if taskCount == 0 {
		rows.WriteString(`<tr><td colspan="3" style="color:#667085">当前队列为空</td></tr>`)
	}
	volText := "存储卷可写"
	volClass := "ok"
	if volErr != nil {
		volText = "存储卷不可用：" + errString(volErr)
		volClass = "err"
	}
	schedText := "全天允许下载"
	if sched.Enabled {
		schedText = fmt.Sprintf("夜间队列窗口 %02d:00 - %02d:00", sched.StartHour, sched.EndHour)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>云取无界面服务 yungetd</title>
<style>
body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#F5F7F9;color:#18212B;padding:24px}
.sheet{max-width:840px;margin:0 auto;background:#FFF;border:1px solid #E2E7EC;border-radius:14px;padding:22px}
h1{font-size:20px;margin:0 0 6px}.meta{font-size:13px;color:#5B6775;margin-bottom:16px}
.pill{display:inline-block;padding:3px 10px;border-radius:999px;font-size:12px;margin-right:8px}
.ok{background:#E5F2F8;color:#245E82}.err{background:#FDECEC;color:#A63232}
table{width:100%%;border-collapse:collapse;margin-top:16px;font-size:13px}
th,td{text-align:left;padding:9px 10px;border-bottom:1px solid #EAECEF}th{color:#5B6775;font-weight:600}
</style>
</head>
<body><div class="sheet">
<h1>云取无界面守护进程（yungetd）</h1>
<div class="meta">
  <span class="pill %s">%s</span>
  <span class="pill ok">%s</span>
  <span>任务总数：%d</span>
</div>
<table><thead><tr><th>文件名</th><th>状态</th><th>备注</th></tr></thead><tbody>%s</tbody></table>
</div></body></html>`,
		volClass, html.EscapeString(volText), html.EscapeString(schedText), taskCount, rows.String())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func guessBaseName(rawURL string) string {
	s := strings.Split(strings.Split(rawURL, "?")[0], "#")[0]
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 && idx+1 < len(s) {
		return s[idx+1:]
	}
	return "download.bin"
}
