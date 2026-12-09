package rt

import (
	"unsafe"
	"weak"
)

// A Go string cannot grow, so s + t copies s: a loop that appends to a
// string n times copies on the order of n*n characters.  Icon appends in
// place to a string that ends where its string region does, and cat does
// the like.  A long result is put at the start of a buffer that has room
// to spare.  When such a string is the left operand again, and it is still
// all that its buffer holds, the right operand is written after it and the
// result is a longer string of the same characters.  Nothing that a string
// already made can see is changed: the characters written are past the end
// of every string in the buffer.
//
// This needs package unsafe, to make a string of the buffer and to find
// the buffer of a string.

// catMin is the length from which a result gets a buffer.
const catMin = 128

// A catBuf is a buffer that cat made: used of its size characters are the
// string that starts at base.  The pointer is weak, so that the table of
// buffers keeps none of them, and it is nil once the buffer is collected:
// a later one at the same address is not taken for it.
type catBuf struct {
	base weak.Pointer[byte]
	used int
	size int
}

// catBufs has the buffers, each where the hash of its address puts it: one
// that another displaces is no longer appended to in place.
var catBufs [1024]catBuf

func catSlot(p *byte) *catBuf {
	return &catBufs[(uintptr(unsafe.Pointer(p))*0x9E3779B97F4A7C15)>>54]
}

// cat returns a + b.
func cat(a, b string) string {
	n := len(a) + len(b)
	if n < catMin || len(b) == 0 || len(a) == 0 {
		return a + b
	}
	p := unsafe.StringData(a)
	if c := catSlot(p); c.used == len(a) && c.base.Value() == p {
		if n <= c.size {
			copy(unsafe.Slice(p, c.size)[len(a):], b)
			c.used = n
			return unsafe.String(p, n)
		}
		// It has grown before and is likely to again.
		return catNew(a, b, 2*n)
	}
	return catNew(a, b, n+n/4)
}

// catNew returns a + b at the start of a new buffer of the given size.
func catNew(a, b string, size int) string {
	buf := make([]byte, size)
	copy(buf, a)
	copy(buf[len(a):], b)
	p := &buf[0]
	*catSlot(p) = catBuf{weak.Make(p), len(a) + len(b), size}
	return unsafe.String(p, len(a)+len(b))
}
