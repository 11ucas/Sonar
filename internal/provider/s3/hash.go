package s3

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var _ provider.Hasher = (*Provider)(nil)

// Hash reports the strongest content digest the object metadata exposes.
// S3 single-part ETags are MD5 content digests; multipart ETags are not MD5
// of the whole object and are reported as a weak size+mtime comparison.
func (p *Provider) Hash(ctx context.Context, target string) (provider.HashResult, error) {
	key, dir, err := parsePath(target)
	if err != nil || dir || key == "" {
		return provider.HashResult{}, fmt.Errorf("invalid S3 object")
	}
	head, err := p.headObject(ctx, target, true)
	if err != nil && isCode(err, "NotImplemented", "InvalidArgument", "BadRequest", "400", "501") {
		// Some S3-compatible stores reject the checksum-mode header; retry
		// without requesting additional checksum fields and use the ETag path.
		head, err = p.head(ctx, target)
	}
	if err != nil {
		return provider.HashResult{}, err
	}
	return hashResultFromHead(head), nil
}

func hashResultFromHead(head *awss3.HeadObjectOutput) provider.HashResult {
	if head == nil {
		return provider.WeakHash(provider.Entry{}, "S3 object metadata unavailable")
	}
	size := aws.ToInt64(head.ContentLength)
	modTime := aws.ToTime(head.LastModified)
	weak := func(reason string) provider.HashResult {
		return provider.WeakHash(provider.Entry{Size: size, ModTime: modTime}, reason)
	}

	type checksumField struct {
		label  string
		algo   string
		hexLen int
		value  string
	}
	fields := []checksumField{
		{"SHA256", provider.HashAlgorithmSHA256, 64, aws.ToString(head.ChecksumSHA256)},
		{"SHA512", provider.HashAlgorithmSHA512, 128, aws.ToString(head.ChecksumSHA512)},
		{"SHA1", provider.HashAlgorithmSHA1, 40, aws.ToString(head.ChecksumSHA1)},
		{"MD5", provider.HashAlgorithmMD5, 32, aws.ToString(head.ChecksumMD5)},
		{"CRC32", provider.HashAlgorithmCRC32, 8, aws.ToString(head.ChecksumCRC32)},
		{"CRC32C", provider.HashAlgorithmCRC32C, 8, aws.ToString(head.ChecksumCRC32C)},
		{"CRC64NVME", provider.HashAlgorithmCRC64NVME, 16, aws.ToString(head.ChecksumCRC64NVME)},
	}
	hasChecksum := false
	for _, f := range fields {
		if strings.TrimSpace(f.value) != "" {
			hasChecksum = true
			break
		}
	}
	if head.ChecksumType == types.ChecksumTypeComposite && hasChecksum {
		return weak("S3 multipart composite checksum is not a whole-object content digest")
	}

	invalidChecksum := ""
	for _, f := range fields {
		raw := strings.TrimSpace(f.value)
		if raw == "" {
			continue
		}
		digest, ok := decodeS3Checksum(raw, f.hexLen)
		if !ok {
			invalidChecksum = fmt.Sprintf("S3 %s checksum field is malformed", f.label)
			continue
		}
		return provider.HashResult{
			Algorithm:  f.algo,
			Digest:     digest,
			Size:       size,
			ModTime:    modTime,
			Confidence: provider.HashConfidenceStrong,
			Reason:     fmt.Sprintf("S3 %s checksum", f.label),
		}
	}

	etag := strings.TrimSpace(aws.ToString(head.ETag))
	etag = strings.TrimPrefix(etag, "W/")
	etag = strings.Trim(etag, "\"")
	lower := strings.ToLower(etag)
	if prefix, parts, multipart := splitMultipartETag(lower); multipart {
		return weak(fmt.Sprintf("S3 multipart ETag (%s, %s parts) is not an MD5 content digest", prefix, parts))
	}
	if len(lower) == 32 && isHexString(lower) {
		return provider.HashResult{
			Algorithm:  provider.HashAlgorithmMD5,
			Digest:     lower,
			Size:       size,
			ModTime:    modTime,
			Confidence: provider.HashConfidenceStrong,
			Reason:     "S3 single-part ETag (MD5 content digest)",
		}
	}
	if invalidChecksum != "" {
		return weak(invalidChecksum)
	}
	if etag != "" {
		return weak("S3 ETag is opaque and not an MD5 content digest (for example SSE-KMS or a non-MD5 compatible store)")
	}
	return weak("S3 object exposes neither a checksum field nor a usable ETag")
}

func decodeS3Checksum(raw string, hexLen int) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == hexLen && isHexString(trimmed) {
		return strings.ToLower(trimmed), true
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		decoded, err := enc.DecodeString(trimmed)
		if err == nil && len(decoded)*2 == hexLen {
			return hex.EncodeToString(decoded), true
		}
	}
	return "", false
}

func splitMultipartETag(etag string) (prefix string, parts string, ok bool) {
	idx := strings.LastIndexByte(etag, '-')
	if idx <= 0 || idx == len(etag)-1 {
		return "", "", false
	}
	prefix = etag[:idx]
	parts = etag[idx+1:]
	if !isHexString(prefix) || !isDigits(parts) {
		return "", "", false
	}
	return prefix, parts, true
}

func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
