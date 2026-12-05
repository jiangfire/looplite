// Package credcrypt seals the credentials the platform stores on behalf of
// its users: the secrets attached to resource-hub entries and the secret half
// of an API token. Sealing is AES-256-GCM and the keys live in
// LOOPLITE_CREDENTIAL_KEYS:
//
//	kid:base64(32 bytes)[,kid:base64(32 bytes)...]
//
// The first entry is the write key, every entry may decrypt. A sealed value
// reads "lf1:<kid>:<base64(nonce||ciphertext)>". The additional data binds a
// ciphertext to the row that owns it, so a value that was copied into
// another row no longer opens.
package credcrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	// EnvKeys is the environment variable that carries the keyring.
	EnvKeys = "LOOPLITE_CREDENTIAL_KEYS"
	// sealedPrefix marks a stored value as ciphertext.
	sealedPrefix = "lf1:"
)

var (
	// ErrKeyMissing means nothing is configured to write with, or the key a
	// sealed value names is not in the keyring.
	ErrKeyMissing = errors.New("credential_key_missing")
	// ErrDecrypt means a sealed value failed to authenticate.
	ErrDecrypt = errors.New("credential_decrypt_failed")

	kidFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
)

// Keyring holds the write key together with every key that may decrypt.
type Keyring struct {
	writeKid string
	ciphers  map[string]cipher.AEAD
}

// Parse reads a keyring out of the environment format. An empty string
// yields a nil keyring: stored plaintext stays readable, but nothing new can
// be sealed.
func Parse(raw string) (*Keyring, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	ring := &Keyring{ciphers: map[string]cipher.AEAD{}}
	for position, entry := range strings.Split(raw, ",") {
		kid, encoded, found := strings.Cut(strings.TrimSpace(entry), ":")
		if !found || !kidFormat.MatchString(kid) {
			return nil, fmt.Errorf("%s 第 %d 项写法应为 kid:base64 密钥，kid 取 [A-Za-z0-9_-]{1,32}", EnvKeys, position+1)
		}
		if _, duplicate := ring.ciphers[kid]; duplicate {
			return nil, fmt.Errorf("%s 中 kid %q 重复", EnvKeys, kid)
		}
		material, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
		if err != nil || len(material) != 32 {
			return nil, fmt.Errorf("%s 中密钥 %q 必须是恰好 32 字节的 base64", EnvKeys, kid)
		}
		block, err := aes.NewCipher(material)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		ring.ciphers[kid] = aead
		if position == 0 {
			ring.writeKid = kid
		}
	}
	return ring, nil
}

// FromEnv reads the keyring from LOOPLITE_CREDENTIAL_KEYS.
func FromEnv() (*Keyring, error) { return Parse(os.Getenv(EnvKeys)) }

// CurrentKID returns the id of the write key, or "" when there is no
// keyring at all.
func (k *Keyring) CurrentKID() string {
	if k == nil {
		return ""
	}
	return k.writeKid
}

// IsSealed reports whether a stored value is ciphertext. A value that
// carries the prefix is always read as ciphertext, never as plaintext.
func IsSealed(value string) bool { return strings.HasPrefix(value, sealedPrefix) }

// KID returns the id of the key a sealed value was written with, or "" when
// the value is not sealed.
func KID(value string) string {
	if !IsSealed(value) {
		return ""
	}
	kid, _, _ := strings.Cut(strings.TrimPrefix(value, sealedPrefix), ":")
	return kid
}

// Seal encrypts plaintext with the write key and binds it to aad.
func (k *Keyring) Seal(plaintext []byte, aad string) (string, error) {
	if k == nil || k.writeKid == "" {
		return "", ErrKeyMissing
	}
	aead, known := k.ciphers[k.writeKid]
	if !known {
		return "", ErrKeyMissing
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	blob := aead.Seal(nonce, nonce, plaintext, []byte(aad))
	return sealedPrefix + k.writeKid + ":" + base64.StdEncoding.EncodeToString(blob), nil
}

// Open decrypts a sealed value. It fails closed on an unknown key, on a
// malformed value and on a failed authentication.
func (k *Keyring) Open(value, aad string) ([]byte, error) {
	if !IsSealed(value) {
		return nil, ErrDecrypt
	}
	kid, encoded, found := strings.Cut(strings.TrimPrefix(value, sealedPrefix), ":")
	if !found {
		return nil, ErrDecrypt
	}
	if k == nil {
		return nil, ErrKeyMissing
	}
	aead, known := k.ciphers[kid]
	if !known {
		return nil, ErrKeyMissing
	}
	blob, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(blob) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrDecrypt
	}
	plain, err := aead.Open(nil, blob[:aead.NonceSize()], blob[aead.NonceSize():], []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// NeedsRewrap reports whether a stored value has to be sealed again: either
// it is legacy plaintext, or it was sealed with a key that is no longer the
// write key.
func (k *Keyring) NeedsRewrap(value string) bool {
	if !IsSealed(value) {
		return value != ""
	}
	return KID(value) != k.CurrentKID()
}
