package httpapi

// Tests of the login route. They run against the real router with a test
// store, so the contract the shell was written against is the contract that
// is tested.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"looplite/internal/credcrypt"
	"looplite/internal/domain"
	"looplite/internal/llm"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

func newTestRouter(t *testing.T) (*gin.Engine, *repo.Store) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	keyring, err := credcrypt.Parse("test:" + base64.StdEncoding.EncodeToString([]byte("looplite-test-credential-key-v32")))
	if err != nil {
		t.Fatal(err)
	}
	store.SetCredentialKeyring(keyring)
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	return New(store, nil, client), store
}

func createAccount(t *testing.T, store *repo.Store, login, credential string) domain.User {
	t.Helper()
	if err := store.PutUser(domain.User{LoginName: login, ChineseName: login}); err != nil {
		t.Fatal(err)
	}
	user, found := store.UserByLoginName(login)
	if !found {
		t.Fatal("the account was not stored")
	}
	if err := store.SetUserCredential(user.ID, credential); err != nil {
		t.Fatal(err)
	}
	return user
}

func postLogin(t *testing.T, router *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/password", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://example.test")
	request.Host = "example.test"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestLoginSucceedsWithTheRightCredential(t *testing.T) {
	router, store := newTestRouter(t)
	user := createAccount(t, store, "ada", "s3cret")

	recorder := postLogin(t, router, `{"login":"ada","password":"s3cret"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	cookies := recorder.Result().Cookies()
	var session *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == sessionCookieName {
			session = cookie
		}
	}
	if session == nil || session.Value == "" {
		t.Fatalf("no session cookie in %v", cookies)
	}
	if !session.HttpOnly {
		t.Fatal("the session cookie is readable by scripts")
	}
	var payload struct {
		User struct {
			LoginName string `json:"loginName"`
		} `json:"user"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.User.LoginName != user.LoginName {
		t.Fatalf("payload = %s", recorder.Body.String())
	}

	// The cookie opens the session route.
	request := httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	request.AddCookie(session)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("session status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestLoginFailsWithTheWrongCredential(t *testing.T) {
	router, store := newTestRouter(t)
	createAccount(t, store, "ada", "s3cret")

	recorder := postLogin(t, router, `{"login":"ada","password":"wrong"}`)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "Invalid username or password" {
		t.Fatalf("payload = %s", recorder.Body.String())
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			t.Fatal("a failed login set a session cookie")
		}
	}
}

func TestLoginOfAStoppedAccountIsForbidden(t *testing.T) {
	router, store := newTestRouter(t)
	user := createAccount(t, store, "ada", "s3cret")
	if err := store.SetUserDisabled(user.ID, true, "admin"); err != nil {
		t.Fatal(err)
	}

	recorder := postLogin(t, router, `{"login":"ada","password":"s3cret"}`)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["code"] != "account_disabled" {
		t.Fatalf("payload = %s", recorder.Body.String())
	}
}

func TestLoginNeedsTheOriginOfTheShell(t *testing.T) {
	router, store := newTestRouter(t)
	createAccount(t, store, "ada", "s3cret")

	request := httptest.NewRequest(http.MethodPost, "/api/auth/password",
		bytes.NewBufferString(`{"login":"ada","password":"s3cret"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://other.test")
	request.Host = "example.test"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestLoginIsLimitedPerClient(t *testing.T) {
	router, store := newTestRouter(t)
	createAccount(t, store, "ada", "s3cret")

	var last *httptest.ResponseRecorder
	for i := 0; i < passwordAttemptLimit+1; i++ {
		last = postLogin(t, router, `{"login":"ada","password":"wrong"}`)
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("status after the budget = %d, body = %s", last.Code, last.Body.String())
	}
}

func TestLoginRejectsAMalformedBody(t *testing.T) {
	router, _ := newTestRouter(t)
	for _, body := range []string{
		`not json`,
		`{"login":"","password":"x"}`,
		`{"login":"ada","password":""}`,
	} {
		recorder := postLogin(t, router, body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %q: status = %d", body, recorder.Code)
		}
	}
}
