package locations

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestParseServerAddress(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		protocol MountProtocol
		host     string
		port     string
		share    string
		scheme   string
		user     string
		display  string
		volName  string
	}{
		{"smb url", "smb://nas.local/share", ProtocolSMB, "nas.local", "", "share", "smb", "", "smb://nas.local/share", "share"},
		{"bare host", "nas.local/Photos", ProtocolSMB, "nas.local", "", "Photos", "smb", "", "smb://nas.local/Photos", "Photos"},
		{"double slash", "//nas.local/share", ProtocolSMB, "nas.local", "", "share", "smb", "", "smb://nas.local/share", "share"},
		{"unc input", `\\nas.local\share`, ProtocolSMB, "nas.local", "", "share", "smb", "", "smb://nas.local/share", "share"},
		{"smb user", "smb://alice@nas.local/share", ProtocolSMB, "nas.local", "", "share", "smb", "alice", "smb://nas.local/share", "share"},
		{"smb port", "smb://nas.local:445/share", ProtocolSMB, "nas.local", "445", "share", "smb", "", "smb://nas.local:445/share", "share"},
		{"afp", "afp://nas.local:548/Share", ProtocolAFP, "nas.local", "548", "Share", "afp", "", "afp://nas.local:548/Share", "Share"},
		{"nfs nested", "nfs://nas.local/export/photos", ProtocolNFS, "nas.local", "", "export/photos", "nfs", "", "nfs://nas.local/export/photos", "photos"},
		{"webdav", "webdav://nas.local/dav/root", ProtocolWebDAV, "nas.local", "", "dav/root", "http", "", "http://nas.local/dav/root", "root"},
		{"https", "https://nas.local:8443/dav", ProtocolWebDAV, "nas.local", "8443", "dav", "https", "", "https://nas.local:8443/dav", "dav"},
		{"webdav root", "http://nas.local", ProtocolWebDAV, "nas.local", "", "", "http", "", "http://nas.local", "nas.local"},
		{"ipv6", "smb://[fe80::1]/share", ProtocolSMB, "fe80::1", "", "share", "smb", "", "smb://[fe80::1]/share", "share"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseServerAddress(tc.raw)
			if err != nil {
				t.Fatalf("ParseServerAddress(%q) error: %v", tc.raw, err)
			}
			if got.Protocol != tc.protocol || got.Host != tc.host || got.Port != tc.port || got.Share != tc.share || got.Scheme != tc.scheme || got.User != tc.user {
				t.Fatalf("ParseServerAddress(%q) = %+v", tc.raw, got)
			}
			if got.DisplayURL() != tc.display {
				t.Fatalf("DisplayURL = %q, want %q", got.DisplayURL(), tc.display)
			}
			if got.DisplayName() != tc.volName {
				t.Fatalf("DisplayName = %q, want %q", got.DisplayName(), tc.volName)
			}
		})
	}
}

func TestParseServerAddressErrors(t *testing.T) {
	tests := []struct {
		raw  string
		kind NetworkErrorKind
	}{
		{"", NetworkErrEmptyAddress},
		{"   ", NetworkErrEmptyAddress},
		{"ftp://nas.local/share", NetworkErrUnsupportedProtocol},
		{"smb://", NetworkErrMissingHost},
		{"smb://nas.local", NetworkErrMissingShare},
		{"smb://alice:secret@nas.local/share", NetworkErrEmbeddedPassword},
		{"smb://nas.local/share?x=1", NetworkErrInvalidAddress},
		{"smb://nas.local/share#frag", NetworkErrInvalidAddress},
		{"smb://nas.local/a/b", NetworkErrInvalidAddress},
		{"smb://nas.local/../share", NetworkErrInvalidAddress},
		{"smb://nas.local/share\nrm -rf /", NetworkErrInvalidAddress},
		{"smb://bad host/share", NetworkErrInvalidAddress},
		{"smb://nas.local:99999/share", NetworkErrInvalidAddress},
	}
	for _, tc := range tests {
		_, err := ParseServerAddress(tc.raw)
		if err == nil {
			t.Fatalf("ParseServerAddress(%q) expected error", tc.raw)
		}
		if got := NetworkErrorKindOf(err); got != tc.kind {
			t.Fatalf("ParseServerAddress(%q) kind = %q, want %q (err=%v)", tc.raw, got, tc.kind, err)
		}
	}
}

func TestNetworkCredentialAccount(t *testing.T) {
	target := ServerTarget{Protocol: ProtocolSMB, Host: "NAS.Local", Port: "445", Share: "Share"}
	if got := NetworkCredentialAccount(target, "Alice"); got != "network|smb://nas.local:445/Share|Alice" {
		t.Fatalf("unexpected account key: %q", got)
	}
	target.User = "bob"
	if got := NetworkCredentialAccount(target, ""); got != "network|smb://nas.local:445/Share|bob" {
		t.Fatalf("expected target user fallback, got %q", got)
	}
}

func TestWindowsHelpers(t *testing.T) {
	driveCases := map[string]string{"z": "Z:", "Z:": "Z:", `Z:\`: "Z:", " z: ": "Z:"}
	for in, want := range driveCases {
		got, err := NormalizeWindowsDriveLetter(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeWindowsDriveLetter(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "1:", "ZZ", "Z:\\foo"} {
		if _, err := NormalizeWindowsDriveLetter(bad); NetworkErrorKindOf(err) != NetworkErrInvalidDrive {
			t.Fatalf("expected invalid drive for %q, got %v", bad, err)
		}
	}
	if got := NextAvailableWindowsDriveLetter(nil); got != "Z:" {
		t.Fatalf("next letter = %q", got)
	}
	if got := NextAvailableWindowsDriveLetter([]string{"Z:", "Y:", "X:"}); got != "W:" {
		t.Fatalf("next letter = %q", got)
	}
	var all []string
	for c := byte('D'); c <= byte('Z'); c++ {
		all = append(all, string(c)+":")
	}
	if got := NextAvailableWindowsDriveLetter(all); got != "" {
		t.Fatalf("expected no free letter, got %q", got)
	}

	uncCases := map[string]string{
		`\\server\share`:            `\\server\share`,
		`//server/share/`:           `\\server\share`,
		`\\server\share\sub folder`: `\\server\share\sub folder`,
		`\\server\\share`:           `\\server\share`,
	}
	for in, want := range uncCases {
		got, err := NormalizeWindowsUNC(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeWindowsUNC(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", `\\server`, `\\server\share\..\x`, `\\se rver\share`, `https://server/share`, `\\server\sha:re`} {
		if _, err := NormalizeWindowsUNC(bad); NetworkErrorKindOf(err) != NetworkErrInvalidUNC {
			t.Fatalf("expected invalid UNC for %q, got %v", bad, err)
		}
	}
	if got := WindowsShareLabel(`\\server\My Share`); got != "My Share" {
		t.Fatalf("WindowsShareLabel = %q", got)
	}
	if got := WindowsCredentialKey(`\\Server\Share\`, "Alice"); got != `windows|\\server\share|alice` {
		t.Fatalf("WindowsCredentialKey = %q", got)
	}

	req, err := ValidateWindowsMapRequest(WindowsMapRequest{Drive: "z", UNC: "//server/share/", Username: " Alice "})
	if err != nil {
		t.Fatal(err)
	}
	if req.Drive != "Z:" || req.UNC != `\\server\share` || req.Username != "Alice" {
		t.Fatalf("unexpected normalized request: %+v", req)
	}
	if _, err := ValidateWindowsMapRequest(WindowsMapRequest{Drive: "bad", UNC: `\\server\share`}); NetworkErrorKindOf(err) != NetworkErrInvalidDrive {
		t.Fatalf("expected invalid drive, got %v", err)
	}

	codeCases := map[uint32]NetworkErrorKind{
		1326: NetworkErrAuthFailed,
		86:   NetworkErrAuthFailed,
		5:    NetworkErrPermission,
		53:   NetworkErrNotFound,
		67:   NetworkErrNotFound,
		1219: NetworkErrCredentialConflict,
		85:   NetworkErrDriveInUse,
		1231: NetworkErrUnreachable,
		121:  NetworkErrTimeout,
		9999: NetworkErrUnknown,
	}
	for code, want := range codeCases {
		if got := ClassifyWindowsNetworkError(code); got != want {
			t.Fatalf("ClassifyWindowsNetworkError(%d) = %q, want %q", code, got, want)
		}
	}
	if got := ClassifyWindowsNetworkErrorText("The password is incorrect"); got != NetworkErrAuthFailed {
		t.Fatalf("text classification auth = %q", got)
	}
	if got := ClassifyWindowsNetworkErrorText("network path not found"); got != NetworkErrNotFound {
		t.Fatalf("text classification not found = %q", got)
	}
}

func TestPathWithinWindowsDrive(t *testing.T) {
	tests := []struct {
		dir  string
		root string
		want bool
	}{
		{`Z:\`, `Z:\`, true},
		{`z:\folder`, `Z:\`, true},
		{`z:/folder/file.txt`, `Z:`, true},
		{`Z:`, `Z:\`, true},
		{`ZA:\folder`, `Z:\`, false},
		{`Y:\folder`, `Z:\`, false},
		{``, `Z:\`, false},
	}
	for _, tc := range tests {
		if got := PathWithinWindowsDrive(tc.dir, tc.root); got != tc.want {
			t.Fatalf("PathWithinWindowsDrive(%q, %q) = %v, want %v", tc.dir, tc.root, got, tc.want)
		}
	}
}

func TestBuildMacMountCommand(t *testing.T) {
	smbTarget, err := ParseServerAddress("smb://nas.local/share")
	if err != nil {
		t.Fatal(err)
	}
	bin, args, err := BuildMacMountCommand(MacMountRequest{Target: smbTarget, MountPoint: "/mnt/share"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_smbfs" || len(args) != 4 || args[0] != "-o" || args[1] != "nopassprompt" || args[2] != "//nas.local/share" || args[3] != "/mnt/share" {
		t.Fatalf("unexpected SMB guest command: %s %v", bin, args)
	}

	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: smbTarget, Username: "alice", Password: "p@ss:w/ord", MountPoint: "/mnt/share"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_smbfs" || args[2] != "//alice:p%40ss%3Aw%2Ford@nas.local/share" {
		t.Fatalf("unexpected SMB credential command: %s %v", bin, args)
	}
	for _, arg := range args {
		if strings.Contains(arg, "p@ss:w/ord") {
			t.Fatalf("raw password leaked in args: %v", args)
		}
	}

	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: smbTarget, Username: "alice", MountPoint: "/mnt/share"})
	if err != nil {
		t.Fatal(err)
	}
	if args[2] != "//alice@nas.local/share" {
		t.Fatalf("unexpected SMB user-only URL: %v", args)
	}

	afpTarget, _ := ParseServerAddress("afp://nas.local:548/Share")
	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: afpTarget, Username: "alice", Password: "pw", MountPoint: "/mnt/afp"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_afp" || len(args) != 2 || args[0] != "afp://alice:pw@nas.local:548/Share" || args[1] != "/mnt/afp" {
		t.Fatalf("unexpected AFP command: %s %v", bin, args)
	}

	nfsTarget, _ := ParseServerAddress("nfs://nas.local/export/photos")
	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: nfsTarget, Username: "alice", Password: "ignored", MountPoint: "/mnt/nfs"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_nfs" || len(args) != 4 || args[0] != "-o" || args[1] != "soft,intr" || args[2] != "nas.local:/export/photos" || args[3] != "/mnt/nfs" {
		t.Fatalf("unexpected NFS command: %s %v", bin, args)
	}

	davTarget, _ := ParseServerAddress("webdav://nas.local/dav/root")
	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: davTarget, Username: "alice", Password: "pw", MountPoint: "/mnt/dav"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_webdav" || len(args) != 3 || args[0] != "-S" || args[1] != "http://alice:pw@nas.local/dav/root" || args[2] != "/mnt/dav" {
		t.Fatalf("unexpected WebDAV command: %s %v", bin, args)
	}

	httpsTarget, _ := ParseServerAddress("https://nas.local/dav")
	bin, args, err = BuildMacMountCommand(MacMountRequest{Target: httpsTarget, Username: "alice", Password: "pw", MountPoint: "/mnt/davs"})
	if err != nil {
		t.Fatal(err)
	}
	if bin != "/sbin/mount_webdav" || len(args) != 4 || args[0] != "-S" || args[1] != "-s" || args[2] != "https://alice:pw@nas.local/dav" {
		t.Fatalf("unexpected WebDAV HTTPS command: %s %v", bin, args)
	}

	if _, _, err := BuildMacMountCommand(MacMountRequest{Target: smbTarget}); NetworkErrorKindOf(err) != NetworkErrInvalidAddress {
		t.Fatalf("expected invalid mount request error, got %v", err)
	}
}

func TestSanitizeMountTextAndClassify(t *testing.T) {
	raw := "mount_smbfs: //alice:s3cret@nas.local/share: Authentication error for s3cret"
	clean := SanitizeMountText(raw, "s3cret")
	if strings.Contains(clean, "s3cret") || strings.Contains(clean, "alice:") {
		t.Fatalf("sanitized text leaked credentials: %q", clean)
	}
	if !strings.Contains(clean, "//***@nas.local/share") {
		t.Fatalf("expected redacted userinfo: %q", clean)
	}

	authErr := ClassifyMountError(context.Background(), "mount_smbfs: server rejected the connection: Authentication error (s3cret)", errors.New("exit status 1"), "s3cret")
	if NetworkErrorKindOf(authErr) != NetworkErrAuthFailed {
		t.Fatalf("expected auth error, got %v", authErr)
	}
	if strings.Contains(authErr.Error(), "s3cret") {
		t.Fatalf("classified error leaked secret: %v", authErr)
	}
	if got := NetworkErrorKindOf(ClassifyMountError(context.Background(), "mount_smbfs: server connection failed: No route to host", errors.New("exit status 1"))); got != NetworkErrUnreachable {
		t.Fatalf("expected unreachable, got %q", got)
	}
	if got := NetworkErrorKindOf(ClassifyMountError(context.Background(), "No such file or directory", errors.New("exit status 1"))); got != NetworkErrNotFound {
		t.Fatalf("expected not found, got %q", got)
	}
	if got := NetworkErrorKindOf(ClassifyMountError(context.Background(), "mount_smbfs: Permission denied", errors.New("exit status 1"))); got != NetworkErrPermission {
		t.Fatalf("expected permission, got %q", got)
	}
	if got := NetworkErrorKindOf(ClassifyMountError(context.Background(), "", errors.New("exit status 1"))); got != NetworkErrUnknown {
		t.Fatalf("expected unknown, got %q", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := NetworkErrorKindOf(ClassifyMountError(ctx, "", errors.New("signal: killed"))); got != NetworkErrCanceled {
		t.Fatalf("expected canceled, got %q", got)
	}
}

func TestMountPointHelpers(t *testing.T) {
	if got, want := DefaultMacNetworkMountsRoot("/Users/alice"), filepath.Join("/Users/alice", "Library", "Application Support", "sonar", "Volumes"); got != want {
		t.Fatalf("unexpected root: %q, want %q", got, want)
	}
	if DefaultMacNetworkMountsRoot("") != "" {
		t.Fatal("expected empty root for empty home")
	}
	nameCases := map[string]string{
		`My:Share/Name`:  "My_Share_Name",
		"  .hidden.  ":   "hidden",
		"..":             "volume",
		"":               "volume",
		`a\b*c?"d<e>f|g`: "a_b_c__d_e_f_g",
	}
	for in, want := range nameCases {
		if got := SanitizeMountName(in); got != want {
			t.Fatalf("SanitizeMountName(%q) = %q, want %q", in, got, want)
		}
	}
	long := SanitizeMountName(strings.Repeat("a", 100))
	if len([]rune(long)) != 64 {
		t.Fatalf("expected 64 rune truncation, got %d", len([]rune(long)))
	}
}

type fakeCredentialStore struct {
	values map[string]string
	fail   error
}

func (f *fakeCredentialStore) key(service, account string) string { return service + "|" + account }
func (f *fakeCredentialStore) Get(service, account string) (string, error) {
	if f.fail != nil {
		return "", f.fail
	}
	v, ok := f.values[f.key(service, account)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (f *fakeCredentialStore) Set(service, account, secret string) error {
	if f.fail != nil {
		return f.fail
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[f.key(service, account)] = secret
	return nil
}
func (f *fakeCredentialStore) Delete(service, account string) error {
	if f.fail != nil {
		return f.fail
	}
	delete(f.values, f.key(service, account))
	return nil
}

func TestNetworkCredentialStore(t *testing.T) {
	store := &fakeCredentialStore{}
	account := "network|smb://nas.local/share|alice"
	if _, ok, err := LoadNetworkCredential(store, account); err != nil || ok {
		t.Fatalf("expected missing credential, ok=%v err=%v", ok, err)
	}
	if err := SaveNetworkCredential(store, account, " s3cret "); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := LoadNetworkCredential(store, account); err != nil || !ok || got != " s3cret " {
		t.Fatalf("loaded credential = %q, ok=%v, err=%v", got, ok, err)
	}
	if _, exists := store.values[NetworkCredentialService+"|"+account]; !exists {
		t.Fatalf("expected keyring service %q to be used", NetworkCredentialService)
	}
	if err := SaveNetworkCredential(store, account, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := LoadNetworkCredential(store, account); ok {
		t.Fatal("expected empty save to delete credential")
	}
	if err := SaveNetworkCredential(store, "", "x"); NetworkErrorKindOf(err) != NetworkErrInvalidAddress {
		t.Fatalf("expected invalid account error, got %v", err)
	}
	store.fail = errors.New("keychain locked")
	if _, _, err := LoadNetworkCredential(store, account); NetworkErrorKindOf(err) != NetworkErrUnknown {
		t.Fatalf("expected wrapped keychain error, got %v", err)
	}
}
