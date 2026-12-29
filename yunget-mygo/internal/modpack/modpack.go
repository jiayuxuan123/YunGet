package modpack

import (
	"archive/zip"
	"bytes"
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
	"strings"
	"time"
)

// TrustTier defines the 4-tier source trust classification for .ygpack modpacks (Guardrail #6).
type TrustTier string

const (
	TrustOfficial  TrustTier = "official"
	TrustVerified  TrustTier = "verified"
	TrustCommunity TrustTier = "community"
	TrustUntrusted TrustTier = "untrusted"
)

// Manifest is stored at manifest.json inside a standard ZIP .ygpack archive.
type Manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Author        string            `json:"author"`
	Description   string            `json:"description,omitempty"`
	TrustTier     TrustTier         `json:"trustTier"`
	CreatedAt     string            `json:"createdAt"`
	Platforms     []string          `json:"platforms"` // e.g. ["windows","android"]
	Settings      map[string]any    `json:"settings,omitempty"`
	KeyID         string            `json:"keyId,omitempty"`
	Signature     string            `json:"signature,omitempty"` // Ed25519 over canonical lock.json bytes
}

// LockEntry pins an exact plugin/mod artifact by ID, version, platform, and SHA-256.
type LockEntry struct {
	ID           string   `json:"id"`
	Name         string   `json:"name,omitempty"`
	Version      string   `json:"version"`
	EntryFile    string   `json:"entryFile"` // relative path inside archive, e.g. "plugins/provider.quark.js"
	SHA256       string   `json:"sha256"`
	Platforms    []string `json:"platforms"` // ["windows","android"] or ["windows"]
	Capabilities []string `json:"capabilities,omitempty"`
}

// Lockfile is stored at lock.json inside the .ygpack archive and is signed by Ed25519.
type Lockfile struct {
	LockVersion int         `json:"lockVersion"`
	PackID      string      `json:"packId"`
	PackVersion string      `json:"packVersion"`
	Entries     []LockEntry `json:"entries"`
}

// ExportInput supplies the non-sensitive items to bundle into a .ygpack archive.
type ExportInput struct {
	Manifest   Manifest
	Plugins    []ExportPlugin
	RawConfig  map[string]any // Will be strictly stripped of any credential/cookie/token/secret keys!
	PrivateKey ed25519.PrivateKey
	KeyID      string
}

type ExportPlugin struct {
	ID           string
	Name         string
	Version      string
	Platforms    []string
	Capabilities []string
	Content      []byte
}

// forbiddenSettingKeyParts lists substrings that MUST NEVER be exported into a .ygpack archive.
var forbiddenSettingKeyParts = []string{
	"cookie", "token", "secret", "password", "passwd", "auth", "credential", "session", "apikey", "api_key", "privatekey", "private_key",
}

// StripSensitiveSettings recursively strips any key that could hold credentials, cookies, tokens,
// or account secrets before exporting a .ygpack archive (Guardrail #6).
func StripSensitiveSettings(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		low := strings.ToLower(strings.TrimSpace(k))
		blocked := false
		for _, bad := range forbiddenSettingKeyParts {
			if strings.Contains(low, bad) {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			cleaned := StripSensitiveSettings(sub)
			if len(cleaned) > 0 {
				out[k] = cleaned
			}
			continue
		}
		out[k] = v
	}
	return out
}

// Export builds a standard ZIP .ygpack file with lockfile SHA-256 pins, stripped settings, and
// optional Ed25519 signature over lock.json bytes.
func Export(destPath string, in ExportInput) error {
	if strings.TrimSpace(in.Manifest.ID) == "" || strings.TrimSpace(in.Manifest.Version) == "" {
		return errors.New("modpack: manifest id and version are required")
	}
	manifest := in.Manifest
	manifest.SchemaVersion = 1
	if manifest.CreatedAt == "" {
		manifest.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if len(manifest.Platforms) == 0 {
		manifest.Platforms = []string{"windows", "android"}
	}
	if manifest.TrustTier == "" {
		manifest.TrustTier = TrustCommunity
	}
	manifest.Settings = StripSensitiveSettings(in.RawConfig)

	lock := Lockfile{
		LockVersion: 1,
		PackID:      manifest.ID,
		PackVersion: manifest.Version,
		Entries:     make([]LockEntry, 0, len(in.Plugins)),
	}
	for _, p := range in.Plugins {
		if strings.TrimSpace(p.ID) == "" || len(p.Content) == 0 {
			return fmt.Errorf("modpack: invalid plugin %q", p.ID)
		}
		sum := sha256.Sum256(p.Content)
		plats := p.Platforms
		if len(plats) == 0 {
			plats = []string{"windows", "android"}
		}
		lock.Entries = append(lock.Entries, LockEntry{
			ID:           p.ID,
			Name:         strings.TrimSpace(p.Name),
			Version:      p.Version,
			EntryFile:    "plugins/" + safeFileName(p.ID) + ".js",
			SHA256:       hex.EncodeToString(sum[:]),
			Platforms:    plats,
			Capabilities: p.Capabilities,
		})
	}
	lockBytes, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if len(in.PrivateKey) == ed25519.PrivateKeySize {
		sig := ed25519.Sign(in.PrivateKey, lockBytes)
		manifest.Signature = base64.StdEncoding.EncodeToString(sig)
		manifest.KeyID = in.KeyID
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
	if err := writeZipEntry(zw, "manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := writeZipEntry(zw, "lock.json", lockBytes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	for i, p := range in.Plugins {
		if err := writeZipEntry(zw, lock.Entries[i].EntryFile, p.Content); err != nil {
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
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, destPath)
}

const (
	maxModpackEntryBytes = 8 << 20
	maxModpackTotalBytes = 64 << 20
	maxModpackEntries    = 512
)

// InspectReport describes the verified contents of a .ygpack archive prior to installation.
type InspectReport struct {
	Manifest       Manifest `json:"manifest"`
	Lock           Lockfile `json:"lock"`
	CompatibleIDs  []string `json:"compatibleIds"`
	SkippedIDs     []string `json:"skippedIds"`
	ConfigKeys     []string `json:"configKeys,omitempty"`
	SignatureValid bool     `json:"signatureValid"`
	HasSignature   bool     `json:"hasSignature"`
	TotalBytes     int64    `json:"totalBytes"`
}

func readModpackZip(packPath string) (map[string][]byte, int64, error) {
	zr, err := zip.OpenReader(packPath)
	if err != nil {
		return nil, 0, fmt.Errorf("modpack: open zip: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxModpackEntries {
		return nil, 0, fmt.Errorf("modpack: archive contains too many entries (%d > %d)", len(zr.File), maxModpackEntries)
	}

	files := make(map[string][]byte, len(zr.File))
	var totalBytes int64
	for _, zf := range zr.File {
		if strings.Contains(zf.Name, "..") || strings.HasPrefix(zf.Name, "/") || strings.HasPrefix(zf.Name, "\\") {
			return nil, 0, fmt.Errorf("modpack: unsafe zip entry %q", zf.Name)
		}
		if zf.UncompressedSize64 > maxModpackEntryBytes {
			return nil, 0, fmt.Errorf("modpack: zip entry %q exceeds 8MiB limit", zf.Name)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, 0, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxModpackEntryBytes+1))
		_ = rc.Close()
		if err != nil {
			return nil, 0, err
		}
		if len(data) > maxModpackEntryBytes {
			return nil, 0, fmt.Errorf("modpack: zip entry %q exceeds 8MiB actual uncompressed limit", zf.Name)
		}
		totalBytes += int64(len(data))
		if totalBytes > maxModpackTotalBytes {
			return nil, 0, fmt.Errorf("modpack: archive exceeds 64MiB total uncompressed limit")
		}
		files[zf.Name] = data
	}
	return files, totalBytes, nil
}

// Inspect opens a .ygpack archive, verifies all lockfile SHA-256 digests and optional Ed25519
// signature, and returns a read-only preview report without modifying any files on disk.
func Inspect(packPath, targetPlatform string, pubKey ed25519.PublicKey) (*InspectReport, error) {
	files, totalBytes, err := readModpackZip(packPath)
	if err != nil {
		return nil, err
	}

	manifestBytes, ok := files["manifest.json"]
	if !ok {
		return nil, errors.New("modpack: missing manifest.json")
	}
	lockBytes, ok := files["lock.json"]
	if !ok {
		return nil, errors.New("modpack: missing lock.json")
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return nil, fmt.Errorf("modpack: invalid manifest.json: %w", err)
	}
	var lock Lockfile
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		return nil, fmt.Errorf("modpack: invalid lock.json: %w", err)
	}
	if lock.PackID != manifest.ID || lock.PackVersion != manifest.Version {
		return nil, errors.New("modpack: lockfile pack id/version mismatch with manifest")
	}

	sigValid := false
	hasSig := strings.TrimSpace(manifest.Signature) != ""
	if hasSig && len(pubKey) == ed25519.PublicKeySize {
		sigBytes, err := base64.StdEncoding.DecodeString(manifest.Signature)
		if err != nil || !ed25519.Verify(pubKey, lockBytes, sigBytes) {
			return nil, errors.New("modpack: ed25519 signature verification failed")
		}
		sigValid = true
	}
	// Prevent unsigned/unverified archives from spoofing official/verified trust tiers.
	if !sigValid && (manifest.TrustTier == TrustOfficial || manifest.TrustTier == TrustVerified) {
		if manifest.TrustTier == TrustOfficial {
			return nil, errors.New("modpack: official trustTier requires a valid Ed25519 signature")
		}
		manifest.TrustTier = TrustCommunity
	}

	var compatible, skipped []string
	for _, entry := range lock.Entries {
		data, exists := files[entry.EntryFile]
		if !exists {
			return nil, fmt.Errorf("modpack: locked file %q missing from archive", entry.EntryFile)
		}
		sum := sha256.Sum256(data)
		actual := hex.EncodeToString(sum[:])
		if actual != strings.ToLower(strings.TrimSpace(entry.SHA256)) {
			return nil, fmt.Errorf("modpack: sha256 mismatch for %q", entry.ID)
		}
		if targetPlatform != "" && len(entry.Platforms) > 0 && !containsIgnoreCase(entry.Platforms, targetPlatform) {
			skipped = append(skipped, entry.ID)
			continue
		}
		compatible = append(compatible, entry.ID)
	}

	cfgKeySet := map[string]bool{}
	var cfgKeys []string
	for k := range manifest.Settings {
		if !cfgKeySet[k] {
			cfgKeySet[k] = true
			cfgKeys = append(cfgKeys, k)
		}
	}
	if rawCfg, ok := files["config.json"]; ok && len(rawCfg) > 0 {
		var m map[string]any
		if json.Unmarshal(rawCfg, &m) == nil {
			for k := range m {
				if !cfgKeySet[k] {
					cfgKeySet[k] = true
					cfgKeys = append(cfgKeys, k)
				}
			}
		}
	}

	return &InspectReport{
		Manifest:       manifest,
		Lock:           lock,
		CompatibleIDs:  compatible,
		SkippedIDs:     skipped,
		ConfigKeys:     cfgKeys,
		SignatureValid: sigValid,
		HasSignature:   hasSig,
		TotalBytes:     totalBytes,
	}, nil
}

// InstallResult reports what was installed, skipped (e.g. platform-incompatible), and where the
// pre-install rollback backup lives.
type InstallResult struct {
	Manifest       Manifest `json:"manifest"`
	InstalledIDs   []string `json:"installedIds"`
	SkippedIDs     []string `json:"skippedIds"`
	RollbackDir    string   `json:"rollbackDir"`
	SignatureValid bool     `json:"signatureValid"`
}

// VerifyAndInstall validates signature (when pubKey is provided or required), verifies every lockfile
// SHA-256 pin, takes a pre-install rollback snapshot of targetDir, and atomically installs entries
// matching targetPlatform. Any failure automatically restores targetDir from the rollback snapshot.
func VerifyAndInstall(packPath, targetDir, targetPlatform string, pubKey ed25519.PublicKey, requireSignature bool) (*InstallResult, error) {
	files, _, err := readModpackZip(packPath)
	if err != nil {
		return nil, err
	}

	manifestBytes, ok := files["manifest.json"]
	if !ok {
		return nil, errors.New("modpack: missing manifest.json")
	}
	lockBytes, ok := files["lock.json"]
	if !ok {
		return nil, errors.New("modpack: missing lock.json")
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return nil, fmt.Errorf("modpack: invalid manifest.json: %w", err)
	}
	var lock Lockfile
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		return nil, fmt.Errorf("modpack: invalid lock.json: %w", err)
	}
	if lock.PackID != manifest.ID || lock.PackVersion != manifest.Version {
		return nil, errors.New("modpack: lockfile pack id/version mismatch with manifest")
	}

	// Verify Ed25519 signature over lock.json bytes
	sigValid := false
	if strings.TrimSpace(manifest.Signature) != "" && len(pubKey) == ed25519.PublicKeySize {
		sigBytes, err := base64.StdEncoding.DecodeString(manifest.Signature)
		if err != nil || !ed25519.Verify(pubKey, lockBytes, sigBytes) {
			return nil, errors.New("modpack: ed25519 signature verification failed")
		}
		sigValid = true
	} else if requireSignature {
		return nil, errors.New("modpack: signature required but missing or no trusted public key")
	}
	if !sigValid && (manifest.TrustTier == TrustOfficial || manifest.TrustTier == TrustVerified) {
		if manifest.TrustTier == TrustOfficial && len(pubKey) == ed25519.PublicKeySize {
			return nil, errors.New("modpack: official trustTier requires a valid Ed25519 signature")
		}
		manifest.TrustTier = TrustCommunity
	}

	// Verify ALL lockfile SHA-256 digests before touching targetDir
	type stagedFile struct {
		entry LockEntry
		data  []byte
	}
	var toInstall []stagedFile
	var skipped []string
	for _, entry := range lock.Entries {
		data, exists := files[entry.EntryFile]
		if !exists {
			return nil, fmt.Errorf("modpack: locked file %q missing from archive", entry.EntryFile)
		}
		sum := sha256.Sum256(data)
		actual := hex.EncodeToString(sum[:])
		if actual != strings.ToLower(strings.TrimSpace(entry.SHA256)) {
			return nil, fmt.Errorf("modpack: sha256 mismatch for %q: got %s want %s", entry.ID, actual, entry.SHA256)
		}
		if targetPlatform != "" && len(entry.Platforms) > 0 && !containsIgnoreCase(entry.Platforms, targetPlatform) {
			skipped = append(skipped, entry.ID)
			continue
		}
		toInstall = append(toInstall, stagedFile{entry: entry, data: data})
	}

	// Snapshot existing targetDir before modifying anything (pre-install rollback)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, err
	}
	rollbackDir := filepath.Join(filepath.Dir(targetDir), fmt.Sprintf(".rollback_%s_%d", safeFileName(manifest.ID), time.Now().UnixNano()))
	if err := copyDirContents(targetDir, rollbackDir); err != nil {
		return nil, fmt.Errorf("modpack: create rollback snapshot: %w", err)
	}

	installed := make([]string, 0, len(toInstall))
	for _, item := range toInstall {
		dst := filepath.Join(targetDir, safeFileName(item.entry.ID)+".js")
		if err := os.WriteFile(dst, item.data, 0o644); err != nil {
			_ = restoreDir(rollbackDir, targetDir)
			return nil, fmt.Errorf("modpack: write %q failed (rolled back): %w", item.entry.ID, err)
		}
		installed = append(installed, item.entry.ID)
	}

	return &InstallResult{
		Manifest:       manifest,
		InstalledIDs:   installed,
		SkippedIDs:     skipped,
		RollbackDir:    rollbackDir,
		SignatureValid: sigValid,
	}, nil
}

// Rollback restores targetDir from a previously recorded pre-install rollback snapshot.
func Rollback(rollbackDir, targetDir string) error {
	return restoreDir(rollbackDir, targetDir)
}

func writeZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, bytes.NewReader(data))
	return err
}

func safeFileName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "._")
	if s == "" {
		return "plugin"
	}
	return s
}

func containsIgnoreCase(list []string, target string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func copyDirContents(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func restoreDir(snapshotDir, targetDir string) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	existing, _ := os.ReadDir(targetDir)
	for _, e := range existing {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(targetDir, e.Name()))
		}
	}
	return copyDirContents(snapshotDir, targetDir)
}
