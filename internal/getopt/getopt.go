// Package getopt reads the options of a command as Icon's commands do,
// by the rules of getopt(3): single letters after "-", which may be run
// together, some of which take an operand that follows at once or is
// the next argument.  The options end at the first argument that is not
// one, or at "--".
package getopt

import (
	"fmt"
	"strings"
)

// An Option is one option as it was given.
type Option struct {
	Letter  byte
	Operand string
}

// Parse reads the options at the start of args.  Letters has each
// letter that is an option, followed by ":" if it takes an operand.  It
// returns the options in order and the arguments that are left.
func Parse(args []string, letters string) (opts []Option, rest []string, err error) {
	for len(args) > 0 {
		a := args[0]
		if a == "--" {
			return opts, args[1:], nil
		}
		if len(a) < 2 || a[0] != '-' {
			break
		}
		args = args[1:]
		for i := 1; i < len(a); i++ {
			at := strings.IndexByte(letters, a[i])
			if at < 0 || a[i] == ':' {
				return nil, nil, fmt.Errorf("illegal option -- %c", a[i])
			}
			o := Option{Letter: a[i]}
			if at+1 < len(letters) && letters[at+1] == ':' {
				switch {
				case i+1 < len(a):
					o.Operand = a[i+1:]
				case len(args) > 0:
					o.Operand, args = args[0], args[1:]
				default:
					return nil, nil, fmt.Errorf("option requires an argument -- %c", a[i])
				}
				opts = append(opts, o)
				break
			}
			opts = append(opts, o)
		}
	}
	return opts, args, nil
}
