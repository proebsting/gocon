package desktop

import (
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"

	"gocon/graphics"
)

func TestKeys(t *testing.T) {
	for _, k := range []struct {
		key  glfw.Key
		mods glfw.ModifierKey
		want any
	}{
		{glfw.KeyLeft, 0, 65361},
		{glfw.KeyF12, glfw.ModShift, 65481},
		{glfw.KeyEnter, 0, "\r"},
		{glfw.KeyKPEnter, 0, "\r"},
		{glfw.KeyBackspace, 0, "\b"},
		{glfw.KeyEscape, 0, "\x1b"},
		{glfw.KeyDelete, 0, "\x7f"},
		{glfw.KeyA, glfw.ModControl, "\x01"},
		{glfw.KeyZ, glfw.ModControl | glfw.ModShift, "\x1a"},
		{glfw.KeyLeftBracket, glfw.ModControl, "\x1b"},
	} {
		if got, ok := keyEvent(k.key, k.mods); !ok || got != k.want {
			t.Errorf("key %v with %v is %q, %v, not %q", k.key, k.mods, got, ok, k.want)
		}
	}
	// a letter without Control comes as a character
	for _, k := range []glfw.Key{glfw.KeyA, glfw.Key1, glfw.KeySpace, glfw.KeyLeftShift} {
		if got, ok := keyEvent(k, glfw.ModShift); ok {
			t.Errorf("key %v is %q, and not a character", k, got)
		}
	}
}

func TestCharacters(t *testing.T) {
	for r, want := range map[rune]any{'a': "a", ' ': " ", '~': "~", 'é': "\xe9", 'ÿ': "\xff"} {
		if got, ok := charEvent(r); !ok || got != want {
			t.Errorf("%q is %q, not %q", r, got, want)
		}
	}
	for _, r := range []rune{'\r', 0x7f, 'Ā', '€'} {
		if got, ok := charEvent(r); ok {
			t.Errorf("%q is %q, and not an event", r, got)
		}
	}
}

func TestMouse(t *testing.T) {
	for b, want := range map[glfw.MouseButton][3]int{
		glfw.MouseButtonLeft:   {graphics.LeftPress, graphics.LeftRelease, graphics.LeftDrag},
		glfw.MouseButtonMiddle: {graphics.LeftPress - 1, graphics.LeftRelease - 1, graphics.LeftDrag - 1},
		glfw.MouseButtonRight:  {graphics.LeftPress - 2, graphics.LeftRelease - 2, graphics.LeftDrag - 2},
	} {
		i, ok := button(b)
		if !ok || [3]int{press(i), release(i), drag(i)} != want {
			t.Errorf("button %v is %d: %d %d %d", b, i, press(i), release(i), drag(i))
		}
	}
	if _, ok := button(glfw.MouseButton4); ok {
		t.Error("a fourth button is one of Icon's")
	}
	if c, m, s := modifiers(glfw.ModSuper | glfw.ModShift); c || !m || !s {
		t.Error("Command is not &meta")
	}
}
