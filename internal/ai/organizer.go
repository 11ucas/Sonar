package ai

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
)

// MoveProposal represents a single suggested move in an Organize Plan.
type MoveProposal struct {
	SrcPath      string
	DstPath      string
	FileName     string
	TargetFolder string
	CategoryID   string
	CategoryName string
	Reason       string
	Selected     bool
}

// OrganizePlan is a user-reviewable, non-destructive plan for organizing a messy folder (e.g. Downloads/Desktop).
type OrganizePlan struct {
	HostID    provider.HostID
	RootDir   string
	Proposals []MoveProposal
}

// BuildOrganizePlan analyzes top-level non-hidden files in dir and proposes categorized subfolder moves.
// It never touches disk until the user explicitly confirms ExecuteOrganizePlan.
func (s *Service) BuildOrganizePlan(ctx context.Context, hostID provider.HostID, dir string) (*OrganizePlan, error) {
	cleanDir := filepath.Clean(dir)
	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, err
	}

	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	catNameByID := make(map[string]string, len(cats))
	for _, c := range cats {
		catNameByID[c.ID] = c.Name
	}

	plan := &OrganizePlan{
		HostID:  hostID,
		RootDir: cleanDir,
	}

	// Track planned destination paths to avoid collisions within the same batch.
	plannedDst := make(map[string]bool)

	for _, de := range entries {
		if de.IsDir() || strings.HasPrefix(de.Name(), ".") {
			continue
		}
		name := de.Name()
		srcPath := filepath.Join(cleanDir, name)
		ext := strings.ToLower(filepath.Ext(name))

		// Prefer stored AI/manual classification; fall back to instant rule classifier.
		var catID, reason string
		if meta, ok, _ := s.store.GetFileAIMeta(ctx, string(hostID), srcPath); ok && meta.CategoryID != "" {
			catID = meta.CategoryID
			if meta.Summary != "" {
				reason = meta.Summary
			} else {
				reason = "Classified via " + meta.Source
			}
		} else {
			r := ClassifyByRule(srcPath, name, ext)
			catID = r.CategoryID
			reason = r.Summary
		}

		if catID == "" {
			continue
		}
		folderName := catNameByID[catID]
		if folderName == "" {
			folderName = catID
		}

		dstPath := pickUniqueDst(filepath.Join(cleanDir, folderName), name, plannedDst)
		plannedDst[dstPath] = true

		plan.Proposals = append(plan.Proposals, MoveProposal{
			SrcPath:      srcPath,
			DstPath:      dstPath,
			FileName:     name,
			TargetFolder: folderName,
			CategoryID:   catID,
			CategoryName: folderName,
			Reason:       reason,
			Selected:     true,
		})
	}

	sort.Slice(plan.Proposals, func(i, j int) bool {
		if plan.Proposals[i].TargetFolder != plan.Proposals[j].TargetFolder {
			return plan.Proposals[i].TargetFolder < plan.Proposals[j].TargetFolder
		}
		return strings.ToLower(plan.Proposals[i].FileName) < strings.ToLower(plan.Proposals[j].FileName)
	})

	return plan, nil
}

// ExecuteOrganizePlan executes all selected proposals in plan as a single undoable BatchMove.
func (s *Service) ExecuteOrganizePlan(ctx context.Context, plan *OrganizePlan, fops *fileops.Manager) (int, error) {
	if plan == nil {
		return 0, nil
	}
	pairs := make([]fileops.MovePair, 0, len(plan.Proposals))
	for _, prop := range plan.Proposals {
		if !prop.Selected {
			continue
		}
		pairs = append(pairs, fileops.MovePair{
			Src: prop.SrcPath,
			Dst: prop.DstPath,
		})
	}
	if len(pairs) == 0 {
		return 0, nil
	}
	label := fmt.Sprintf("Organize %s (%d files)", filepath.Base(plan.RootDir), len(pairs))
	return fops.BatchMove(ctx, plan.HostID, pairs, label)
}

func pickUniqueDst(dir, name string, taken map[string]bool) string {
	cand := filepath.Join(dir, name)
	if !taken[cand] {
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if !taken[next] {
			if _, err := os.Stat(next); os.IsNotExist(err) {
				return next
			}
		}
	}
	return filepath.Join(dir, name)
}
