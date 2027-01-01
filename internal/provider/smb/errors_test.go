package smb

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/hirochachacha/go-smb2"
)

func TestMapClientErrorStatuses(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		target error
	}{
		{"object not found status", &smb2.ResponseError{Code: statusObjectNameNotFound}, os.ErrNotExist},
		{"path not found status", &smb2.ResponseError{Code: statusObjectPathNotFound}, os.ErrNotExist},
		{"accept mapped not exist", os.ErrNotExist, os.ErrNotExist},
		{"access denied status", &smb2.ResponseError{Code: statusAccessDenied}, os.ErrPermission},
		{"accept mapped permission", os.ErrPermission, os.ErrPermission},
		{"collision", &smb2.ResponseError{Code: statusObjectNameCollision}, provider.ErrConflict},
		{"collision os exist", &smb2.ResponseError{Code: statusObjectNameCollision}, os.ErrExist},
		{"is dir", &smb2.ResponseError{Code: statusFileIsADirectory}, syscall.EISDIR},
		{"not dir", &smb2.ResponseError{Code: statusNotADirectory}, syscall.ENOTDIR},
		{"dir not empty", &smb2.ResponseError{Code: statusDirectoryNotEmpty}, syscall.ENOTEMPTY},
		{"disk full", &smb2.ResponseError{Code: statusDiskFull}, syscall.ENOSPC},
		{"read only", &smb2.ResponseError{Code: statusMediaWriteProtected}, provider.ErrReadOnly},
		{"not implemented", &smb2.ResponseError{Code: statusNotImplemented}, provider.ErrUnsupported},
		{"offline status", &smb2.ResponseError{Code: statusNetworkSessionExpired}, provider.ErrHostOffline},
		{"transport", &smb2.TransportError{Err: io.EOF}, provider.ErrHostOffline},
		{"net closed", net.ErrClosed, provider.ErrHostOffline},
		{"auth status", &smb2.ResponseError{Code: statusLogonFailure}, provider.ErrHostAccessDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := mapClientError("stat", "/file", tc.err)
			if !errors.Is(err, tc.target) {
				t.Fatalf("mapClientError(%v) = %v, want errors.Is %v", tc.err, err, tc.target)
			}
			var pathErr *os.PathError
			if !errors.As(err, &pathErr) {
				t.Fatalf("expected *os.PathError, got %T", err)
			}
		})
	}
}

func TestMapClientErrorContextPassthrough(t *testing.T) {
	ctxErr := mapClientError("stat", "/a", &smb2.ContextError{Err: context.DeadlineExceeded})
	if !errors.Is(ctxErr, context.DeadlineExceeded) {
		t.Fatalf("got %v, want deadline exceeded", ctxErr)
	}
	if isOfflineClientError(&smb2.ContextError{Err: context.Canceled}) {
		t.Fatal("context cancellation must not be treated as offline")
	}
	if isOfflineClientError(context.Canceled) || isOfflineClientError(context.DeadlineExceeded) {
		t.Fatal("context errors must not invalidate sessions")
	}
}

func TestMapConnectError(t *testing.T) {
	if err := mapConnectError(&smb2.ResponseError{Code: statusLogonFailure}); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("logon failure = %v, want ErrHostAccessDenied", err)
	}
	if err := mapConnectError(net.ErrClosed); !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("net closed = %v, want ErrHostOffline", err)
	}
	if err := mapConnectError(context.Canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel = %v, want context.Canceled", err)
	}
}
