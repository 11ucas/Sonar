package sonarsync

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	syncS3SinglePutLimit = 256 << 20 // 256 MiB
	syncS3PartSize       = 16 << 20  // 16 MiB
	syncUploadChunkSize  = 1 << 20
)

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

func ensureTargetParents(ctx context.Context, dp provider.FileProvider, cfg Config, targetPath string) error {
	if dp.Kind() == "s3" {
		return nil
	}
	parent := path.Dir(targetPath)
	root := pathKey(cfg.TargetPath)
	if parent == "." || parent == "/" && root == "/" || pathKey(parent) == root {
		return nil
	}
	return dp.Mkdir(ctx, parent)
}

func (m *Manager) uploadFile(ctx context.Context, cfg Config, dp provider.FileProvider, task fileTask) (uploadOutcome, error) {
	var out uploadOutcome
	f, err := os.Open(task.Abs)
	if err != nil {
		return out, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() {
		return out, fmt.Errorf("源文件不是普通文件")
	}
	size := info.Size()
	mtimeNs := info.ModTime().UnixNano()

	targetPath, err := targetPathFor(dp, cfg.TargetPath, task.Rel)
	if err != nil {
		return out, err
	}
	contentType := mime.TypeByExtension(filepath.Ext(task.Base))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	if mp, ok := dp.(provider.MultipartUploadProvider); ok {
		if err := uploadToS3(ctx, f, mp, targetPath, size, contentType); err != nil {
			return out, err
		}
	} else if rp, ok := dp.(provider.ResumableUploadProvider); ok {
		if err := ensureTargetParents(ctx, dp, cfg, targetPath); err != nil {
			return out, err
		}
		sessionID := ""
		if dp.Kind() == "ssh" {
			// SSH uses the session ID as the staged .part path; make each attempt
			// unique so a stale partial file from an earlier crash is never reused.
			sessionID = targetPath + "." + newConfigID() + ".part"
		}
		if err := uploadResumable(ctx, f, rp, targetPath, size, sessionID); err != nil {
			return out, err
		}
	} else {
		if err := ensureTargetParents(ctx, dp, cfg, targetPath); err != nil {
			return out, err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return out, err
		}
		if err := dp.WriteFile(ctx, targetPath, f, time.Time{}); err != nil {
			return out, err
		}
	}

	// Detect source mutation during transfer; the next retry will upload the new bytes.
	if after, statErr := f.Stat(); statErr == nil {
		if after.Size() != size || after.ModTime().UnixNano() != mtimeNs {
			return out, fmt.Errorf("源文件在同步期间发生变化，稍后重试")
		}
	}

	statCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	ent, err := dp.Stat(statCtx, targetPath)
	cancel()
	if err != nil {
		return out, fmt.Errorf("同步后无法读取目标文件: %w", err)
	}
	out.SourceSize = size
	out.SourceMtimeNs = mtimeNs
	out.Target = ent
	return out, nil
}

func uploadToS3(ctx context.Context, f *os.File, mp provider.MultipartUploadProvider, targetPath string, size int64, contentType string) error {
	if size <= syncS3SinglePutLimit {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return mp.PutObjectDirect(ctx, targetPath, f, size, contentType)
	}
	uploadID, err := mp.StartMultipartUpload(ctx, targetPath, contentType)
	if err != nil {
		return err
	}
	abort := true
	defer func() {
		if abort {
			abortCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = mp.AbortMultipartUpload(abortCtx, targetPath, uploadID)
			cancel()
		}
	}()
	var parts []provider.MultipartPart
	partNum := int32(1)
	buf := make([]byte, syncUploadChunkSize)
	for offset := int64(0); offset < size; {
		remaining := size - offset
		partSize := int64(syncS3PartSize)
		if remaining < partSize {
			partSize = remaining
		}
		// S3 multipart parts other than the last must be >= 5 MiB, so buffer parts locally
		// when the requested part size is larger than the read buffer.
		data := make([]byte, 0, partSize)
		for int64(len(data)) < partSize {
			want := int64(len(buf))
			if left := partSize - int64(len(data)); left < want {
				want = left
			}
			readN, readErr := io.ReadFull(f, buf[:want])
			if readN > 0 {
				data = append(data, buf[:readN]...)
			}
			if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
				return readErr
			}
			if readN == 0 {
				break
			}
		}
		if int64(len(data)) == 0 {
			break
		}
		etag, err := mp.UploadMultipartPart(ctx, targetPath, uploadID, partNum, bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		parts = append(parts, provider.MultipartPart{PartNumber: partNum, ETag: etag, Size: int64(len(data))})
		offset += int64(len(data))
		partNum++
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	if err := mp.CompleteMultipartUpload(ctx, targetPath, uploadID, parts); err != nil {
		return err
	}
	abort = false
	return nil
}

func uploadResumable(ctx context.Context, f *os.File, rp provider.ResumableUploadProvider, targetPath string, size int64, sessionSeed string) error {
	sess, err := rp.BeginOrResumeUpload(ctx, sessionSeed, targetPath, size, 0o644, time.Time{})
	if err != nil {
		return err
	}
	sessionID := sess.SessionID
	offset := sess.Offset
	committed := false
	defer func() {
		if !committed {
			abortCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = rp.AbortUpload(abortCtx, sessionID, targetPath)
			cancel()
		}
	}()
	if offset < 0 {
		offset = 0
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}
	buf := make([]byte, syncUploadChunkSize)
	for offset < size {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		want := int64(len(buf))
		if left := size - offset; left < want {
			want = left
		}
		n, readErr := io.ReadFull(f, buf[:want])
		if readErr != nil && readErr != io.ErrUnexpectedEOF && readErr != io.EOF {
			return readErr
		}
		if n == 0 {
			break
		}
		written, err := rp.WriteUploadChunk(ctx, sessionID, targetPath, offset, bytes.NewReader(buf[:n]), int64(n))
		if err != nil {
			return err
		}
		if written <= 0 {
			return io.ErrShortWrite
		}
		offset += written
	}
	if err := rp.CommitUpload(ctx, sessionID, targetPath, true, 0o644, time.Time{}); err != nil {
		return err
	}
	committed = true
	return nil
}
