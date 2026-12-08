package recent

import (
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type xbelDoc struct {
	Bookmarks []xbelBookmark `xml:"bookmark"`
}

type xbelBookmark struct {
	Href     string `xml:"href,attr"`
	Added    string `xml:"added,attr"`
	Modified string `xml:"modified,attr"`
	Visited  string `xml:"visited,attr"`
}

// ParseXBEL parses a Freedesktop recently-used.xbel stream and returns local file candidates
// with timestamps >= since.
func ParseXBEL(r io.Reader, since time.Time) ([]candidate, error) {
	var doc xbelDoc
	dec := xml.NewDecoder(r)
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	out := make([]candidate, 0, len(doc.Bookmarks))
	for _, bm := range doc.Bookmarks {
		path, ok := fileURLToPath(bm.Href)
		if !ok {
			continue
		}
		ts := parseBestXBELTime(bm.Visited, bm.Modified, bm.Added)
		if ts.IsZero() {
			continue
		}
		if !since.IsZero() && ts.Before(since) {
			continue
		}
		out = append(out, candidate{Path: path, Timestamp: ts})
	}
	return out, nil
}

func parseXBELFile(path string, since time.Time) ([]candidate, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	return ParseXBEL(f, since)
}

func fileURLToPath(href string) (string, bool) {
	if !strings.HasPrefix(href, "file://") {
		return "", false
	}
	u, err := url.Parse(href)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", false
	}
	decoded, err := url.PathUnescape(u.Path)
	if err != nil || decoded == "" {
		return "", false
	}
	return filepath.Clean(decoded), true
}

func parseBestXBELTime(visited, modified, added string) time.Time {
	for _, raw := range []string{visited, modified, added} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}
