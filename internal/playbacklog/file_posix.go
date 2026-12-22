//go:build !darwin && !windows

package playbacklog

import (
	"os"
	"runtime"
)

// On Linux the group mode bits bound POSIX ACL grants.
func noExtraAccess(_ *os.File) bool { return runtime.GOOS == "linux" }
