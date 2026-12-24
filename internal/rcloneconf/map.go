package rcloneconf

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
)

// Reason codes attached to skipped import items. UI layers localize these
// codes instead of displaying raw parser errors.
const (
	ReasonUnsupportedType     = "unsupported_type"
	ReasonUnsupportedProvider = "unsupported_provider"
	ReasonMissingType         = "missing_type"
	ReasonMissingField        = "missing_field"
	ReasonInvalidValue        = "invalid_value"
	ReasonDuplicate           = "duplicate"
)

// Device is one rclone remote mapped to a Sonar device configuration.
// Credentials are held only in memory and are never part of preview metadata.
type Device struct {
	Remote    string
	Name      string
	Backend   string // rclone backend: s3, sftp, smb, webdav
	Protocol  string // Sonar device kind/protocol: s3, ssh, smb, webdav
	Address   string // non-secret display location
	Supported bool
	Reason    string
	Detail    string

	NetworkHost  config.NetworkHost
	NetworkCreds config.NetworkCredentials
	S3Config     s3prov.Config
	S3Creds      s3prov.Credentials
}

// Map maps every remote section in cfg to a Sonar device candidate. Pure
// mapping never contacts remote servers; connection errors are reported by the
// engine during apply.
func Map(cfg *Config) []Device {
	if cfg == nil {
		return nil
	}
	out := make([]Device, 0, len(cfg.Remotes))
	for _, remote := range cfg.Remotes {
		out = append(out, MapRemote(remote))
	}
	return out
}

// MapRemote maps a single rclone remote.
func MapRemote(remote Remote) Device {
	backend := remote.Type()
	base := Device{Remote: remote.Name, Name: remote.Name, Backend: backend}
	if backend == "" {
		base.Reason = ReasonMissingType
		return base
	}
	switch backend {
	case "s3":
		return mapS3(remote, base)
	case "sftp":
		return mapSFTP(remote, base)
	case "smb":
		return mapSMB(remote, base)
	case "webdav":
		return mapWebDAV(remote, base)
	default:
		base.Reason = ReasonUnsupportedType
		base.Detail = backend
		return base
	}
}

func skipDevice(device Device, reason, detail string) Device {
	device.Supported = false
	device.Reason = reason
	device.Detail = detail
	return device
}

func mapS3(remote Remote, device Device) Device {
	device.Protocol = "s3"
	rawProvider := remote.Field("provider")
	rawEndpoint := remote.Field("endpoint")
	providerID, known := resolveS3Provider(rawProvider, rawEndpoint)
	if !known {
		return skipDevice(device, ReasonUnsupportedProvider, rawProvider)
	}
	preset, _ := s3prov.PresetByID(providerID)
	endpoint := strings.TrimSpace(rawEndpoint)
	if endpoint == "" && (providerID == s3prov.ProviderR2 || providerID == s3prov.ProviderCustom) {
		return skipDevice(device, ReasonMissingField, "endpoint")
	}
	if endpoint != "" {
		if !validHTTPURL(endpoint) {
			return skipDevice(device, ReasonInvalidValue, "endpoint")
		}
	}
	region := remote.Field("region")
	if region == "" {
		region = preset.DefaultRegion
	}
	region = s3prov.NormalizeRegion(providerID, region)
	if providerID != s3prov.ProviderAWS && !s3prov.ValidRegionSlug(region) {
		return skipDevice(device, ReasonInvalidValue, "region")
	}
	if preset.AutoEndpoint && endpoint == "" && s3prov.DeriveEndpoint(providerID, region) == "" {
		return skipDevice(device, ReasonInvalidValue, "region")
	}

	bucket := strings.TrimSpace(remote.Field("bucket", "bucket_name"))
	if bucket == "" {
		return skipDevice(device, ReasonMissingField, "bucket")
	}
	if strings.ContainsAny(bucket, "/\\\x00") {
		return skipDevice(device, ReasonInvalidValue, "bucket")
	}
	prefix := strings.TrimLeft(strings.TrimSpace(remote.Field("prefix")), "/")

	pathStyle := preset.DefaultPathStyle
	if rawBool := remote.Field("force_path_style", "path_style"); rawBool != "" {
		parsed, ok := parseBool(rawBool)
		if !ok {
			return skipDevice(device, ReasonInvalidValue, "force_path_style")
		}
		pathStyle = parsed
	}

	accessKey, _ := DecodeSecret(remote.Field("access_key_id"))
	secretKey, _ := DecodeSecret(remote.Field("secret_access_key"))
	sessionToken, _ := DecodeSecret(remote.Field("session_token"))
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	sessionToken = strings.TrimSpace(sessionToken)
	if accessKey == "" && secretKey != "" {
		return skipDevice(device, ReasonMissingField, "access_key_id")
	}
	if accessKey != "" && secretKey == "" {
		return skipDevice(device, ReasonMissingField, "secret_access_key")
	}
	requiresKeys := preset.ManualOnly || providerID == s3prov.ProviderR2
	if requiresKeys && accessKey == "" {
		return skipDevice(device, ReasonMissingField, "access_key_id")
	}

	cfg := s3prov.Config{
		Name:              remote.Name,
		Bucket:            bucket,
		Prefix:            prefix,
		Endpoint:          endpoint,
		Region:            region,
		Provider:          providerID,
		Manual:            accessKey != "" || secretKey != "",
		PathStyle:         pathStyle,
		ConditionalWrites: preset.DefaultConditionalWrites,
	}
	if !cfg.Manual {
		cfg.Profile = strings.TrimSpace(remote.Field("profile"))
	}
	device.S3Config = cfg
	device.S3Creds = s3prov.Credentials{AccessKey: accessKey, SecretKey: secretKey, SessionToken: sessionToken}
	device.Address = s3Address(cfg)
	device.Supported = true
	return device
}

func s3Address(cfg s3prov.Config) string {
	location := cfg.Bucket
	if prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/"); prefix != "" {
		location += "/" + prefix
	}
	endpoint := s3prov.EffectiveEndpoint(cfg)
	if endpoint == "" {
		endpoint = cfg.Region
	}
	if endpoint != "" {
		location += " · " + endpoint
	}
	return location
}

func resolveS3Provider(rawProvider, endpoint string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(rawProvider))
	compact := strings.NewReplacer("-", "", "_", "", " ", "").Replace(normalized)
	switch compact {
	case "":
		if strings.TrimSpace(endpoint) == "" {
			return s3prov.ProviderAWS, true
		}
		if inferred := s3prov.InferProviderFromEndpoint(endpoint); inferred != "" {
			return inferred, true
		}
		return s3prov.ProviderCustom, true
	case "aws", "amazon", "amazons3", "s3":
		return s3prov.ProviderAWS, true
	case "cloudflare", "cloudflarer2", "r2":
		return s3prov.ProviderR2, true
	case "alibaba", "alibabaoss", "aliyun", "aliyunoss", "oss":
		return s3prov.ProviderAliyunOSS, true
	case "tencent", "tencentcos", "cos", "qcloud":
		return s3prov.ProviderTencentCOS, true
	case "qiniu", "qiniukodo", "kodo":
		return s3prov.ProviderQiniuKodo, true
	case "volcengine", "volcenginetos", "volc", "tos":
		return s3prov.ProviderVolcengineTOS, true
	default:
		if strings.TrimSpace(endpoint) != "" {
			return s3prov.ProviderCustom, true
		}
		return "", false
	}
}

func mapSFTP(remote Remote, device Device) Device {
	device.Protocol = config.NetworkProtocolSSH
	rawHost := remote.Field("host")
	if rawHost == "" {
		return skipDevice(device, ReasonMissingField, "host")
	}
	user := remote.Field("user")
	if user == "" {
		return skipDevice(device, ReasonMissingField, "user")
	}
	host, port, status, detail := parseHostPort(rawHost, remote.Field("port"), 22)
	if status != "" {
		return skipDevice(device, status, detail)
	}
	keyPath := remote.Field("key_file")
	password, _ := DecodeSecret(remote.Field("pass"))
	keyPassphrase, _ := DecodeSecret(remote.Field("key_file_pass"))
	hostModel := config.NetworkHost{
		Protocol:   config.NetworkProtocolSSH,
		Name:       remote.Name,
		Address:    host,
		Port:       port,
		RootDir:    strings.TrimSpace(remote.Field("root")),
		Username:   user,
		KeyPath:    keyPath,
		AuthMethod: config.NetworkAuthPassword,
	}
	if keyPath != "" {
		hostModel.AuthMethod = config.NetworkAuthKey
	}
	hostModel = hostModel.Normalize()
	if err := hostModel.Validate(); err != nil {
		return skipDevice(device, ReasonInvalidValue, err.Error())
	}
	device.NetworkHost = hostModel
	device.NetworkCreds = config.NetworkCredentials{Password: password, KeyPassphrase: keyPassphrase}
	device.Address = sftpAddress(hostModel)
	device.Supported = true
	return device
}

func mapSMB(remote Remote, device Device) Device {
	device.Protocol = config.NetworkProtocolSMB
	rawHost := remote.Field("host")
	if rawHost == "" {
		return skipDevice(device, ReasonMissingField, "host")
	}
	share := remote.Field("share", "share_name")
	if share == "" {
		return skipDevice(device, ReasonMissingField, "share")
	}
	host, port, status, detail := parseHostPort(rawHost, remote.Field("port"), 445)
	if status != "" {
		return skipDevice(device, status, detail)
	}
	password, _ := DecodeSecret(remote.Field("pass"))
	domain := remote.Field("domain")
	hostModel := config.NetworkHost{
		Protocol:   config.NetworkProtocolSMB,
		Name:       remote.Name,
		Address:    host,
		Port:       port,
		RootDir:    strings.TrimSpace(remote.Field("root")),
		Share:      share,
		Username:   remote.Field("user"),
		AuthMethod: config.NetworkAuthPassword,
	}.Normalize()
	if err := hostModel.Validate(); err != nil {
		return skipDevice(device, ReasonInvalidValue, err.Error())
	}
	device.NetworkHost = hostModel
	device.NetworkCreds = config.NetworkCredentials{Password: password, Domain: domain}
	device.Address = smbAddress(hostModel)
	device.Supported = true
	return device
}

func mapWebDAV(remote Remote, device Device) Device {
	device.Protocol = config.NetworkProtocolWebDAV
	rawURL := remote.Field("url")
	if rawURL == "" {
		return skipDevice(device, ReasonMissingField, "url")
	}
	password, _ := DecodeSecret(remote.Field("pass"))
	bearer, _ := DecodeSecret(remote.Field("bearer_token"))
	authMethod := config.NetworkAuthPassword
	creds := config.NetworkCredentials{Password: password}
	if strings.TrimSpace(bearer) != "" {
		authMethod = config.NetworkAuthToken
		creds = config.NetworkCredentials{BearerToken: bearer}
	}
	hostModel := config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       remote.Name,
		Address:    rawURL,
		RootDir:    strings.TrimSpace(remote.Field("root")),
		Username:   remote.Field("user"),
		AuthMethod: authMethod,
	}.Normalize()
	if err := hostModel.Validate(); err != nil {
		detail := "url"
		if strings.Contains(err.Error(), "root") {
			detail = "root"
		}
		return skipDevice(device, ReasonInvalidValue, detail)
	}
	if err := config.ValidateNetworkCredentials(hostModel, creds); err != nil {
		return skipDevice(device, ReasonInvalidValue, "bearer_token")
	}
	device.NetworkHost = hostModel
	device.NetworkCreds = creds
	device.Address = strings.TrimSpace(hostModel.Address)
	device.Supported = true
	return device
}

func parseHostPort(rawHost, rawPort string, defaultPort int) (string, int, string, string) {
	hostPart := strings.TrimSpace(rawHost)
	embeddedPort := 0
	if host, portText, err := net.SplitHostPort(hostPart); err == nil {
		hostPart = host
		if parsed, parseErr := strconv.Atoi(portText); parseErr == nil && parsed > 0 && parsed <= 65535 {
			embeddedPort = parsed
		} else {
			return "", 0, ReasonInvalidValue, "port"
		}
	} else {
		hostPart = strings.Trim(hostPart, "[]")
	}
	if hostPart == "" {
		return "", 0, ReasonMissingField, "host"
	}
	port := defaultPort
	if rawPort != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(rawPort))
		if err != nil || parsed <= 0 || parsed > 65535 {
			return "", 0, ReasonInvalidValue, "port"
		}
		port = parsed
	} else if embeddedPort > 0 {
		port = embeddedPort
	}
	return hostPart, port, "", ""
}

func sftpAddress(host config.NetworkHost) string {
	address := config.JoinNetworkAddress(host.Address, host.Port, 22)
	if host.Username != "" {
		return host.Username + "@" + address
	}
	return address
}

func smbAddress(host config.NetworkHost) string {
	address := strings.TrimSpace(host.Address)
	if host.Port > 0 && host.Port != 445 {
		address = config.JoinNetworkAddress(address, host.Port, 445)
	}
	if host.Share != "" {
		address = strings.TrimRight(address, "/") + "/" + host.Share
	}
	if root := strings.Trim(host.RootDir, "/"); root != "" {
		address += "/" + root
	}
	return address
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	default:
		return false, false
	}
}

// DescribeConnection returns a stable, non-secret connection identity used for
// duplicate detection.
func DescribeConnection(device Device) string {
	switch device.Protocol {
	case "s3":
		endpoint := strings.ToLower(strings.TrimRight(s3prov.EffectiveEndpoint(device.S3Config), "/"))
		prefix := strings.Trim(strings.TrimSpace(device.S3Config.Prefix), "/")
		return fmt.Sprintf("s3|%s|%s|%s|%s",
			s3prov.ResolveProvider(device.S3Config.Provider, device.S3Config.Endpoint),
			strings.ToLower(strings.TrimSpace(device.S3Config.Bucket)),
			strings.ToLower(prefix), endpoint)
	case config.NetworkProtocolSSH:
		host := device.NetworkHost.Normalize()
		return fmt.Sprintf("ssh|%s|%d", strings.ToLower(strings.TrimSpace(host.Address)), defaultPort(host.Port, 22))
	case config.NetworkProtocolSMB:
		host := device.NetworkHost.Normalize()
		return fmt.Sprintf("smb|%s|%d|%s", strings.ToLower(strings.TrimSpace(host.Address)), defaultPort(host.Port, 445), strings.ToLower(strings.TrimSpace(host.Share)))
	case config.NetworkProtocolWebDAV:
		host := device.NetworkHost.Normalize()
		return "webdav|" + strings.TrimRight(strings.ToLower(strings.TrimSpace(host.Address)), "/")
	default:
		return ""
	}
}

func defaultPort(port, fallback int) int {
	if port > 0 {
		return port
	}
	return fallback
}
