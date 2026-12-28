package relay

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// PairedDevice represents an authorized peer device (e.g. user's Android phone).
type PairedDevice struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Token      string `json:"token"`
	PairedAt   int64  `json:"pairedAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
}

// PairChallenge is an ephemeral QR pairing challenge valid for 5 minutes.
type PairChallenge struct {
	Code      string `json:"code"`
	ExpiresAt int64  `json:"expiresAt"`
	HostName  string `json:"hostName"`
}

// DeliveryReceipt tracks one cross-device pushed task/collection item and enables on-demand LAN fetch.
type DeliveryReceipt struct {
	DeliveryID string `json:"deliveryId"`
	DeviceID   string `json:"deviceId"`
	Title      string `json:"title,omitempty"`
	FileName   string `json:"fileName,omitempty"`
	Status     string `json:"status"` // queued / downloading / completed / failed / cancelled
	Progress   int    `json:"progress"`
	TotalBytes int64  `json:"totalBytes,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	LocalPath  string `json:"-"` // Never exposed over JSON; only used server-side for authorized fetch
	FetchReady bool   `json:"fetchReady"`
	Error      string `json:"error,omitempty"`
	UpdatedAt  int64  `json:"updatedAt"`
}

// PairingManager manages device pairing, revocation, delivery idempotency, receipts, and LAN fetch.
type PairingManager struct {
	mu        sync.Mutex
	storePath string
	devices   map[string]PairedDevice
	challenge *PairChallenge
	receipts  map[string]DeliveryReceipt
}

func OpenPairingManager(dataDir string) *PairingManager {
	pm := &PairingManager{
		devices:  map[string]PairedDevice{},
		receipts: map[string]DeliveryReceipt{},
	}
	if dataDir != "" {
		pm.storePath = filepath.Join(dataDir, "paired_devices.json")
		if raw, err := os.ReadFile(pm.storePath); err == nil && len(raw) > 0 {
			var list []PairedDevice
			if json.Unmarshal(raw, &list) == nil {
				for _, d := range list {
					if d.ID != "" && d.Token != "" {
						pm.devices[d.ID] = d
					}
				}
			}
		}
	}
	return pm
}

func (pm *PairingManager) saveLocked() {
	if pm.storePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(pm.storePath), 0o755)
	list := make([]PairedDevice, 0, len(pm.devices))
	for _, d := range pm.devices {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].PairedAt < list[j].PairedAt })
	raw, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(pm.storePath, raw, 0o600)
}

func (pm *PairingManager) GenerateChallenge(hostName string) PairChallenge {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	num := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) % 1_000_000
	ch := PairChallenge{
		Code:      fmt.Sprintf("%06d", num),
		ExpiresAt: time.Now().Add(5 * time.Minute).Unix(),
		HostName:  hostName,
	}
	pm.mu.Lock()
	pm.challenge = &ch
	pm.mu.Unlock()
	return ch
}

func (pm *PairingManager) CompletePair(code, peerID, peerName string) (PairedDevice, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.challenge == nil || time.Now().Unix() > pm.challenge.ExpiresAt {
		return PairedDevice{}, errors.New("pairing challenge expired or missing")
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(pm.challenge.Code)) != 1 {
		return PairedDevice{}, errors.New("invalid pairing code")
	}
	if strings.TrimSpace(peerID) == "" {
		peerID = "dev_" + randomHex(6)
	}
	if strings.TrimSpace(peerName) == "" {
		peerName = "移动设备"
	}
	now := time.Now().Unix()
	dev := PairedDevice{
		ID:         peerID,
		Name:       strings.TrimSpace(peerName),
		Token:      randomHex(32),
		PairedAt:   now,
		LastSeenAt: now,
	}
	pm.devices[dev.ID] = dev
	pm.challenge = nil // single-use challenge
	pm.saveLocked()
	return dev, nil
}

func (pm *PairingManager) Authenticate(token string) (PairedDevice, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return PairedDevice{}, false
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	for id, dev := range pm.devices {
		if subtle.ConstantTimeCompare([]byte(token), []byte(dev.Token)) == 1 {
			dev.LastSeenAt = time.Now().Unix()
			pm.devices[id] = dev
			return dev, true
		}
	}
	return PairedDevice{}, false
}

func (pm *PairingManager) ListDevices() []PairedDevice {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	out := make([]PairedDevice, 0, len(pm.devices))
	for _, d := range pm.devices {
		d.Token = "" // never leak secret token in list views
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PairedAt < out[j].PairedAt })
	return out
}

func (pm *PairingManager) RenameDevice(id, newName string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	d, ok := pm.devices[id]
	if !ok {
		return fmt.Errorf("device %q not found", id)
	}
	d.Name = strings.TrimSpace(newName)
	pm.devices[id] = d
	pm.saveLocked()
	return nil
}

func (pm *PairingManager) RevokeDevice(id string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if _, ok := pm.devices[id]; !ok {
		return fmt.Errorf("device %q not found", id)
	}
	delete(pm.devices, id)
	pm.saveLocked()
	return nil
}

// RegisterDelivery records a unique deliveryId; returns duplicate=true if already received (idempotent dedup).
func (pm *PairingManager) RegisterDelivery(deliveryID, deviceID, title, fileName string) (duplicate bool) {
	deliveryID = strings.TrimSpace(deliveryID)
	if deliveryID == "" {
		return false
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if _, exists := pm.receipts[deliveryID]; exists {
		return true
	}
	pm.receipts[deliveryID] = DeliveryReceipt{
		DeliveryID: deliveryID,
		DeviceID:   deviceID,
		Title:      title,
		FileName:   fileName,
		Status:     "queued",
		UpdatedAt:  time.Now().Unix(),
	}
	return false
}

func (pm *PairingManager) UpdateReceipt(deliveryID, status string, progress int, totalBytes int64, localPath, errMsg string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	r, ok := pm.receipts[deliveryID]
	if !ok {
		r = DeliveryReceipt{DeliveryID: deliveryID}
	}
	r.Status = status
	r.Progress = progress
	r.TotalBytes = totalBytes
	r.Error = errMsg
	if localPath != "" {
		r.LocalPath = filepath.Clean(localPath)
		if st, err := os.Stat(r.LocalPath); err == nil && !st.IsDir() {
			r.FetchReady = status == "completed"
			if r.FileName == "" {
				r.FileName = filepath.Base(r.LocalPath)
			}
			if r.FetchReady && r.SHA256 == "" {
				r.SHA256 = fileSHA256(r.LocalPath)
			}
		}
	}
	r.UpdatedAt = time.Now().Unix()
	pm.receipts[deliveryID] = r
}

func (pm *PairingManager) GetReceipt(deliveryID string) (DeliveryReceipt, bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	r, ok := pm.receipts[deliveryID]
	return r, ok
}

func (pm *PairingManager) ListReceipts(deviceID string) []DeliveryReceipt {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	var out []DeliveryReceipt
	for _, r := range pm.receipts {
		if deviceID == "" || r.DeviceID == deviceID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// ServeFetch streams a completed, receipt-registered file over LAN using standard http.ServeFile
// (supporting HTTP Range resume) after authenticating the paired device token.
func (pm *PairingManager) ServeFetch(w http.ResponseWriter, r *http.Request) {
	dev, ok := pm.Authenticate(extractHeaderToken(r))
	if !ok {
		http.Error(w, "unauthorized device", http.StatusUnauthorized)
		return
	}
	deliveryID := strings.TrimSpace(r.URL.Query().Get("deliveryId"))
	rec, found := pm.GetReceipt(deliveryID)
	if !found || !rec.FetchReady || rec.LocalPath == "" {
		http.Error(w, "file not ready for fetch", http.StatusNotFound)
		return
	}
	if rec.DeviceID != "" && rec.DeviceID != dev.ID {
		http.Error(w, "delivery owned by another device", http.StatusForbidden)
		return
	}
	if rec.SHA256 != "" {
		w.Header().Set("X-YunGet-SHA256", rec.SHA256)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(rec.LocalPath)))
	http.ServeFile(w, r, rec.LocalPath)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func fileSHA256(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
