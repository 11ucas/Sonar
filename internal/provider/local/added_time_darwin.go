package local

import (
	"encoding/binary"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func directoryAddedTime(path string) time.Time {
	name, err := unix.BytePtrFromString(path)
	if err != nil {
		return time.Time{}
	}
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_ADDEDTIME,
	}
	// getattrlist packs a 4-byte length, five 4-byte attribute bitmaps,
	// and a 16-byte timespec when the requested attribute is available.
	const timeOffset = 4 + 5*4
	var buf [timeOffset + 16]byte
	_, _, errno := syscall.Syscall6(unix.SYS_GETATTRLIST,
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&buf)), uintptr(len(buf)), unix.FSOPT_NOFOLLOW, 0)
	if errno != 0 || binary.NativeEndian.Uint32(buf[:4]) != uint32(len(buf)) ||
		binary.NativeEndian.Uint32(buf[4:8])&unix.ATTR_CMN_ADDEDTIME == 0 {
		return time.Time{}
	}
	sec := int64(binary.NativeEndian.Uint64(buf[timeOffset:]))
	nsec := int64(binary.NativeEndian.Uint64(buf[timeOffset+8:]))
	if (sec == 0 && nsec == 0) || nsec < 0 || nsec >= int64(time.Second) {
		return time.Time{}
	}
	return time.Unix(sec, nsec)
}
