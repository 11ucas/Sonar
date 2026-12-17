package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

const s3CredentialService = "Sonar S3"

func (e *Engine) restoreS3(ctx context.Context, h store.HostRecord) {
	var cfg s3prov.Config
	if err := json.Unmarshal([]byte(h.ConfigJSON), &cfg); err != nil {
		return
	}
	cfg.ID, cfg.Name = h.ID, h.Name
	var creds *s3prov.Credentials
	if cfg.Manual {
		value, err := keyring.Get(s3CredentialService, cfg.ID)
		if err != nil {
			return
		}
		creds = new(s3prov.Credentials)
		if err := json.Unmarshal([]byte(value), creds); err != nil {
			return
		}
	}
	if p, err := s3prov.New(ctx, cfg, creds); err == nil {
		e.Registry.Register(p)
	}
}

// AddS3 verifies access to the configured prefix and registers a connection.
// Manual credentials that the system could not store keep the connection session-only.
func (e *Engine) AddS3(ctx context.Context, cfg s3prov.Config, creds *s3prov.Credentials) (*s3prov.Provider, bool, error) {
	cfg.ID = "s3-" + rand.Text()
	if cfg.Name == "" {
		cfg.Name = cfg.Bucket
	}
	p, err := s3prov.New(ctx, cfg, creds)
	if err != nil {
		return nil, false, err
	}
	if err := p.Connect(ctx); err != nil {
		return nil, false, err
	}

	if cfg.Manual {
		value, err := json.Marshal(creds)
		if err != nil {
			return nil, false, err
		}
		if err := keyring.Set(s3CredentialService, cfg.ID, string(value)); err != nil {
			p.SessionOnly = true
			e.setSessionS3Credentials(cfg.ID, *creds)
			e.Registry.Register(p)
			e.notifyHostChange(HostChangeAdded, p.HostID())
			return p, true, nil
		}
	}
	saved := p.Config()
	configJSON, err := json.Marshal(saved)
	if err != nil {
		return nil, false, err
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID: saved.ID, Name: saved.Name, Kind: p.Kind(), Endpoint: p.EffectiveEndpoint(),
		LastSeenAt: time.Now().Unix(), ConfigJSON: string(configJSON),
	}); err != nil {
		if cfg.Manual {
			_ = keyring.Delete(s3CredentialService, cfg.ID)
		}
		return nil, false, err
	}
	e.Registry.Register(p)
	e.clearSessionS3Credentials(cfg.ID)
	e.notifyHostChange(HostChangeAdded, p.HostID())
	return p, false, nil
}

func deleteS3Credential(id string) error {
	err := keyring.Delete(s3CredentialService, id)
	if err != nil && err != keyring.ErrNotFound {
		return fmt.Errorf("remove S3 credential: %w", err)
	}
	return nil
}

// ClearS3PreviewCaches drops downloaded and parsed S3 preview data. Call it
// when no open window is still browsing an S3 host. WebKit releases the S3
// preview session itself once the last S3 preview page is destroyed.
func (e *Engine) ClearS3PreviewCaches() {
	if e == nil || e.Preview == nil || e.Registry == nil {
		return
	}
	var ids []provider.HostID
	for _, h := range e.Registry.Hosts() {
		if h.Kind == "s3" {
			ids = append(ids, h.ID)
		}
	}
	e.Preview.ClearHostCaches(ids)
}
