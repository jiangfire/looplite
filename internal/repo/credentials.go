package repo

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"looplite/internal/credcrypt"
)

// ErrCredentialKeyMissing is returned when a credential must be sealed but no
// credential key is configured. The HTTP layer maps it to
// 503 credential_key_missing.
var ErrCredentialKeyMissing = credcrypt.ErrKeyMissing

// SetCredentialKeyring installs the keyring that seals stored credentials. A
// nil keyring keeps stored values readable but refuses new ones.
func (r *UsersRepo) SetCredentialKeyring(k *credcrypt.Keyring) {
	r.keyringMu.Lock()
	defer r.keyringMu.Unlock()
	r.keyring = k
}

// credentialKeyring returns the installed keyring, or nil when none is set.
func (r *UsersRepo) credentialKeyring() *credcrypt.Keyring {
	r.keyringMu.RLock()
	defer r.keyringMu.RUnlock()
	return r.keyring
}

// credentialAAD binds a sealed credential to the account that owns it, so a
// sealed value cannot be moved to another account.
func credentialAAD(userID int64) string {
	return fmt.Sprintf("local_account:%d", userID)
}

// SetUserCredential stores the credential of an account. The value is sealed
// with the credential keyring: a copy of the database file does not hand out
// the credentials themselves.
func (r *UsersRepo) SetUserCredential(userID int64, credential string) error {
	if userID <= 0 {
		return errors.New("user id is required")
	}
	if strings.TrimSpace(credential) == "" {
		return errors.New("credential is required")
	}
	keyring := r.credentialKeyring()
	if keyring == nil {
		return ErrCredentialKeyMissing
	}
	sealed, err := keyring.Seal([]byte(credential), credentialAAD(userID))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	created := now
	var existing localAccountRow
	if err := r.DB.Select("created_at").Where("user_id = ?", userID).Take(&existing).Error; err == nil && existing.Created != nil {
		created = *existing.Created
	}
	return upsert(r.DB, "local_accounts", map[string]any{
		"user_id": userID, "credential_sealed": sealed,
		"created_at": timePtr(created), "updated_at": timePtr(now),
	})
}

// UserCredential returns the stored credential of an account.
func (r *UsersRepo) UserCredential(userID int64) (string, error) {
	var row localAccountRow
	if err := r.DB.Where("user_id = ?", userID).Take(&row).Error; err != nil {
		return "", fmt.Errorf("account %d has no credential", userID)
	}
	keyring := r.credentialKeyring()
	if keyring == nil {
		return "", ErrCredentialKeyMissing
	}
	plain, err := keyring.Open(row.CredentialSealed, credentialAAD(userID))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// CheckUserCredential compares the stored credential of an account with the
// one that was presented. The comparison takes the same time whether the
// credential matches or not, so it does not tell a caller how far it got.
func (r *UsersRepo) CheckUserCredential(userID int64, presented string) bool {
	stored, err := r.UserCredential(userID)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(presented)) == 1
}
