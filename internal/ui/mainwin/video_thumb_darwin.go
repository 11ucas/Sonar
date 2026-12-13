//go:build darwin && !ios

package mainwin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var macVideoThumbSlots = make(chan struct{}, 2)

func defaultVideoThumbLoader() VideoThumbLoader {
	return loadMacOSVideoThumb
}

// loadMacOSVideoThumb uses macOS's native QuickLook thumbnailer (qlmanage)
// out-of-process to extract a video's representative first-frame PNG safely.
func loadMacOSVideoThumb(path string, maxSide int) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("empty video path")
	}
	if maxSide <= 0 {
		maxSide = 320
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	select {
	case macVideoThumbSlots <- struct{}{}:
		defer func() { <-macVideoThumbSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	tmpDir, err := os.MkdirTemp("", "sonar-vthumb-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	cmd := exec.CommandContext(ctx, "/usr/bin/qlmanage", "-t", "-s", strconv.Itoa(maxSide), "-o", tmpDir, path)
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			data, err := os.ReadFile(filepath.Join(tmpDir, entry.Name()))
			if err != nil {
				return nil, err
			}
			if len(data) > 0 {
				return data, nil
			}
		}
	}
	return nil, fmt.Errorf("no video thumbnail generated")
}
