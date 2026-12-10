//go:build !darwin

package desktop

// haveScreen is true: elsewhere, GLFW says when there is no screen
// (glfw.Init fails without $DISPLAY or $WAYLAND_DISPLAY).
func haveScreen() bool { return true }
