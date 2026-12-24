package smb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/hirochachacha/go-smb2"
)

// NTSTATUS values from [MS-ERREF]. go-smb2 exposes codes numerically through
// ResponseError, so the provider keeps the small subset it maps.
const (
	statusNoSuchFile             = 0xC000000F
	statusObjectNameNotFound     = 0xC0000034
	statusObjectPathNotFound     = 0xC000003A
	statusObjectPathInvalid      = 0xC0000039
	statusObjectPathSyntaxBad    = 0xC000003B
	statusObjectNameCollision    = 0xC0000035
	statusObjectNameExists       = 0x40000000
	statusAccessDenied           = 0xC0000022
	statusCannotDelete           = 0xC0000121
	statusLogonFailure           = 0xC000006D
	statusWrongPassword          = 0xC000006A
	statusNoSuchUser             = 0xC0000064
	statusAccountRestriction     = 0xC000006E
	statusInvalidLogonHours      = 0xC000006F
	statusInvalidWorkstation     = 0xC0000070
	statusPasswordExpired        = 0xC0000071
	statusAccountDisabled        = 0xC0000072
	statusAccountLockedOut       = 0xC0000234
	statusFileIsADirectory       = 0xC00000BA
	statusNotADirectory          = 0xC0000103
	statusDirectoryNotEmpty      = 0xC0000101
	statusNotImplemented         = 0xC0000002
	statusInvalidDeviceRequest   = 0xC0000010
	statusDiskFull               = 0xC000007F
	statusMediaWriteProtected    = 0xC00000A2
	statusSharingViolation       = 0xC0000043
	statusFileLockConflict       = 0xC0000054
	statusLockNotGranted         = 0xC0000055
	statusNetworkNameDeleted     = 0xC00000C9
	statusBadNetworkName         = 0xC00000CC
	statusUserSessionDeleted     = 0xC0000203
	statusConnectionDisconnected = 0xC000020C
	statusConnectionReset        = 0xC000020D
	statusConnectionAborted      = 0xC0000241
	statusNetworkSessionExpired  = 0xC000035C
)

func smbStatusCode(err error) (uint32, bool) {
	var rerr *smb2.ResponseError
	if errors.As(err, &rerr) {
		return rerr.Code, true
	}
	return 0, false
}

func isAuthStatus(code uint32) bool {
	switch code {
	case statusLogonFailure, statusWrongPassword, statusNoSuchUser,
		statusAccountRestriction, statusInvalidLogonHours, statusInvalidWorkstation,
		statusPasswordExpired, statusAccountDisabled, statusAccountLockedOut:
		return true
	}
	return false
}

func isOfflineStatus(code uint32) bool {
	switch code {
	case statusNetworkNameDeleted, statusUserSessionDeleted,
		statusConnectionDisconnected, statusConnectionReset,
		statusConnectionAborted, statusNetworkSessionExpired:
		return true
	}
	return false
}

// isOfflineClientError reports whether err means the SMB connection/session is
// no longer usable and should be dropped so a later call can reconnect.
func isOfflineClientError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ce *smb2.ContextError
	if errors.As(err, &ce) {
		return false
	}
	var te *smb2.TransportError
	if errors.As(err, &te) {
		return true
	}
	if code, ok := smbStatusCode(err); ok {
		return isOfflineStatus(code)
	}
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ENETDOWN) ||
		errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return false
}

func isAuthClientError(err error) bool {
	if code, ok := smbStatusCode(err); ok {
		return isAuthStatus(code)
	}
	return false
}

func pathError(op, displayPath string, sentinel, cause error) error {
	if sentinel == nil {
		return cause
	}
	inner := errors.Join(sentinel, cause)
	if displayPath == "" {
		return inner
	}
	return &os.PathError{Op: op, Path: displayPath, Err: inner}
}

// mapClientError converts go-smb2/NTSTATUS failures into the sentinel errors
// understood by the rest of Sonar while preserving the original cause.
func mapClientError(op, displayPath string, err error) error {
	if err == nil {
		return nil
	}
	var ce *smb2.ContextError
	if errors.As(err, &ce) {
		if ce.Err != nil {
			return ce.Err
		}
		return context.Canceled
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if code, ok := smbStatusCode(err); ok {
		switch {
		case isAuthStatus(code):
			return pathError(op, displayPath, provider.ErrHostAccessDenied, err)
		case isOfflineStatus(code):
			return pathError(op, displayPath, provider.ErrHostOffline, err)
		case code == statusNoSuchFile || code == statusObjectNameNotFound ||
			code == statusObjectPathNotFound || code == statusObjectPathInvalid ||
			code == statusObjectPathSyntaxBad:
			return pathError(op, displayPath, os.ErrNotExist, err)
		case code == statusAccessDenied || code == statusCannotDelete:
			return pathError(op, displayPath, os.ErrPermission, err)
		case code == statusObjectNameCollision || code == statusObjectNameExists:
			return pathError(op, displayPath, errors.Join(provider.ErrConflict, os.ErrExist), err)
		case code == statusFileIsADirectory:
			return pathError(op, displayPath, syscall.EISDIR, err)
		case code == statusNotADirectory:
			return pathError(op, displayPath, syscall.ENOTDIR, err)
		case code == statusDirectoryNotEmpty:
			return pathError(op, displayPath, syscall.ENOTEMPTY, err)
		case code == statusDiskFull:
			return pathError(op, displayPath, syscall.ENOSPC, err)
		case code == statusMediaWriteProtected:
			return pathError(op, displayPath, provider.ErrReadOnly, err)
		case code == statusNotImplemented || code == statusInvalidDeviceRequest:
			return pathError(op, displayPath, provider.ErrUnsupported, err)
		case code == statusSharingViolation || code == statusFileLockConflict || code == statusLockNotGranted:
			return pathError(op, displayPath, syscall.EBUSY, err)
		case code == statusBadNetworkName:
			return fmt.Errorf("SMB share not found: %w", err)
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return pathError(op, displayPath, os.ErrNotExist, err)
	}
	if errors.Is(err, os.ErrPermission) {
		return pathError(op, displayPath, os.ErrPermission, err)
	}
	if errors.Is(err, os.ErrExist) {
		return pathError(op, displayPath, errors.Join(provider.ErrConflict, os.ErrExist), err)
	}
	if isOfflineClientError(err) {
		return pathError(op, displayPath, provider.ErrHostOffline, err)
	}
	return err
}

// mapConnectError classifies failures while dialing/authenticating/mounting.
func mapConnectError(err error) error {
	if err == nil {
		return nil
	}
	var ce *smb2.ContextError
	if errors.As(err, &ce) && ce.Err != nil {
		err = ce.Err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if code, ok := smbStatusCode(err); ok {
		switch {
		case isAuthStatus(code):
			return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, err)
		case isOfflineStatus(code):
			return fmt.Errorf("%w: %v", provider.ErrHostOffline, err)
		case code == statusAccessDenied || code == statusCannotDelete:
			return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, err)
		case code == statusBadNetworkName:
			return fmt.Errorf("SMB share not found: %w", err)
		}
	}
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, err)
	}
	var invalid *smb2.InvalidResponseError
	if errors.As(err, &invalid) {
		msg := strings.ToLower(invalid.Message)
		if strings.Contains(msg, "logon_failure") || strings.Contains(msg, "access_denied") ||
			strings.Contains(msg, "logon failure") || strings.Contains(msg, "access denied") {
			return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, err)
		}
	}
	if isOfflineClientError(err) {
		return fmt.Errorf("%w: %v", provider.ErrHostOffline, err)
	}
	return err
}
