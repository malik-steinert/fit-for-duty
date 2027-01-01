package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

const minAppKey = 32

// Sealer encrypts what must not be readable in the database or in a copy of it: the key of the AI service.
// It works with the app key from the configuration, which is never stored next to what it protects.
type Sealer struct{ aead cipher.AEAD }

// newSealer returns nil without an app key: the app then keeps no secrets.
func newSealer(appKey string) (*Sealer, error) {
	if appKey == "" {
		return nil, nil
	}
	if len(appKey) < minAppKey {
		return nil, errors.New("FFD_APP_KEY must have at least 32 characters, for example from: openssl rand -base64 32")
	}
	key, err := hkdf.Key(sha256.New, []byte(appKey), nil, "fit-for-duty sealed settings", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	return &Sealer{aead}, err
}

// seal binds the result to a purpose, so that a sealed value cannot be moved to another place and opened there.
func (s *Sealer) seal(plain, purpose string) string {
	nonce := make([]byte, s.aead.NonceSize())
	rand.Read(nonce)
	return "v1." + base64.RawStdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, []byte(plain), []byte(purpose)))
}

func (s *Sealer) open(sealed, purpose string) (string, error) {
	unreadable := errors.New("sealed with another app key, or damaged")
	encoded, versioned := strings.CutPrefix(sealed, "v1.")
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if !versioned || err != nil || len(raw) < s.aead.NonceSize() {
		return "", unreadable
	}
	plain, err := s.aead.Open(nil, raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():], []byte(purpose))
	if err != nil {
		return "", unreadable
	}
	return string(plain), nil
}
