package preview

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// TextEditMaxBytes is the maximum file size accepted for built-in text editing.
const TextEditMaxBytes int64 = 4 * 1024 * 1024

// TextFileMeta captures the on-disk text structure needed to round-trip saves.
type TextFileMeta struct {
	Encoding string
	BOM      bool
	EOL      string // "lf" or "crlf"
	Editable bool
}

// PreviewState is the runtime editing state reported by a preview plugin.
type PreviewState struct {
	Token           string `json:"token"`
	Dirty           bool   `json:"dirty"`
	EditAvailable   bool   `json:"editAvailable"`
	EditBlockReason string `json:"editBlockReason,omitempty"`
}

func stateForTarget(token string, at ActiveTarget) PreviewState {
	return PreviewState{
		Token:           token,
		Dirty:           at.Dirty,
		EditAvailable:   at.EditAvailable,
		EditBlockReason: at.EditBlockReason,
	}
}

// TargetState returns the current runtime editing state for a preview token.
func (m *Manager) TargetState(token string) (PreviewState, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if at, ok := m.targets[token]; ok {
		return stateForTarget(token, at), true
	}
	if token != "" && m.active.Token == token {
		return stateForTarget(token, m.active), true
	}
	return PreviewState{}, false
}

// AddOnStateChanged registers a listener invoked when a plugin reports its editing state.
func (m *Manager) AddOnStateChanged(fn func(PreviewState)) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	if m.onStateHooks == nil {
		m.onStateHooks = make(map[uint64]func(PreviewState))
	}
	m.nextStateID++
	id := m.nextStateID
	m.onStateHooks[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.onStateHooks, id)
		m.mu.Unlock()
	}
}

func (m *Manager) notifyState(state PreviewState) {
	m.mu.RLock()
	hooks := make([]func(PreviewState), 0, len(m.onStateHooks))
	for _, fn := range m.onStateHooks {
		if fn != nil {
			hooks = append(hooks, fn)
		}
	}
	m.mu.RUnlock()
	for _, fn := range hooks {
		fn(state)
	}
}

func (m *Manager) mutateTargetState(token string, fn func(*ActiveTarget)) (PreviewState, bool) {
	m.mu.Lock()
	updated := false
	var state PreviewState
	if at, ok := m.targets[token]; ok {
		fn(&at)
		m.targets[token] = at
		updated = true
		state = stateForTarget(token, at)
	}
	if m.active.Token == token {
		fn(&m.active)
		updated = true
		state = stateForTarget(token, m.active)
	}
	m.mu.Unlock()
	if !updated {
		return PreviewState{}, false
	}
	return state, true
}

// SetTargetState updates runtime editing state for a preview token and notifies listeners.
func (m *Manager) SetTargetState(token string, dirty *bool, editable *bool, reason *string) (PreviewState, bool) {
	state, ok := m.mutateTargetState(token, func(at *ActiveTarget) {
		if dirty != nil {
			at.Dirty = *dirty
		}
		if editable != nil {
			at.EditAvailable = *editable
			if *editable {
				at.EditBlockReason = ""
			} else if reason != nil && strings.TrimSpace(*reason) != "" {
				at.EditBlockReason = strings.TrimSpace(*reason)
			}
		} else if reason != nil {
			at.EditBlockReason = strings.TrimSpace(*reason)
		}
	})
	if ok {
		m.notifyState(state)
	}
	return state, ok
}

func (m *Manager) handleFileState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "invalid_token", "invalid file token")
		return
	}
	lp, exists := m.byID[active.PluginID]
	if !exists || !lp.manifest.Capabilities.Editable || !lp.manifest.HasPermission("fs:write-current") {
		writeJSONError(w, http.StatusForbidden, "permission_denied", "plugin is not editable")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		Dirty           *bool   `json:"dirty"`
		Editable        *bool   `json:"editable"`
		EditBlockReason *string `json:"editBlockReason"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "invalid state payload: "+err.Error())
		return
	}
	if req.EditBlockReason != nil {
		v := strings.TrimSpace(*req.EditBlockReason)
		if len(v) > 120 {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "editBlockReason is too long")
			return
		}
		req.EditBlockReason = &v
	}
	if _, updated := m.SetTargetState(active.Token, req.Dirty, req.Editable, req.EditBlockReason); !updated {
		writeJSONError(w, http.StatusNotFound, "unknown_token", "unknown preview token")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    code,
		"message": msg,
	})
}

// DetectEOL returns the dominant line ending style and whether both CRLF and LF occur.
func DetectEOL(text string) (eol string, mixed bool) {
	crlf, lf := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			crlf++
			i++
			continue
		}
		if text[i] == '\n' {
			lf++
		}
	}
	if crlf > 0 && lf == 0 {
		return "crlf", false
	}
	if lf > 0 && crlf == 0 {
		return "lf", false
	}
	if crlf > 0 && lf > 0 {
		if crlf > lf {
			return "crlf", true
		}
		return "lf", true
	}
	return "lf", false
}

// NormalizeTextForSave converts editor output (LF) to the original file's EOL and BOM.
func NormalizeTextForSave(text string, meta TextFileMeta) []byte {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if meta.EOL == "crlf" {
		normalized = strings.ReplaceAll(normalized, "\n", "\r\n")
	}
	if meta.BOM {
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(normalized)...)
	}
	return []byte(normalized)
}

// IsEditableTextEncoding reports whether the decoded encoding can be round-tripped safely.
func IsEditableTextEncoding(encoding string) bool {
	return encoding == "UTF-8" || encoding == "UTF-8 BOM"
}

// TextEditability classifies whether decoded content can be edited and why not.
func TextEditability(dec DecodedText, totalSize int64) (bool, string) {
	if dec.IsBinary {
		return false, "binary"
	}
	if !IsEditableTextEncoding(dec.Encoding) {
		return false, "encoding"
	}
	if totalSize > TextEditMaxBytes {
		return false, "too_large"
	}
	return true, ""
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
