package search

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

type windowsIndex struct{}

func platformSystemIndex() systemIndex { return windowsIndex{} }

var windowsQuerySlots = make(chan struct{}, 2)

func (windowsIndex) paths(ctx context.Context, roots []string, pq ParsedQuery, limit int) ([]string, error) {
	return runWindowsIndexSQL(ctx, systemIndexSQL(roots, pq, limit), limit)
}

func (windowsIndex) mediaPaths(ctx context.Context, roots []string, pq ParsedQuery, limit int) ([]string, error) {
	return runWindowsIndexSQL(ctx, systemMediaIndexSQL(roots, pq, limit), limit)
}

func runWindowsIndexSQL(ctx context.Context, sql string, limit int) ([]string, error) {
	select {
	case windowsQuerySlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	reply := make(chan struct {
		paths []string
		err   error
	}, 1)
	go func() {
		defer func() { <-windowsQuerySlots }()
		paths, err := runWindowsQuery(ctx, sql, limit)
		reply <- struct {
			paths []string
			err   error
		}{paths, err}
	}()
	select {
	case result := <-reply:
		return result.paths, result.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func runWindowsQuery(ctx context.Context, sql string, limit int) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oleErr *ole.OleError
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 { // S_FALSE also requires CoUninitialize.
			return nil, err
		}
	}
	defer ole.CoUninitialize()
	connection, err := createDispatch("ADODB.Connection")
	if err != nil {
		return nil, err
	}
	defer connection.Release()
	if err := setADO(connection, "ConnectionTimeout", 2); err != nil {
		return nil, err
	}
	const source = `Provider=Search.CollatorDSO.1;Extended Properties="Application=Windows";`
	if err := callADO(connection, "Open", source); err != nil {
		return nil, err
	}
	defer callADO(connection, "Close")

	if err := setADO(connection, "CommandTimeout", 3); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	value, err := oleutil.CallMethod(connection, "Execute", sql)
	if err != nil {
		return nil, err
	}
	defer value.Clear()
	recordset := value.ToIDispatch()
	if recordset == nil {
		return nil, errors.New("Windows Search did not return a recordset")
	}
	defer callADO(recordset, "Close")

	fieldsValue, err := oleutil.GetProperty(recordset, "Fields")
	if err != nil {
		return nil, err
	}
	defer fieldsValue.Clear()
	fields := fieldsValue.ToIDispatch()
	if fields == nil {
		return nil, errors.New("Windows Search did not return result fields")
	}
	fieldValue, err := oleutil.GetProperty(fields, "Item", "System.ItemPathDisplay")
	if err != nil {
		return nil, err
	}
	defer fieldValue.Clear()
	field := fieldValue.ToIDispatch()
	if field == nil {
		return nil, errors.New("Windows Search did not return item paths")
	}
	var paths []string
	for len(paths) < limit {
		if ctx.Err() != nil {
			return paths, ctx.Err()
		}
		eof, err := adoValue(recordset, "EOF")
		if err != nil {
			return paths, err
		}
		if eof == true {
			break
		}
		path, err := adoValue(field, "Value")
		if err != nil {
			return paths, err
		}
		if name, ok := path.(string); ok && name != "" {
			paths = append(paths, name)
		}
		if err := callADO(recordset, "MoveNext"); err != nil {
			return paths, err
		}
	}
	return paths, nil
}

func createDispatch(name string) (*ole.IDispatch, error) {
	object, err := oleutil.CreateObject(name)
	if err != nil {
		return nil, err
	}
	defer object.Release()
	return object.QueryInterface(ole.IID_IDispatch)
}

func setADO(object *ole.IDispatch, key string, value any) error {
	result, err := oleutil.PutProperty(object, key, value)
	if result != nil {
		_ = result.Clear()
	}
	return err
}

func callADO(object *ole.IDispatch, method string, args ...any) error {
	result, err := oleutil.CallMethod(object, method, args...)
	if result != nil {
		_ = result.Clear()
	}
	return err
}

func adoValue(object *ole.IDispatch, key string) (any, error) {
	result, err := oleutil.GetProperty(object, key)
	if err != nil {
		return nil, err
	}
	defer result.Clear()
	return result.Value(), nil
}

func systemIndexSQL(roots []string, pq ParsedQuery, limit int) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var scopes []string
	for _, root := range roots {
		scopes = append(scopes, "SCOPE="+quote("file:"+strings.ReplaceAll(root, `\`, "/")))
	}
	clauses := []string{"(" + strings.Join(scopes, " OR ") + ")"}
	switch pq.Mode {
	case ModeContent:
		clauses = append(clauses, "FREETEXT(System.Search.Contents, "+quote(pq.Terms)+")")
	case ModeDirsOnly:
		clauses = append(clauses, "System.Kind = 'folder'")
	}
	if pq.Mode != ModeContent {
		escape := strings.NewReplacer("[", "[[]", "%", "[%]", "_", "[_]")
		for _, token := range strings.Fields(pq.Terms) {
			clauses = append(clauses, "System.FileName LIKE "+quote("%"+escape.Replace(token)+"%"))
		}
	}
	return fmt.Sprintf("SELECT TOP %d System.ItemPathDisplay FROM SystemIndex WHERE %s ORDER BY System.Search.Rank DESC", limit, strings.Join(clauses, " AND "))
}

func systemMediaIndexSQL(roots []string, pq ParsedQuery, limit int) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	var scopes []string
	for _, root := range roots {
		scopes = append(scopes, "SCOPE="+quote("file:"+strings.ReplaceAll(root, `\`, "/")))
	}
	clauses := []string{
		"(" + strings.Join(scopes, " OR ") + ")",
		"(System.Kind = 'picture' OR System.Kind = 'video')",
	}
	escape := strings.NewReplacer("[", "[[]", "%", "[%]", "_", "[_]")
	for _, token := range strings.Fields(pq.Terms) {
		clauses = append(clauses, "System.FileName LIKE "+quote("%"+escape.Replace(token)+"%"))
	}
	return fmt.Sprintf("SELECT TOP %d System.ItemPathDisplay FROM SystemIndex WHERE %s ORDER BY System.Search.Rank DESC", limit, strings.Join(clauses, " AND "))
}
