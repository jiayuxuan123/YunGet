package extkernel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
)

// ExtensionOrigin distinguishes user-installed extensions, pack-managed members, and auto dependencies.
type ExtensionOrigin string

const (
	OriginUser    ExtensionOrigin = "user"
	OriginPack    ExtensionOrigin = "pack"
	OriginAutoDep ExtensionOrigin = "auto_dep"
)

// PackMode differentiates lightweight reference packs from self-contained offline packs.
type PackMode string

const (
	PackModeLightweight PackMode = "lightweight"
	PackModeOffline     PackMode = "offline"
)

// ExtensionEntry is the unified metadata record for JS, WASM, Sidecar, and experimental native entries.
type ExtensionEntry struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Version          string          `json:"version"`
	Level            string          `json:"level"` // js | wasm | sidecar | native_experimental
	Origin           ExtensionOrigin `json:"origin"`
	DigestSHA256     string          `json:"digestSha256"`
	Enabled          bool            `json:"enabled"`
	TrustTier        string          `json:"trustTier"`
	KeyID            string          `json:"keyId,omitempty"`
	ActivationEvents []string        `json:"activationEvents,omitempty"`
	Dependencies     []string        `json:"dependencies,omitempty"`
	RequiredBy       []string        `json:"requiredBy,omitempty"`
	InstalledAt      int64           `json:"installedAt"`
}

// PendingManualDownload tracks a pack entry whose upstream source requires manual user download.
type PendingManualDownload struct {
	PackID    string `json:"packId"`
	PluginID  string `json:"pluginId"`
	Version   string `json:"version"`
	ManualURL string `json:"manualUrl"`
	SHA256    string `json:"sha256"`
	Reason    string `json:"reason"`
}

// PostUpgradeNotice surfaces pack-level migration or capability notices after upgrade.
type PostUpgradeNotice struct {
	ID          string `json:"id"`
	PackID      string `json:"packId"`
	FromVersion string `json:"fromVersion,omitempty"`
	ToVersion   string `json:"toVersion"`
	Message     string `json:"message"`
	CreatedAt   int64  `json:"createdAt"`
	Dismissed   bool   `json:"dismissed,omitempty"`
}

type PackManifestV2 struct {
	SchemaVersion int               `json:"schemaVersion"` // 2
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Author        string            `json:"author"`
	Mode          PackMode          `json:"mode"`
	TrustTier     modpack.TrustTier `json:"trustTier"`
	CreatedAt     string            `json:"createdAt"`
	Platforms     []string          `json:"platforms"`
	Settings      map[string]any    `json:"settings,omitempty"`
	UpgradeNotice string            `json:"upgradeNotice,omitempty"`
	KeyID         string            `json:"keyId,omitempty"`
	Signature     string            `json:"signature,omitempty"`
}

type PackLockEntryV2 struct {
	ID                string   `json:"id"`
	Name              string   `json:"name,omitempty"`
	Version           string   `json:"version"`
	Level             string   `json:"level"` // js | wasm | sidecar
	SHA256            string   `json:"sha256"`
	EntryFile         string   `json:"entryFile,omitempty"`
	DownloadURLs      []string `json:"downloadUrls,omitempty"`
	ManualDownloadURL string   `json:"manualDownloadUrl,omitempty"`
	Dependencies      []string `json:"dependencies,omitempty"`
	ActivationEvents  []string `json:"activationEvents,omitempty"`
	Optional          bool     `json:"optional,omitempty"`
}

type PackLockfileV2 struct {
	LockVersion int               `json:"lockVersion"` // 2
	PackID      string            `json:"packId"`
	PackVersion string            `json:"packVersion"`
	Entries     []PackLockEntryV2 `json:"entries"`
}

type PackDiff struct {
	PackID          string   `json:"packId"`
	FromVersion     string   `json:"fromVersion,omitempty"`
	ToVersion       string   `json:"toVersion"`
	ToAdd           []string `json:"toAdd,omitempty"`
	ToUpgrade       []string `json:"toUpgrade,omitempty"`
	ToRemove        []string `json:"toRemove,omitempty"`
	SkippedUnlinked []string `json:"skippedUnlinked,omitempty"`
	ManualRequired  []string `json:"manualRequired,omitempty"`
}

type UnifiedRegistryState struct {
	Version                int                       `json:"version"`
	ExtensionEntries       map[string]ExtensionEntry `json:"extension_entries"`
	PackVersions           map[string]string         `json:"pack_versions"`
	PackMembers            map[string][]string       `json:"pack_members"`
	PackUnlinks            map[string][]string       `json:"pack_unlinks"`
	PendingManualDownloads []PendingManualDownload   `json:"pending_manual_downloads"`
	PostUpgradeNotices     []PostUpgradeNotice       `json:"post_upgrade_notices"`
}

type PackRegistry struct {
	mu          sync.Mutex
	path        string
	cas         *CasStore
	revocations *RevocationStore
	state       UnifiedRegistryState
}

func OpenPackRegistry(rootDir string, cas *CasStore, rev *RevocationStore) (*PackRegistry, error) {
	p := filepath.Join(rootDir, "extension_registry_v3.json")
	r := &PackRegistry{
		path:        p,
		cas:         cas,
		revocations: rev,
		state: UnifiedRegistryState{
			Version:          3,
			ExtensionEntries: map[string]ExtensionEntry{},
			PackVersions:     map[string]string{},
			PackMembers:      map[string][]string{},
			PackUnlinks:      map[string][]string{},
		},
	}
	if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
		var loaded UnifiedRegistryState
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.ExtensionEntries == nil {
				loaded.ExtensionEntries = map[string]ExtensionEntry{}
			}
			if loaded.PackVersions == nil {
				loaded.PackVersions = map[string]string{}
			}
			if loaded.PackMembers == nil {
				loaded.PackMembers = map[string][]string{}
			}
			if loaded.PackUnlinks == nil {
				loaded.PackUnlinks = map[string][]string{}
			}
			r.state = loaded
		}
	}
	return r, nil
}

func (r *PackRegistry) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", r.path, time.Now().UnixNano())
	if err := writeSyncFile(tmp, raw, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, r.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (r *PackRegistry) Snapshot() UnifiedRegistryState {
	r.mu.Lock()
	defer r.mu.Unlock()
	raw, _ := json.Marshal(r.state)
	var cp UnifiedRegistryState
	_ = json.Unmarshal(raw, &cp)
	return cp
}

func (r *PackRegistry) UpsertUserEntry(entry ExtensionEntry) error {
	if strings.TrimSpace(entry.ID) == "" {
		return errors.New("extkernel: empty extension id")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if entry.Origin == "" {
		entry.Origin = OriginUser
	}
	if entry.InstalledAt == 0 {
		entry.InstalledAt = time.Now().Unix()
	}
	r.state.ExtensionEntries[entry.ID] = entry
	return r.saveLocked()
}

// UnlinkFromPack detaches a plugin from pack ownership while preserving it as OriginUser.
func (r *PackRegistry) UnlinkFromPack(packID, pluginID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	pid := strings.TrimSpace(pluginID)
	pk := strings.TrimSpace(packID)
	if pid == "" || pk == "" {
		return errors.New("extkernel: packID and pluginID are required")
	}
	unlinks := r.state.PackUnlinks[pk]
	if !stringSliceContains(unlinks, pid) {
		r.state.PackUnlinks[pk] = append(unlinks, pid)
	}
	if entry, ok := r.state.ExtensionEntries[pid]; ok && entry.Origin == OriginPack {
		entry.Origin = OriginUser
		r.state.ExtensionEntries[pid] = entry
	}
	return r.saveLocked()
}

func (r *PackRegistry) ComputePackDiff(manifest PackManifestV2, lock PackLockfileV2) PackDiff {
	r.mu.Lock()
	defer r.mu.Unlock()
	diff := PackDiff{
		PackID:      manifest.ID,
		FromVersion: r.state.PackVersions[manifest.ID],
		ToVersion:   manifest.Version,
	}
	unlinked := toSet(r.state.PackUnlinks[manifest.ID])
	targetSet := map[string]bool{}
	for _, e := range lock.Entries {
		targetSet[e.ID] = true
		if unlinked[e.ID] {
			diff.SkippedUnlinked = append(diff.SkippedUnlinked, e.ID)
			continue
		}
		if e.ManualDownloadURL != "" && e.EntryFile == "" && len(e.DownloadURLs) == 0 {
			diff.ManualRequired = append(diff.ManualRequired, e.ID)
		}
		existing, ok := r.state.ExtensionEntries[e.ID]
		if !ok {
			diff.ToAdd = append(diff.ToAdd, e.ID)
		} else if existing.Version != e.Version || existing.DigestSHA256 != strings.ToLower(e.SHA256) {
			diff.ToUpgrade = append(diff.ToUpgrade, e.ID)
		}
	}
	for _, oldID := range r.state.PackMembers[manifest.ID] {
		if !targetSet[oldID] && !unlinked[oldID] {
			diff.ToRemove = append(diff.ToRemove, oldID)
		}
	}
	sort.Strings(diff.ToAdd)
	sort.Strings(diff.ToUpgrade)
	sort.Strings(diff.ToRemove)
	sort.Strings(diff.SkippedUnlinked)
	sort.Strings(diff.ManualRequired)
	return diff
}

type PackExportItem struct {
	Entry   PackLockEntryV2
	Payload []byte
}

func ExportPackV2(destPath string, manifest PackManifestV2, items []PackExportItem, rawConfig map[string]any, priv ed25519.PrivateKey, keyID string) error {
	if strings.TrimSpace(manifest.ID) == "" || strings.TrimSpace(manifest.Version) == "" {
		return errors.New("extkernel: pack manifest id and version required")
	}
	manifest.SchemaVersion = 2
	if manifest.Mode == "" {
		manifest.Mode = PackModeOffline
	}
	if manifest.CreatedAt == "" {
		manifest.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if len(manifest.Platforms) == 0 {
		manifest.Platforms = []string{"windows", "android"}
	}
	if manifest.TrustTier == "" {
		manifest.TrustTier = modpack.TrustCommunity
	}
	manifest.Settings = modpack.StripSensitiveSettings(rawConfig)

	lock := PackLockfileV2{
		LockVersion: 2,
		PackID:      manifest.ID,
		PackVersion: manifest.Version,
		Entries:     make([]PackLockEntryV2, 0, len(items)),
	}
	payloads := map[string][]byte{}
	for _, item := range items {
		e := item.Entry
		if strings.TrimSpace(e.ID) == "" {
			return errors.New("extkernel: empty lock entry id")
		}
		if manifest.Mode == PackModeOffline {
			if len(item.Payload) == 0 {
				return fmt.Errorf("extkernel: offline pack item %q missing payload", e.ID)
			}
			sum := sha256.Sum256(item.Payload)
			e.SHA256 = hex.EncodeToString(sum[:])
			if e.EntryFile == "" {
				ext := ".js"
				if e.Level == "wasm" {
					ext = ".wasm"
				}
				e.EntryFile = "blobs/" + safeZipName(e.ID) + ext
			}
			payloads[e.EntryFile] = item.Payload
		} else {
			if len(item.Payload) > 0 && e.SHA256 == "" {
				sum := sha256.Sum256(item.Payload)
				e.SHA256 = hex.EncodeToString(sum[:])
			}
			if len(e.SHA256) != 64 {
				return fmt.Errorf("extkernel: lightweight pack item %q requires 64-char sha256", e.ID)
			}
		}
		lock.Entries = append(lock.Entries, e)
	}

	lockBytes, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if len(priv) == ed25519.PrivateKeySize {
		sig := ed25519.Sign(priv, lockBytes)
		manifest.Signature = base64.StdEncoding.EncodeToString(sig)
		manifest.KeyID = keyID
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp := destPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := writeEntry("lock.json", lockBytes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	for path, data := range payloads {
		if err := writeEntry(path, data); err != nil {
			_ = zw.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, destPath)
}

type PayloadFetcher func(ctx context.Context, entry PackLockEntryV2) ([]byte, error)

func (r *PackRegistry) InstallPackV2(
	ctx context.Context,
	archivePath string,
	trustedKeys map[string]ed25519.PublicKey,
	fetcher PayloadFetcher,
) (*PackDiff, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	files := map[string][]byte{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		files[zf.Name] = data
	}

	var manifest PackManifestV2
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		return nil, fmt.Errorf("extkernel: invalid manifest.json: %w", err)
	}
	if manifest.SchemaVersion != 2 {
		return nil, fmt.Errorf("extkernel: expected ygpack schemaVersion 2, got %d", manifest.SchemaVersion)
	}
	lockRaw := files["lock.json"]
	var lock PackLockfileV2
	if err := json.Unmarshal(lockRaw, &lock); err != nil {
		return nil, fmt.Errorf("extkernel: invalid lock.json: %w", err)
	}
	if manifest.Signature != "" {
		pub, ok := trustedKeys[manifest.KeyID]
		if !ok || len(pub) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("extkernel: untrusted pack signing keyId %q", manifest.KeyID)
		}
		sig, err := base64.StdEncoding.DecodeString(manifest.Signature)
		if err != nil || !ed25519.Verify(pub, lockRaw, sig) {
			return nil, errors.New("extkernel: pack Ed25519 signature verification failed")
		}
	}

	diff := r.ComputePackDiff(manifest, lock)
	unlinked := toSet(r.Snapshot().PackUnlinks[manifest.ID])
	stagedEntries := make([]ExtensionEntry, 0, len(lock.Entries))
	var pendingManual []PendingManualDownload
	var newMembers []string

	for _, e := range lock.Entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("extkernel: pack install cancelled (rolled back): %w", err)
		}
		if r.revocations != nil {
			if err := r.revocations.CheckAllowed(e.ID, manifest.KeyID, e.SHA256); err != nil {
				return nil, fmt.Errorf("extkernel: pack entry %q blocked by revocation: %w", e.ID, err)
			}
		}
		if unlinked[e.ID] {
			continue
		}
		var payload []byte
		if e.EntryFile != "" {
			payload = files[e.EntryFile]
		}
		if len(payload) == 0 && len(e.DownloadURLs) > 0 && fetcher != nil {
			var ferr error
			payload, ferr = fetcher(ctx, e)
			if ferr != nil {
				if e.ManualDownloadURL != "" {
					pendingManual = append(pendingManual, PendingManualDownload{
						PackID:    manifest.ID,
						PluginID:  e.ID,
						Version:   e.Version,
						ManualURL: e.ManualDownloadURL,
						SHA256:    e.SHA256,
						Reason:    ferr.Error(),
					})
					continue
				}
				return nil, fmt.Errorf("extkernel: fetch %q failed (rolled back): %w", e.ID, ferr)
			}
		}
		if len(payload) == 0 {
			if e.ManualDownloadURL != "" {
				pendingManual = append(pendingManual, PendingManualDownload{
					PackID:    manifest.ID,
					PluginID:  e.ID,
					Version:   e.Version,
					ManualURL: e.ManualDownloadURL,
					SHA256:    e.SHA256,
					Reason:    "manual download required by source",
				})
				continue
			}
			return nil, fmt.Errorf("extkernel: missing payload for %q", e.ID)
		}
		sum := sha256.Sum256(payload)
		actual := hex.EncodeToString(sum[:])
		if !strings.EqualFold(actual, e.SHA256) {
			return nil, fmt.Errorf("extkernel: sha256 mismatch for %q (want %s got %s)", e.ID, e.SHA256, actual)
		}
		digest, err := r.cas.Put(payload)
		if err != nil {
			return nil, fmt.Errorf("extkernel: cas put %q failed: %w", e.ID, err)
		}
		origin := OriginPack
		if e.Optional {
			origin = OriginAutoDep
		}
		stagedEntries = append(stagedEntries, ExtensionEntry{
			ID:               e.ID,
			Name:             e.Name,
			Version:          e.Version,
			Level:            e.Level,
			Origin:           origin,
			DigestSHA256:     digest,
			Enabled:          true,
			TrustTier:        string(manifest.TrustTier),
			KeyID:            manifest.KeyID,
			ActivationEvents: e.ActivationEvents,
			Dependencies:     e.Dependencies,
			InstalledAt:      time.Now().Unix(),
		})
		newMembers = append(newMembers, e.ID)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("extkernel: pack install cancelled before commit (rolled back): %w", err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	prevVersion := r.state.PackVersions[manifest.ID]
	for _, removeID := range diff.ToRemove {
		if existing, ok := r.state.ExtensionEntries[removeID]; ok && existing.Origin != OriginUser {
			delete(r.state.ExtensionEntries, removeID)
		}
	}
	for _, entry := range stagedEntries {
		r.state.ExtensionEntries[entry.ID] = entry
	}
	r.state.PackVersions[manifest.ID] = manifest.Version
	r.state.PackMembers[manifest.ID] = newMembers

	filteredManual := r.state.PendingManualDownloads[:0]
	for _, pm := range r.state.PendingManualDownloads {
		if pm.PackID != manifest.ID {
			filteredManual = append(filteredManual, pm)
		}
	}
	r.state.PendingManualDownloads = append(filteredManual, pendingManual...)

	if strings.TrimSpace(manifest.UpgradeNotice) != "" {
		r.state.PostUpgradeNotices = append(r.state.PostUpgradeNotices, PostUpgradeNotice{
			ID:          fmt.Sprintf("%s@%s-%d", manifest.ID, manifest.Version, time.Now().UnixNano()),
			PackID:      manifest.ID,
			FromVersion: prevVersion,
			ToVersion:   manifest.Version,
			Message:     strings.TrimSpace(manifest.UpgradeNotice),
			CreatedAt:   time.Now().Unix(),
		})
	}
	if err := r.saveLocked(); err != nil {
		return nil, err
	}
	return &diff, nil
}

func (r *PackRegistry) FindOrphanAutoDeps() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	referenced := map[string]bool{}
	for _, e := range r.state.ExtensionEntries {
		if e.Origin == OriginAutoDep {
			continue
		}
		for _, dep := range e.Dependencies {
			referenced[dep] = true
		}
	}
	var orphans []string
	for id, e := range r.state.ExtensionEntries {
		if e.Origin != OriginAutoDep {
			continue
		}
		stillUsed := referenced[id]
		if !stillUsed {
			for _, req := range e.RequiredBy {
				if _, exists := r.state.ExtensionEntries[req]; exists {
					stillUsed = true
					break
				}
			}
		}
		if !stillUsed {
			orphans = append(orphans, id)
		}
	}
	sort.Strings(orphans)
	return orphans
}

func (r *PackRegistry) PruneOrphanAutoDeps() ([]string, error) {
	orphans := r.FindOrphanAutoDeps()
	if len(orphans) == 0 {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range orphans {
		delete(r.state.ExtensionEntries, id)
	}
	return orphans, r.saveLocked()
}

func (r *PackRegistry) RemoveEntry(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.state.ExtensionEntries, strings.TrimSpace(id))
	return r.saveLocked()
}

func safeZipName(id string) string {
	var b bytes.Buffer
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "._")
	if s == "" {
		return "ext"
	}
	return s
}

func stringSliceContains(xs []string, target string) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}
