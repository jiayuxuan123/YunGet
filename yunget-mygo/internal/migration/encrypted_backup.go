package migration

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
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

const (
	BackupFormatDPAPI     = "dpapi-v1"
	BackupFormatAES256GCM = "aes256gcm-v1"
)

// EncryptedBackupEnvelope stores encrypted sensitive legacy data with SHA-256 verification.
type EncryptedBackupEnvelope struct {
	Format          string `json:"format"`
	Scope           string `json:"scope"`
	CreatedAt       string `json:"createdAt"`
	CiphertextB64   string `json:"ciphertextB64"`
	NonceB64        string `json:"nonceB64,omitempty"`
	PlaintextSHA256 string `json:"plaintextSha256"`
}

// CreateEncryptedBackup encrypts plaintext using AES-256-GCM (when key32 is provided)
// or OS-native DPAPI on Windows (when key32 is nil), writes atomically, and marks read-only (0o444).
func CreateEncryptedBackup(backupPath, scope string, plaintext, key32 []byte) (*EncryptedBackupEnvelope, error) {
	if strings.TrimSpace(backupPath) == "" {
		return nil, errors.New("migration: empty backupPath")
	}
	psum := sha256.Sum256(plaintext)
	env := &EncryptedBackupEnvelope{
		Scope:           strings.TrimSpace(scope),
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
		PlaintextSHA256: hex.EncodeToString(psum[:]),
	}

	if len(key32) > 0 {
		if len(key32) != 32 {
			return nil, errors.New("migration: AES-256-GCM key must be 32 bytes")
		}
		block, err := aes.NewCipher(key32)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		nonce := make([]byte, gcm.NonceSize())
		if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
			return nil, err
		}
		ct := gcm.Seal(nil, nonce, plaintext, []byte(env.Scope))
		env.Format = BackupFormatAES256GCM
		env.NonceB64 = base64.StdEncoding.EncodeToString(nonce)
		env.CiphertextB64 = base64.StdEncoding.EncodeToString(ct)
	} else {
		ct, err := protectOS(plaintext)
		if err != nil {
			return nil, fmt.Errorf("migration: OS backup protection failed: %w", err)
		}
		env.Format = BackupFormatDPAPI
		env.CiphertextB64 = base64.StdEncoding.EncodeToString(ct)
	}

	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(backupPath), 0o755); err != nil {
		return nil, err
	}
	tmp := backupPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, backupPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	_ = os.Chmod(backupPath, 0o444)
	return env, nil
}

// RestoreEncryptedBackup decrypts and verifies SHA-256 integrity of an encrypted backup file.
func RestoreEncryptedBackup(backupPath string, key32 []byte) ([]byte, *EncryptedBackupEnvelope, error) {
	raw, err := os.ReadFile(backupPath)
	if err != nil {
		return nil, nil, err
	}
	var env EncryptedBackupEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil, fmt.Errorf("migration: parse backup envelope: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(env.CiphertextB64)
	if err != nil {
		return nil, nil, fmt.Errorf("migration: decode ciphertext: %w", err)
	}
	var pt []byte
	switch env.Format {
	case BackupFormatAES256GCM:
		if len(key32) != 32 {
			return nil, nil, errors.New("migration: AES-256-GCM key required to restore backup")
		}
		nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
		if err != nil {
			return nil, nil, err
		}
		block, err := aes.NewCipher(key32)
		if err != nil {
			return nil, nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, nil, err
		}
		pt, err = gcm.Open(nil, nonce, ct, []byte(env.Scope))
		if err != nil {
			return nil, nil, fmt.Errorf("migration: decrypt backup failed: %w", err)
		}
	case BackupFormatDPAPI:
		pt, err = unprotectOS(ct)
		if err != nil {
			return nil, nil, fmt.Errorf("migration: OS unprotect backup failed: %w", err)
		}
	default:
		return nil, nil, fmt.Errorf("migration: unsupported backup format %q", env.Format)
	}
	sum := sha256.Sum256(pt)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, env.PlaintextSHA256) {
		return nil, nil, fmt.Errorf("migration: backup integrity mismatch (want %s got %s)", env.PlaintextSHA256, actual)
	}
	return pt, &env, nil
}

// DestroyBackup deletes a backup file only when userConfirmed is explicitly true.
func DestroyBackup(backupPath string, userConfirmed bool) error {
	if !userConfirmed {
		return errors.New("migration: refusing to destroy backup without explicit confirmation")
	}
	_ = os.Chmod(backupPath, 0o644)
	err := os.Remove(backupPath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
