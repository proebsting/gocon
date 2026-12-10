package desktop

import (
	"github.com/go-gl/glfw/v3.3/glfw"

	"gocon/graphics"
)

// The keys that are not characters, by the numbers that Icon has for
// them, which are X's.
var keys = map[glfw.Key]int{
	glfw.KeyHome: 65360, glfw.KeyLeft: 65361, glfw.KeyUp: 65362, glfw.KeyRight: 65363,
	glfw.KeyDown: 65364, glfw.KeyPageUp: 65365, glfw.KeyPageDown: 65366, glfw.KeyEnd: 65367,
	glfw.KeyInsert: 65379,

	glfw.KeyF1: 65470, glfw.KeyF2: 65471, glfw.KeyF3: 65472, glfw.KeyF4: 65473,
	glfw.KeyF5: 65474, glfw.KeyF6: 65475, glfw.KeyF7: 65476, glfw.KeyF8: 65477,
	glfw.KeyF9: 65478, glfw.KeyF10: 65479, glfw.KeyF11: 65480, glfw.KeyF12: 65481,
}

// The keys that are control characters.
var controls = map[glfw.Key]string{
	glfw.KeyEnter: "\r", glfw.KeyKPEnter: "\r", glfw.KeyBackspace: "\b",
	glfw.KeyTab: "\t", glfw.KeyEscape: "\x1b", glfw.KeyDelete: "\x7f",
}

// keyEvent is what Icon has for a key that is pressed (or repeats),
// if GLFW does not give it as a character: a number, or a string of
// one control character.
func keyEvent(key glfw.Key, mods glfw.ModifierKey) (any, bool) {
	if n, ok := keys[key]; ok {
		return n, true
	}
	if s, ok := controls[key]; ok {
		return s, true
	}
	// a letter with Control, and [ \ ], are control characters, which
	// GLFW does not give as characters
	if mods&glfw.ModControl != 0 && (key >= glfw.KeyA && key <= glfw.KeyZ ||
		key >= glfw.KeyLeftBracket && key <= glfw.KeyRightBracket) {
		return string(rune(int(key) & 31)), true
	}
	return nil, false
}

// charEvent is what Icon has for a character typed: a string of one
// byte, if the character is one of Latin-1, as Icon's strings are.
func charEvent(r rune) (any, bool) {
	if r < ' ' || r == 0x7f || r > 0xff {
		return nil, false
	}
	return string([]byte{byte(r)}), true
}

// button is which of Icon's three buttons a button of the mouse is:
// 0 for the left, 1 the middle and 2 the right.
func button(b glfw.MouseButton) (int, bool) {
	switch b {
	case glfw.MouseButtonLeft:
		return 0, true
	case glfw.MouseButtonMiddle:
		return 1, true
	case glfw.MouseButtonRight:
		return 2, true
	}
	return 0, false
}

// The events of the mouse, for each button.
func press(i int) int   { return graphics.LeftPress - i }
func release(i int) int { return graphics.LeftRelease - i }
func drag(i int) int    { return graphics.LeftDrag - i }

// modifiers is Icon's &control, &meta and &shift for GLFW's mods: Alt
// and Command (Super) are both &meta.
func modifiers(mods glfw.ModifierKey) (control, meta, shift bool) {
	return mods&glfw.ModControl != 0, mods&(glfw.ModAlt|glfw.ModSuper) != 0, mods&glfw.ModShift != 0
}
