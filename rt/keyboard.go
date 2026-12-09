package rt

import (
	"os"
	"os/exec"
)

// The keyboard functions read the terminal a character at a time, with
// no wait for the end of a line.  The terminal is put in that mode by
// the stty command for as long as a function reads.

var (
	tty     *os.File
	pending []byte // a character that kbhit found
)

// keyboard opens the terminal, and reports whether there is one.
func keyboard() bool {
	if tty == nil {
		tty, _ = os.OpenFile("/dev/tty", os.O_RDWR, 0)
	}
	return tty != nil
}

func stty(args ...string) string {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = tty
	out, _ := cmd.Output()
	return string(out)
}

// key reads a character: at once if wait is false, when there may be none.
func key(wait bool) (byte, bool) {
	if len(pending) > 0 {
		c := pending[0]
		pending = pending[1:]
		return c, true
	}
	if !keyboard() {
		return 0, false
	}
	flushAll()
	saved := stty("-g")
	if wait {
		stty("-icanon", "-echo", "min", "1", "time", "0")
	} else {
		stty("-icanon", "-echo", "min", "0", "time", "0")
	}
	defer stty(saved[:max(len(saved)-1, 0)])
	var b [1]byte
	if n, _ := tty.Read(b[:]); n == 1 {
		return b[0], true
	}
	return 0, false
}

// Getch is getch(): the next character typed, which is not shown.
func Getch() (V, bool) {
	c, ok := key(true)
	if !ok {
		return Null, false
	}
	return Str(chars[c : c+1]), true
}

// Getche is getche(): the next character typed, which is shown.
func Getche() (V, bool) {
	v, ok := Getch()
	if ok {
		tty.WriteString(v.str())
	}
	return v, ok
}

// Kbhit is kbhit(): it succeeds if a character has been typed.
func Kbhit() (V, bool) {
	if len(pending) > 0 {
		return Null, true
	}
	c, ok := key(false)
	if !ok {
		return Null, false
	}
	pending = append(pending, c)
	return Null, true
}
