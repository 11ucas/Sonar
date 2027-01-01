package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestManagerLoadCSVTypedAPILocalGBKAndDelimiter(t *testing.T) {
	tmp := t.TempDir()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("姓名;城市;备注\n张三;北京;测试\n李四;上海;数据\n"))
	if err != nil {
		t.Fatal(err)
	}
	csvPath := filepath.Join(tmp, "people.csv")
	if err := os.WriteFile(csvPath, gbk, 0o644); err != nil {
		t.Fatal(err)
	}
	ent, _ := reg.Local().Stat(context.Background(), csvPath)
	plan := mgr.Resolve(ent)
	res, err := mgr.LoadCSV(plan.Token, 0, "")
	if err != nil {
		t.Fatalf("LoadCSV: %v", err)
	}
	if res.Delimiter != ";" || res.Encoding != "GB18030" || len(res.Headers) != 3 || res.Headers[0] != "姓名" || res.Rows[1][1] != "上海" {
		t.Fatalf("unexpected CSV response: %+v", res)
	}
	if res.Truncated || res.LoadedBytes != int64(len(gbk)) || res.TotalSize != int64(len(gbk)) {
		t.Fatalf("unexpected chunk metadata: %+v", res)
	}

	// Forced delimiter overrides auto-detection.
	forced, err := mgr.LoadCSV(plan.Token, 0, ",")
	if err != nil {
		t.Fatalf("LoadCSV forced delimiter: %v", err)
	}
	if forced.Delimiter != "," || len(forced.Headers) == 0 || forced.Headers[0] != "姓名;城市;备注" {
		t.Fatalf("forced comma parse mismatch: %+v", forced)
	}

	// .tsv auto-detection defaults to tab.
	tsvPath := filepath.Join(tmp, "items.tsv")
	if err := os.WriteFile(tsvPath, []byte("name\tqty\napple\t3\npear\t5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tsvEnt, _ := reg.Local().Stat(context.Background(), tsvPath)
	tsvPlan := mgr.Resolve(tsvEnt)
	tsvRes, err := mgr.LoadCSV(tsvPlan.Token, 0, "")
	if err != nil {
		t.Fatalf("LoadCSV tsv: %v", err)
	}
	if tsvRes.Delimiter != "\t" || len(tsvRes.Headers) != 2 || tsvRes.Rows[0][0] != "apple" || tsvRes.Rows[0][1] != "3" {
		t.Fatalf("unexpected TSV response: %+v", tsvRes)
	}

	if _, err := mgr.LoadCSV("", 0, ""); err == nil {
		t.Fatal("expected error for empty token")
	}
	if _, err := mgr.LoadCSV("unknown-token", 0, ""); err == nil {
		t.Fatal("expected error for invalid token")
	}

	// Tiny maxBytes truncates and preserves TotalSize so the UI can load more.
	part, err := mgr.LoadCSV(plan.Token, 12, "")
	if err != nil {
		t.Fatalf("LoadCSV truncated: %v", err)
	}
	if !part.Truncated || part.LoadedBytes != 12 || part.TotalSize != int64(len(gbk)) {
		t.Fatalf("expected truncated chunk: %+v", part)
	}

	// Hard cap is enforced even for huge requested limits.
	big := strings.Repeat("a,b\n", 4096)
	bigPath := filepath.Join(tmp, "big.csv")
	if err := os.WriteFile(bigPath, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	bigEnt, _ := reg.Local().Stat(context.Background(), bigPath)
	bigPlan := mgr.Resolve(bigEnt)
	all, err := mgr.LoadCSV(bigPlan.Token, 1<<60, "")
	if err != nil {
		t.Fatalf("LoadCSV clamped: %v", err)
	}
	if all.Truncated || all.LoadedBytes != int64(len(big)) {
		t.Fatalf("unexpected clamped full load: %+v", all)
	}
}
