//go:build windows

package recent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

func collectPlatformCandidates(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	if kind == TabOpened {
		return collectWindowsRecentLinks(ctx, since, limit)
	}
	cands, err := queryWindowsSearchRecent(ctx, kind, roots, since, limit)
	if err == nil && len(cands) > 0 {
		return cands, nil
	}
	return walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
}

func collectWindowsRecentLinks(ctx context.Context, since time.Time, limit int) ([]candidate, error) {
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	if appData == "" {
		return nil, nil
	}
	recentDir := filepath.Join(appData, "Microsoft", "Windows", "Recent")
	entries, err := os.ReadDir(recentDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []candidate
	for _, entry := range entries {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		ts := info.ModTime()
		if ts.IsZero() || (!since.IsZero() && ts.Before(since)) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(recentDir, entry.Name()))
		if err != nil {
			continue
		}
		target := ParseLNKTarget(data)
		if target == "" {
			continue
		}
		out = append(out, candidate{
			Path:      filepath.Clean(target),
			Timestamp: ts,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].Path < out[j].Path
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func queryWindowsSearchRecent(ctx context.Context, kind TabKind, roots []string, since time.Time, limit int) ([]candidate, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oleErr *ole.OleError
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 {
			return nil, err
		}
	}
	defer ole.CoUninitialize()

	obj, err := oleutil.CreateObject("ADODB.Connection")
	if err != nil {
		return nil, err
	}
	defer obj.Release()
	conn, err := obj.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, err
	}
	defer conn.Release()

	if res, err := oleutil.PutProperty(conn, "ConnectionTimeout", 2); err != nil {
		return nil, err
	} else if res != nil {
		_ = res.Clear()
	}
	const source = `Provider=Search.CollatorDSO.1;Extended Properties="Application=Windows";`
	if res, err := oleutil.CallMethod(conn, "Open", source); err != nil {
		return nil, err
	} else if res != nil {
		_ = res.Clear()
	}
	defer func() {
		if res, _ := oleutil.CallMethod(conn, "Close"); res != nil {
			_ = res.Clear()
		}
	}()
	if res, err := oleutil.PutProperty(conn, "CommandTimeout", 4); err != nil {
		return nil, err
	} else if res != nil {
		_ = res.Clear()
	}

	dateCol := "System.DateModified"
	if kind == TabAdded {
		dateCol = "System.DateCreated"
	}
	sqlText := windowsRecentSQL(roots, dateCol, since, max(limit*3, 400))
	val, err := oleutil.CallMethod(conn, "Execute", sqlText)
	if err != nil {
		return nil, err
	}
	defer val.Clear()
	rs := val.ToIDispatch()
	if rs == nil {
		return nil, errors.New("Windows Search returned empty recordset")
	}
	defer func() {
		if res, _ := oleutil.CallMethod(rs, "Close"); res != nil {
			_ = res.Clear()
		}
	}()

	fieldsVal, err := oleutil.GetProperty(rs, "Fields")
	if err != nil {
		return nil, err
	}
	defer fieldsVal.Clear()
	fields := fieldsVal.ToIDispatch()
	if fields == nil {
		return nil, errors.New("Windows Search missing fields")
	}

	pathFieldVal, err := oleutil.GetProperty(fields, "Item", "System.ItemPathDisplay")
	if err != nil {
		return nil, err
	}
	defer pathFieldVal.Clear()
	pathField := pathFieldVal.ToIDispatch()

	dateFieldVal, err := oleutil.GetProperty(fields, "Item", dateCol)
	if err != nil {
		return nil, err
	}
	defer dateFieldVal.Clear()
	dateField := dateFieldVal.ToIDispatch()

	var out []candidate
	for len(out) < max(limit*3, 400) {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		eofVal, err := oleutil.GetProperty(rs, "EOF")
		if err != nil {
			return out, err
		}
		eof := eofVal.Value() == true
		_ = eofVal.Clear()
		if eof {
			break
		}

		pVal, err := oleutil.GetProperty(pathField, "Value")
		if err == nil {
			dVal, dErr := oleutil.GetProperty(dateField, "Value")
			if dErr == nil {
				pathStr, _ := pVal.Value().(string)
				if ts, ok := dVal.Value().(time.Time); ok && pathStr != "" && !ts.IsZero() {
					out = append(out, candidate{
						Path:      filepath.Clean(pathStr),
						Timestamp: ts,
					})
				}
				_ = dVal.Clear()
			}
			_ = pVal.Clear()
		}
		if res, err := oleutil.CallMethod(rs, "MoveNext"); err != nil {
			return out, err
		} else if res != nil {
			_ = res.Clear()
		}
	}
	return out, nil
}

func windowsRecentSQL(roots []string, dateCol string, since time.Time, top int) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var scopes []string
	for _, root := range roots {
		scopes = append(scopes, "SCOPE="+quote("file:"+strings.ReplaceAll(root, `\`, "/")))
	}
	sinceStr := since.UTC().Format("2006-01-02 15:04:05")
	return fmt.Sprintf(
		"SELECT TOP %d System.ItemPathDisplay, %s FROM SystemIndex WHERE (%s) AND System.Kind <> 'folder' AND %s >= %s ORDER BY %s DESC",
		top, dateCol, strings.Join(scopes, " OR "), dateCol, quote(sinceStr), dateCol,
	)
}
