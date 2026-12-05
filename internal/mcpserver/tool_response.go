package mcpserver

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// eventStreamMediaType is the media type of a Server-Sent Events reply.
const eventStreamMediaType = "text/event-stream"

// heartbeatDelay is the pause before the first heartbeat comment. A tool that
// answers faster never switches the reply to an event stream.
const heartbeatDelay = time.Second

// heartbeatInterval is the pause between two heartbeat comments.
const heartbeatInterval = 15 * time.Second

// AcceptsEventStream reports whether the client advertised Streamable HTTP SSE.
//
// A client asks for an event stream by listing text/event-stream in the
// Accept header. The quality value decides how much it wants that media
// type: a weight of zero means the client does not accept it at all.
func AcceptsEventStream(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, header := range r.Header.Values("Accept") {
		for _, entry := range strings.Split(header, ",") {
			mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(entry))
			if err != nil || mediaType != eventStreamMediaType {
				continue
			}
			weight, given := params["q"]
			if !given || weight == "" {
				return true
			}
			quality, err := strconv.ParseFloat(weight, 64)
			if err != nil {
				continue
			}
			if quality > 0 && quality <= 1 {
				return true
			}
		}
	}
	return false
}

// WriteToolResponse keeps a slow tool call, including an approval wait, alive
// on transports with an idle timeout.
//
// The reply starts as a plain JSON answer. When the call outlives the first
// heartbeat, the headers are switched to an event stream and comment lines
// keep the connection busy until the tool result is written. The heartbeats
// stop before the handler returns.
func WriteToolResponse(w http.ResponseWriter, r *http.Request, id any, call func() (json.RawMessage, error)) {
	stop := make(chan struct{})
	finished := make(chan struct{})
	// stopHeartbeats ends the heartbeat writer and waits for it, so the
	// handler never writes the result while a heartbeat is still in flight.
	stopHeartbeats := sync.OnceFunc(func() {
		close(stop)
		<-finished
	})
	defer stopHeartbeats()

	streaming := false
	go func() {
		defer close(finished)
		ticker := time.NewTimer(heartbeatDelay)
		defer ticker.Stop()
		controller := http.NewResponseController(w)
		for {
			select {
			case <-stop:
				return
			case <-r.Context().Done():
				return
			case <-ticker.C:
				if !streaming {
					w.Header().Set("Content-Type", eventStreamMediaType)
					w.Header().Set("Cache-Control", "no-cache")
					w.Header().Set("X-Accel-Buffering", "no")
					streaming = true
				}
				if _, err := io.WriteString(w, ": awaiting tool result\n\n"); err != nil {
					return
				}
				if err := controller.Flush(); err != nil {
					return
				}
				ticker.Reset(heartbeatInterval)
			}
		}
	}()

	body, err := call()
	stopHeartbeats()
	if err != nil {
		if !streaming {
			http.Error(w, "gateway unavailable", http.StatusBadGateway)
			return
		}
		body, _ = json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"error":   map[string]any{"code": -32603, "message": "gateway unavailable"},
		})
	}
	if streaming {
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", body)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if len(body) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	_, _ = w.Write(body)
}
