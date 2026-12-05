package repo

import (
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
