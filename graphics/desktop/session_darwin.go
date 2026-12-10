package desktop

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>

// hasSession reports whether this process may use the screen: it may
// not if it was started from a login that is not the one at the screen,
// as by ssh, and then to open a window would wait for ever.
static int hasSession(void) {
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (d == NULL) return 0;
	CFRelease(d);
	return 1;
}
*/
import "C"

func haveScreen() bool { return C.hasSession() != 0 }
