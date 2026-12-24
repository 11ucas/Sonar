package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/rcloneconf"
)

// RcloneImportItem is the non-secret preview entry for one rclone remote.
type RcloneImportItem struct {
	Remote    string
	Name      string
	Backend   string // s3, sftp, smb, webdav
	Protocol  string // s3, ssh, smb, webdav
	Address   string
	Supported bool
	Reason    string
	Detail    string
	Duplicate bool
}

// RcloneImportPreview describes what applying an rclone.conf would create.
// It never contains credentials.
type RcloneImportPreview struct {
	Path      string
	Items     []RcloneImportItem
	Supported int
	Skipped   int
}

// RcloneImportItemResult reports the outcome of one remote during apply.
type RcloneImportItemResult struct {
	Remote      string
	Name        string
	Backend     string
	Protocol    string
	Address     string
	Status      string // imported, failed, skipped
	Reason      string
	Detail      string
	Error       string
	SessionOnly bool
	HostID      string
}

// RcloneImportResult reports every per-item apply outcome.
type RcloneImportResult struct {
	Path     string
	Items    []RcloneImportItemResult
	Imported int
	Failed   int
	Skipped  int
}

type rcloneExistingIndex struct {
	names     map[string]string
	addresses map[string]string
}

func newRcloneExistingIndex() *rcloneExistingIndex {
	return &rcloneExistingIndex{names: map[string]string{}, addresses: map[string]string{}}
}

func (idx *rcloneExistingIndex) addName(name, label string) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return
	}
	if _, exists := idx.names[name]; !exists {
		idx.names[name] = label
	}
}

func (idx *rcloneExistingIndex) addAddress(device rcloneconf.Device, label string) {
	key := rcloneconf.DescribeConnection(device)
	if key == "" {
		return
	}
	if _, exists := idx.addresses[key]; !exists {
		idx.addresses[key] = label
	}
}

func (idx *rcloneExistingIndex) duplicate(device rcloneconf.Device, label string) (bool, string) {
	if existing, ok := idx.names[strings.ToLower(strings.TrimSpace(device.Name))]; ok {
		return true, existing
	}
	if key := rcloneconf.DescribeConnection(device); key != "" {
		if existing, ok := idx.addresses[key]; ok {
			return true, existing
		}
	}
	return false, ""
}

func (idx *rcloneExistingIndex) addDevice(device rcloneconf.Device) {
	label := strings.TrimSpace(device.Name)
	if label == "" {
		label = device.Remote
	}
	idx.addName(device.Name, label)
	idx.addAddress(device, label)
}

func (e *Engine) loadRcloneExistingIndex(ctx context.Context) (*rcloneExistingIndex, error) {
	idx := newRcloneExistingIndex()
	if e == nil || e.Store == nil {
		return idx, nil
	}
	records, err := e.Store.ListHosts(ctx)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		label := strings.TrimSpace(record.Name)
		if label == "" {
			label = record.ID
		}
		idx.addName(record.Name, label)
		idx.addName(record.ID, label)
		switch record.Kind {
		case "s3":
			var cfg s3prov.Config
			if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil {
				if strings.TrimSpace(cfg.Name) != "" {
					idx.addName(cfg.Name, cfg.Name)
				}
				idx.addAddress(rcloneconf.Device{Protocol: "s3", S3Config: cfg}, label)
			}
		default:
			host, _, parseErr := parseNetworkHostRecord(record)
			if parseErr == nil {
				if strings.TrimSpace(host.Name) != "" {
					idx.addName(host.Name, host.Name)
				}
				idx.addAddress(rcloneconf.Device{Protocol: host.Protocol, NetworkHost: host}, label)
			} else if record.Kind == "ssh" {
				var cfg sshRecordConfig
				if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil {
					idx.addName(cfg.Name, label)
					address, port := config.SplitNetworkAddress(cfg.Addr, 22)
					idx.addAddress(rcloneconf.Device{Protocol: config.NetworkProtocolSSH, NetworkHost: config.NetworkHost{Address: address, Port: port}}, label)
				}
			}
		}
	}
	return idx, nil
}

// sshRecordConfig is a minimal migration shape for legacy SSH records when
// the full unified parser cannot decode them.
type sshRecordConfig struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

func buildRcloneItems(cfg *rcloneconf.Config, idx *rcloneExistingIndex) ([]RcloneImportItem, []rcloneconf.Device) {
	devices := rcloneconf.Map(cfg)
	items := make([]RcloneImportItem, 0, len(devices))
	for _, device := range devices {
		item := RcloneImportItem{
			Remote:    device.Remote,
			Name:      device.Name,
			Backend:   device.Backend,
			Protocol:  device.Protocol,
			Address:   device.Address,
			Supported: device.Supported,
			Reason:    device.Reason,
			Detail:    device.Detail,
		}
		if item.Supported {
			if duplicate, existing := idx.duplicate(device, item.Name); duplicate {
				item.Supported = false
				item.Duplicate = true
				item.Reason = rcloneconf.ReasonDuplicate
				item.Detail = existing
			} else {
				idx.addDevice(device)
			}
		}
		items = append(items, item)
	}
	return items, devices
}

// PreviewRcloneImport parses path and reports the devices that would be
// created. It never connects to remote hosts and never exposes credentials.
func (e *Engine) PreviewRcloneImport(path string) (RcloneImportPreview, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return RcloneImportPreview{}, errors.New("rclone config path is required")
	}
	cfg, err := rcloneconf.ParseFile(path)
	if err != nil {
		return RcloneImportPreview{}, err
	}
	idx, err := e.loadRcloneExistingIndex(context.Background())
	if err != nil {
		return RcloneImportPreview{}, err
	}
	items, _ := buildRcloneItems(cfg, idx)
	preview := RcloneImportPreview{Path: path, Items: items}
	for _, item := range items {
		if item.Supported {
			preview.Supported++
		} else {
			preview.Skipped++
		}
	}
	return preview, nil
}

// ApplyRcloneImport creates the selected supported devices (all supported
// devices when selection is empty) through the existing AddNetworkHost/AddS3
// paths. Each item is applied independently so one failure does not abort the
// rest. Credentials are stored in the system keychain; rclone.conf is read-only.
func (e *Engine) ApplyRcloneImport(ctx context.Context, path string, selection []string) (RcloneImportResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return RcloneImportResult{}, errors.New("rclone config path is required")
	}
	cfg, err := rcloneconf.ParseFile(path)
	if err != nil {
		return RcloneImportResult{}, err
	}
	idx, err := e.loadRcloneExistingIndex(ctx)
	if err != nil {
		return RcloneImportResult{}, err
	}

	selected := map[string]bool{}
	if len(selection) > 0 {
		available := map[string]bool{}
		for _, remote := range cfg.Remotes {
			available[strings.ToLower(strings.TrimSpace(remote.Name))] = true
		}
		for _, name := range selection {
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" {
				continue
			}
			if !available[key] {
				return RcloneImportResult{}, fmt.Errorf("unknown rclone remote %q", strings.TrimSpace(name))
			}
			selected[key] = true
		}
	}

	items, devices := buildRcloneItems(cfg, idx)
	result := RcloneImportResult{Path: path}
	for index, item := range items {
		if len(selected) > 0 && !selected[strings.ToLower(strings.TrimSpace(item.Remote))] {
			continue
		}
		device := devices[index]
		entry := RcloneImportItemResult{
			Remote:   item.Remote,
			Name:     item.Name,
			Backend:  item.Backend,
			Protocol: item.Protocol,
			Address:  item.Address,
			Reason:   item.Reason,
			Detail:   item.Detail,
		}
		if !item.Supported {
			entry.Status = "skipped"
			result.Skipped++
			result.Items = append(result.Items, entry)
			continue
		}
		hostID, sessionOnly, applyErr := e.applyRcloneDevice(ctx, device)
		if applyErr != nil {
			entry.Status = "failed"
			entry.Error = applyErr.Error()
			result.Failed++
			result.Items = append(result.Items, entry)
			continue
		}
		entry.Status = "imported"
		entry.HostID = hostID
		entry.SessionOnly = sessionOnly
		result.Imported++
		result.Items = append(result.Items, entry)
	}
	return result, nil
}

func (e *Engine) applyRcloneDevice(ctx context.Context, device rcloneconf.Device) (string, bool, error) {
	if device.Protocol == "s3" {
		var creds *s3prov.Credentials
		if device.S3Config.Manual {
			value := device.S3Creds
			creds = &value
		}
		p, sessionOnly, err := e.AddS3(ctx, device.S3Config, creds)
		if err != nil {
			return "", false, err
		}
		return string(p.HostID()), sessionOnly, nil
	}
	p, err := e.AddNetworkHost(ctx, device.NetworkHost, device.NetworkCreds)
	if err != nil {
		return "", false, err
	}
	hostID := p.HostID()
	sessionOnly := e.NetworkCredentialsSessionOnly(hostID)
	if p.Kind() == "ssh" {
		sessionOnly = sessionOnly || e.SSHPasswordSessionOnly(hostID)
	}
	return string(hostID), sessionOnly, nil
}
