package connectivity

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
)

const directInfoVersion = 1

// DirectCache is persisted alongside a paired relay client identity so a
// previously verified LAN endpoint can still be tried while the relay is down.
type DirectCache struct {
	HostID        string                 `json:"hostId"`
	Info          daemon.DirectInfo      `json:"info"`
	LastMode      string                 `json:"lastMode,omitempty"`
	LastCandidate daemon.DirectCandidate `json:"lastCandidate,omitempty"`
	UpdatedAt     int64                  `json:"updatedAt,omitempty"`
}

func directCachePath(identityDir, hostID string) string {
	safe := strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(strings.TrimSpace(hostID))
	return filepath.Join(identityDir, "sonar-connect-direct", safe+".json")
}

// LoadDirectCache reads cached LAN candidates for a paired host.
func LoadDirectCache(identityDir, hostID string) (DirectCache, error) {
	var cache DirectCache
	if strings.TrimSpace(identityDir) == "" || strings.TrimSpace(hostID) == "" {
		return cache, os.ErrNotExist
	}
	if err := loadJSONFile(directCachePath(identityDir, hostID), &cache); err != nil {
		return cache, err
	}
	return cache, nil
}

// SaveDirectCache atomically stores LAN candidates and the last confirmed path.
func SaveDirectCache(identityDir, hostID string, cache DirectCache) error {
	if strings.TrimSpace(identityDir) == "" || strings.TrimSpace(hostID) == "" {
		return nil
	}
	cache.HostID = hostID
	cache.UpdatedAt = time.Now().Unix()
	return saveJSONFile(directCachePath(identityDir, hostID), cache)
}

// RemoveDirectCache deletes cached LAN candidates for a removed paired host.
func RemoveDirectCache(identityDir, hostID string) error {
	if strings.TrimSpace(identityDir) == "" || strings.TrimSpace(hostID) == "" {
		return nil
	}
	err := os.Remove(directCachePath(identityDir, hostID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (h *Host) startLANListener() {
	if h.opts.DisableLAN {
		return
	}
	bind := strings.TrimSpace(h.opts.LANListenAddr)
	if bind == "" {
		bind = ":0"
	}
	bound, err := h.opts.Server.AddLANListener(bind)
	if err != nil {
		h.mu.Lock()
		h.lanError = err.Error()
		h.mu.Unlock()
		return
	}
	bindHost, portStr, err := net.SplitHostPort(bound)
	if err != nil {
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		return
	}
	// A wildcard IPv6 listener accepts IPv4 too; an IPv4-only bind must not
	// advertise IPv6 candidates that cannot reach it.
	ipv4Only := bindHost != "" && bindHost != "::" && net.ParseIP(bindHost).To4() != nil
	h.mu.Lock()
	h.lanPort = port
	h.lanIPv4Only = ipv4Only
	h.lanError = ""
	h.mu.Unlock()
	info := h.DirectInfo()
	h.mu.Lock()
	h.lanAvailable = info.Available
	if len(info.Candidates) > 0 {
		h.lanAddr = net.JoinHostPort(info.Candidates[0].Address, portStr)
	} else {
		h.lanAddr = bound
	}
	h.mu.Unlock()
}

// DirectInfo builds the authenticated /v1/direct advertisement for paired clients.
func (h *Host) DirectInfo() daemon.DirectInfo {
	info := daemon.DirectInfo{Version: directInfoVersion}
	if h.opts.DisableLAN {
		info.UnavailableReason = "disabled"
		return info
	}
	h.mu.RLock()
	port := h.lanPort
	ipv4Only := h.lanIPv4Only
	bindErr := h.lanError
	h.mu.RUnlock()
	if port <= 0 {
		info.UnavailableReason = "bind_failed"
		if bindErr == "" {
			info.UnavailableReason = "disabled"
		}
		return info
	}
	source := h.opts.CandidateAddresses
	if source == nil {
		source = lanCandidateAddresses
	}
	addresses := source()
	seen := make(map[string]bool, len(addresses))
	for _, raw := range addresses {
		addr := strings.TrimSpace(raw)
		if addr == "" || seen[addr] {
			continue
		}
		ip := net.ParseIP(addr)
		if ip == nil {
			continue
		}
		if ipv4Only && ip.To4() == nil {
			continue
		}
		seen[addr] = true
		info.Candidates = append(info.Candidates, daemon.DirectCandidate{Address: addr, Port: port})
	}
	if len(info.Candidates) == 0 {
		info.UnavailableReason = "no_lan_address"
		return info
	}
	info.Available = true
	return info
}

func isPrivateLANIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 10 || (v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31) || (v4[0] == 192 && v4[1] == 168)
	}
	// Unique local IPv6 addresses (fc00::/7).
	return (ip[0] & 0xfe) == 0xfc
}

func virtualInterfaceName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"docker", "veth", "br-", "virbr", "vmnet", "vboxnet", "utun", "tun", "tap", "tailscale", "zt", "wg"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// lanCandidateAddresses enumerates private interface addresses reachable by
// other devices on the same LAN. Virtual adapters are included but sorted last.
func lanCandidateAddresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type scored struct {
		addr  string
		score int
	}
	var found []scored
	seen := make(map[string]bool)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if !isPrivateLANIP(ip) {
				continue
			}
			text := ip.String()
			if seen[text] {
				continue
			}
			seen[text] = true
			score := 0
			if virtualInterfaceName(iface.Name) {
				score += 10
			}
			if ip.To4() == nil {
				score += 2
			}
			found = append(found, scored{addr: text, score: score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score < found[j].score
		}
		return found[i].addr < found[j].addr
	})
	out := make([]string, 0, len(found))
	for _, item := range found {
		out = append(out, item.addr)
	}
	return out
}

func localInterfaceSubnets() []*net.IPNet {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []*net.IPNet
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil {
				out = append(out, ipNet)
			}
		}
	}
	return out
}

func candidateSameSubnet(address string, subnets []*net.IPNet) bool {
	ip := net.ParseIP(strings.TrimSpace(address))
	if ip == nil {
		return false
	}
	for _, subnet := range subnets {
		if subnet.Contains(ip) {
			return true
		}
	}
	return false
}

func cloneDirectInfo(info daemon.DirectInfo) daemon.DirectInfo {
	out := info
	out.Candidates = append([]daemon.DirectCandidate(nil), info.Candidates...)
	return out
}

func encodeDirectCache(cache *DirectCache) []byte {
	raw, _ := json.Marshal(cache)
	return raw
}
