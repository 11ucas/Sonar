package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/11ucas/sonar/internal/provider"
)

func (s *Server) handleCreateFile(w http.ResponseWriter, r *http.Request) {
	fs, ok := s.localFS.(provider.SafeFileProvider)
	if !ok {
		http.NotFound(w, r)
		return
	}
	reportMutation(w, fs.CreateFile(r.Context(), r.URL.Query().Get("path"), r.Body))
}

func (s *Server) handleSafePathOperation(w http.ResponseWriter, r *http.Request) {
	fs, ok := s.localFS.(provider.SafeFileProvider)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var req pathOpReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid file operation", http.StatusBadRequest)
		return
	}
	var err error
	switch r.URL.Path {
	case "/v1/fs/mkdir-single":
		err = fs.MkdirSingle(r.Context(), req.Path)
	case "/v1/fs/rename-exclusive":
		err = fs.RenameNoReplace(r.Context(), req.OldPath, req.NewPath)
	case "/v1/fs/remove-single":
		err = fs.RemoveSingle(r.Context(), req.Path)
	}
	reportMutation(w, err)
}

func reportMutation(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, provider.ErrConflict), errors.Is(err, os.ErrExist):
		http.Error(w, "a file or folder already exists at the destination", http.StatusConflict)
	case errors.Is(err, provider.ErrUnsupported):
		http.Error(w, err.Error(), http.StatusNotImplemented)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}
