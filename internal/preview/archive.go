package preview

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ArchiveEntry describes an item inside a .zip, .tar, or .tar.gz archive.
type ArchiveEntry struct {
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

const maxArchiveEntries = 2000
const maxInnerReadBytes = 256 * 1024

// ListArchive lists entries inside a local .zip, .tar, .tar.gz, or .tgz archive.
func ListArchive(filePath string) ([]ArchiveEntry, error) {
	lower := strings.ToLower(filePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return listZip(filePath)
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		return listTar(filePath, true)
	case strings.HasSuffix(lower, ".tar"):
		return listTar(filePath, false)
	default:
		return nil, errors.New("unsupported archive format for inline listing")
	}
}

// ReadArchiveEntry reads up to maxInnerReadBytes of a single file inside an archive.
func ReadArchiveEntry(filePath, innerPath string) ([]byte, bool, error) {
	lower := strings.ToLower(filePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return readZipEntry(filePath, innerPath)
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		return readTarEntry(filePath, innerPath, true)
	case strings.HasSuffix(lower, ".tar"):
		return readTarEntry(filePath, innerPath, false)
	default:
		return nil, false, errors.New("unsupported archive format")
	}
}

func listZip(filePath string) ([]ArchiveEntry, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	entries := make([]ArchiveEntry, 0, min(len(r.File), maxArchiveEntries))
	for _, f := range r.File {
		if len(entries) >= maxArchiveEntries {
			break
		}
		entries = append(entries, ArchiveEntry{
			Path:  strings.TrimSuffix(filepath.ToSlash(f.Name), "/"),
			IsDir: f.FileInfo().IsDir(),
			Size:  int64(f.UncompressedSize64),
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func readZipEntry(filePath, innerPath string) ([]byte, bool, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()

	cleanInner := strings.TrimPrefix(filepath.ToSlash(innerPath), "/")
	for _, f := range r.File {
		if strings.TrimSuffix(filepath.ToSlash(f.Name), "/") == cleanInner {
			rc, err := f.Open()
			if err != nil {
				return nil, false, err
			}
			defer rc.Close()
			data, err := io.ReadAll(io.LimitReader(rc, maxInnerReadBytes+1))
			if err != nil {
				return nil, false, err
			}
			truncated := len(data) > maxInnerReadBytes
			if truncated {
				data = data[:maxInnerReadBytes]
			}
			return data, truncated, nil
		}
	}
	return nil, false, os.ErrNotExist
}

func listTar(filePath string, gz bool) ([]ArchiveEntry, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var rd io.Reader = f
	if gz {
		gr, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gr.Close()
		rd = gr
	}

	tr := tar.NewReader(rd)
	entries := make([]ArchiveEntry, 0, 128)
	for len(entries) < maxArchiveEntries {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		entries = append(entries, ArchiveEntry{
			Path:  strings.TrimSuffix(filepath.ToSlash(hdr.Name), "/"),
			IsDir: hdr.Typeflag == tar.TypeDir,
			Size:  hdr.Size,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func readTarEntry(filePath, innerPath string, gz bool) ([]byte, bool, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	var rd io.Reader = f
	if gz {
		gr, err := gzip.NewReader(f)
		if err != nil {
			return nil, false, err
		}
		defer gr.Close()
		rd = gr
	}

	cleanInner := strings.TrimPrefix(filepath.ToSlash(innerPath), "/")
	tr := tar.NewReader(rd)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		if strings.TrimSuffix(filepath.ToSlash(hdr.Name), "/") == cleanInner {
			data, err := io.ReadAll(io.LimitReader(tr, maxInnerReadBytes+1))
			if err != nil {
				return nil, false, err
			}
			truncated := len(data) > maxInnerReadBytes
			if truncated {
				data = data[:maxInnerReadBytes]
			}
			return data, truncated, nil
		}
	}
	return nil, false, os.ErrNotExist
}
