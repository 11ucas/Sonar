package s3

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// JoinChild implements provider.PathResolver for S3's typed d-/f- path encoding.
func (p *Provider) JoinChild(dir, name string, isDir bool) (string, error) {
	return Child(dir, name, isDir)
}

// BaseName implements provider.PathResolver.
func (p *Provider) BaseName(rawPath string) string {
	disp := strings.TrimSuffix(DisplayPath(rawPath), "/")
	if disp == "" || disp == "/" {
		return p.cfg.Bucket
	}
	return path.Base(disp)
}

// PutObjectDirect uploads a small object (<= 16 MiB) directly to S3.
func (p *Provider) PutObjectDirect(ctx context.Context, targetPath string, body io.ReadSeeker, size int64, contentType string) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(targetPath)
	if err != nil || folder || key == "" || size < 0 {
		return fmt.Errorf("invalid S3 upload target")
	}
	fullKey := p.cfg.Prefix + key
	if len(fullKey) > 1024 {
		return fmt.Errorf("S3 object key exceeds 1024 bytes")
	}
	return p.put(ctx, fullKey, body, size, "", "", contentType)
}

// StartMultipartUpload initiates a resumable S3 multipart upload and returns its UploadID.
func (p *Provider) StartMultipartUpload(ctx context.Context, targetPath, contentType string) (string, error) {
	if err := p.writable(); err != nil {
		return "", err
	}
	key, folder, err := parsePath(targetPath)
	if err != nil || folder || key == "" {
		return "", fmt.Errorf("invalid S3 multipart target")
	}
	fullKey := p.cfg.Prefix + key
	if len(fullKey) > 1024 {
		return "", fmt.Errorf("S3 object key exceeds 1024 bytes")
	}
	in := &awss3.CreateMultipartUploadInput{
		Bucket: aws.String(p.cfg.Bucket),
		Key:    aws.String(fullKey),
	}
	if contentType != "" {
		in.ContentType = aws.String(contentType)
	}
	out, err := p.client.CreateMultipartUpload(ctx, in, noRetry)
	if err != nil {
		return "", err
	}
	return aws.ToString(out.UploadId), nil
}

// UploadMultipartPart uploads a single numbered part and returns its ETag.
func (p *Provider) UploadMultipartPart(ctx context.Context, targetPath, uploadID string, partNumber int32, body io.ReadSeeker, size int64) (string, error) {
	if err := p.writable(); err != nil {
		return "", err
	}
	key, folder, err := parsePath(targetPath)
	if err != nil || folder || key == "" {
		return "", fmt.Errorf("invalid S3 multipart target")
	}
	fullKey := p.cfg.Prefix + key
	out, err := p.client.UploadPart(ctx, &awss3.UploadPartInput{
		Bucket:        aws.String(p.cfg.Bucket),
		Key:           aws.String(fullKey),
		UploadId:      aws.String(uploadID),
		PartNumber:    aws.Int32(partNumber),
		Body:          body,
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return "", err
	}
	return aws.ToString(out.ETag), nil
}

// CompleteMultipartUpload finalizes a multipart upload from its ordered completed parts.
func (p *Provider) CompleteMultipartUpload(ctx context.Context, targetPath, uploadID string, parts []provider.MultipartPart) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(targetPath)
	if err != nil || folder || key == "" {
		return fmt.Errorf("invalid S3 multipart target")
	}
	fullKey := p.cfg.Prefix + key
	completed := make([]types.CompletedPart, len(parts))
	for i, part := range parts {
		completed[i] = types.CompletedPart{
			PartNumber: aws.Int32(part.PartNumber),
			ETag:       aws.String(part.ETag),
		}
	}
	_, err = p.client.CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket:   aws.String(p.cfg.Bucket),
		Key:      aws.String(fullKey),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completed,
		},
	}, noRetry)
	return commitError(err)
}

// AbortMultipartUpload cancels an in-progress multipart upload so no orphan parts remain billed.
func (p *Provider) AbortMultipartUpload(ctx context.Context, targetPath, uploadID string) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(targetPath)
	if err != nil || folder || key == "" || uploadID == "" {
		return nil
	}
	fullKey := p.cfg.Prefix + key
	_, err = p.client.AbortMultipartUpload(ctx, &awss3.AbortMultipartUploadInput{
		Bucket:   aws.String(p.cfg.Bucket),
		Key:      aws.String(fullKey),
		UploadId: aws.String(uploadID),
	})
	if err != nil && isCode(err, "NoSuchUpload") {
		return nil
	}
	return err
}
