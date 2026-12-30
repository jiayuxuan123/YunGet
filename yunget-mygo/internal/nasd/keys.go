package nasd

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	EnvMasterKey     = "YUNGET_MASTER_KEY"
	EnvMasterKeyFile = "YUNGET_MASTER_KEY_FILE"
)

// KeyConfig specifies how the headless daemon locates its 32-byte AES-256-GCM master key.
// ZERO desktop keyring dependencies are used.
type KeyConfig struct {
	EnvKey       string // optional override (defaults to os.Getenv(EnvMasterKey))
	KeyFilePath  string // optional Docker secret / local file path (defaults to EnvMasterKeyFile)
	DataDir      string // fallback location for auto-generated 0600 master.key
	AutoGenerate bool   // create master.key (0600) in DataDir when none supplied
}

// MasterKey wraps a 32-byte AES-256-GCM key loaded from headless storage.
type MasterKey struct {
	key    [32]byte
	source string
}

func (m *MasterKey) Source() string { return m.source }

// LoadMasterKey resolves the daemon master key without any OS desktop keyring:
// 1. YUNGET_MASTER_KEY env (hex, base64, or passphrase hashed via SHA-256)
// 2. YUNGET_MASTER_KEY_FILE / Docker secret file (enforcing 0600 on Unix)
// 3. Local <dataDir>/master.key (enforcing 0600 on Unix; auto-generated with 0600 if AutoGenerate)
func LoadMasterKey(cfg KeyConfig) (*MasterKey, error) {
	envVal := strings.TrimSpace(cfg.EnvKey)
	if envVal == "" {
		envVal = strings.TrimSpace(os.Getenv(EnvMasterKey))
	}
	if envVal != "" {
		k, err := decodeOrDeriveKey(envVal)
		if err != nil {
			return nil, fmt.Errorf("nasd: invalid %s: %w", EnvMasterKey, err)
		}
		return &MasterKey{key: k, source: "env:" + EnvMasterKey}, nil
	}

	filePath := strings.TrimSpace(cfg.KeyFilePath)
	if filePath == "" {
		filePath = strings.TrimSpace(os.Getenv(EnvMasterKeyFile))
	}
	if filePath != "" {
		k, err := readMasterKeyFile(filePath, true)
		if err != nil {
			return nil, err
		}
		return &MasterKey{key: k, source: "file:" + filePath}, nil
	}

	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("nasd: no master key configured (set YUNGET_MASTER_KEY, YUNGET_MASTER_KEY_FILE, or DataDir)")
	}
	localPath := filepath.Join(cfg.DataDir, "master.key")
	if _, err := os.Stat(localPath); err == nil {
		k, rerr := readMasterKeyFile(localPath, true)
		if rerr != nil {
			return nil, rerr
		}
		return &MasterKey{key: k, source: "local:" + localPath}, nil
	}
	if !cfg.AutoGenerate {
		return nil, fmt.Errorf("nasd: master key file %q not found", localPath)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	var raw [32]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err != nil {
		return nil, err
	}
	encoded := hex.EncodeToString(raw[:]) + "\n"
	tmp := localPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(encoded), 0o600); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmp, 0o600); err != nil && runtime.GOOS != "windows" {
		_ = os.Remove(tmp)
		return nil, err
	}
	if err := os.Rename(tmp, localPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &MasterKey{key: raw, source: "generated:" + localPath}, nil
}

// ValidateKeyFilePermissions verifies that a master key file does not grant group/other permissions on Unix.
func ValidateKeyFilePermissions(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	return checkUnixPermMode(info.Mode().Perm(), path)
}

func checkUnixPermMode(perm os.FileMode, path string) error {
	if perm&0o077 != 0 {
		return fmt.Errorf("nasd: insecure master key file permissions %04o on %q (require 0600 or stricter)", perm, path)
	}
	return nil
}

func readMasterKeyFile(path string, enforcePerm bool) ([32]byte, error) {
	var zero [32]byte
	if enforcePerm {
		if err := ValidateKeyFilePermissions(path); err != nil {
			return zero, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return zero, fmt.Errorf("nasd: read master key file %q: %w", path, err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return zero, fmt.Errorf("nasd: master key file %q is empty", path)
	}
	return decodeOrDeriveKey(trimmed)
}

func decodeOrDeriveKey(raw string) ([32]byte, error) {
	var out [32]byte
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			copy(out[:], b)
			return out, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		copy(out[:], b)
		return out, nil
	}
	sum := sha256.Sum256([]byte(raw))
	return sum, nil
}

// Seal encrypts plaintext with AES-256-GCM bound to aad (e.g. "device:<id>" or "cred:<id>").
func (m *MasterKey) Seal(plaintext []byte, aad string) (string, error) {
	block, err := aes.NewCipher(m.key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, plaintext, []byte(aad))
	return "v1:" + base64.StdEncoding.EncodeToString(ct), nil
}

// Open decrypts a ciphertext produced by Seal and verifies its GCM tag & aad.
func (m *MasterKey) Open(encoded string, aad string) ([]byte, error) {
	if !strings.HasPrefix(encoded, "v1:") {
		return nil, errors.New("nasd: invalid ciphertext prefix")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, "v1:"))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(m.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("nasd: truncated ciphertext")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, []byte(aad))
}
