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
	Code            string `json:"code"`
	ExpiresAt       int64  `json:"expiresAt"`
	HostName        string `json:"hostName"`
	CertFingerprint string `json:"certFingerprint,omitempty"`
	LANURL          string `json:"lanUrl,omitempty"`
	failedAttempts  int
}

const (
	maxPairingFailedAttempts = 5
	maxPersistedReceipts     = 500
)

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
	LocalPath  string `json:"-"` // Never exposed over HTTP JSON; stored internally for restart-safe LAN fetch
	FetchReady bool   `json:"fetchReady"`
	Error      string `json:"error,omitempty"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type persistedReceipt struct {
	DeliveryReceipt
	StoredLocalPath string `json:"localPath,omitempty"`
}

// PairingManager manages device pairing, revocation, delivery idempotency, persistent receipts,
// encrypted token storage, and LAN fetch.
type PairingManager struct {
	mu              sync.Mutex
	storePath       string
	receiptPath     string
	certFingerprint string
	lanURL          string
	encryptFn       func(plain, aad string) (string, error)
	decryptFn       func(stored, aad string) (string, error)
	devices         map[string]PairedDevice
	challenge       *PairChallenge
	receipts        map[string]DeliveryReceipt
}

const pairingTokenAAD = "relay:paired_device_token"

func OpenPairingManager(dataDir string) *PairingManager {
	return OpenPairingManagerWithCipher(dataDir, nil, nil)
}

// OpenPairingManagerWithCipher opens paired devices & receipts stores with optional at-rest token encryption.
func OpenPairingManagerWithCipher(
	dataDir string,
	encryptFn func(plain, aad string) (string, error),
	decryptFn func(stored, aad string) (string, error),
) *PairingManager {
	pm := &PairingManager{
		encryptFn: encryptFn,
		decryptFn: decryptFn,
		devices:   map[string]PairedDevice{},
		receipts:  map[string]DeliveryReceipt{},
	}
	if dataDir != "" {
		pm.storePath = filepath.Join(dataDir, "paired_devices.json")
		pm.receiptPath = filepath.Join(dataDir, "relay_receipts.json")
		pm.loadDevicesLocked()
		pm.loadReceiptsLocked()
	}
	return pm
}

// SetCipher attaches at-rest encryption/decryption hooks and transparently re-encrypts any
// previously loaded plaintext device tokens.
func (pm *PairingManager) SetCipher(
	encryptFn func(plain, aad string) (string, error),
	decryptFn func(stored, aad string) (string, error),
) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.encryptFn = encryptFn
	pm.decryptFn = decryptFn
	if pm.storePath != "" {
		// Re-read in case encrypted records were on disk before cipher was attached, then persist encrypted.
		pm.loadDevicesLocked()
		if len(pm.devices) > 0 && pm.encryptFn != nil {
			pm.saveLocked()
		}
	}
}

// SetTLSInfo attaches the LAN HTTPS URL and leaf certificate SHA-256 fingerprint so generated
// pairing challenges include certificate pinning metadata.
func (pm *PairingManager) SetTLSInfo(lanURL, certFingerprint string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.lanURL = strings.TrimSpace(lanURL)
	pm.certFingerprint = strings.TrimSpace(certFingerprint)
}

func (pm *PairingManager) loadDevicesLocked() {
	if pm.storePath == "" {
		return
	}
	raw, err := os.ReadFile(pm.storePath)
	if err != nil || len(raw) == 0 {
		return
	}
	var list []PairedDevice
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	needsReencrypt := false
	for _, d := range list {
		if d.ID == "" || d.Token == "" {
			continue
		}
		tok := d.Token
		if pm.decryptFn != nil && strings.HasPrefix(tok, "ygm:v1:") {
			dec, derr := pm.decryptFn(tok, pairingTokenAAD+":"+d.ID)
			if derr != nil || dec == "" {
				continue
			}
			tok = dec
		} else if pm.encryptFn != nil && !strings.HasPrefix(tok, "ygm:v1:") {
			needsReencrypt = true
		}
		d.Token = tok
		pm.devices[d.ID] = d
	}
	if needsReencrypt && pm.encryptFn != nil {
		pm.saveLocked()
	}
}

func (pm *PairingManager) loadReceiptsLocked() {
	if pm.receiptPath == "" {
		return
	}
	raw, err := os.ReadFile(pm.receiptPath)
	if err != nil || len(raw) == 0 {
		return
	}
	var list []persistedReceipt
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	for _, pr := range list {
		if pr.DeliveryID == "" {
			continue
		}
		r := pr.DeliveryReceipt
		r.LocalPath = pr.StoredLocalPath
		if r.FetchReady && r.LocalPath != "" {
			if st, serr := os.Stat(r.LocalPath); serr != nil || st.IsDir() {
				r.FetchReady = false
			}
		}
		pm.receipts[r.DeliveryID] = r
	}
}

func (pm *PairingManager) saveLocked() {
	if pm.storePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(pm.storePath), 0o755)
	list := make([]PairedDevice, 0, len(pm.devices))
	for _, d := range pm.devices {
		stored := d
		if pm.encryptFn != nil && stored.Token != "" && !strings.HasPrefix(stored.Token, "ygm:v1:") {
			enc, err := pm.encryptFn(stored.Token, pairingTokenAAD+":"+stored.ID)
			if err != nil || enc == "" {
				// Fail-closed: never silently downgrade and persist plaintext device tokens to disk.
				return
			}
			stored.Token = enc
		}
		list = append(list, stored)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].PairedAt < list[j].PairedAt })
	raw, _ := json.MarshalIndent(list, "", "  ")
	tmp := fmt.Sprintf("%s.%d.tmp", pm.storePath, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		if os.Rename(tmp, pm.storePath) != nil {
			_ = os.WriteFile(pm.storePath, raw, 0o600)
			_ = os.Remove(tmp)
		}
	}
}

func (pm *PairingManager) saveReceiptsLocked() {
	if pm.receiptPath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(pm.receiptPath), 0o755)
	list := make([]persistedReceipt, 0, len(pm.receipts))
	for _, r := range pm.receipts {
		list = append(list, persistedReceipt{
			DeliveryReceipt: r,
			StoredLocalPath: r.LocalPath,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
	if len(list) > maxPersistedReceipts {
		for _, drop := range list[maxPersistedReceipts:] {
			delete(pm.receipts, drop.DeliveryID)
		}
		list = list[:maxPersistedReceipts]
	}
	raw, _ := json.MarshalIndent(list, "", "  ")
	tmp := fmt.Sprintf("%s.%d.tmp", pm.receiptPath, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		if os.Rename(tmp, pm.receiptPath) != nil {
			_ = os.WriteFile(pm.receiptPath, raw, 0o600)
			_ = os.Remove(tmp)
		}
	}
}

func (pm *PairingManager) GenerateChallenge(hostName string) PairChallenge {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	num := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) % 1_000_000
	pm.mu.Lock()
	ch := PairChallenge{
		Code:            fmt.Sprintf("%06d", num),
		ExpiresAt:       time.Now().Add(5 * time.Minute).Unix(),
		HostName:        hostName,
		CertFingerprint: pm.certFingerprint,
		LANURL:          pm.lanURL,
	}
	pm.challenge = &ch
	pm.mu.Unlock()
	return ch
}

func (pm *PairingManager) CompletePair(code, peerID, peerName string) (PairedDevice, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.challenge == nil || time.Now().Unix() > pm.challenge.ExpiresAt {
		pm.challenge = nil
		return PairedDevice{}, errors.New("pairing challenge expired or missing")
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(pm.challenge.Code)) != 1 {
		pm.challenge.failedAttempts++
		if pm.challenge.failedAttempts >= maxPairingFailedAttempts {
			pm.challenge = nil
			return PairedDevice{}, errors.New("too many failed pairing attempts; challenge invalidated")
		}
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
	pm.saveReceiptsLocked()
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
	pm.saveReceiptsLocked()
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
	out := make([]DeliveryReceipt, 0, len(pm.receipts))
	for _, r := range pm.receipts {
		if deviceID == "" || r.DeviceID == deviceID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// RegisterLocalFileForFetch registers a readable local file so a paired device can pull it over LAN
// (with HTTP Range resume and SHA-256 integrity header) using its authenticated device token.
func (pm *PairingManager) RegisterLocalFileForFetch(deviceID, localPath string) (DeliveryReceipt, error) {
	clean := filepath.Clean(strings.TrimSpace(localPath))
	if clean == "" {
		return DeliveryReceipt{}, errors.New("文件路径为空")
	}
	st, err := os.Stat(clean)
	if err != nil {
		return DeliveryReceipt{}, fmt.Errorf("读取文件失败: %w", err)
	}
	if st.IsDir() {
		return DeliveryReceipt{}, errors.New("暂不支持直接发送文件夹，请先压缩后发送")
	}
	digest := fileSHA256(clean)
	if digest == "" {
		return DeliveryReceipt{}, errors.New("计算文件校验和失败")
	}
	did := "pc-" + randomHex(8)
	rec := DeliveryReceipt{
		DeliveryID: did,
		DeviceID:   strings.TrimSpace(deviceID),
		Title:      "来自电脑：" + filepath.Base(clean),
		FileName:   filepath.Base(clean),
		Status:     "completed",
		Progress:   100,
		TotalBytes: st.Size(),
		SHA256:     digest,
		LocalPath:  clean,
		FetchReady: true,
		UpdatedAt:  time.Now().Unix(),
	}
	pm.mu.Lock()
	pm.receipts[did] = rec
	pm.saveReceiptsLocked()
	pm.mu.Unlock()
	return rec, nil
}

// RecordIncomingUpload persists a completed LAN file upload received from a paired mobile device.
func (pm *PairingManager) RecordIncomingUpload(deliveryID, deviceID, fileName, localPath, shaHex string, size int64) DeliveryReceipt {
	did := strings.TrimSpace(deliveryID)
	if did == "" {
		did = "up-" + randomHex(8)
	}
	rec := DeliveryReceipt{
		DeliveryID: did,
		DeviceID:   strings.TrimSpace(deviceID),
		Title:      "来自手机：" + fileName,
		FileName:   fileName,
		Status:     "completed",
		Progress:   100,
		TotalBytes: size,
		SHA256:     strings.ToLower(strings.TrimSpace(shaHex)),
		LocalPath:  filepath.Clean(localPath),
		FetchReady: false,
		UpdatedAt:  time.Now().Unix(),
	}
	pm.mu.Lock()
	pm.receipts[did] = rec
	pm.saveReceiptsLocked()
	pm.mu.Unlock()
	return rec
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
	if rec.DeviceID == "" || rec.DeviceID != dev.ID {
		http.Error(w, "delivery not owned by this device", http.StatusForbidden)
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
