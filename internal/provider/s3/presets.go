package s3

import (
	"fmt"
	"net/url"
	"strings"
)

const (
	ProviderAWS           = "aws"
	ProviderR2            = "r2"
	ProviderAliyunOSS     = "aliyun-oss"
	ProviderTencentCOS    = "tencent-cos"
	ProviderQiniuKodo     = "qiniu-kodo"
	ProviderVolcengineTOS = "volcengine-tos"
	ProviderCustom        = "custom"
)

// Preset describes static defaults and capabilities for a supported S3-compatible provider.
type Preset struct {
	ID                       string
	DefaultRegion            string
	DefaultPathStyle         bool
	DefaultConditionalWrites bool
	ManualOnly               bool
	AutoEndpoint             bool
	Badge                    string
}

var presets = []Preset{
	{
		ID:                       ProviderAWS,
		DefaultRegion:            "us-east-1",
		DefaultPathStyle:         false,
		DefaultConditionalWrites: true,
		Badge:                    "AWS S3",
	},
	{
		ID:                       ProviderR2,
		DefaultRegion:            "auto",
		DefaultPathStyle:         true,
		DefaultConditionalWrites: true,
		Badge:                    "R2",
	},
	{
		ID:                       ProviderAliyunOSS,
		DefaultRegion:            "cn-hangzhou",
		DefaultPathStyle:         false,
		DefaultConditionalWrites: false,
		ManualOnly:               true,
		AutoEndpoint:             true,
		Badge:                    "OSS",
	},
	{
		ID:                       ProviderTencentCOS,
		DefaultRegion:            "ap-guangzhou",
		DefaultPathStyle:         false,
		DefaultConditionalWrites: false,
		ManualOnly:               true,
		AutoEndpoint:             true,
		Badge:                    "COS",
	},
	{
		ID:                       ProviderQiniuKodo,
		DefaultRegion:            "cn-east-1",
		DefaultPathStyle:         false,
		DefaultConditionalWrites: false,
		ManualOnly:               true,
		AutoEndpoint:             true,
		Badge:                    "Kodo",
	},
	{
		ID:                       ProviderVolcengineTOS,
		DefaultRegion:            "cn-beijing",
		DefaultPathStyle:         false,
		DefaultConditionalWrites: false,
		ManualOnly:               true,
		AutoEndpoint:             true,
		Badge:                    "TOS",
	},
	{
		ID:                       ProviderCustom,
		DefaultRegion:            "us-east-1",
		DefaultPathStyle:         true,
		DefaultConditionalWrites: false,
		Badge:                    "S3",
	},
}

// Presets returns all supported S3-compatible provider presets in display order.
func Presets() []Preset {
	out := make([]Preset, len(presets))
	copy(out, presets)
	return out
}

// PresetByID looks up a known preset by ID.
func PresetByID(id string) (Preset, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// IsKnownProvider reports whether id matches a supported preset ID.
func IsKnownProvider(id string) bool {
	_, ok := PresetByID(id)
	return ok
}

// ResolveProvider returns an explicit known provider ID or infers one from endpoint for legacy records.
func ResolveProvider(providerID, endpoint string) string {
	if p, ok := PresetByID(providerID); ok {
		return p.ID
	}
	return InferProviderFromEndpoint(endpoint)
}

// InferProviderFromEndpoint infers a provider preset from a stored endpoint URL.
func InferProviderFromEndpoint(endpoint string) string {
	raw := strings.TrimSpace(endpoint)
	if raw == "" {
		return ProviderAWS
	}
	host := ""
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		host = strings.ToLower(u.Hostname())
	} else {
		host = strings.ToLower(raw)
	}
	switch {
	case strings.HasSuffix(host, ".r2.cloudflarestorage.com"):
		return ProviderR2
	case strings.HasSuffix(host, ".aliyuncs.com"):
		return ProviderAliyunOSS
	case strings.HasSuffix(host, ".myqcloud.com"):
		return ProviderTencentCOS
	case strings.HasSuffix(host, ".qiniucs.com"):
		return ProviderQiniuKodo
	case strings.HasSuffix(host, ".volces.com"), strings.HasSuffix(host, ".ivolces.com"):
		return ProviderVolcengineTOS
	default:
		return ProviderCustom
	}
}

// BadgeLabel returns the short badge text for an object storage provider.
func BadgeLabel(providerID, endpoint string) string {
	resolved := ResolveProvider(providerID, endpoint)
	if p, ok := PresetByID(resolved); ok {
		return p.Badge
	}
	return "S3"
}

// NormalizeRegion normalizes vendor-specific region inputs (such as Aliyun's oss- prefix).
func NormalizeRegion(providerID, region string) string {
	region = strings.TrimSpace(region)
	if ResolveProvider(providerID, "") == ProviderAliyunOSS {
		lower := strings.ToLower(region)
		if strings.HasPrefix(lower, "oss-") && len(region) > 4 {
			region = region[4:]
		}
	}
	return region
}

// ValidRegionSlug reports whether region is a valid DNS label for endpoint derivation.
func ValidRegionSlug(region string) bool {
	if region == "" || len(region) > 63 {
		return false
	}
	for i := 0; i < len(region); i++ {
		c := region[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '-' {
			return false
		}
		if (i == 0 || i == len(region)-1) && c == '-' {
			return false
		}
	}
	return true
}

// DeriveEndpoint computes the default public S3-compatible endpoint for a preset and region.
func DeriveEndpoint(providerID, region string) string {
	resolved := ResolveProvider(providerID, "")
	norm := strings.ToLower(NormalizeRegion(resolved, region))
	if !ValidRegionSlug(norm) {
		return ""
	}
	switch resolved {
	case ProviderAliyunOSS:
		return fmt.Sprintf("https://s3.oss-%s.aliyuncs.com", norm)
	case ProviderTencentCOS:
		return fmt.Sprintf("https://cos.%s.myqcloud.com", norm)
	case ProviderQiniuKodo:
		return fmt.Sprintf("https://s3.%s.qiniucs.com", norm)
	case ProviderVolcengineTOS:
		return fmt.Sprintf("https://tos-s3-%s.volces.com", norm)
	default:
		return ""
	}
}

// EffectiveEndpoint returns the explicit endpoint override if set, or the derived endpoint for presets that support it.
func EffectiveEndpoint(cfg Config) string {
	if ep := strings.TrimSpace(cfg.Endpoint); ep != "" {
		return ep
	}
	return DeriveEndpoint(cfg.Provider, cfg.Region)
}
