package extkernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// OperationStatus marks the lifecycle of a durable CAS store journal entry.
type OperationStatus string

const (
	OpPending   OperationStatus = "pending"
	OpCommitted OperationStatus = "committed"
	OpRolledBak OperationStatus = "rolled_back"
)

// StoreOperation records an in-flight storage mutation in store_operations.json
// so power loss or disk-full interruptions can be safely recovered on next open.
type StoreOperation struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"` // put | override | gc
	Digest     string          `json:"digest,omitempty"`
	TempPath   string          `json:"tempPath,omitempty"`
	TargetPath string          `json:"targetPath,omitempty"`
	Status     OperationStatus `json:"status"`
	StartedAt  int64           `json:"startedAt"`
	UpdatedAt  int64           `json:"updatedAt"`
	Error      string          `json:"error,omitempty"`
}

type operationJournal struct {
	Version    int              `json:"version"`
	Operations []StoreOperation `json:"operations"`
}

// RecoverReport summarizes what CasStore.Recover repaired after an interruption.
type RecoverReport struct {
	CleanedTempFiles int
	RolledBackOps    int
	QuarantinedBlobs int
}

// CasStore provides content-addressed read-only storage under cas/sha256/<ab>/<sha256>
// and copy-on-write per-instance overrides under overrides/<instanceId>/<relPath>.
//
// Security invariant: shared CAS objects are strictly read-only (0o444) and must never
// be modified in place. Any mutable customization must materialize an independent copy
// via WriteOverride.
type CasStore struct {
	mu            sync.Mutex
	rootDir       string
	casDir        string
	overridesDir  string
	journalPath   string
	failWriteHook func(stage string) error
}

// OpenCasStore initializes the CAS directory layout and automatically recovers
// any interrupted operations recorded in store_operations.json.
func OpenCasStore(rootDir string) (*CasStore, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, errors.New("extkernel: empty cas rootDir")
	}
	s := &CasStore{
		rootDir:      rootDir,
		casDir:       filepath.Join(rootDir, "cas", "sha256"),
		overridesDir: filepath.Join(rootDir, "overrides"),
		journalPath:  filepath.Join(rootDir, "store_operations.json"),
	}
	if err := os.MkdirAll(s.casDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.overridesDir, 0o755); err != nil {
		return nil, err
	}
	if _, err := s.Recover(); err != nil {
		return nil, err
	}
	return s, nil
}

// SetFailWriteHook injects deterministic failures at named stages
// ("after_journal", "after_temp_write", "before_rename", "before_commit")
// for power-loss and disk-full recovery tests.
func (s *CasStore) SetFailWriteHook(fn func(stage string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failWriteHook = fn
}

func (s *CasStore) blobPath(digest string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(digest))
	if len(d) != 64 {
		return "", fmt.Errorf("extkernel: invalid sha256 digest %q", digest)
	}
	if _, err := hex.DecodeString(d); err != nil {
		return "", fmt.Errorf("extkernel: invalid hex digest %q: %w", digest, err)
	}
	return filepath.Join(s.casDir, d[:2], d), nil
}

// BlobPath returns the read-only CAS file path for an existing digest.
func (s *CasStore) BlobPath(digest string) (string, error) {
	p, err := s.blobPath(digest)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	return p, nil
}

// Put stores content in the read-only CAS store using atomic tmp -> fsync -> rename
// guarded by store_operations.json. If the digest already exists and passes hash
// verification, it is deduplicated without rewriting.
func (s *CasStore) Put(content []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])
	target, err := s.blobPath(digest)
	if err != nil {
		return "", err
	}
	if existing, err := os.ReadFile(target); err == nil {
		esum := sha256.Sum256(existing)
		if hex.EncodeToString(esum[:]) == digest {
			_ = enforceReadOnly(target)
			return digest, nil
		}
		_ = os.Chmod(target, 0o644)
		_ = os.Remove(target)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	tmpPath := fmt.Sprintf("%s.%d.tmp", target, time.Now().UnixNano())
	op := StoreOperation{
		ID:         fmt.Sprintf("put-%d", time.Now().UnixNano()),
		Kind:       "put",
		Digest:     digest,
		TempPath:   tmpPath,
		TargetPath: target,
		Status:     OpPending,
		StartedAt:  time.Now().Unix(),
		UpdatedAt:  time.Now().Unix(),
	}
	if err := s.appendOpLocked(op); err != nil {
		return "", err
	}
	if err := s.triggerHookLocked("after_journal"); err != nil {
		return "", err
	}

	if err := writeSyncFile(tmpPath, content, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		_ = s.markOpLocked(op.ID, OpRolledBak, err.Error())
		return "", err
	}
	if err := s.triggerHookLocked("after_temp_write"); err != nil {
		return "", err
	}
	if err := enforceReadOnly(tmpPath); err != nil {
		_ = os.Chmod(tmpPath, 0o644)
		_ = os.Remove(tmpPath)
		_ = s.markOpLocked(op.ID, OpRolledBak, err.Error())
		return "", err
	}
	if err := s.triggerHookLocked("before_rename"); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		if existing, rerr := os.ReadFile(target); rerr == nil {
			esum := sha256.Sum256(existing)
			if hex.EncodeToString(esum[:]) == digest {
				_ = os.Chmod(tmpPath, 0o644)
				_ = os.Remove(tmpPath)
				_ = s.markOpLocked(op.ID, OpCommitted, "")
				return digest, nil
			}
		}
		_ = os.Chmod(tmpPath, 0o644)
		_ = os.Remove(tmpPath)
		_ = s.markOpLocked(op.ID, OpRolledBak, err.Error())
		return "", err
	}
	_ = enforceReadOnly(target)
	if err := s.triggerHookLocked("before_commit"); err != nil {
		return "", err
	}
	if err := s.markOpLocked(op.ID, OpCommitted, ""); err != nil {
		return "", err
	}
	return digest, nil
}

// Get reads and verifies the SHA-256 of a CAS object.
func (s *CasStore) Get(digest string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, err := s.blobPath(digest)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != strings.ToLower(strings.TrimSpace(digest)) {
		return nil, fmt.Errorf("extkernel: cas integrity mismatch for %s (got %s)", digest, actual)
	}
	return data, nil
}

// WriteOverride materializes an independent copy-on-write file under overrides/<instanceId>/<relPath>.
// It never touches the shared CAS object.
func (s *CasStore) WriteOverride(instanceID, relPath string, content []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	safeInst, err := sanitizeSegment(instanceID)
	if err != nil {
		return "", err
	}
	target, err := safeJoinUnder(filepath.Join(s.overridesDir, safeInst), relPath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	tmpPath := fmt.Sprintf("%s.%d.tmp", target, time.Now().UnixNano())
	op := StoreOperation{
		ID:         fmt.Sprintf("ovr-%d", time.Now().UnixNano()),
		Kind:       "override",
		TempPath:   tmpPath,
		TargetPath: target,
		Status:     OpPending,
		StartedAt:  time.Now().Unix(),
		UpdatedAt:  time.Now().Unix(),
	}
	if err := s.appendOpLocked(op); err != nil {
		return "", err
	}
	if err := writeSyncFile(tmpPath, content, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		_ = s.markOpLocked(op.ID, OpRolledBak, err.Error())
		return "", err
	}
	if err := s.triggerHookLocked("before_rename"); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		_ = s.markOpLocked(op.ID, OpRolledBak, err.Error())
		return "", err
	}
	if err := s.markOpLocked(op.ID, OpCommitted, ""); err != nil {
		return "", err
	}
	return target, nil
}

// ReadEffective returns the per-instance override if present; otherwise reads the immutable CAS object.
func (s *CasStore) ReadEffective(instanceID, relPath, fallbackDigest string) ([]byte, bool, error) {
	safeInst, err := sanitizeSegment(instanceID)
	if err != nil {
		return nil, false, err
	}
	overridePath, err := safeJoinUnder(filepath.Join(s.overridesDir, safeInst), relPath)
	if err != nil {
		return nil, false, err
	}
	if data, rerr := os.ReadFile(overridePath); rerr == nil {
		return data, true, nil
	}
	data, err := s.Get(fallbackDigest)
	return data, false, err
}

// Recover replays store_operations.json after an unclean shutdown (power loss / disk full),
// cleans up orphaned .tmp files, verifies any half-committed CAS targets, and compacts the journal.
func (s *CasStore) Recover() (RecoverReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var report RecoverReport
	j := s.loadJournalLocked()
	dirty := false
	for i := range j.Operations {
		op := &j.Operations[i]
		if op.Status != OpPending {
			continue
		}
		dirty = true
		if op.TempPath != "" {
			if _, err := os.Stat(op.TempPath); err == nil {
				_ = os.Chmod(op.TempPath, 0o644)
				if os.Remove(op.TempPath) == nil {
					report.CleanedTempFiles++
				}
			}
		}
		if op.Kind == "put" && op.TargetPath != "" && op.Digest != "" {
			if data, err := os.ReadFile(op.TargetPath); err == nil {
				sum := sha256.Sum256(data)
				if hex.EncodeToString(sum[:]) == op.Digest {
					_ = enforceReadOnly(op.TargetPath)
					op.Status = OpCommitted
					op.UpdatedAt = time.Now().Unix()
					continue
				}
				_ = os.Chmod(op.TargetPath, 0o644)
				_ = os.Remove(op.TargetPath)
				report.QuarantinedBlobs++
			}
		}
		op.Status = OpRolledBak
		op.Error = "recovered after interrupted operation"
		op.UpdatedAt = time.Now().Unix()
		report.RolledBackOps++
	}

	for _, base := range []string{s.casDir, s.overridesDir} {
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(d.Name(), ".tmp") {
				_ = os.Chmod(path, 0o644)
				if os.Remove(path) == nil {
					report.CleanedTempFiles++
				}
			}
			return nil
		})
	}

	if dirty {
		if err := s.saveJournalLocked(j); err != nil {
			return report, err
		}
	}
	return report, nil
}

// VerifyAll verifies SHA-256 and read-only bit of every blob in CAS.
func (s *CasStore) VerifyAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return filepath.WalkDir(s.casDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		if len(name) != 64 {
			return fmt.Errorf("extkernel: unexpected file in cas: %s", path)
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != name {
			return fmt.Errorf("extkernel: corrupt cas blob %s", name)
		}
		fi, serr := os.Stat(path)
		if serr != nil {
			return serr
		}
		if fi.Mode().Perm()&0o222 != 0 {
			return fmt.Errorf("extkernel: cas blob %s is unexpectedly writable (mode %o)", name, fi.Mode().Perm())
		}
		return nil
	})
}

// GC deletes CAS objects whose digest is not present in liveDigests.
func (s *CasStore) GC(liveDigests map[string]bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	err := filepath.WalkDir(s.casDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		digest := strings.ToLower(d.Name())
		if liveDigests[digest] {
			return nil
		}
		_ = os.Chmod(path, 0o644)
		if rerr := os.Remove(path); rerr == nil {
			removed++
		}
		return nil
	})
	return removed, err
}

func (s *CasStore) triggerHookLocked(stage string) error {
	if s.failWriteHook == nil {
		return nil
	}
	return s.failWriteHook(stage)
}

func (s *CasStore) loadJournalLocked() operationJournal {
	raw, err := os.ReadFile(s.journalPath)
	if err != nil || len(raw) == 0 {
		return operationJournal{Version: 1}
	}
	var j operationJournal
	if err := json.Unmarshal(raw, &j); err != nil {
		return operationJournal{Version: 1}
	}
	if j.Version == 0 {
		j.Version = 1
	}
	return j
}

func (s *CasStore) saveJournalLocked(j operationJournal) error {
	if len(j.Operations) > 128 {
		j.Operations = j.Operations[len(j.Operations)-128:]
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", s.journalPath, time.Now().UnixNano())
	if err := writeSyncFile(tmp, raw, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.journalPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *CasStore) appendOpLocked(op StoreOperation) error {
	j := s.loadJournalLocked()
	j.Operations = append(j.Operations, op)
	return s.saveJournalLocked(j)
}

func (s *CasStore) markOpLocked(id string, status OperationStatus, errMsg string) error {
	j := s.loadJournalLocked()
	for i := range j.Operations {
		if j.Operations[i].ID == id {
			j.Operations[i].Status = status
			j.Operations[i].Error = errMsg
			j.Operations[i].UpdatedAt = time.Now().Unix()
			break
		}
	}
	return s.saveJournalLocked(j)
}

func writeSyncFile(path string, content []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if len(content) > 0 {
		if _, err := f.Write(content); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func enforceReadOnly(path string) error {
	return os.Chmod(path, 0o444)
}

func sanitizeSegment(seg string) (string, error) {
	s := strings.TrimSpace(seg)
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `/\:*?"<>|`) {
		return "", fmt.Errorf("extkernel: invalid path segment %q", seg)
	}
	return s, nil
}

func safeJoinUnder(baseDir, relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" {
		return "", errors.New("extkernel: empty relative path")
	}
	cleanBase := filepath.Clean(baseDir)
	joined := filepath.Clean(filepath.Join(cleanBase, relPath))
	rel, err := filepath.Rel(cleanBase, joined)
	if err != nil {
		return "", err
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("extkernel: path %q escapes base %q", relPath, baseDir)
	}
	return joined, nil
}
