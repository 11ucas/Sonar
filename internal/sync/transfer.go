package sonarsync

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
)

// targetPathFor resolves rel under base using the target provider's path rules
// (PathResolver providers such as S3 use a typed path encoding).
func targetPathFor(dp provider.FileProvider, base, rel string) (string, error) {
	if rel == "" || rel == "." {
		return base, nil
	}
	cur := base
	parts := strings.Split(filepath.ToSlash(rel), "/")
	pr, _ := dp.(provider.PathResolver)
	for i, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		isDir := i < len(parts)-1
		if pr != nil {
			next, err := pr.JoinChild(cur, seg, isDir)
			if err != nil {
				return "", err
			}
			cur = next
		} else {
			cur = path.Join(cur, seg)
		}
	}
	return cur, nil
}
