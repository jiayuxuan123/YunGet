package collection

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ItemLocalState represents the verified local disk status of a collection item.
type ItemLocalState string

const (
	StateUnknown      ItemLocalState = "unknown"
	StateSaved        ItemLocalState = "saved"        // Verified at expected local path
	StateMoved        ItemLocalState = "moved"        // Verified at another path inside authorized dirs
	StateInaccessible ItemLocalState = "inaccessible" // Offline drive or permission revoked
	StateMissing      ItemLocalState = "missing"      // Genuinely missing; needs download
)

// CollectionItem is a tracked file inside a YunGet 3.0 Collection (云取清单).
type CollectionItem struct {
	ID             string         `json:"id"`
	SourceURL      string         `json:"sourceUrl"`
	ProviderID     string         `json:"providerId,omitempty"`
	RemoteFileID   string         `json:"remoteFileId,omitempty"`
	RemoteVersion  string         `json:"remoteVersion,omitempty"` // ETag / release tag / mtime
	FileName       string         `json:"fileName"`
	RelativeDir    string         `json:"relativeDir,omitempty"`
	ExpectedSize   int64          `json:"expectedSize"` // -1 = unknown
	ExpectedSHA256 string         `json:"expectedSha256,omitempty"`
	LocalState     ItemLocalState `json:"localState"`
	LocalPath      string         `json:"localPath,omitempty"`
	LastError      string         `json:"lastError,omitempty"`
	LastVerifiedAt int64          `json:"lastVerifiedAt,omitempty"`
	AddedAt        int64          `json:"addedAt"`
}

// WatchSchedulePolicy configures conditional periodic follow-up checks (按条件定期追更).
type WatchSchedulePolicy struct {
	Enabled             bool   `json:"enabled"`
	IntervalMinutes     int    `json:"intervalMinutes"` // e.g. 60, 360, 1440
	WifiOnly            bool   `json:"wifiOnly"`
	ChargingOnly        bool   `json:"chargingOnly"`
	MinBatteryPercent   int    `json:"minBatteryPercent"`
	AllowedStartHour    int    `json:"allowedStartHour"` // 0..23
	AllowedEndHour      int    `json:"allowedEndHour"`   // 0..23
	MinFreeDiskBytes    int64  `json:"minFreeDiskBytes"`
	LastCheckedAt       int64  `json:"lastCheckedAt,omitempty"`
	DeferredReason      string `json:"deferredReason,omitempty"`
}

// Collection is a YunGet 3.0 tracked download manifest (云取清单).
type Collection struct {
	SchemaVersion  int                 `json:"schemaVersion"`
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Template       string              `json:"template,omitempty"` // course / oss-release / photos / archive
	TargetDir      string              `json:"targetDir,omitempty"`
	SourceFeedURL  string              `json:"sourceFeedUrl,omitempty"` // e.g. GitHub releases API or cloud share root
	OrganizeRule   OrganizeRule        `json:"organizeRule,omitempty"`
	WatchPolicy    WatchSchedulePolicy `json:"watchPolicy,omitempty"`
	Items          []CollectionItem    `json:"items"`
	CreatedAt      int64               `json:"createdAt"`
	UpdatedAt      int64               `json:"updatedAt"`
}

// CompletionStats summarizes collection completeness (e.g. 10/12 已收齐).
type CompletionStats struct {
	Total        int `json:"total"`
	Saved        int `json:"saved"`
	Moved        int `json:"moved"`
	Missing      int `json:"missing"`
	Inaccessible int `json:"inaccessible"`
	Failed       int `json:"failed"`
}

func (c *Collection) Stats() CompletionStats {
	var st CompletionStats
	st.Total = len(c.Items)
	for _, it := range c.Items {
		switch it.LocalState {
		case StateSaved:
			st.Saved++
		case StateMoved:
			st.Moved++
		case StateInaccessible:
			st.Inaccessible++
		default:
			st.Missing++
		}
		if it.LastError != "" {
			st.Failed++
		}
	}
	return st
}

// BuiltinTemplates provides the 4 ready-to-use 3.0 collection templates.
func BuiltinTemplates() []Collection {
	return []Collection{
		{
			SchemaVersion: 1,
			Template:      "course",
			Name:          "课程资料",
			OrganizeRule:  OrganizeRule{Mode: OrganizeKeepOriginal, NumberingPrefix: true},
			WatchPolicy:   WatchSchedulePolicy{IntervalMinutes: 1440, WifiOnly: true, MinFreeDiskBytes: 2 << 30},
		},
		{
			SchemaVersion: 1,
			Template:      "oss-release",
			Name:          "开源软件更新",
			OrganizeRule:  OrganizeRule{Mode: OrganizeBySource},
			WatchPolicy:   WatchSchedulePolicy{Enabled: true, IntervalMinutes: 360, WifiOnly: true, MinFreeDiskBytes: 1 << 30},
		},
		{
			SchemaVersion: 1,
			Template:      "photos",
			Name:          "照片与素材",
			OrganizeRule:  OrganizeRule{Mode: OrganizeByDate},
			WatchPolicy:   WatchSchedulePolicy{IntervalMinutes: 1440, WifiOnly: true, ChargingOnly: true, MinFreeDiskBytes: 4 << 30},
		},
		{
			SchemaVersion: 1,
			Template:      "archive",
			Name:          "项目归档",
			OrganizeRule:  OrganizeRule{Mode: OrganizeByType},
			WatchPolicy:   WatchSchedulePolicy{IntervalMinutes: 1440, WifiOnly: true, MinFreeDiskBytes: 2 << 30},
		},
	}
}

// Store persists YunGet 3.0 collections locally with atomic writes and idempotent manifest import/export.
type Store struct {
	mu          sync.Mutex
	path        string
	collections map[string]*Collection
}

func OpenStore(dataDir string) (*Store, error) {
	p := filepath.Join(dataDir, "collections", "collections.json")
	s := &Store{
		path:        p,
		collections: map[string]*Collection{},
	}
	if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
		var list []*Collection
		if err := json.Unmarshal(raw, &list); err == nil {
			for _, c := range list {
				if c != nil && c.ID != "" {
					s.collections[c.ID] = c
				}
			}
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	list := make([]*Collection, 0, len(s.collections))
	for _, c := range s.collections {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.WriteFile(s.path, raw, 0o644)
		_ = os.Remove(tmp)
	}
	return nil
}

func (s *Store) Upsert(c *Collection) error {
	if c == nil || strings.TrimSpace(c.ID) == "" {
		return errors.New("collection: empty id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	if c.SchemaVersion == 0 {
		c.SchemaVersion = 1
	}
	if c.CreatedAt == 0 {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	copyVal := *c
	copyVal.Items = append([]CollectionItem(nil), c.Items...)
	s.collections[c.ID] = &copyVal
	return s.saveLocked()
}

func (s *Store) Get(id string) (*Collection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.collections[id]
	if !ok {
		return nil, false
	}
	cp := *c
	cp.Items = append([]CollectionItem(nil), c.Items...)
	return &cp, true
}

func (s *Store) List() []*Collection {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Collection, 0, len(s.collections))
	for _, c := range s.collections {
		cp := *c
		cp.Items = append([]CollectionItem(nil), c.Items...)
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.collections, id)
	return s.saveLocked()
}

// ExportManifestJSON exports a portable, versioned collection manifest with sensitive query tokens,
// extraction codes, and ephemeral signed URLs stripped by default.
func ExportManifestJSON(c *Collection, stripSensitive bool) ([]byte, error) {
	if c == nil {
		return nil, errors.New("collection: nil collection")
	}
	out := *c
	out.SchemaVersion = 1
	out.Items = make([]CollectionItem, 0, len(c.Items))
	for _, it := range c.Items {
		clean := it
		if stripSensitive {
			clean.SourceURL = stripSensitiveQueryParams(it.SourceURL)
			clean.LocalPath = ""
			clean.LastError = ""
		}
		out.Items = append(out.Items, clean)
	}
	return json.MarshalIndent(&out, "", "  ")
}

func sanitizeManifestFileName(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\\", "/")
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	s = strings.ReplaceAll(s, ":", "_")
	s = strings.ReplaceAll(s, "..", "_")
	s = strings.Trim(s, ". ")
	if s == "" {
		return ""
	}
	base := s
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		s = "_" + s
	}
	return s
}

func sanitizeManifestRelDir(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\\", "/")
	parts := strings.Split(s, "/")
	var clean []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." || strings.Contains(p, ":") {
			continue
		}
		clean = append(clean, p)
	}
	return filepath.Join(clean...)
}

func sanitizeImportedItem(it CollectionItem) CollectionItem {
	// Never trust device-bound local paths or verification states from external manifests!
	it.LocalPath = ""
	it.LocalState = StateMissing
	it.LastVerifiedAt = 0
	it.LastError = ""
	it.FileName = sanitizeManifestFileName(it.FileName)
	it.RelativeDir = sanitizeManifestRelDir(it.RelativeDir)
	return it
}

// ImportManifestJSON imports a manifest idempotently into the Store: re-importing the same manifest
// multiple times merges by stable key (RemoteFileID or SourceURL+FileName) with ZERO duplicate rows.
// All device-bound paths (TargetDir, LocalPath, LocalState) from untrusted manifests are stripped.
func (s *Store) ImportManifestJSON(raw []byte) (*Collection, int, error) {
	var incoming Collection
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return nil, 0, fmt.Errorf("collection: invalid manifest json: %w", err)
	}
	if strings.TrimSpace(incoming.ID) == "" {
		return nil, 0, errors.New("collection: manifest missing id")
	}
	if incoming.SchemaVersion <= 0 || incoming.SchemaVersion > 1 {
		return nil, 0, fmt.Errorf("collection: unsupported manifest schemaVersion %d", incoming.SchemaVersion)
	}
	// Strip untrusted local directory binding so imports can never redirect file organization outside local dirs.
	incoming.TargetDir = ""
	for i := range incoming.Items {
		incoming.Items[i] = sanitizeImportedItem(incoming.Items[i])
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.collections[incoming.ID]
	if !ok {
		now := time.Now().Unix()
		incoming.CreatedAt = now
		incoming.UpdatedAt = now
		s.collections[incoming.ID] = &incoming
		if err := s.saveLocked(); err != nil {
			return nil, 0, err
		}
		cp := incoming
		return &cp, len(incoming.Items), nil
	}

	// Idempotent merge by stable item identity
	seen := map[string]int{}
	for idx, it := range existing.Items {
		seen[itemStableKey(it)] = idx
	}
	added := 0
	for _, inc := range incoming.Items {
		key := itemStableKey(inc)
		if pos, dup := seen[key]; dup {
			// Update metadata without clobbering verified local path/state
			if inc.ExpectedSHA256 != "" && existing.Items[pos].ExpectedSHA256 == "" {
				existing.Items[pos].ExpectedSHA256 = inc.ExpectedSHA256
			}
			if inc.ExpectedSize > 0 && existing.Items[pos].ExpectedSize <= 0 {
				existing.Items[pos].ExpectedSize = inc.ExpectedSize
			}
			continue
		}
		seen[key] = len(existing.Items)
		existing.Items = append(existing.Items, inc)
		added++
	}
	existing.UpdatedAt = time.Now().Unix()
	if err := s.saveLocked(); err != nil {
		return nil, 0, err
	}
	cp := *existing
	cp.Items = append([]CollectionItem(nil), existing.Items...)
	return &cp, added, nil
}

func itemStableKey(it CollectionItem) string {
	if it.RemoteFileID != "" {
		return strings.ToLower(it.ProviderID + "|" + it.RemoteFileID)
	}
	return strings.ToLower(stripSensitiveQueryParams(it.SourceURL) + "|" + it.FileName)
}

func stripSensitiveQueryParams(raw string) string {
	idx := strings.IndexByte(raw, '?')
	if idx < 0 {
		return raw
	}
	base := raw[:idx]
	query := raw[idx+1:]
	parts := strings.Split(query, "&")
	var kept []string
	for _, p := range parts {
		k := strings.ToLower(strings.SplitN(p, "=", 2)[0])
		if k == "pwd" || k == "code" || k == "token" || k == "access_token" || k == "auth" || k == "sign" || k == "sig" || k == "expires" || k == "password" {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return base
	}
	return base + "?" + strings.Join(kept, "&")
}
