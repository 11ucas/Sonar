package trash

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestFormatRecycleBinIV2RoundTrip(t *testing.T) {
	deleted := time.Date(2026, 12, 31, 11, 22, 33, 123456700, time.FixedZone("CST", 8*60*60))
	longPath := `C:\` + strings.Repeat(`很长的目录\`, 60) + `项目`
	tests := []struct {
		name       string
		original   string
		wantStored string
	}{
		{name: "unicode", original: `C:\用户\阿尔法\文档 2026\文件夹`, wantStored: `C:\用户\阿尔法\文档 2026\文件夹`},
		{name: "long path", original: longPath, wantStored: longPath},
		{name: "extended prefix", original: `\\?\C:\Temp\项目`, wantStored: `C:\Temp\项目`},
		{name: "extended UNC", original: `\\?\UNC\server\share\folder`, wantStored: `\\server\share\folder`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := FormatRecycleBinI(tt.original, 0, deleted)
			if got := binary.LittleEndian.Uint64(raw[0:8]); got != 2 {
				t.Fatalf("version = %d, want 2", got)
			}
			if got := binary.LittleEndian.Uint64(raw[8:16]); got != 0 {
				t.Fatalf("size = %d, want 0", got)
			}
			units := utf16.Encode([]rune(tt.wantStored))
			wantLen := len(units) + 1
			if got := int(binary.LittleEndian.Uint32(raw[24:28])); got != wantLen {
				t.Fatalf("path length = %d, want %d (including UTF-16 NUL)", got, wantLen)
			}
			if len(raw) != 28+wantLen*2 {
				t.Fatalf("payload length = %d, want %d", len(raw), 28+wantLen*2)
			}
			if raw[len(raw)-2] != 0 || raw[len(raw)-1] != 0 {
				t.Fatalf("path is not NUL-terminated: % x", raw[len(raw)-2:])
			}

			parsed, err := ParseRecycleBinI(raw)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if parsed.Version != 2 {
				t.Fatalf("parsed version = %d, want 2", parsed.Version)
			}
			if parsed.OriginalPath != tt.wantStored {
				t.Fatalf("parsed path = %q, want %q", parsed.OriginalPath, tt.wantStored)
			}
			if parsed.Size != 0 {
				t.Fatalf("parsed size = %d, want 0", parsed.Size)
			}
			if !parsed.DeletedAt.Equal(deleted.UTC()) {
				t.Fatalf("parsed deletedAt = %v, want %v", parsed.DeletedAt, deleted.UTC())
			}
		})
	}

	raw := FormatRecycleBinI(`C:\Temp\folder`, 0, deleted)
	if _, err := ParseRecycleBinI(raw[:len(raw)-2]); err == nil {
		t.Fatal("expected error for truncated v2 path")
	}
}

func TestWindowsRecycleBinSIDAndPathSelection(t *testing.T) {
	validSID := "S-1-5-21-1000-1001-1002-1003"
	for _, sid := range []string{validSID, "S-1-5-18"} {
		if !validWindowsRecycleBinSID(sid) {
			t.Fatalf("expected valid SID %q", sid)
		}
	}
	for _, sid := range []string{
		"",
		"S-1-5",
		"S-2-5-18",
		"S-1-5-abc",
		"S-1-5-..",
		`S-1-5-21\..\evil`,
		`C:\S-1-5-18`,
	} {
		if validWindowsRecycleBinSID(sid) {
			t.Fatalf("expected invalid SID %q", sid)
		}
	}

	if got, want := windowsRecycleBinSIDDir(`C:\`, validSID), `C:\$Recycle.Bin\`+validSID; got != want {
		t.Fatalf("system volume recycle dir = %q, want %q", got, want)
	}
	if got, want := windowsRecycleBinSIDDir(`D:\Mount\`, validSID), `D:\Mount\$Recycle.Bin\`+validSID; got != want {
		t.Fatalf("mounted volume recycle dir = %q, want %q", got, want)
	}
	for input, want := range map[string]string{
		`C:\`:            `C:\`,
		`C:`:             `C:\`,
		`C:\Mount`:       `C:\Mount\`,
		`\\server\share`: "",
	} {
		if got := normalizeWindowsVolumeRoot(input); got != want {
			t.Fatalf("normalizeWindowsVolumeRoot(%q) = %q, want %q", input, got, want)
		}
	}
}

func eligibleWindowsFastTrashInput() windowsFastTrashInput {
	return windowsFastTrashInput{
		SourcePath:       `C:\Users\Alice\Documents\folder`,
		VolumeRoot:       `C:\`,
		FileSystem:       "NTFS",
		SourceVolumeID:   0x12345678,
		RecycleVolumeID:  0x12345678,
		SID:              "S-1-5-21-1000-1001-1002-1003",
		RecycleDirExists: true,
		IsDir:            true,
		NextID:           func() string { return "A1B2C3" },
	}
}

func TestPlanWindowsFastTrashDecisions(t *testing.T) {
	deleted := time.Date(2026, 12, 31, 3, 4, 5, 0, time.UTC)
	sidDir := `C:\$Recycle.Bin\S-1-5-21-1000-1001-1002-1003`

	plan, reason := planWindowsFastTrash(eligibleWindowsFastTrashInput(), deleted)
	if reason != fastTrashOK {
		t.Fatalf("eligible plan fallback reason = %q", reason)
	}
	if plan.SourcePath != `C:\Users\Alice\Documents\folder` ||
		plan.RecycleDir != sidDir ||
		plan.InfoPath != sidDir+`\$IA1B2C3` ||
		plan.DataPath != sidDir+`\$RA1B2C3` ||
		!plan.DeletedAt.Equal(deleted) {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	tests := []struct {
		name   string
		mutate func(*windowsFastTrashInput)
		want   windowsFastTrashFallbackReason
	}{
		{
			name:   "non NTFS",
			mutate: func(in *windowsFastTrashInput) { in.FileSystem = "exFAT" },
			want:   fastTrashFallbackNotNTFS,
		},
		{
			name:   "cross volume serial",
			mutate: func(in *windowsFastTrashInput) { in.RecycleVolumeID = 0x87654321 },
			want:   fastTrashFallbackCrossVolume,
		},
		{
			name:   "recycle bin disabled",
			mutate: func(in *windowsFastTrashInput) { in.RecycleDisabled = true },
			want:   fastTrashFallbackDisabled,
		},
		{
			name:   "missing recycle bin SID directory",
			mutate: func(in *windowsFastTrashInput) { in.RecycleDirExists = false },
			want:   fastTrashFallbackRecycleBinUnavailable,
		},
		{
			name:   "invalid SID",
			mutate: func(in *windowsFastTrashInput) { in.SID = `S-1-5-21\..\other` },
			want:   fastTrashFallbackInvalidSID,
		},
		{
			name:   "not a directory",
			mutate: func(in *windowsFastTrashInput) { in.IsDir = false },
			want:   fastTrashFallbackNotDirectory,
		},
		{
			name:   "reparse point",
			mutate: func(in *windowsFastTrashInput) { in.IsReparsePoint = true },
			want:   fastTrashFallbackReparsePoint,
		},
		{
			name:   "source outside volume root",
			mutate: func(in *windowsFastTrashInput) { in.SourcePath = `D:\Users\Alice\folder` },
			want:   fastTrashFallbackCrossVolume,
		},
		{
			name:   "source is volume root",
			mutate: func(in *windowsFastTrashInput) { in.SourcePath = `C:\` },
			want:   fastTrashFallbackUnsafePath,
		},
		{
			name:   "source inside recycle bin",
			mutate: func(in *windowsFastTrashInput) { in.SourcePath = sidDir + `\already` },
			want:   fastTrashFallbackUnsafePath,
		},
		{
			name: "mounted volume",
			mutate: func(in *windowsFastTrashInput) {
				in.SourcePath = `D:\Mount\Users\Alice\folder`
				in.VolumeRoot = `D:\Mount`
			},
			want: fastTrashOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := eligibleWindowsFastTrashInput()
			tt.mutate(&in)
			gotPlan, gotReason := planWindowsFastTrash(in, deleted)
			if gotReason != tt.want {
				t.Fatalf("fallback reason = %q, want %q", gotReason, tt.want)
			}
			if gotReason == fastTrashOK && tt.name == "mounted volume" {
				if gotPlan.InfoPath != `D:\Mount\$Recycle.Bin\S-1-5-21-1000-1001-1002-1003\$IA1B2C3` {
					t.Fatalf("mounted volume info path = %q", gotPlan.InfoPath)
				}
			}
		})
	}
}

func TestPlanWindowsFastTrashNameConflict(t *testing.T) {
	deleted := time.Date(2026, 12, 31, 3, 4, 5, 0, time.UTC)
	sidDir := `C:\$Recycle.Bin\S-1-5-21-1000-1001-1002-1003`

	ids := []string{"AAAAAA", "BBBBBB"}
	in := eligibleWindowsFastTrashInput()
	in.NextID = func() string {
		if len(ids) == 0 {
			return "CCCCCC"
		}
		id := ids[0]
		ids = ids[1:]
		return id
	}
	in.NameExists = func(path string) bool {
		return path == sidDir+`\$RAAAAAA`
	}
	plan, reason := planWindowsFastTrash(in, deleted)
	if reason != fastTrashOK || plan.DataPath != sidDir+`\$RBBBBBB` {
		t.Fatalf("conflict retry plan=%+v reason=%q", plan, reason)
	}

	in = eligibleWindowsFastTrashInput()
	in.NameExists = func(string) bool { return true }
	if _, reason := planWindowsFastTrash(in, deleted); reason != fastTrashFallbackNameConflict {
		t.Fatalf("all-conflict reason = %q, want %q", reason, fastTrashFallbackNameConflict)
	}
}

func TestPlanWindowsFastTrashPreservesDirectoryExtension(t *testing.T) {
	in := eligibleWindowsFastTrashInput()
	in.SourcePath = `C:\Users\Alice\Documents\folder.old`
	plan, reason := planWindowsFastTrash(in, time.Now())
	if reason != fastTrashOK {
		t.Fatalf("fallback reason = %q", reason)
	}
	sidDir := `C:\$Recycle.Bin\S-1-5-21-1000-1001-1002-1003`
	if plan.InfoPath != sidDir+`\$IA1B2C3.old` || plan.DataPath != sidDir+`\$RA1B2C3.old` {
		t.Fatalf("unexpected paths: info=%q data=%q", plan.InfoPath, plan.DataPath)
	}
}

func TestNewWindowsRecycleBinID(t *testing.T) {
	seen := make(map[string]bool)
	for range 64 {
		id, err := newWindowsRecycleBinID()
		if err != nil {
			t.Fatal(err)
		}
		if !validWindowsRecycleBinID(id) {
			t.Fatalf("generated invalid recycle bin ID %q", id)
		}
		if seen[id] {
			t.Fatalf("generated duplicate recycle bin ID %q", id)
		}
		seen[id] = true
	}
}

func TestNewTrashFuncUsesFallback(t *testing.T) {
	called := false
	fn := NewTrashFunc(func(path string) (string, error) {
		called = true
		return "fallback:" + path, nil
	})
	path := filepath.Join(t.TempDir(), "missing-item-for-fallback")
	got, err := fn(path)
	if err != nil {
		t.Fatal(err)
	}
	if !called || got != "fallback:"+path {
		t.Fatalf("fallback called=%v result=%q", called, got)
	}
}
