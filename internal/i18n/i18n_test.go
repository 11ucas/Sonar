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

	if en.CategoryName("code", "Code Projects") != "Code Projects" {
		t.Fatalf("unexpected EN category name")
	}
	if zh.CategoryName("code", "Code Projects") != "代码项目" {
		t.Fatalf("unexpected ZH category name: %s", zh.CategoryName("code", "Code Projects"))
	}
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
	if zh.FavoriteLabelForKindOnPlatform("custom", "Downloads", "linux") != "Downloads" {
		t.Fatalf("expected custom folder label kept verbatim, got %s", zh.FavoriteLabelForKindOnPlatform("custom", "Downloads", "linux"))
	}
	if got := zh.RelTime(time.Now().Add(-5 * time.Minute)); got != "5分钟前" {
		t.Fatalf("unexpected ZH relative time: %s", got)
	}
	if en.ToggleLang() != LangZH || zh.ToggleLang() != LangEN {
		t.Fatalf("unexpected ToggleLang behavior")
	}
}

func TestMissingAndValidTimestamps(t *testing.T) {
	en := New(LangEN)
	zh := New(LangZH)
	for _, bundle := range []*Bundle{en, zh} {
		for _, missing := range []time.Time{{}, time.Unix(0, 0)} {
			if got := bundle.RelTime(missing); got != "--" {
				t.Fatalf("RelTime(%v) = %q, want --", missing, got)
			}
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
