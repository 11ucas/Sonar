//go:build e2e

package e2e_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type fakeRelay struct {
	server *httptest.Server

	mu            sync.Mutex
	rooms         map[string]*fakeRelayRoom
	controlOpens  map[string]int
	clientSession map[string]int
}

type fakeRelayRoom struct {
	id         string
	hostToken  string
	guestOpen  bool
	guestUntil time.Time
	control    *fakeSocket
	sessions   map[string]*fakeRelaySession
	tickets    map[string]*fakeRelayTicket
	peers      map[string]string
	peerByHash map[string]string
	tunnels    map[string]map[string]*fakeSocket
	buffers    map[string]map[string][][]byte
	ioMu       sync.Mutex
}

type fakeRelaySession struct {
	id               string
	expiresAt        time.Time
	guest            bool
	peerHash         string
	hostTicketIssued bool
}

type fakeRelayTicket struct {
	sessionID string
	role      string
	expiresAt time.Time
	used      bool
}

type fakeSocket struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	closed  bool
}

func newFakeRelay(t *testing.T) *fakeRelay {
	t.Helper()
	relay := &fakeRelay{rooms: make(map[string]*fakeRelayRoom), controlOpens: make(map[string]int), clientSession: make(map[string]int)}
	relay.server = httptest.NewServer(http.HandlerFunc(relay.serveHTTP))
	t.Cleanup(relay.server.Close)
	return relay
}

func (f *fakeRelay) URL() string { return f.server.URL }

func (f *fakeRelay) serveHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 && parts[0] == "v1" && parts[1] == "rooms" && r.Method == http.MethodPost {
		room := &fakeRelayRoom{
			id:         fakeToken(16),
			hostToken:  fakeToken(32),
			sessions:   make(map[string]*fakeRelaySession),
			tickets:    make(map[string]*fakeRelayTicket),
			peers:      make(map[string]string),
			peerByHash: make(map[string]string),
			tunnels:    make(map[string]map[string]*fakeSocket),
			buffers:    make(map[string]map[string][][]byte),
		}
		f.mu.Lock()
		f.rooms[room.id] = room
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{"roomId": room.id, "hostToken": room.hostToken})
		return
	}
	if len(parts) < 4 || parts[0] != "v1" || parts[1] != "rooms" {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	room := f.rooms[parts[2]]
	f.mu.Unlock()
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}
	switch parts[3] {
	case "guest":
		f.serveGuest(w, r, room)
	case "sessions":
		f.serveSessions(w, r, room)
	case "control":
		f.serveControl(w, r, room)
	case "tunnel":
		f.serveTunnel(w, r, room)
	case "peers":
		f.servePeers(w, r, room, parts[4:])
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeRelay) serveGuest(w http.ResponseWriter, r *http.Request, room *fakeRelayRoom) {
	if !fakeHostAuthorized(r, room) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			TTLSeconds int `json:"ttlSeconds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		if room.control == nil {
			f.mu.Unlock()
			http.Error(w, "host is offline", http.StatusConflict)
			return
		}
		if body.TTLSeconds <= 0 {
			room.guestOpen = true
			room.guestUntil = time.Time{}
			f.mu.Unlock()
			writeFakeJSON(w, http.StatusOK, map[string]any{"expiresAt": 0})
			return
		}
		room.guestOpen = false
		room.guestUntil = time.Now().Add(time.Duration(body.TTLSeconds) * time.Second)
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{"expiresAt": room.guestUntil.UnixMilli()})
	case http.MethodDelete:
		f.mu.Lock()
		room.guestOpen = false
		room.guestUntil = time.Time{}
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (f *fakeRelay) serveSessions(w http.ResponseWriter, r *http.Request, room *fakeRelayRoom) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Role      string `json:"role"`
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if body.Role == "host" {
		if !fakeHostAuthorized(r, room) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		session := room.sessions[body.SessionID]
		if session == nil || time.Now().After(session.expiresAt) {
			f.mu.Unlock()
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		if session.hostTicketIssued {
			f.mu.Unlock()
			http.Error(w, "host session already issued", http.StatusConflict)
			return
		}
		session.hostTicketIssued = true
		ticket := fakeToken(32)
		room.tickets[fakeHash(ticket)] = &fakeRelayTicket{
			sessionID: session.id,
			role:      "host",
			expiresAt: session.expiresAt,
		}
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{
			"ticket": ticket, "role": "host", "sessionId": session.id, "expiresAt": session.expiresAt.UnixMilli(),
		})
		return
	}
	if body.Role != "client" {
		http.Error(w, "invalid role", http.StatusBadRequest)
		return
	}

	f.mu.Lock()
	if room.control == nil {
		f.mu.Unlock()
		http.Error(w, "host is offline", http.StatusConflict)
		return
	}
	clientToken := fakeBearer(r)
	guest := clientToken == ""
	peerHash := ""
	if guest {
		if !room.guestOpen && !time.Now().Before(room.guestUntil) {
			f.mu.Unlock()
			http.Error(w, "guest window is closed", http.StatusForbidden)
			return
		}
	} else {
		peerHash = fakeHash(clientToken)
		if room.peerByHash[peerHash] == "" {
			f.mu.Unlock()
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	session := &fakeRelaySession{
		id:        fakeUUID(),
		expiresAt: time.Now().Add(30 * time.Second),
		guest:     guest,
		peerHash:  peerHash,
	}
	room.sessions[session.id] = session
	f.clientSession[room.id]++
	ticket := fakeToken(32)
	room.tickets[fakeHash(ticket)] = &fakeRelayTicket{
		sessionID: session.id,
		role:      "client",
		expiresAt: session.expiresAt,
	}
	control := room.control
	f.mu.Unlock()

	if err := control.sendText(fmt.Sprintf(`{"type":"open-session","sessionId":%q}`, session.id)); err != nil {
		f.mu.Lock()
		delete(room.sessions, session.id)
		f.mu.Unlock()
		http.Error(w, "host is offline", http.StatusConflict)
		return
	}
	writeFakeJSON(w, http.StatusOK, map[string]any{
		"ticket": ticket, "role": "client", "sessionId": session.id, "expiresAt": session.expiresAt.UnixMilli(),
	})
}

func (f *fakeRelay) serveControl(w http.ResponseWriter, r *http.Request, room *fakeRelayRoom) {
	if !fakeHostAuthorized(r, room) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(1 << 20)
	socket := &fakeSocket{conn: ws}
	f.mu.Lock()
	if room.control != nil {
		_ = room.control.close(websocket.StatusNormalClosure, "replaced")
	}
	room.control = socket
	f.controlOpens[room.id]++
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		if room.control == socket {
			room.control = nil
		}
		f.mu.Unlock()
		_ = socket.close(websocket.StatusNormalClosure, "")
	}()
	for {
		if _, _, err := ws.Read(r.Context()); err != nil {
			return
		}
	}
}

func (f *fakeRelay) serveTunnel(w http.ResponseWriter, r *http.Request, room *fakeRelayRoom) {
	ticketValue := fakeBearer(r)
	hash := fakeHash(ticketValue)
	f.mu.Lock()
	ticket := room.tickets[hash]
	if ticket == nil || ticket.used || time.Now().After(ticket.expiresAt) {
		f.mu.Unlock()
		http.Error(w, "invalid or expired ticket", http.StatusUnauthorized)
		return
	}
	ticket.used = true
	sessionID, role := ticket.sessionID, ticket.role
	f.mu.Unlock()

	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(1 << 20)
	socket := &fakeSocket{conn: ws}
	f.attachTunnel(room, sessionID, role, socket)

	for {
		typ, data, err := ws.Read(r.Context())
		if err != nil {
			break
		}
		if typ == websocket.MessageBinary {
			f.deliver(room, sessionID, role, data)
		}
	}
	f.detachTunnel(room, sessionID, role, socket)
}

func (f *fakeRelay) servePeers(w http.ResponseWriter, r *http.Request, room *fakeRelayRoom, rest []string) {
	if !fakeHostAuthorized(r, room) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if len(rest) == 0 && r.Method == http.MethodPost {
		var body struct {
			Fingerprint string `json:"fingerprint"`
			Name        string `json:"name"`
			TokenHash   string `json:"tokenHash"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		room.peers[body.Fingerprint] = body.TokenHash
		room.peerByHash[body.TokenHash] = body.Fingerprint
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	if len(rest) == 1 && r.Method == http.MethodDelete {
		fingerprint := rest[0]
		f.mu.Lock()
		if hash := room.peers[fingerprint]; hash != "" {
			delete(room.peerByHash, hash)
			delete(room.peers, fingerprint)
		}
		f.mu.Unlock()
		writeFakeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	http.NotFound(w, r)
}

func (f *fakeRelay) attachTunnel(room *fakeRelayRoom, sessionID, role string, socket *fakeSocket) {
	room.ioMu.Lock()
	defer room.ioMu.Unlock()
	f.mu.Lock()
	if room.tunnels[sessionID] == nil {
		room.tunnels[sessionID] = make(map[string]*fakeSocket)
	}
	room.tunnels[sessionID][role] = socket
	peerRole := otherFakeRole(role)
	pending := room.buffers[sessionID][peerRole]
	delete(room.buffers, sessionID)
	f.mu.Unlock()
	for _, frame := range pending {
		_ = socket.send(frame)
	}
}

func (f *fakeRelay) deliver(room *fakeRelayRoom, sessionID, role string, data []byte) {
	room.ioMu.Lock()
	defer room.ioMu.Unlock()
	f.mu.Lock()
	peerRole := otherFakeRole(role)
	peer := room.tunnels[sessionID][peerRole]
	if peer == nil {
		if room.buffers[sessionID] == nil {
			room.buffers[sessionID] = make(map[string][][]byte)
		}
		frame := append([]byte(nil), data...)
		room.buffers[sessionID][role] = append(room.buffers[sessionID][role], frame)
		f.mu.Unlock()
		return
	}
	f.mu.Unlock()
	_ = peer.send(data)
}

func (f *fakeRelay) detachTunnel(room *fakeRelayRoom, sessionID, role string, socket *fakeSocket) {
	f.mu.Lock()
	if room.tunnels[sessionID][role] == socket {
		delete(room.tunnels[sessionID], role)
	}
	peerRole := otherFakeRole(role)
	peer := room.tunnels[sessionID][peerRole]
	delete(room.tunnels, sessionID)
	delete(room.buffers, sessionID)
	delete(room.sessions, sessionID)
	for hash, ticket := range room.tickets {
		if ticket.sessionID == sessionID {
			delete(room.tickets, hash)
		}
	}
	f.mu.Unlock()
	if peer != nil {
		_ = peer.close(websocket.StatusNormalClosure, "peer closed")
	}
}

func (f *fakeRelay) dropControl(roomID string) {
	f.mu.Lock()
	room := f.rooms[roomID]
	var controls []*fakeSocket
	if room != nil {
		if room.control != nil {
			controls = append(controls, room.control)
			room.control = nil
		}
		for _, tunnels := range room.tunnels {
			for _, socket := range tunnels {
				controls = append(controls, socket)
			}
		}
	}
	f.mu.Unlock()
	for _, socket := range controls {
		_ = socket.close(websocket.StatusGoingAway, "relay restart")
	}
}

func (f *fakeRelay) peerCount(roomID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if room := f.rooms[roomID]; room != nil {
		return len(room.peers)
	}
	return 0
}

func (f *fakeRelay) controlCount(roomID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.controlOpens[roomID]
}

func (f *fakeRelay) clientSessionCount(roomID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clientSession[roomID]
}

func (f *fakeRelay) dropTunnels(roomID string) {
	f.mu.Lock()
	room := f.rooms[roomID]
	var sockets []*fakeSocket
	if room != nil {
		for _, tunnels := range room.tunnels {
			for _, socket := range tunnels {
				sockets = append(sockets, socket)
			}
		}
	}
	f.mu.Unlock()
	for _, socket := range sockets {
		_ = socket.close(websocket.StatusGoingAway, "relay tunnels reset")
	}
}

func (s *fakeSocket) send(data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageBinary, data)
}

func (s *fakeSocket) sendText(text string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageText, []byte(text))
}

func (s *fakeSocket) close(code websocket.StatusCode, reason string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.conn.Close(code, reason)
}

func fakeHostAuthorized(r *http.Request, room *fakeRelayRoom) bool {
	return fakeBearer(r) == room.hostToken
}

func fakeBearer(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(value, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(value, "Bearer "))
}

func fakeHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func fakeToken(size int) string {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func fakeUUID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

func otherFakeRole(role string) string {
	if role == "host" {
		return "client"
	}
	return "host"
}

func writeFakeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
