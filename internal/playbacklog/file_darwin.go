package playbacklog

import (
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func noExtraAccess(f *os.File) bool {
	// A macOS ACL can grant read access even when the mode is 0600.
	attrs := unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: unix.ATTR_CMN_EXTENDED_SECURITY}
	var result struct {
		size   uint32
		offset int32
		length uint32
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_FGETATTRLIST, f.Fd(),
		uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&result)),
		unsafe.Sizeof(result), unix.FSOPT_REPORT_FULLSIZE, 0)
	return errno == 0 && result.size == uint32(unsafe.Sizeof(result)) && result.length == 0
}
