package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// sshProfileKeyFileName lives next to the SQLite DB file — there's no
// existing secret/encryption-key config in this project (see config.go), so
// this establishes a minimal one: a 32-byte AES-256 key, generated once on
// first use and persisted with owner-only permissions, rather than requiring
// the user to configure an env var up front.
const sshProfileKeyFileName = "ssh_profiles.key"

// loadOrCreateSSHProfileKey reads the key next to dbDSN (the same file the
// SQLite database itself lives in), generating and persisting a fresh one
// if it doesn't exist yet.
func loadOrCreateSSHProfileKey(dbDSN string) ([]byte, error) {
	keyPath := filepath.Join(filepath.Dir(dbDSN), sshProfileKeyFileName)

	if data, err := os.ReadFile(keyPath); err == nil && len(data) == 32 {
		return data, nil
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// encryptSecret/decryptSecret use AES-256-GCM — the nonce is prepended to
// the ciphertext it protects, the standard way to carry a random per-message
// nonce without a separate column for it.
func encryptSecret(key []byte, plaintext string) ([]byte, error) {
	block, err := aes.NewCipher(key)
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
	return gcm.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

func decryptSecret(key []byte, data []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("encrypted secret is malformed")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}
