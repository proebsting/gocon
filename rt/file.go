package rt

import (
	"bufio"
	"bytes"
	"io"
	"iter"
	"os"
	"os/exec"
	"sort"
	"strings"

	"gocon/ext"
)

// A File is a file that is open, or was.
type File struct {
	name         string // as image shows it
	f            *os.File
	r            *bufio.Reader // nil if it is not open for reading
	w            *bufio.Writer // nil if it is not open for writing
	closed       bool
	eager        bool      // what is written is passed on at once
	dir          bool      // a directory
	untranslated bool      // opened with "u": a carriage return is a character like others
	cmd          *exec.Cmd // a pipe: the command at its other end
	end          io.Closer // a pipe: our end of it
}

// Input, Output and Errout are &input, &output and &errout.
var (
	input  = &File{name: "&input", f: os.Stdin, r: bufio.NewReader(os.Stdin)}
	output = &File{name: "&output", f: os.Stdout, w: bufio.NewWriter(os.Stdout)}
	errout = &File{name: "&errout", f: os.Stderr, w: bufio.NewWriterSize(os.Stderr, 0)}

	Input  = fileV(input)
	Output = fileV(output)
	Errout = fileV(errout)
)

// openFiles has the files that are open for writing, to flush at the end.
var openFiles = map[*File]bool{output: true}

func flushAll() {
	for f := range openFiles {
		f.w.Flush()
	}
}

func (f *File) image() string {
	if strings.HasPrefix(f.name, "&") {
		return f.name
	}
	return "file(" + f.name + ")"
}

func toFile(x, dflt V) *File {
	if x.IsNull() {
		x = dflt
	}
	f, ok := x.val().(*File)
	if !ok {
		fail(105, "file expected", x)
	}
	return f
}

func (f *File) reader() *bufio.Reader {
	if f.r == nil || f.closed {
		fail(212, "attempt to read file not open for reading", fileV(f))
	}
	if f.w != nil {
		f.w.Flush()
	}
	return f.r
}

func (f *File) writer() *bufio.Writer {
	if f.w == nil || f.closed {
		fail(213, "attempt to write file not open for writing", fileV(f))
	}
	return f.w
}

// Open is open(name, mode).  What comes after the mode is for a mode
// that an extension has: see openExtended.
func Open(name V, more ...V) (V, bool) {
	path := toStr(name)
	m := "r"
	mode := Null
	if len(more) > 0 {
		mode = more[0]
	}
	if !mode.IsNull() {
		m = toStr(mode)
	}
	if f, ok, found := openExtended(m, append([]V{name}, more...)); found {
		return f, ok
	}
	var read, write, appending, create, pipe, untranslated bool
	for _, c := range m {
		switch c {
		case 'p':
			pipe = true
		case 'r':
			read = true
		case 'w':
			write = true
		case 'a':
			write, appending = true, true
		case 'b':
			read, write = true, true
		case 'c':
			write, create = true, true
		case 'u':
			untranslated = true
		case 't':
		default:
			fail(209, "invalid second argument to open", mode)
		}
	}
	if pipe {
		f, ok := openPipe(path, write)
		if ok {
			f.file().untranslated = untranslated
		}
		return f, ok
	}
	if Memory != nil {
		if f, ok := openMemory(path, read, write, appending); ok {
			f.untranslated = untranslated
			return fileV(f), true
		}
	}
	flag := os.O_RDONLY
	switch {
	case read && write:
		flag = os.O_RDWR | os.O_CREATE
	case write:
		flag = os.O_WRONLY | os.O_CREATE
	}
	switch {
	case appending:
		flag |= os.O_APPEND
	case write && !read || create:
		flag |= os.O_TRUNC
	}
	file, err := os.OpenFile(path, flag, 0o666)
	if err != nil {
		return Null, false
	}
	f := &File{name: path, f: file, untranslated: untranslated}
	if read || !write {
		f.r = bufio.NewReader(file)
		if info, err := file.Stat(); err == nil && info.IsDir() {
			// a directory reads as the names in it, one to a line
			names, _ := file.Readdirnames(-1)
			sort.Strings(names)
			names = append([]string{".", ".."}, names...)
			f.r = bufio.NewReader(strings.NewReader(strings.Join(names, "\n") + "\n"))
			f.dir = true
		}
	}
	if write {
		f.w = bufio.NewWriter(file)
		openFiles[f] = true
	}
	return fileV(f), true
}

// Close is close(f).
func Close(x V) V {
	if x.k == kObject {
		if c, ok := ext.Closes(x.object()); ok {
			extFailed(c.Close())
			return x
		}
	}
	f := toFile(x, Null)
	if !f.closed {
		if f.w != nil {
			f.w.Flush()
			delete(openFiles, f)
		}
		f.closed = true
		if f.cmd != nil {
			// the result of closing a pipe is the status of its command
			flushAll() // what was written before the command's own output
			f.end.Close()
			if err := f.cmd.Wait(); err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					return Int(exit.ExitCode())
				}
				return Int(-1)
			}
			return Int(0)
		}
		if f.f != nil {
			f.f.Close()
		}
	}
	return x
}

// Flush is flush(f).
func Flush(x V) V {
	f := toFile(x, Null)
	if f.w != nil && !f.closed {
		f.w.Flush()
	}
	return x
}

// readLine reads a line.  Unless the file was opened untranslated ("u"),
// a carriage return ends a line as a newline does, and the two together
// are one end.
func (f *File) readLine() (V, bool) {
	r := f.reader()
	if f.untranslated {
		line, err := r.ReadString('\n')
		if err != nil && line == "" {
			return Null, false
		}
		return Str(strings.TrimSuffix(line, "\n")), true
	}
	var line []byte
	for {
		if _, err := r.Peek(1); err != nil {
			// the end of the file
			return Str(string(line)), line != nil
		}
		buf, _ := r.Peek(r.Buffered())
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			i = len(buf)
		}
		if j := bytes.IndexByte(buf[:i], '\r'); j >= 0 {
			i = j
		}
		if line == nil || i > 0 {
			line = append(line, buf[:i]...)
		}
		if i == len(buf) {
			r.Discard(i)
			continue
		}
		cr := buf[i] == '\r'
		r.Discard(i + 1)
		if cr {
			if next, err := r.Peek(1); err == nil && next[0] == '\n' {
				r.Discard(1)
			}
		}
		return Str(string(line)), true
	}
}

// Read is read(f): the next line of f, which is &input if it is null.
func Read(x V) (V, bool) {
	if r, ok := objectReader(x); ok {
		return readObject(r.ReadLine())
	}
	return toFile(x, Input).readLine()
}

// readObject is what an object of an extension read: it fails at the
// end.
func readObject(s string, err error) (V, bool) {
	if err == io.EOF {
		return Null, false
	}
	extFailed(err)
	return Str(s), true
}

// objectReader returns x as what reads, if it is an object of an
// extension that does.
func objectReader(x V) (ext.Reader, bool) {
	if x.k != kObject {
		return nil, false
	}
	return ext.Reads(x.object())
}

// Reads is reads(f, i): the next i characters of f, or as many as there
// are before its end.
func Reads(x, i V) (V, bool) {
	n := 1
	if !i.IsNull() {
		n = toInt(i)
	}
	if n <= 0 {
		fail(205, "invalid value", i)
	}
	if r, ok := objectReader(x); ok {
		return readObject(r.ReadString(n))
	}
	f := toFile(x, Input)
	if f.dir {
		return f.readLine() // a name at a time
	}
	buf := make([]byte, n)
	got, _ := io.ReadFull(f.reader(), buf)
	if got == 0 {
		return Null, false
	}
	return Str(string(buf[:got])), true
}

// lines generates the lines of f that are left, for !f.
func (f *File) lines() iter.Seq[V] {
	return func(yield func(V) bool) {
		for {
			line, ok := f.readLine()
			if !ok || !yield(line) {
				return
			}
		}
	}
}

// Seek is seek(f, i): the position of f becomes i.
func Seek(x, i V) (V, bool) {
	f := toFile(x, Null)
	if f.closed || f.cmd != nil {
		return Null, false
	}
	pos := 1
	if !i.IsNull() {
		pos = toInt(i)
	}
	if f.f == nil {
		return Null, false // a file in memory
	}
	if f.w != nil {
		f.w.Flush()
	}
	if pos <= 0 {
		// from the end, as a position in a string is
		info, err := f.f.Stat()
		if err != nil {
			return Null, false
		}
		pos += int(info.Size()) + 1
		if pos < 1 {
			return Null, false
		}
	}
	if _, err := f.f.Seek(int64(pos-1), io.SeekStart); err != nil {
		return Null, false
	}
	if f.r != nil {
		f.r.Reset(f.f)
	}
	return fileV(f), true
}

// Where is where(f): the position of f.
func Where(x V) (V, bool) {
	f := toFile(x, Null)
	if f.closed || f.cmd != nil || f.f == nil {
		return Null, false
	}
	if f.w != nil {
		f.w.Flush()
	}
	at, err := f.f.Seek(0, io.SeekCurrent)
	if err != nil {
		return Null, false
	}
	if f.r != nil {
		at -= int64(f.r.Buffered())
	}
	return Int(int(at) + 1), true
}

// Remove is remove(s) and Rename is rename(s1, s2).
func Remove(name V) (V, bool) {
	if _, ok := Memory[toStr(name)]; ok {
		delete(Memory, toStr(name))
		return Null, true
	}
	if Memory != nil {
		return Null, false // nothing on disk is changed while files are in memory
	}
	return Null, os.Remove(toStr(name)) == nil
}
func Rename(from, to V) (V, bool) {
	return Null, os.Rename(toStr(from), toStr(to)) == nil
}

// Getenv is getenv(s).
func Getenv(name V) (V, bool) {
	s, ok := os.LookupEnv(toStr(name))
	return Str(s), ok
}

// Exit is exit(i).
func Exit(status V) V {
	flushAll()
	termination()
	flushAll()
	for _, f := range atExit {
		f()
	}
	code := 0
	if !status.IsNull() {
		code = toInt(status)
	}
	if embedded != nil {
		leave(code)
	}
	os.Exit(code)
	return Null
}

// put writes the arguments of write, writes or stop.  A file among them
// is where the ones after it go; each file's output ends with end.
func put(to *File, args []V, end string) V {
	last := Str("")
	if to == errout {
		output.w.Flush() // what was written before this comes before it
	}
	var object ext.Writer // where they go, if that is an object of an extension
	write := func(s string) {
		if object != nil {
			extFailed(object.WriteString(s))
		} else {
			to.writer().WriteString(s)
		}
	}
	for i, a := range args {
		switch a.k {
		case kFile:
			if i > 0 {
				write(end)
			}
			to, object = a.file(), nil
			last = a
		case kObject:
			w, ok := ext.Writes(a.object())
			if !ok {
				fail(109, "string or file expected", a)
			}
			if i > 0 {
				write(end)
			}
			object = w
			last = a
		case kNull:
			last = Str("")
		case kStr:
			write(a.str())
			last = a
		case kInt, kReal, kBig, kCset:
			write(toStr(a))
			last = a
		default:
			fail(109, "string or file expected", a)
		}
	}
	write(end)
	if object == nil && (to == errout || to.eager) {
		to.w.Flush()
	}
	return last
}

// Write is write(x1, x2, ...).
func Write(args ...V) V { return put(output, args, "\n") }

// Writes is writes(x1, x2, ...).
func Writes(args ...V) V { return put(output, args, "") }

// Stop is stop(x1, x2, ...): it writes to &errout and ends the program.
func Stop(args ...V) V {
	flushAll()
	put(errout, args, "\n")
	flushAll()
	if embedded != nil {
		leave(1)
	}
	termination()
	flushAll()
	for _, f := range atExit {
		f()
	}
	os.Exit(1)
	return Null
}

// System is system(s): the shell runs the command s, and the result is
// its exit status.
func System(command V) V {
	flushAll()
	cmd := exec.Command("sh", "-c", toStr(command))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	if err == nil {
		return Int(0)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return Int(exit.ExitCode())
	}
	return Int(-1)
}

// openPipe is open(command, "p"): a pipe from the command, or to it.
func openPipe(command string, write bool) (V, bool) {
	flushAll()
	cmd := exec.Command("sh", "-c", command)
	cmd.Stderr = os.Stderr
	f := &File{name: command, cmd: cmd}
	if write {
		cmd.Stdout = os.Stdout
		in, err := cmd.StdinPipe()
		if err != nil {
			return Null, false
		}
		f.w, f.end = bufio.NewWriter(in), in
	} else {
		cmd.Stdin = os.Stdin
		out, err := cmd.StdoutPipe()
		if err != nil {
			return Null, false
		}
		f.r, f.end = bufio.NewReader(out), out
	}
	if cmd.Start() != nil {
		return Null, false
	}
	if write {
		openFiles[f] = true
	}
	return fileV(f), true
}
