//go:build windows

package locations

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wnetResourceTypeDisk = 0x00000001
	connectUpdateProfile = 0x00000001
	fsctlLockVolume      = 0x00090018
	fsctlDismountVolume  = 0x00090020
	ioctlStorageRemoval  = 0x002D4804
	ioctlStorageEject    = 0x002D4808
)

type netResourceW struct {
	dwScope       uint32
	dwType        uint32
	dwDisplayType uint32
	dwUsage       uint32
	lpLocalName   *uint16
	lpRemoteName  *uint16
	lpComment     *uint16
	lpProvider    *uint16
}

var (
	modMPR                     = windows.NewLazySystemDLL("mpr.dll")
	procWNetAddConnection2W    = modMPR.NewProc("WNetAddConnection2W")
	procWNetCancelConnection2W = modMPR.NewProc("WNetCancelConnection2W")
	procWNetGetConnectionW     = modMPR.NewProc("WNetGetConnectionW")
)

func windowsNetworkErrorFromCode(code uint32) error {
	if code == 0 {
		return nil
	}
	return &NetworkError{
		Kind:   ClassifyWindowsNetworkError(code),
		Detail: fmt.Sprintf("%s (%d)", windows.Errno(code).Error(), code),
	}
}

func windowsNetworkErrorFromErr(err error) error {
	if err == nil {
		return nil
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return windowsNetworkErrorFromCode(uint32(errno))
	}
	return &NetworkError{Kind: ClassifyWindowsNetworkErrorText(err.Error()), Detail: err.Error(), Err: err}
}

func windowsNetworkRemote(drive string) (string, error) {
	tag, err := NormalizeWindowsDriveLetter(drive)
	if err != nil {
		return "", err
	}
	local, err := windows.UTF16PtrFromString(tag)
	if err != nil {
		return "", &NetworkError{Kind: NetworkErrInvalidDrive, Detail: err.Error(), Err: err}
	}
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r1, _, _ := procWNetGetConnectionW.Call(
		uintptr(unsafe.Pointer(local)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	runtime.KeepAlive(local)
	runtime.KeepAlive(buf)
	if r1 != 0 {
		return "", windowsNetworkErrorFromCode(uint32(r1))
	}
	return windows.UTF16ToString(buf), nil
}

// MapWindowsNetworkDrive maps unc to drive using WNetAddConnection2W. The
// password is passed directly to the Win32 API and never appears on a command
// line; persistent mappings are stored by Windows in the user profile.
func MapWindowsNetworkDrive(raw WindowsMapRequest) error {
	req, err := ValidateWindowsMapRequest(raw)
	if err != nil {
		return err
	}
	rootPtr, err := windows.UTF16PtrFromString(req.Drive + `\`)
	if err != nil {
		return &NetworkError{Kind: NetworkErrInvalidDrive, Detail: err.Error(), Err: err}
	}
	if dt := windows.GetDriveType(rootPtr); dt != windows.DRIVE_NO_ROOT_DIR && dt != windows.DRIVE_UNKNOWN {
		return &NetworkError{Kind: NetworkErrDriveInUse}
	}
	localPtr, err := windows.UTF16PtrFromString(req.Drive)
	if err != nil {
		return &NetworkError{Kind: NetworkErrInvalidDrive, Detail: err.Error(), Err: err}
	}
	remotePtr, err := windows.UTF16PtrFromString(req.UNC)
	if err != nil {
		return &NetworkError{Kind: NetworkErrInvalidUNC, Detail: err.Error(), Err: err}
	}
	var userPtr, passPtr *uint16
	if req.Username != "" {
		userPtr, err = windows.UTF16PtrFromString(req.Username)
		if err != nil {
			return &NetworkError{Kind: NetworkErrInvalidAddress, Detail: err.Error(), Err: err}
		}
	}
	if req.Password != "" {
		passPtr, err = windows.UTF16PtrFromString(req.Password)
		if err != nil {
			return &NetworkError{Kind: NetworkErrAuthFailed, Detail: err.Error(), Err: err}
		}
	}
	res := netResourceW{
		dwType:       wnetResourceTypeDisk,
		lpLocalName:  localPtr,
		lpRemoteName: remotePtr,
	}
	var flags uintptr
	if req.Persistent {
		flags = connectUpdateProfile
	}
	r1, _, _ := procWNetAddConnection2W.Call(
		uintptr(unsafe.Pointer(&res)),
		uintptr(unsafe.Pointer(passPtr)),
		uintptr(unsafe.Pointer(userPtr)),
		flags,
	)
	runtime.KeepAlive(res)
	runtime.KeepAlive(localPtr)
	runtime.KeepAlive(remotePtr)
	runtime.KeepAlive(userPtr)
	runtime.KeepAlive(passPtr)
	runtime.KeepAlive(req)
	if r1 != 0 {
		return windowsNetworkErrorFromCode(uint32(r1))
	}
	return nil
}

// DisconnectWindowsNetworkDrive removes a mapped network drive.
func DisconnectWindowsNetworkDrive(drive string) error {
	tag, err := NormalizeWindowsDriveLetter(drive)
	if err != nil {
		return err
	}
	localPtr, err := windows.UTF16PtrFromString(tag)
	if err != nil {
		return &NetworkError{Kind: NetworkErrInvalidDrive, Detail: err.Error(), Err: err}
	}
	r1, _, _ := procWNetCancelConnection2W.Call(
		uintptr(unsafe.Pointer(localPtr)),
		0,
		1, // force
	)
	runtime.KeepAlive(localPtr)
	if r1 != 0 && uint32(r1) != 2250 { // ERROR_NOT_CONNECTED is already disconnected
		return windowsNetworkErrorFromCode(uint32(r1))
	}
	return nil
}

// EjectWindowsVolume safely detaches removable media or an optical disc on a
// Windows drive using volume lock/dismount and storage eject IOCTLs.
func EjectWindowsVolume(path string) error {
	drive, err := NormalizeWindowsDriveLetter(path)
	if err != nil {
		return err
	}
	devPath := `\\.\` + drive
	devPtr, err := windows.UTF16PtrFromString(devPath)
	if err != nil {
		return &NetworkError{Kind: NetworkErrInvalidDrive, Detail: err.Error(), Err: err}
	}
	handle, err := windows.CreateFile(
		devPtr,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		// Some read-only optical/removable devices reject write access; retry read-only.
		handle, err = windows.CreateFile(
			devPtr,
			windows.GENERIC_READ,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
			nil,
			windows.OPEN_EXISTING,
			0,
			0,
		)
	}
	if err != nil {
		return windowsNetworkErrorFromErr(err)
	}
	defer windows.CloseHandle(handle)

	var returned uint32
	if err := windows.DeviceIoControl(handle, fsctlLockVolume, nil, 0, nil, 0, &returned, nil); err != nil {
		return windowsNetworkErrorFromErr(err)
	}
	if err := windows.DeviceIoControl(handle, fsctlDismountVolume, nil, 0, nil, 0, &returned, nil); err != nil {
		return windowsNetworkErrorFromErr(err)
	}
	prevent := byte(0)
	if err := windows.DeviceIoControl(handle, ioctlStorageRemoval, &prevent, 1, nil, 0, &returned, nil); err != nil {
		return windowsNetworkErrorFromErr(err)
	}
	if err := windows.DeviceIoControl(handle, ioctlStorageEject, nil, 0, nil, 0, &returned, nil); err != nil {
		var errno syscall.Errno
		if errors.As(err, &errno) && (errno == 1 || errno == 50) {
			// Volume is already locked/dismounted; device simply has no eject mechanism.
			return nil
		}
		return windowsNetworkErrorFromErr(err)
	}
	return nil
}
