package rt

import (
	"iter"
	"os"
	"runtime"
	"time"
)

// Level is &level: the number of procedure calls under way.  A program
// that uses &level counts them in each of its procedures.
var Level int

var started = time.Now()

// Version is &version.
const Version = "Gocon Version 0.1"

// Progname is &progname.
func Progname() V { return os.Args[0] }

// Host is &host.
func Host() V {
	name, err := os.Hostname()
	if err != nil {
		return "localhost"
	}
	return name
}

// Date is &date, Clock is &clock and Dateline is &dateline.
func Date() V     { return time.Now().Format("2006/01/02") }
func Clock() V    { return time.Now().Format("15:04:05") }
func Dateline() V { return time.Now().Format("Monday, January 2, 2006  3:04 pm") }

// Time is &time: the milliseconds since the program started.
func Time() V { return int(time.Since(started).Milliseconds()) }

// Features is &features.
func Features() iter.Seq[V] {
	return func(yield func(V) bool) {
		system := "UNIX"
		if runtime.GOOS == "windows" {
			system = "MS Windows"
		}
		for _, f := range []string{system, "ASCII", "co-expressions", "environment variables", "large integers"} {
			if !yield(f) {
				return
			}
		}
	}
}

// Limit is the n of "e \ n", as a count of results.
func Limit(n V) int {
	k := toInt(n)
	if k < 0 {
		fail(205, "invalid value", n)
	}
	return k
}
