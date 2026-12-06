package httpapi

// The API token routes: an agent authenticates with a personal access token,
// and a token is minted, listed and revoked by its owner from a browser
// session. The plaintext is answered once, at mint; the store keeps the hash
// and a sealed copy for the owner.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// tokenHandlers serves the API tokens of the signed-in account.
type tokenHandlers struct {
	store *repo.Store
}

func newTokenHandlers(store *repo.Store) *tokenHandlers {
	return &tokenHandlers{store: store}
}

// mint creates a personal access token for the caller. The plaintext leaves
// the platform exactly once, in this answer.
func (h *tokenHandlers) mint(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	// The name of a token is bounded by the column it lands in: a value
	// that does not fit is refused here, so both databases answer the same
	// way (see id_limits.go).
	if refuseTooLongID(c, "name", strings.TrimSpace(body.Name), domain.TokenNameWidth) {
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		fail(c, apperr.New(apperr.Unavailable, "no randomness available"))
		return
	}
	plaintext := "llp_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(plaintext))
	id := "tok-" + hex.EncodeToString(sum[:8])
	token := domain.APIToken{
		ID: id, UserID: who.UserID, Name: strings.TrimSpace(body.Name),
		Prefix: plaintext[:12], TokenHash: hex.EncodeToString(sum[:]),
		CreatedAt: time.Now().UTC(),
	}
	sealed, err := h.store.SealAPIToken(who.UserID, id, plaintext)
	if err != nil {
		fail(c, apperr.New(apperr.Unavailable, err.Error()))
		return
	}
	token.SealedToken = sealed
	if err := h.store.PutAPIToken(token); err != nil {
		fail(c, apperr.New(apperr.Unavailable, err.Error()))
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"token": gin.H{
			"id": token.ID, "name": token.Name, "prefix": token.Prefix,
			"createdAt": token.CreatedAt,
		},
		"plaintext": plaintext,
	})
}

// list answers the tokens of the caller, without their hashes or secrets.
func (h *tokenHandlers) list(c *gin.Context) {
	who := mustCaller(c)
	tokens := h.store.APITokens(who.UserID)
	out := make([]gin.H, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, gin.H{
			"id": token.ID, "name": token.Name, "prefix": token.Prefix,
			"retrievable": token.Retrievable, "lastUsedAt": token.LastUsedAt,
			"expiresAt": token.ExpiresAt, "createdAt": token.CreatedAt,
			"revokedAt": token.RevokedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"tokens": out, "total": len(out)})
}

// revoke retires a token of the caller.
func (h *tokenHandlers) revoke(c *gin.Context) {
	who := mustCaller(c)
	if !h.store.RevokeAPIToken(c.Param("id"), who.UserID, time.Now().UTC()) {
		fail(c, apperr.New(apperr.NotFound, "token not found"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"revoked": c.Param("id")})
}
