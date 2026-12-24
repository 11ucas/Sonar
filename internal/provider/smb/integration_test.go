package smb

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// TestLiveSMBIntegration exercises a real SMB2/3 server when explicitly
// configured through the environment. It is skipped by default so unit tests
// and CGO_ENABLED=0 builds never require an external Samba/NAS service.
//
// Example:
//
//	SONAR_SMB_TEST_ADDR=127.0.0.1:1445 SONAR_SMB_TEST_SHARE=share \
//	SONAR_SMB_TEST_USER=user SONAR_SMB_TEST_PASSWORD=pass go test -run TestLiveSMB -v ./internal/provider/smb
func TestLiveSMBIntegration(t *testing.T) {
	addr := os.Getenv("SONAR_SMB_TEST_ADDR")
	if addr == "" {
		t.Skip("set SONAR_SMB_TEST_ADDR/SHARE/USER/PASSWORD to run real SMB integration test")
	}
	share := os.Getenv("SONAR_SMB_TEST_SHARE")
	if share == "" {
		t.Fatal("SONAR_SMB_TEST_SHARE is required")
	}
	p := New(Config{
		HostID:   "smb-live",
		Name:     "Live SMB",
		Addr:     addr,
		Share:    share,
		Root:     os.Getenv("SONAR_SMB_TEST_ROOT"),
		Domain:   os.Getenv("SONAR_SMB_TEST_DOMAIN"),
		Username: os.Getenv("SONAR_SMB_TEST_USER"),
		Password: os.Getenv("SONAR_SMB_TEST_PASSWORD"),
		Timeout:  10 * time.Second,
	})
	ctx := context.Background()
	if err := p.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer p.Close()

	dir := "/sonar-smb-test-" + time.Now().Format("20060102150405.000000000")
	if err := p.Mkdir(ctx, dir); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	defer p.DeletePermanent(ctx, dir)

	file := dir + "/hello.txt"
	if err := p.WriteFile(ctx, file, strings.NewReader("hello smb"), time.Time{}); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	st, err := p.Stat(ctx, file)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Size != 9 {
		t.Fatalf("size = %d", st.Size)
	}
	entries, err := p.ListDir(ctx, dir)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("ListDir entries=%+v err=%v", entries, err)
	}
	rc, size, err := p.OpenRead(ctx, file, provider.ReadRange{Offset: 6, Length: 3})
	if err != nil {
		t.Fatalf("OpenRead: %v", err)
	}
	data, readErr := io.ReadAll(rc)
	_ = rc.Close()
	if readErr != nil || string(data) != "smb" || size != 9 {
		t.Fatalf("OpenRead data=%q size=%d err=%v", data, size, readErr)
	}
	if err := p.WriteFile(ctx, file, strings.NewReader("stale"), st.ModTime.Add(time.Hour)); err == nil {
		t.Fatal("expected conflict on stale mtime")
	}
	if err := p.Rename(ctx, file, dir+"/renamed.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := p.Copy(ctx, dir+"/renamed.txt", dir+"/copy.txt"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	trashed, err := p.MoveToTrash(ctx, dir+"/copy.txt")
	if err != nil {
		t.Fatalf("MoveToTrash: %v", err)
	}
	if err := p.DeletePermanent(ctx, trashed); err != nil {
		t.Fatalf("DeletePermanent trashed: %v", err)
	}
	if err := p.DeletePermanent(ctx, dir); err != nil {
		t.Fatalf("DeletePermanent dir: %v", err)
	}
}
