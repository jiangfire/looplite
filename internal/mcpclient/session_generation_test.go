package mcpclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// expiringGateway hands out one session identifier per handshake and can be
// told to forget the session it handed out before.
//
// Requests that carry the stale session are held until the test releases
// them, so the recovery of two concurrent callers is deterministic.
type expiringGateway struct {
	mu         sync.Mutex
	handshakes int
	expired    bool
	staleSeen  int
	staleBoth  chan struct{}
	release    chan struct{}
	staleOnce  sync.Once
}

func newExpiringGateway() *expiringGateway {
	return &expiringGateway{
		staleBoth: make(chan struct{}),
		release:   make(chan struct{}),
	}
}

// expire makes the gateway reject the session it handed out before.
func (g *expiringGateway) expire() {
	g.mu.Lock()
	g.expired = true
	g.mu.Unlock()
}

// handshakeCount returns how many times the gateway was asked to handshake.
func (g *expiringGateway) handshakeCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.handshakes
}

func (g *expiringGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var call struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
	}
	_ = json.Unmarshal(body, &call)
	answer := func(value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	switch call.Method {
	case "initialize":
		g.mu.Lock()
		g.handshakes++
		session := fmt.Sprintf("gen-%d", g.handshakes)
		g.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", session)
		answer(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": map[string]any{"protocolVersion": protocolVersions[1]}})
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "tools/list":
		session := r.Header.Get("Mcp-Session-Id")
		g.mu.Lock()
		expired := g.expired
		g.mu.Unlock()
		if expired && session == "gen-1" {
			g.mu.Lock()
			g.staleSeen++
			seen := g.staleSeen
			g.mu.Unlock()
			if seen >= 2 {
				g.staleOnce.Do(func() { close(g.staleBoth) })
			}
			<-g.release
			w.WriteHeader(http.StatusNotFound)
			return
		}
		answer(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": map[string]any{"tools": []map[string]any{{"name": "kb_search"}}}})
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func TestTwoConcurrentCallersRecoverFromAnExpiredSessionOnce(t *testing.T) {
	gateway := newExpiringGateway()
	server := httptest.NewServer(gateway)
	t.Cleanup(server.Close)

	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	if _, err := client.ListTools(); err != nil {
		t.Fatalf("warmup: %v", err)
	}
	session, _ := client.sessionState()
	if session != "gen-1" {
		t.Fatalf("warmup session = %q", session)
	}

	gateway.expire()
	before := gateway.handshakeCount()

	start := make(chan struct{})
	failures := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, err := client.ListToolsContext(nil)
			failures <- err
		}()
	}
	close(start)
	<-gateway.staleBoth
	close(gateway.release)

	for i := 0; i < 2; i++ {
		if err := <-failures; err != nil {
			t.Fatalf("a concurrent caller failed after the session expired: %v", err)
		}
	}
	if recovered := gateway.handshakeCount() - before; recovered != 1 {
		t.Fatalf("handshakes during the recovery = %d, want 1", recovered)
	}
	session, _ = client.sessionState()
	if session != "gen-2" {
		t.Fatalf("final session = %q, want the fresh session to survive", session)
	}
}

func TestDropSessionIgnoresASessionThatIsNoLongerCurrent(t *testing.T) {
	client := New("http://example.invalid", nil)
	client.mu.Lock()
	client.session = "current"
	client.epoch = 7
	client.negotiated = true
	client.mu.Unlock()

	if client.dropSession("current", 6) {
		t.Fatal("a stale epoch was allowed to drop the session")
	}
	if client.dropSession("other", 7) {
		t.Fatal("a foreign session was allowed to drop the session")
	}
	session, epoch := client.sessionState()
	if session != "current" || epoch != 7 {
		t.Fatalf("the session changed: %q / %d", session, epoch)
	}
	if !client.dropSession("current", 7) {
		t.Fatal("the current session was not dropped")
	}
	session, epoch = client.sessionState()
	if session != "" || epoch != 8 {
		t.Fatalf("the session was not cleared: %q / %d", session, epoch)
	}
}
