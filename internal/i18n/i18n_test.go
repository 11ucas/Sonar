package i18n

import (
	"testing"
	"time"
)

func TestTranslationKeyParity(t *testing.T) {
	for k := range enMessages {
		if _, ok := zhMessages[k]; !ok {
			t.Errorf("missing zh-CN translation for key %q", k)
		}
	}
	for k := range zhMessages {
		if _, ok := enMessages[k]; !ok {
			t.Errorf("extra zh-CN key %q not present in enMessages", k)
		}
	}
}

func TestNormalizeAndDetectSystem(t *testing.T) {
	if got := Normalize("zh"); got != LangZH {
		t.Fatalf("expected %s, got %s", LangZH, got)
	}
	if got := Normalize("zh_CN.UTF-8"); got != LangZH {
		t.Fatalf("expected %s, got %s", LangZH, got)
	}
	if got := Normalize("en-US"); got != LangEN {
		t.Fatalf("expected %s, got %s", LangEN, got)
	}

	t.Setenv("SONAR_LANG", "zh_CN.UTF-8")
	if got := Normalize("auto"); got != LangZH {
		t.Fatalf("expected auto to detect %s from SONAR_LANG, got %s", LangZH, got)
	}

	t.Setenv("SONAR_LANG", "en_US.UTF-8")
	if got := Normalize(""); got != LangEN {
		t.Fatalf("expected empty to detect %s from SONAR_LANG, got %s", LangEN, got)
	}
}

func TestBundleHelpers(t *testing.T) {
	en := New(LangEN)
	zh := New(LangZH)

	if zh.FavoriteLabel("Downloads") != "下载" {
		t.Fatalf("unexpected ZH favorite label: %s", zh.FavoriteLabel("Downloads"))
	}
	if zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "darwin") != "文稿" {
		t.Fatalf("expected macOS ZH documents label '文稿', got %s", zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "darwin"))
	}
	if zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "windows") != "文档" {
		t.Fatalf("expected Windows ZH documents label '文档', got %s", zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "windows"))
	}
	if zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "linux") != "文档" {
		t.Fatalf("expected Linux ZH documents label '文档', got %s", zh.FavoriteLabelForKindOnPlatform("documents", "Documents", "linux"))
	}
	if zh.FavoriteLabelForKindOnPlatform("applications", "Applications", "darwin") != "应用程序" {
		t.Fatalf("unexpected ZH applications label: %s", zh.FavoriteLabelForKindOnPlatform("applications", "Applications", "darwin"))
	}
	if zh.FavoriteLabelForKindOnPlatform("pictures", "Pictures", "linux") != "图片" {
		t.Fatalf("unexpected ZH pictures label: %s", zh.FavoriteLabelForKindOnPlatform("pictures", "Pictures", "linux"))
	}
	for _, tc := range []struct{ kind, wantZH, wantEN string }{
		{"photos", "照片", "Photos"},
		{"videos", "视频", "Videos"},
		{"audio", "音频", "Audio"},
	} {
		if got := zh.FavoriteLabelForKindOnPlatform(tc.kind, "", ""); got != tc.wantZH {
			t.Fatalf("ZH %s label = %q, want %q", tc.kind, got, tc.wantZH)
		}
		if got := en.FavoriteLabelForKindOnPlatform(tc.kind, "", ""); got != tc.wantEN {
			t.Fatalf("EN %s label = %q, want %q", tc.kind, got, tc.wantEN)
		}
	}
	if zh.FavoriteLabelForKindOnPlatform("custom", "Downloads", "linux") != "Downloads" {
		t.Fatalf("expected custom folder label kept verbatim, got %s", zh.FavoriteLabelForKindOnPlatform("custom", "Downloads", "linux"))
	}
	if en.T("recent.section_today") != "Last 24 Hours" || en.T("recent.section_this_week") != "Last 7 Days" {
		t.Fatalf("unexpected EN recent section labels: %q / %q", en.T("recent.section_today"), en.T("recent.section_this_week"))
	}
	if en.ToggleLang() != LangZH || zh.ToggleLang() != LangEN {
		t.Fatalf("unexpected ToggleLang behavior")
	}
}

func TestCalendarTime(t *testing.T) {
	cst := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, cst)
	tests := []struct {
		name string
		lang string
		now  time.Time
		ts   time.Time
		want string
	}{
		{
			name: "zh today midnight",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 9, 0, 0, 0, 0, cst),
			want: "今天 00:00",
		},
		{
			name: "zh today future",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 9, 23, 59, 0, 0, cst),
			want: "今天 23:59",
		},
		{
			name: "zh yesterday",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 8, 23, 59, 0, 0, cst),
			want: "昨天 23:59",
		},
		{
			name: "zh day before yesterday",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 7, 23, 59, 0, 0, cst),
			want: "2026-12-07 23:59",
		},
		{
			name: "zh older",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2024, 3, 4, 5, 6, 0, 0, cst),
			want: "2024-03-04 05:06",
		},
		{
			name: "zh tomorrow absolute",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 10, 0, 0, 0, 0, cst),
			want: "2026-12-10 00:00",
		},
		{
			name: "en today",
			lang: LangEN,
			now:  now,
			ts:   time.Date(2026, 12, 9, 0, 0, 0, 0, cst),
			want: "Today 00:00",
		},
		{
			name: "en yesterday",
			lang: LangEN,
			now:  now,
			ts:   time.Date(2026, 12, 8, 23, 59, 0, 0, cst),
			want: "Yesterday 23:59",
		},
		{
			name: "en tomorrow absolute",
			lang: LangEN,
			now:  now,
			ts:   time.Date(2026, 12, 10, 0, 0, 0, 0, cst),
			want: "2026-12-10 00:00",
		},
		{
			name: "month boundary",
			lang: LangZH,
			now:  time.Date(2026, 12, 1, 0, 5, 0, 0, cst),
			ts:   time.Date(2026, 11, 30, 23, 59, 0, 0, cst),
			want: "昨天 23:59",
		},
		{
			name: "year boundary",
			lang: LangZH,
			now:  time.Date(2027, 1, 1, 0, 5, 0, 0, cst),
			ts:   time.Date(2026, 12, 31, 23, 59, 0, 0, cst),
			want: "昨天 23:59",
		},
		{
			name: "timezone crosses into today",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 8, 16, 30, 0, 0, time.UTC),
			want: "今天 00:30",
		},
		{
			name: "timezone stays yesterday",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 8, 15, 30, 0, 0, time.UTC),
			want: "昨天 23:30",
		},
		{
			name: "timezone crosses into day before",
			lang: LangZH,
			now:  now,
			ts:   time.Date(2026, 12, 7, 15, 30, 0, 0, time.UTC),
			want: "2026-12-07 23:30",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := New(tt.lang).CalendarTime(tt.ts, tt.now); got != tt.want {
				t.Fatalf("CalendarTime(%v, %v) = %q, want %q", tt.ts, tt.now, got, tt.want)
			}
		})
	}

	for _, lang := range []string{LangEN, LangZH} {
		for _, missing := range []time.Time{{}, time.Unix(0, 0)} {
			if got := New(lang).CalendarTime(missing, now); got != "--" {
				t.Fatalf("CalendarTime(%v) = %q, want --", missing, got)
			}
		}
	}
}

func TestMissingAndValidTimestamps(t *testing.T) {
	en := New(LangEN)
	zh := New(LangZH)
	for _, bundle := range []*Bundle{en, zh} {
		for _, missing := range []time.Time{{}, time.Unix(0, 0)} {
			if got := bundle.AbsTime(missing, "2006-01-02, 15:04"); got != "--" {
				t.Fatalf("AbsTime(%v) = %q, want --", missing, got)
			}
		}

		valid := time.Date(2024, 3, 4, 5, 6, 0, 0, time.UTC)
		if got := bundle.AbsTime(valid, "2006-01-02, 15:04"); got != "2024-03-04, 05:06" {
			t.Fatalf("AbsTime(%v) = %q, want formatted timestamp", valid, got)
		}
		preEpoch := time.Unix(0, 0).Add(-time.Second)
		if got := bundle.AbsTime(preEpoch, "2006-01-02, 15:04"); got == "--" {
			t.Fatalf("AbsTime(%v) unexpectedly treated a pre-epoch timestamp as missing", preEpoch)
		}
	}
}
