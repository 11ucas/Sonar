package rcloneconf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
)

func TestRevealKnownRcloneVectors(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"YWFhYWFhYWFhYWFhYWFhYQ", ""},
		{"YWFhYWFhYWFhYWFhYWFhYXMaGgIlEQ", "potato"},
		{"YmJiYmJiYmJiYmJiYmJiYp3gcEWbAw", "potato"},
	} {
		got, err := Reveal(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("Reveal(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"YmJiYmJiYmJiYmJiYmJiYp*gcEWbAw", "aGVsbG8", ""} {
		if _, err := Reveal(bad); err == nil {
			t.Fatalf("Reveal(%q) expected error", bad)
		}
	}
}

func TestObscureAndDecodeSecret(t *testing.T) {
	encoded, err := Obscure("p@ss word/中文")
	if err != nil {
		t.Fatal(err)
	}
	revealed, err := Reveal(encoded)
	if err != nil || revealed != "p@ss word/中文" {
		t.Fatalf("round trip Reveal = %q, %v", revealed, err)
	}
	if got, obscured := DecodeSecret(encoded); !obscured || got != "p@ss word/中文" {
		t.Fatalf("DecodeSecret obscured = %q, %v", got, obscured)
	}
	for _, plain := range []string{"", "plain-secret", "0123456789abcdef", "not-a-password"} {
		got, obscured := DecodeSecret(plain)
		if obscured || got != plain {
			t.Fatalf("DecodeSecret(%q) = %q, %v; want plaintext", plain, got, obscured)
		}
	}
}

func TestParseMultipleRemotesAndErrors(t *testing.T) {
	data := "\ufeff# comment\r\n[alpha]\r\ntype = s3\r\nregion = us-east-1\r\n\r\n; another\r\n[beta]\r\n type = webdav \r\nurl = https://dav.example/files\r\npassword=x\r\n"
	cfg, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Remotes) != 2 {
		t.Fatalf("expected 2 remotes, got %d", len(cfg.Remotes))
	}
	if cfg.Remotes[0].Name != "alpha" || cfg.Remotes[0].Type() != "s3" || cfg.Remotes[0].Get("REGION") != "us-east-1" {
		t.Fatalf("unexpected alpha remote: %+v", cfg.Remotes[0])
	}
	if cfg.Remotes[1].Name != "beta" || cfg.Remotes[1].Get("url") != "https://dav.example/files" || cfg.Remotes[1].Get("password") != "x" {
		t.Fatalf("unexpected beta remote: %+v", cfg.Remotes[1])
	}

	for _, bad := range []string{
		"type = s3\n",
		"[broken\ntype = s3\n",
		"[]\ntype = s3\n",
		"[a]\nnot-a-pair\n",
		"[a]\ntype = s3\n[a]\ntype = sftp\n",
	} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("expected parse error for %q", bad)
		} else if strings.Contains(err.Error(), "secret-value") {
			t.Fatalf("parse error leaked value: %v", err)
		}
	}
}

func TestParseFileAndDefaultPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rclone.conf")
	if err := os.WriteFile(path, []byte("[web]\ntype = webdav\nurl = https://dav.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseFile(path)
	if err != nil || len(cfg.Remotes) != 1 {
		t.Fatalf("ParseFile = %+v, %v", cfg, err)
	}
	if _, err := ParseFile(filepath.Join(dir, "missing.conf")); err == nil {
		t.Fatal("expected missing file error")
	}
	if DefaultConfigPath() == "" {
		t.Fatal("expected default config path")
	}
}

func TestMapS3ProvidersAndCredentials(t *testing.T) {
	secret, err := Obscure("s3-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(`
[r2]
type = s3
provider = Cloudflare
endpoint = https://acct.r2.cloudflarestorage.com
bucket = photos
prefix = /albums/
access_key_id = ak-r2
secret_access_key = ` + secret + `
force_path_style = true

[oss]
type = s3
provider = Alibaba
region = oss-cn-hangzhou
bucket = oss-bucket
access_key_id = ak-oss
secret_access_key = plain-secret

[cos]
type = s3
provider = TencentCOS
region = ap-guangzhou
bucket = cos-bucket
access_key_id = ak-cos
secret_access_key = sk-cos

[kodo]
type = s3
provider = Qiniu
region = cn-east-1
bucket = kodo-bucket
access_key_id = ak-kodo
secret_access_key = sk-kodo

[tos]
type = s3
provider = Volcengine
region = cn-beijing
bucket = tos-bucket
access_key_id = ak-tos
secret_access_key = sk-tos

[oss-nocreds]
type = s3
provider = Alibaba
region = cn-hangzhou
bucket = oss-bucket

[custom]
type = s3
provider = Minio
endpoint = http://127.0.0.1:9000
region = us-east-1
bucket = local
access_key_id = minio
secret_access_key = minio-secret

[aws]
type = s3
bucket = aws-bucket

[nobucket]
type = s3
provider = AWS

[badprovider]
type = s3
provider = UnknownVendor
`)
	if err != nil {
		t.Fatal(err)
	}
	devices := Map(cfg)
	byName := map[string]Device{}
	for _, d := range devices {
		byName[d.Remote] = d
	}

	r2 := byName["r2"]
	if !r2.Supported || r2.Protocol != "s3" || r2.S3Config.Provider != s3prov.ProviderR2 ||
		r2.S3Config.Bucket != "photos" || r2.S3Config.Prefix != "albums/" || !r2.S3Config.PathStyle ||
		!r2.S3Config.Manual || r2.S3Creds.AccessKey != "ak-r2" || r2.S3Creds.SecretKey != "s3-secret" ||
		!strings.Contains(r2.Address, r2.S3Config.Bucket) || !strings.Contains(r2.Address, "r2.cloudflarestorage.com") {
		t.Fatalf("unexpected R2 mapping: %+v", r2)
	}
	if strings.Contains(r2.Address, "s3-secret") {
		t.Fatalf("address leaked secret: %q", r2.Address)
	}

	oss := byName["oss"]
	if !oss.Supported || oss.S3Config.Provider != s3prov.ProviderAliyunOSS || oss.S3Config.Region != "cn-hangzhou" {
		t.Fatalf("unexpected OSS mapping: %+v", oss)
	}
	if oss.S3Config.Endpoint != "" || s3prov.EffectiveEndpoint(oss.S3Config) != "https://s3.oss-cn-hangzhou.aliyuncs.com" {
		t.Fatalf("unexpected OSS endpoint: %+v", oss.S3Config)
	}
	if oss.S3Creds.SecretKey != "plain-secret" {
		t.Fatalf("expected plain secret passthrough, got %q", oss.S3Creds.SecretKey)
	}
	if oss.S3Config.Manual != true || oss.S3Config.PathStyle != false {
		t.Fatalf("unexpected OSS flags: %+v", oss.S3Config)
	}

	for _, tc := range []struct {
		name      string
		provider  string
		region    string
		effective string
	}{
		{"cos", s3prov.ProviderTencentCOS, "ap-guangzhou", "https://cos.ap-guangzhou.myqcloud.com"},
		{"kodo", s3prov.ProviderQiniuKodo, "cn-east-1", "https://s3.cn-east-1.qiniucs.com"},
		{"tos", s3prov.ProviderVolcengineTOS, "cn-beijing", "https://tos-s3-cn-beijing.volces.com"},
	} {
		dev := byName[tc.name]
		if !dev.Supported {
			t.Fatalf("%s should be supported: %+v", tc.name, dev)
		}
		if dev.S3Config.Provider != tc.provider || dev.S3Config.Region != tc.region || s3prov.EffectiveEndpoint(dev.S3Config) != tc.effective {
			t.Fatalf("unexpected %s mapping: %+v", tc.name, dev)
		}
		if dev.Supported && dev.Reason != "" {
			t.Fatalf("%s should not carry skip reason: %q", tc.name, dev.Reason)
		}
	}

	custom := byName["custom"]
	if !custom.Supported || custom.S3Config.Provider != s3prov.ProviderCustom || custom.S3Config.Endpoint != "http://127.0.0.1:9000" || !custom.S3Config.PathStyle {
		t.Fatalf("unexpected custom mapping: %+v", custom)
	}
	aws := byName["aws"]
	if !aws.Supported || aws.S3Config.Provider != s3prov.ProviderAWS || aws.S3Config.Region != "us-east-1" || aws.S3Config.Manual {
		t.Fatalf("unexpected AWS mapping: %+v", aws)
	}
	if nob := byName["nobucket"]; nob.Supported || nob.Reason != ReasonMissingField || nob.Detail != "bucket" {
		t.Fatalf("expected missing bucket skip, got %+v", nob)
	}
	if bad := byName["badprovider"]; bad.Supported || bad.Reason != ReasonUnsupportedProvider || bad.Detail != "UnknownVendor" {
		t.Fatalf("expected unsupported provider skip, got %+v", bad)
	}
	if nocreds := byName["oss-nocreds"]; nocreds.Supported || nocreds.Reason != ReasonMissingField || nocreds.Detail != "access_key_id" {
		t.Fatalf("expected missing access_key_id skip, got %+v", nocreds)
	}
	if byName["cos"].S3Config.Bucket != "cos-bucket" || byName["kodo"].S3Config.Bucket != "kodo-bucket" || byName["tos"].S3Config.Bucket != "tos-bucket" {
		t.Fatalf("expected vendor buckets mapped: %+v", byName)
	}
}

func TestMapNetworkBackendsAndSkipReasons(t *testing.T) {
	pass, _ := Obscure("dav-pass")
	sftpPass, _ := Obscure("ssh-pass")
	smbPass, _ := Obscure("smb-pass")
	cfg, err := Parse(`
[sftp]
type = sftp
host = nas.local
user = alice
port = 2222
key_file = ~/.ssh/id_ed25519
pass = ` + sftpPass + `
known_hosts_file = /etc/ssh/ssh_known_hosts

[sftp-hostport]
type = sftp
host = files.example:2200
user = bob

[smb]
type = smb
host = 192.168.1.20
user = carol
domain = CORP
share = team
pass = ` + smbPass + `

[webdav]
type = webdav
url = https://dav.example.com/files
vendor = nextcloud
user = dave
pass = ` + pass + `

[webdav-token]
type = webdav
url = http://dav.local/root
bearer_token = token-value

[drive]
type = drive
scope = drive

[missing-type]
scope = x

[bad-webdav]
type = webdav
url = https://user:secret@dav.example.com/files

[missing-share]
type = smb
host = nas.local
user = carol
`)
	if err != nil {
		t.Fatal(err)
	}
	devices := Map(cfg)
	byName := map[string]Device{}
	for _, d := range devices {
		byName[d.Remote] = d
	}

	sftp := byName["sftp"]
	if !sftp.Supported || sftp.Protocol != config.NetworkProtocolSSH || sftp.NetworkHost.Address != "nas.local" ||
		sftp.NetworkHost.Port != 2222 || sftp.NetworkHost.Username != "alice" ||
		sftp.NetworkHost.KeyPath != "~/.ssh/id_ed25519" || sftp.NetworkHost.AuthMethod != config.NetworkAuthKey ||
		sftp.NetworkCreds.Password != "ssh-pass" || sftp.Address != "alice@nas.local:2222" {
		t.Fatalf("unexpected SFTP mapping: %+v", sftp)
	}
	sftpHP := byName["sftp-hostport"]
	if !sftpHP.Supported || sftpHP.NetworkHost.Address != "files.example" || sftpHP.NetworkHost.Port != 2200 ||
		sftpHP.NetworkHost.AuthMethod != config.NetworkAuthPassword {
		t.Fatalf("unexpected SFTP host:port mapping: %+v", sftpHP)
	}

	smb := byName["smb"]
	if !smb.Supported || smb.Protocol != config.NetworkProtocolSMB || smb.NetworkHost.Address != "192.168.1.20" ||
		smb.NetworkHost.Port != 445 || smb.NetworkHost.Share != "team" || smb.NetworkHost.Username != "carol" ||
		smb.NetworkCreds.Domain != "CORP" || smb.NetworkCreds.Password != "smb-pass" || smb.Address != "192.168.1.20/team" {
		t.Fatalf("unexpected SMB mapping: %+v", smb)
	}

	webdav := byName["webdav"]
	if !webdav.Supported || webdav.Protocol != config.NetworkProtocolWebDAV ||
		webdav.NetworkHost.Address != "https://dav.example.com/files" || webdav.NetworkHost.Username != "dave" ||
		webdav.NetworkHost.AuthMethod != config.NetworkAuthPassword || webdav.NetworkCreds.Password != "dav-pass" {
		t.Fatalf("unexpected WebDAV mapping: %+v", webdav)
	}
	davToken := byName["webdav-token"]
	if !davToken.Supported || davToken.NetworkHost.AuthMethod != config.NetworkAuthToken || davToken.NetworkCreds.BearerToken != "token-value" || davToken.NetworkCreds.Password != "" {
		t.Fatalf("unexpected WebDAV token mapping: %+v", davToken)
	}

	if drive := byName["drive"]; drive.Supported || drive.Reason != ReasonUnsupportedType || drive.Detail != "drive" {
		t.Fatalf("expected drive skipped, got %+v", drive)
	}
	if mt := byName["missing-type"]; mt.Supported || mt.Reason != ReasonMissingType {
		t.Fatalf("expected missing type skipped, got %+v", mt)
	}
	if bw := byName["bad-webdav"]; bw.Supported || bw.Reason != ReasonInvalidValue || bw.Detail != "url" {
		t.Fatalf("expected invalid WebDAV URL skipped, got %+v", bw)
	}
	if ms := byName["missing-share"]; ms.Supported || ms.Reason != ReasonMissingField || ms.Detail != "share" {
		t.Fatalf("expected missing SMB share skipped, got %+v", ms)
	}
}

func TestMapMissingFieldsAndDuplicateConnectionIdentity(t *testing.T) {
	cfg, err := Parse(`
[no-host]
type = sftp
user = alice

[no-user]
type = sftp
host = example.com

[bad-port]
type = sftp
host = example.com
user = alice
port = 70000

[one]
type = sftp
host = example.com
port = 22
user = alice

[two]
type = sftp
host = EXAMPLE.COM
user = alice
port = 22
`)
	if err != nil {
		t.Fatal(err)
	}
	devices := Map(cfg)
	for _, tc := range []struct{ name, reason, detail string }{
		{"no-host", ReasonMissingField, "host"},
		{"no-user", ReasonMissingField, "user"},
		{"bad-port", ReasonInvalidValue, "port"},
	} {
		dev := deviceByName(devices, tc.name)
		if dev.Supported || dev.Reason != tc.reason || dev.Detail != tc.detail {
			t.Fatalf("unexpected %s mapping: %+v", tc.name, dev)
		}
	}
	one, two := deviceByName(devices, "one"), deviceByName(devices, "two")
	if !one.Supported || !two.Supported || DescribeConnection(one) != DescribeConnection(two) {
		t.Fatalf("expected identical connection identity for case variants: %q vs %q", DescribeConnection(one), DescribeConnection(two))
	}
}

func deviceByName(devices []Device, name string) Device {
	for _, d := range devices {
		if d.Remote == name {
			return d
		}
	}
	return Device{}
}
