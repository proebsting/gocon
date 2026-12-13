//go:build unix

package rt

import (
	"syscall"
	"time"
)

// cpuTime is the CPU time that the process has used, in user and
// system mode, on every thread: the garbage collector's too.
func cpuTime() time.Duration {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
		return 0
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
