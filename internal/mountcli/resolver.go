package mountcli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

// ResolvedHost is a mountable device and its provider.
type ResolvedHost struct {
	ID       provider.HostID
	Name     string
	Kind     string
	Provider provider.FileProvider
}

// HostResolver resolves a device id or display name to a provider.
type HostResolver interface {
	Resolve(ctx context.Context, query string) (ResolvedHost, error)
	Close() error
}

// ResolverFactory builds a resolver using the current configuration.
type ResolverFactory func(ctx context.Context, cfg *config.Config) (HostResolver, error)

func parseDeviceSpec(spec string) (hostQuery, subpath string, err error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", "", errors.New("device is required")
	}
	if strings.ContainsRune(spec, 0) {
		return "", "", errors.New("device contains NUL")
	}
	if idx := strings.Index(spec, ":/"); idx >= 0 {
		hostQuery = strings.TrimSpace(spec[:idx])
		subpath = spec[idx+1:]
		if hostQuery == "" || subpath == "" {
			return "", "", fmt.Errorf("invalid device spec %q", spec)
		}
		return hostQuery, subpath, nil
	}
	return spec, "/", nil
}

func selectHost(hosts []provider.HostInfo, query string, get func(provider.HostID) (provider.FileProvider, bool)) (ResolvedHost, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return ResolvedHost{}, errors.New("device name is empty")
	}
	var matches []provider.HostInfo
	for _, host := range hosts {
		if string(host.ID) == query {
			matches = []provider.HostInfo{host}
			break
		}
	}
	if len(matches) == 0 {
		for _, host := range hosts {
			if strings.EqualFold(strings.TrimSpace(host.Name), query) {
				matches = append(matches, host)
			}
		}
	}
	if len(matches) == 0 {
		return ResolvedHost{}, fmt.Errorf("device %q not found; available: %s", query, hostList(hosts))
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, string(m.ID))
		}
		sort.Strings(ids)
		return ResolvedHost{}, fmt.Errorf("device name %q is ambiguous; use one of: %s", query, strings.Join(ids, ", "))
	}
	host := matches[0]
	if host.Kind != "s3" && host.Kind != "daemon" {
		return ResolvedHost{}, fmt.Errorf("device %q (%s) is %s; only S3 and Sonar Connect devices can be mounted", host.Name, host.ID, host.Kind)
	}
	p, ok := get(host.ID)
	if !ok || p == nil {
		return ResolvedHost{}, fmt.Errorf("device %q is not available", query)
	}
	if !p.Capabilities().Readable {
		return ResolvedHost{}, fmt.Errorf("device %q does not support reading", host.Name)
	}
	return ResolvedHost{ID: host.ID, Name: host.Name, Kind: host.Kind, Provider: p}, nil
}

func hostList(hosts []provider.HostInfo) string {
	if len(hosts) == 0 {
		return "(none)"
	}
	names := make([]string, 0, len(hosts))
	for _, h := range hosts {
		names = append(names, fmt.Sprintf("%s [%s]", h.ID, h.Name))
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

type engineResolver struct {
	eng *engine.Engine
}

func newEngineResolver(_ context.Context, cfg *config.Config) (HostResolver, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:                 config.DBPath(),
		DisablePreviewServer:   true,
		DisableSync:            true,
		DisableTransferRestore: true,
		DisableWatcher:         true,
		DisableConnect:         true,
		DeferIndexing:          true,
		DisableRemoteHosts:     false,
	})
	if err != nil {
		return nil, err
	}
	return &engineResolver{eng: eng}, nil
}

func (r *engineResolver) Resolve(ctx context.Context, query string) (ResolvedHost, error) {
	if err := ctx.Err(); err != nil {
		return ResolvedHost{}, err
	}
	if r.eng == nil || r.eng.Registry == nil {
		return ResolvedHost{}, errors.New("provider registry is unavailable")
	}
	return selectHost(r.eng.Registry.Hosts(), query, r.eng.Registry.Get)
}

func (r *engineResolver) Close() error {
	if r.eng != nil {
		return r.eng.Close()
	}
	return nil
}
