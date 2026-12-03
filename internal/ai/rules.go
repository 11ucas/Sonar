package ai

import (
	"os"
	"path/filepath"
	"strings"
)

// RuleResult is the output of the zero-cost deterministic pre-classifier.
type RuleResult struct {
	CategoryID string
	Tags       []string
	Summary    string
	Confidence float64
	NeedsLLM   bool // true for ambiguous docs/PDFs/screenshots that benefit from LLM understanding
}

// ClassifyByRule classifies obvious files in microseconds with zero LLM tokens.
func ClassifyByRule(fullPath, name, ext string) RuleResult {
	lowerName := strings.ToLower(name)
	lowerPath := strings.ToLower(filepath.ToSlash(fullPath))
	ext = strings.ToLower(ext)

	// 1. High-signal finance keywords
	for _, kw := range []string{"invoice", "receipt", "billing", "tax", "statement", "reimburse", "发票", "报销", "账单", "收据", "合同"} {
		if strings.Contains(lowerName, kw) {
			tag := "invoice"
			if strings.Contains(lowerName, "contract") || strings.Contains(lowerName, "合同") {
				tag = "contract"
			}
			return RuleResult{
				CategoryID: "finance",
				Tags:       []string{tag},
				Summary:    "Finance or billing document",
				Confidence: 0.92,
				NeedsLLM:   ext == ".pdf" || ext == ".docx",
			}
		}
	}

	// 2. Code files or anything inside a Git repository
	if isCodeExt(ext) || isInsideGitRepo(filepath.Dir(fullPath)) && ext != ".pdf" && ext != ".png" && ext != ".jpg" {
		lang := strings.TrimPrefix(ext, ".")
		tags := []string{"code"}
		if lang != "" && len(lang) <= 8 {
			tags = append(tags, lang)
		}
		return RuleResult{
			CategoryID: "code",
			Tags:       tags,
			Summary:    "Source code or project configuration",
			Confidence: 0.95,
			NeedsLLM:   false,
		}
	}

	// 3. Archives & installers (zero reason to call LLM)
	switch ext {
	case ".zip", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".zst", ".7z", ".rar", ".dmg", ".pkg", ".deb", ".rpm", ".appimage", ".iso":
		tag := "archive"
		if ext == ".dmg" || ext == ".pkg" || ext == ".deb" || ext == ".rpm" || ext == ".appimage" {
			tag = "installer"
		}
		return RuleResult{
			CategoryID: "archives",
			Tags:       []string{tag},
			Summary:    "Compressed archive or installer package",
			Confidence: 0.96,
			NeedsLLM:   false,
		}
	}

	// 4. Images / Audio / Video
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".heic", ".bmp", ".raw":
		if strings.Contains(lowerName, "screenshot") || strings.Contains(lowerName, "screen shot") || strings.Contains(lowerName, "截屏") || strings.Contains(lowerPath, "/screenshots/") {
			return RuleResult{
				CategoryID: "media",
				Tags:       []string{"screenshot"},
				Summary:    "Screen capture image",
				Confidence: 0.90,
				NeedsLLM:   false,
			}
		}
		return RuleResult{
			CategoryID: "media",
			Tags:       []string{"image"},
			Summary:    "Image asset",
			Confidence: 0.92,
			NeedsLLM:   false,
		}
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".mp3", ".wav", ".flac", ".m4a", ".ogg":
		return RuleResult{
			CategoryID: "media",
			Tags:       []string{"media"},
			Summary:    "Audio or video media file",
			Confidence: 0.95,
			NeedsLLM:   false,
		}
	}

	// 5. Ambiguous documents (PDF, DOCX, Markdown, TXT, CSV, Office) -> baseline work_docs, flagged for LLM enrichment!
	switch ext {
	case ".pdf", ".doc", ".docx", ".md", ".markdown", ".txt", ".rtf", ".ppt", ".pptx", ".xls", ".xlsx", ".csv", ".tsv":
		tag := "docs"
		if ext == ".csv" || ext == ".xlsx" || ext == ".xls" {
			tag = "spreadsheet"
		} else if ext == ".ppt" || ext == ".pptx" {
			tag = "slides"
		}
		return RuleResult{
			CategoryID: "work_docs",
			Tags:       []string{tag},
			Summary:    "Document file",
			Confidence: 0.65,
			NeedsLLM:   true, // let LLM read excerpt to distinguish invoices, notes, specs, resumes, etc.
		}
	}

	return RuleResult{
		CategoryID: "",
		Confidence: 0,
		NeedsLLM:   true,
	}
}

func isCodeExt(ext string) bool {
	switch ext {
	case ".go", ".rs", ".py", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs",
		".c", ".h", ".cpp", ".hpp", ".java", ".kt", ".swift", ".rb", ".php",
		".sh", ".zsh", ".bash", ".sql", ".css", ".scss", ".html", ".xml",
		".json", ".yaml", ".yml", ".toml", ".mod", ".sum", ".lock", ".proto", ".dockerfile":
		return true
	}
	return false
}

// isInsideGitRepo checks up to 4 parent directories for a .git folder.
func isInsideGitRepo(dir string) bool {
	cur := filepath.Clean(dir)
	for range 4 {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return false
}
