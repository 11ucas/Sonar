package sshprov

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/crypto/ssh"
)

const (
	remoteHashTimeout   = 5 * time.Minute
	remoteHashChunkSize = 128
)

var (
	_ provider.Hasher      = (*Provider)(nil)
	_ provider.BatchHasher = (*Provider)(nil)
)

// Hash computes a remote SHA-256 digest, falling back to a weak size+mtime
// result when the remote host lacks sha256sum/shasum or the command fails.
func (p *Provider) Hash(ctx context.Context, filePath string) (provider.HashResult, error) {
	results, err := p.HashMany(ctx, []string{filePath})
	if err != nil {
		return provider.HashResult{}, err
	}
	res, ok := results[filePath]
	if !ok {
		return provider.HashResult{}, errors.New("remote hash returned no result")
	}
	return res, nil
}

// HashMany computes remote SHA-256 digests in chunked batch shell sessions
// (reusing the provider's SSH connection) and falls back per path to weak
// size+mtime metadata when remote hashing is unavailable.
func (p *Provider) HashMany(ctx context.Context, paths []string) (map[string]provider.HashResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make(map[string]provider.HashResult, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	hashCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		hashCtx, cancel = context.WithTimeout(ctx, remoteHashTimeout)
		defer cancel()
	}
	if _, err := p.ensureClient(hashCtx); err != nil {
		return nil, err
	}

	entries := make(map[string]provider.Entry, len(paths))
	for _, filePath := range paths {
		if _, exists := entries[filePath]; exists {
			continue
		}
		entry, err := p.Stat(hashCtx, filePath)
		if err != nil {
			return nil, err
		}
		if entry.IsDir {
			return nil, fmt.Errorf("cannot hash directory: %s", filePath)
		}
		entries[filePath] = entry
	}

	p.mu.Lock()
	sshCli := p.sshConn
	p.mu.Unlock()
	if sshCli == nil {
		return nil, errors.New("SSH connection is not available")
	}

	for start := 0; start < len(paths); start += remoteHashChunkSize {
		end := min(start+remoteHashChunkSize, len(paths))
		chunk := paths[start:end]
		script := buildRemoteHashScript(chunk)
		output, err := runSSHHashCommand(hashCtx, sshCli, script)
		if hashCtx.Err() != nil {
			return nil, hashCtx.Err()
		}
		if err != nil {
			reason := sshHashFallbackReason(err, output)
			for _, filePath := range chunk {
				out[filePath] = provider.WeakHash(entries[filePath], reason)
			}
			continue
		}
		digests := parseRemoteHashOutput(output)
		for i, filePath := range chunk {
			digest, ok := digests[i]
			if !ok || !isRemoteSHA256Hex(digest) {
				out[filePath] = provider.WeakHash(entries[filePath], "remote sha256sum did not return a valid digest")
				continue
			}
			entry := entries[filePath]
			out[filePath] = provider.HashResult{
				Algorithm:  provider.HashAlgorithmSHA256,
				Digest:     strings.ToLower(digest),
				Size:       entry.Size,
				ModTime:    entry.ModTime,
				Confidence: provider.HashConfidenceStrong,
				Reason:     "remote sha256sum over SSH",
			}
		}
	}
	return out, nil
}

func buildRemoteHashScript(paths []string) string {
	var b strings.Builder
	b.WriteString("set --")
	for _, filePath := range paths {
		b.WriteByte(' ')
		b.WriteString(shellArg(filePath))
	}
	b.WriteString(`; i=0; if command -v sha256sum >/dev/null 2>&1; then h=sha256sum; a=; elif command -v shasum >/dev/null 2>&1; then h=shasum; a="-a 256"; else exit 127; fi; for f do d=$($h $a -- "$f" 2>/dev/null) || { printf '%s\t!\n' "$i"; i=$((i+1)); continue; }; printf '%s\t%s\n' "$i" "${d%% *}"; i=$((i+1)); done`)
	return b.String()
}

func runSSHHashCommand(ctx context.Context, cli *ssh.Client, cmd string) ([]byte, error) {
	session, err := cli.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := session.CombinedOutput(cmd)
		done <- result{out: out, err: err}
	}()
	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		_ = session.Close()
		return nil, ctx.Err()
	case r := <-done:
		return r.out, r.err
	}
}

// parseRemoteHashOutput parses "<index>\t<digest>" lines emitted by the
// remote hashing script. Invalid or failed ("!") lines are omitted.
func parseRemoteHashOutput(output []byte) map[int]string {
	digests := make(map[int]string)
	for _, rawLine := range strings.Split(string(output), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || idx < 0 {
			continue
		}
		digest := strings.TrimSpace(parts[1])
		digest = strings.TrimPrefix(digest, "\\")
		if !isRemoteSHA256Hex(digest) {
			continue
		}
		digests[idx] = strings.ToLower(digest)
	}
	return digests
}

func isRemoteSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func sshHashFallbackReason(err error, output []byte) string {
	msg := strings.TrimSpace(string(output))
	if len(msg) > 256 {
		msg = msg[:256] + "..."
	}
	if msg != "" {
		return fmt.Sprintf("remote sha256sum unavailable: %v (%s)", err, msg)
	}
	return fmt.Sprintf("remote sha256sum unavailable: %v", err)
}
