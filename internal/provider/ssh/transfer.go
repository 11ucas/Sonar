package sshprov

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/crypto/ssh"
)

func detectHostCaps(ctx context.Context, cli *ssh.Client) (remoteOS string, hasTar bool) {
	if cli == nil || ctx.Err() != nil {
		return "", false
	}
	detectCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	type result struct {
		session *ssh.Session
		err     error
	}
	ch := make(chan result, 1)
	go func() {
		session, err := cli.NewSession()
		ch <- result{session: session, err: err}
	}()
	var session *ssh.Session
	select {
	case <-detectCtx.Done():
		go func() {
			if r := <-ch; r.session != nil {
				_ = r.session.Close()
			}
		}()
		return "", false
	case r := <-ch:
		if r.err != nil || r.session == nil {
			return "", false
		}
		session = r.session
	}
	defer session.Close()
	out, err := session.CombinedOutput(`u=$(uname -s 2>/dev/null || true); t=0; command -v tar >/dev/null 2>&1 && t=1; printf '%s|%s\n' "$u" "$t"`)
	if err != nil {
		// Fall back to checking uname only if /bin/sh syntax differs.
		if detectDarwin(ctx, cli) {
			return "darwin", false
		}
		return "", false
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 2)
	if len(parts) >= 1 {
		remoteOS = strings.ToLower(strings.TrimSpace(parts[0]))
	}
	if len(parts) == 2 {
		hasTar = strings.TrimSpace(parts[1]) == "1"
	}
	return remoteOS, hasTar
}

// BeginOrResumeUpload creates or resumes a deterministic hidden .sonar.part sibling over SFTP.
func (p *Provider) BeginOrResumeUpload(ctx context.Context, sessionID, targetPath string, totalSize int64, mode uint32, modTime time.Time) (provider.UploadSessionInfo, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return provider.UploadSessionInfo{}, err
	}
	clean := sftpTransportPath(cleanRemotePath(targetPath))
	if err := cli.MkdirAll(path.Dir(clean)); err != nil {
		return provider.UploadSessionInfo{}, err
	}
	partPath := sessionID
	if partPath == "" {
		partPath = sshPartPath(clean)
	}
	var offset int64
	if info, err := cli.Stat(partPath); err == nil {
		offset = info.Size()
		if totalSize > 0 && offset > totalSize {
			_ = cli.Remove(partPath)
			offset = 0
		}
	}
	return provider.UploadSessionInfo{
		SessionID: partPath,
		Offset:    offset,
	}, nil
}

// WriteUploadChunk writes a chunk at offset into the staged SFTP .part file.
func (p *Provider) WriteUploadChunk(ctx context.Context, sessionID, targetPath string, offset int64, data io.Reader, length int64) (int64, error) {
	if err := ctx.Err(); err != nil {
		return offset, err
	}
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return offset, err
	}
	partPath := sessionID
	if partPath == "" {
		partPath = sshPartPath(sftpTransportPath(cleanRemotePath(targetPath)))
	}
	f, err := cli.OpenFile(partPath, os.O_CREATE|os.O_WRONLY)
	if err != nil {
		return offset, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, err
	}
	n, err := io.Copy(f, data)
	if err != nil {
		return offset + n, err
	}
	return offset + n, nil
}

// CommitUpload applies mode/mtime and atomically replaces targetPath with the staged .part file.
func (p *Provider) CommitUpload(ctx context.Context, sessionID, targetPath string, overwrite bool, mode uint32, modTime time.Time) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	clean := sftpTransportPath(cleanRemotePath(targetPath))
	partPath := sessionID
	if partPath == "" {
		partPath = sshPartPath(clean)
	}
	if mode != 0 {
		_ = cli.Chmod(partPath, os.FileMode(mode&0o777))
	}
	if !modTime.IsZero() && modTime.Unix() > 0 {
		_ = cli.Chtimes(partPath, modTime, modTime)
	}
	if overwrite {
		if err := cli.PosixRename(partPath, clean); err == nil {
			return nil
		}
		// Fallback for SFTP servers without posix-rename@openssh.com.
		_ = cli.Remove(clean)
	}
	return cli.Rename(partPath, clean)
}

// AbortUpload removes the staged SFTP .part file.
func (p *Provider) AbortUpload(ctx context.Context, sessionID, targetPath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	partPath := sessionID
	if partPath == "" {
		partPath = sshPartPath(sftpTransportPath(cleanRemotePath(targetPath)))
	}
	err = cli.Remove(partPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// SetMetadata applies mode and mtime over SFTP.
func (p *Provider) SetMetadata(ctx context.Context, filePath string, mode uint32, modTime time.Time) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	clean := sftpTransportPath(cleanRemotePath(filePath))
	if mode != 0 {
		_ = cli.Chmod(clean, os.FileMode(mode&0o777))
	}
	if !modTime.IsZero() && modTime.Unix() > 0 {
		_ = cli.Chtimes(clean, modTime, modTime)
	}
	return nil
}

// SupportsArchiveTransfer reports whether remote SSH exec + tar is available.
func (p *Provider) SupportsArchiveTransfer(ctx context.Context) bool {
	if _, err := p.ensureClient(ctx); err != nil {
		return false
	}
	return p.hasTar.Load()
}

// ArchiveTempPath returns a hidden temporary archive path inside destDir.
func (p *Provider) ArchiveTempPath(destDir, taskID string) string {
	return path.Join(sftpTransportPath(cleanRemotePath(destDir)), ".sonar-pkg-"+taskID+".tar.gz")
}

// PackArchive runs remote tar -czf on baseDir with relPaths and returns the archive byte size.
func (p *Provider) PackArchive(ctx context.Context, baseDir string, relPaths []string, archivePath string) (int64, error) {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return 0, err
	}
	if !p.hasTar.Load() {
		return 0, provider.ErrUnsupported
	}
	if len(relPaths) == 0 {
		return 0, errors.New("no paths to archive")
	}
	var args strings.Builder
	fmt.Fprintf(&args, "tar -czf %s -C %s --", shellArg(sftpTransportPath(cleanRemotePath(archivePath))), shellArg(sftpTransportPath(cleanRemotePath(baseDir))))
	for _, rel := range relPaths {
		cleanRel := path.Clean(rel)
		if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, "/") || strings.HasPrefix(cleanRel, "../") || strings.HasPrefix(cleanRel, "-") {
			return 0, fmt.Errorf("invalid archive relative path: %q", rel)
		}
		args.WriteByte(' ')
		args.WriteString(shellArg(cleanRel))
	}
	if err := p.runSSHCommand(ctx, args.String()); err != nil {
		return 0, err
	}
	info, err := cli.Stat(sftpTransportPath(cleanRemotePath(archivePath)))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// ExtractArchive extracts archivePath into destDir on the remote SSH host via tar -xzf.
func (p *Provider) ExtractArchive(ctx context.Context, archivePath, destDir string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	if !p.hasTar.Load() {
		return provider.ErrUnsupported
	}
	cleanDest := sftpTransportPath(cleanRemotePath(destDir))
	if err := cli.MkdirAll(cleanDest); err != nil {
		return err
	}
	cmd := fmt.Sprintf("tar -xzf %s -C %s", shellArg(sftpTransportPath(cleanRemotePath(archivePath))), shellArg(cleanDest))
	return p.runSSHCommand(ctx, cmd)
}

// RemoveArchive removes a temporary archive file on the remote SSH host.
func (p *Provider) RemoveArchive(ctx context.Context, archivePath string) error {
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return err
	}
	err = cli.Remove(sftpTransportPath(cleanRemotePath(archivePath)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (p *Provider) runSSHCommand(ctx context.Context, cmd string) error {
	p.mu.Lock()
	sshCli := p.sshConn
	p.mu.Unlock()
	if sshCli == nil {
		return errors.New("SSH connection is not available")
	}
	session, err := sshCli.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	done := make(chan error, 1)
	var out []byte
	go func() {
		var runErr error
		out, runErr = session.CombinedOutput(cmd)
		done <- runErr
	}()
	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		_ = session.Close()
		return ctx.Err()
	case err := <-done:
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("remote tar failed: %s (%w)", msg, err)
			}
			return err
		}
		return nil
	}
}

func sshPartPath(cleanTarget string) string {
	dir := path.Dir(cleanTarget)
	base := path.Base(cleanTarget)
	h := sha256.Sum256([]byte(cleanTarget))
	return path.Join(dir, fmt.Sprintf(".sonar-part-%s-%s", hex.EncodeToString(h[:4]), base))
}
