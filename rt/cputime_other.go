//go:build !unix

package rt

import "time"

var processStarted = time.Now()

// cpuTime is, where the CPU time of the process cannot be had (as in a
// browser), the time since the process started.
func cpuTime() time.Duration { return time.Since(processStarted) }
