package nasd

import (
	"crypto/rand"
	"crypto/sha256"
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

const (
	TaskStateQueued            = "queued"
	TaskStateScheduled         = "scheduled"
	TaskStatePausedVolumeError = "paused_volume_error"
	TaskStateCompleted         = "completed"
	TaskStateCancelled         = "cancelled"
)

// PairedDevice represents a paired remote client whose token is stored encrypted with AES-256-GCM.
type PairedDevice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TokenHash  string `json:"tokenHash"` // SHA-256 for constant-time lookup
	TokenEnc   string `json:"tokenEnc"`  // AES-256-GCM encrypted token
	CreatedAt  int64  `json:"createdAt"`
	Revoked    bool   `json:"revoked"`
	RevokedAt  int64  `json:"revokedAt,omitempty"`
	LastSeenAt int64  `json:"lastSeenAt,omitempty"`
}

// StoredCredential stores an encrypted platform credential at rest.
type StoredCredential struct {
	ID        string `json:"id"`
	Platform  string `json:"platform"`
	Label     string `json:"label"`
	SecretEnc string `json:"secretEnc"`
	UpdatedAt int64  `json:"updatedAt"`
}

// QueueTask is a persisted daemon download task.
type QueueTask struct {
	ID           string `json:"id"`
	DeliveryID   string `json:"deliveryId"`
	URL          string `json:"url"`
	FileName     string `json:"fileName"`
	TargetVolume string `json:"targetVolume"`
	State        string `json:"state"`
	Error        string `json:"error,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// DeliveryReceipt ensures idempotent submission receipts per deliveryId.
type DeliveryReceipt struct {
	DeliveryID string `json:"deliveryId"`
	TaskID     string `json:"taskId"`
	State      string `json:"state"`
	Error      string `json:"error,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
}

// ScheduleWindow controls optional night/scheduled queue activation.
type ScheduleWindow struct {
	Enabled   bool `json:"enabled"`
	StartHour int  `json:"startHour"` // inclusive, 0..23
	EndHour   int  `json:"endHour"`   // exclusive, 0..23 (supports wrapping across midnight, e.g. 23 -> 7)
}

// InWindow reports whether t falls inside the allowed queue window.
// When disabled, always returns true.
func (w ScheduleWindow) InWindow(t time.Time) bool {
	if !w.Enabled {
		return true
	}
	h := t.Hour()
	start := ((w.StartHour % 24) + 24) % 24
	end := ((w.EndHour % 24) + 24) % 24
	if start == end {
		return true
	}
	if start < end {
		return h >= start && h < end
	}
	return h >= start || h < end
}

// State is the on-disk persisted daemon state.
type State struct {
	SchemaVersion int                         `json:"schemaVersion"`
	Devices       map[string]*PairedDevice    `json:"devices"`
	Credentials   map[string]*StoredCredential `json:"credentials"`
	Tasks         []*QueueTask                `json:"tasks"`
	Receipts      map[string]*DeliveryReceipt `json:"receipts"`
	Schedule      ScheduleWindow              `json:"schedule"`
}

func defaultState() *State {
	return &State{
		SchemaVersion: 1,
		Devices:       map[string]*PairedDevice{},
		Credentials:   map[string]*StoredCredential{},
		Tasks:         []*QueueTask{},
		Receipts:      map[string]*DeliveryReceipt{},
	}
}

func stateFilePath(dataDir string) string {
	return filepath.Join(dataDir, "yungetd_state.json")
}

func loadState(dataDir string) (*State, error) {
	p := stateFilePath(dataDir)
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return defaultState(), nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("nasd: corrupt state file %q: %w", p, err)
	}
	if st.Devices == nil {
		st.Devices = map[string]*PairedDevice{}
	}
	if st.Credentials == nil {
		st.Credentials = map[string]*StoredCredential{}
	}
	if st.Receipts == nil {
		st.Receipts = map[string]*DeliveryReceipt{}
	}
	return &st, nil
}

func saveStateAtomic(dataDir string, st *State) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	target := stateFilePath(dataDir)
	tmp := target + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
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
	return os.Rename(tmp, target)
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(tok)))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckVolumeWritable verifies that targetVolume exists, is a directory, and is writable.
// It NEVER creates fallback paths on system root or temp directories.
func CheckVolumeWritable(targetVolume string) error {
	vol := strings.TrimSpace(targetVolume)
	if vol == "" {
		return errors.New("未配置目标存储卷（拒绝回退至系统根盘）")
	}
	info, err := os.Stat(vol)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("目标存储卷不存在或已离线：%s（拒绝回退至系统根盘）", vol)
		}
		return fmt.Errorf("目标存储卷不可访问：%s: %w", vol, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("目标存储卷不是有效目录：%s", vol)
	}
	probeName := fmt.Sprintf(".yungetd_probe_%d", time.Now().UnixNano())
	probePath := filepath.Join(vol, probeName)
	f, err := os.OpenFile(probePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("目标存储卷只读或不可写：%s（拒绝回退至系统根盘）: %w", vol, err)
	}
	_, werr := f.Write([]byte("ok"))
	_ = f.Close()
	_ = os.Remove(probePath)
	if werr != nil {
		return fmt.Errorf("目标存储卷写入探测失败：%s: %w", vol, werr)
	}
	return nil
}
