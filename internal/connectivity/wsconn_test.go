package connectivity

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestWSConnStreamsLargePayloadInChunks(t *testing.T) {
	payload := bytes.Repeat([]byte("sonar-connect-stream-"), 9000)
	var (
		mu       sync.Mutex
		maxFrame int
		received bytes.Buffer
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ws.SetReadLimit(maxTunnelMessage)
		defer ws.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			if typ != websocket.MessageBinary {
				continue
			}
			mu.Lock()
			if len(data) > maxFrame {
				maxFrame = len(data)
			}
			received.Write(data)
			mu.Unlock()
			if err := ws.Write(r.Context(), websocket.MessageBinary, data); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	ws, _, err := websocket.Dial(t.Context(), "ws"+server.URL[len("http"):], nil)
	if err != nil {
		t.Fatal(err)
	}
	conn := NewWSConn(ws)
	defer conn.Close()

	writeErr := make(chan error, 1)
	go func() {
		_, err := conn.Write(payload)
		writeErr <- err
	}()
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatal(err)
	}
	if err := <-writeErr; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("streamed payload mismatch")
	}
	mu.Lock()
	defer mu.Unlock()
	if !bytes.Equal(received.Bytes(), payload) {
		t.Fatal("relayed payload mismatch")
	}
	if maxFrame > writeChunkSize {
		t.Fatalf("frame size %d exceeds %d", maxFrame, writeChunkSize)
	}
}

func TestWSConnReadDeadlineReturnsNetTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close(websocket.StatusNormalClosure, "")
		<-r.Context().Done()
	}))
	defer server.Close()

	ws, _, err := websocket.Dial(t.Context(), "ws"+server.URL[len("http"):], nil)
	if err != nil {
		t.Fatal(err)
	}
	conn := NewWSConn(ws)
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Read(make([]byte, 1))
	var netErr interface {
		error
		Timeout() bool
	}
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected timeout error, got %v", err)
	}
}
