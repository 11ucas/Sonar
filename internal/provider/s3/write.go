package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

var (
	ErrUnsupported   = errors.New("S3 operation is unavailable for this connection")
	ErrReadOnly      = errors.New("S3 connection is read-only")
	ErrNotEmpty      = errors.New("S3 folder is not empty")
	ErrCommitUnknown = errors.New("S3 upload result is uncertain; refresh and check the destination before retrying")
)

func (p *Provider) writable() error {
	if p.cfg.ReadOnly {
		return ErrReadOnly
	}
	return nil
}

func (p *Provider) NewObjectPath(target string) (string, error) {
	key, folder, err := parsePath(target)
	if err != nil || folder || key == "" {
		return "", fmt.Errorf("invalid S3 object")
	}
	return target, nil
}

func (p *Provider) Mkdir(ctx context.Context, target string) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(target)
	if err != nil || !folder || key == "" {
		return fmt.Errorf("invalid S3 folder")
	}
	bucketKey := p.cfg.Prefix + key
	listed, err := p.list(ctx, bucketKey, "", "", 1)
	if err != nil {
		return err
	}
	if aws.ToBool(listed.IsTruncated) || len(listed.Contents) > 0 {
		return provider.ErrConflict
	}
	noneMatch := ""
	if p.ConditionalWrites() {
		noneMatch = "*"
	}
	return p.put(ctx, bucketKey, bytes.NewReader(nil), 0, "", noneMatch, "")
}

func (p *Provider) WriteFile(ctx context.Context, target string, r io.Reader, expected time.Time) error {
	if err := p.writable(); err != nil {
		return err
	}
	if !expected.IsZero() {
		return ErrUnsupported
	}
	reader, ok := r.(interface {
		io.ReaderAt
		Size() int64
	})
	if !ok {
		return ErrUnsupported
	}
	return p.Upload(ctx, target, reader, reader.Size(), "", nil)
}

// Upload replaces only an object whose ETag the user confirmed (or any confirmed
// overwrite with etag == "*" on non-conditional endpoints). A blank ETag creates
// a new object, using If-None-Match on conditional endpoints and a HEAD pre-check
// on non-conditional endpoints.
func (p *Provider) Upload(ctx context.Context, target string, src io.ReaderAt, size int64, etag string, progress func(int64)) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(target)
	if err != nil || folder || key == "" || size < 0 {
		return fmt.Errorf("invalid S3 upload")
	}
	key = p.cfg.Prefix + key
	if len(key) > 1024 {
		return fmt.Errorf("S3 object key exceeds 1024 bytes")
	}

	match := ""
	noneMatch := ""
	if p.ConditionalWrites() {
		if etag != "" {
			match = etag
		} else {
			noneMatch = "*"
		}
	} else if etag == "" {
		// Pre-check to avoid silently overwriting an existing object on endpoints
		// that do not support S3 If-None-Match conditional writes.
		if _, err := p.head(ctx, target); !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				return provider.ErrConflict
			}
			return err
		}
	} else if etag != "*" {
		// Best-effort optimistic check before replacing on non-conditional endpoints.
		head, err := p.head(ctx, target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return provider.ErrConflict
			}
			return err
		}
		if cur := aws.ToString(head.ETag); cur != "" && cur != etag {
			return provider.ErrConflict
		}
	}
	var contentType string
	if size > 0 {
		header := make([]byte, min(size, 512))
		if _, err := src.ReadAt(header, 0); err != nil {
			return err
		}
		contentType = http.DetectContentType(header)
	}
	const partSize = 16 << 20
	if size <= partSize {
		err := p.put(ctx, key, io.NewSectionReader(src, 0, size), size, match, noneMatch, contentType)
		if err == nil && progress != nil {
			progress(size)
		}
		return err
	}

	return p.multipart(ctx, key, src, size, max(int64(partSize), (size-1)/10000+1), match, noneMatch, contentType, progress)
}

func (p *Provider) put(ctx context.Context, key string, src io.ReadSeeker, size int64, match, noneMatch, contentType string) error {
	req := &awss3.PutObjectInput{Bucket: aws.String(p.cfg.Bucket), Key: aws.String(key), Body: src, ContentLength: aws.Int64(size)}
	if match != "" {
		req.IfMatch = aws.String(match)
	}
	if noneMatch != "" {
		req.IfNoneMatch = aws.String(noneMatch)
	}
	if contentType != "" {
		req.ContentType = aws.String(contentType)
	}
	_, err := p.client.PutObject(ctx, req, noRetry)
	return commitError(err)
}

func noRetry(opts *awss3.Options) { opts.Retryer = aws.NopRetryer{} }

func commitError(err error) error {
	if err == nil {
		return nil
	}
	if isCode(err, "PreconditionFailed", "ConditionalRequestConflict", "412", "409") {
		return fmt.Errorf("%w: %v", provider.ErrConflict, err)
	}
	var api smithy.APIError
	if errors.Is(err, context.Canceled) || !errors.As(err, &api) || api.ErrorFault() == smithy.FaultServer {
		return errors.Join(ErrCommitUnknown, err)
	}
	return err
}

func (p *Provider) multipart(ctx context.Context, key string, src io.ReaderAt, size, partSize int64, match, noneMatch, contentType string, progress func(int64)) (result error) {
	bucket, object := aws.String(p.cfg.Bucket), aws.String(key)
	start := &awss3.CreateMultipartUploadInput{Bucket: bucket, Key: object}
	if contentType != "" {
		start.ContentType = aws.String(contentType)
	}
	upload, err := p.client.CreateMultipartUpload(ctx, start, noRetry)
	if err != nil {
		return err
	}
	defer func() {
		if result == nil {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_, err := p.client.AbortMultipartUpload(cleanup, &awss3.AbortMultipartUploadInput{Bucket: bucket, Key: object, UploadId: upload.UploadId})
		if err != nil && !isCode(err, "NoSuchUpload") {
			result = errors.Join(result, fmt.Errorf("remote multipart cleanup failed: %w", err))
		}
	}()
	parts := make([]types.CompletedPart, 0, (size+partSize-1)/partSize)
	for offset := int64(0); offset < size; {
		n := min(partSize, size-offset)
		number := aws.Int32(int32(len(parts) + 1))
		part, err := p.client.UploadPart(ctx, &awss3.UploadPartInput{
			Bucket: bucket, Key: object, UploadId: upload.UploadId, PartNumber: number,
			Body: io.NewSectionReader(src, offset, n), ContentLength: aws.Int64(n),
		})
		if err != nil {
			return err
		}
		parts = append(parts, types.CompletedPart{PartNumber: number, ETag: part.ETag})
		offset += n
		if progress != nil {
			progress(offset)
		}
	}
	req := &awss3.CompleteMultipartUploadInput{
		Bucket: bucket, Key: object, UploadId: upload.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	}
	if match != "" {
		req.IfMatch = aws.String(match)
	}
	if noneMatch != "" {
		req.IfNoneMatch = aws.String(noneMatch)
	}
	_, err = p.client.CompleteMultipartUpload(ctx, req, noRetry)
	return commitError(err)
}

func (p *Provider) DeletePermanent(ctx context.Context, target string) error {
	if err := p.writable(); err != nil {
		return err
	}
	key, folder, err := parsePath(target)
	if err != nil || key == "" {
		return fmt.Errorf("cannot delete S3 connection root")
	}
	key = p.cfg.Prefix + key
	if folder {
		out, err := p.list(ctx, key, "", "", 2)
		if err != nil {
			return err
		}
		if aws.ToBool(out.IsTruncated) || len(out.Contents) > 1 {
			return ErrNotEmpty
		}
		if len(out.Contents) == 0 {
			return nil
		}
		item := out.Contents[0]
		if aws.ToString(item.Key) != key || aws.ToInt64(item.Size) != 0 {
			return ErrNotEmpty
		}
	}
	_, err = p.client.DeleteObject(ctx, &awss3.DeleteObjectInput{Bucket: aws.String(p.cfg.Bucket), Key: aws.String(key)}, noRetry)
	return err
}

func (*Provider) Rename(context.Context, string, string) error        { return ErrUnsupported }
func (*Provider) Copy(context.Context, string, string) error          { return ErrUnsupported }
func (*Provider) MoveToTrash(context.Context, string) (string, error) { return "", ErrUnsupported }
