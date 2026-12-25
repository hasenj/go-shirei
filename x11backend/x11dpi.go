//go:build linux || (darwin && x11darwin)

package x11backend

import (
	"strconv"
	"strings"

	"github.com/jezek/xgb/xproto"
)

// X11 has no single, reliable HiDPI signal. The cross-desktop convention is the
// X resource database (the RESOURCE_MANAGER property on the root window), where
// desktops and `xrdb` publish `Xft.dpi` — the user's configured dots-per-inch.
// WindowScale is device pixels per logical point, so scale = Xft.dpi / 96.
//
// Detected once at startup. Runtime DPI changes (RandR, moving to another
// monitor, `xrdb` reload) aren't tracked yet; that needs watching PropertyNotify
// on RESOURCE_MANAGER and is a later refinement.

// detectScale returns the device-pixel scale from Xft.dpi, or 1 when unavailable.
func detectScale() float32 {
	r, err := xproto.GetProperty(X, false, screen.Root, xproto.AtomResourceManager,
		xproto.AtomString, 0, 1<<16).Reply()
	if err != nil || r == nil || len(r.Value) == 0 {
		return 1
	}
	return scaleFromXftDpi(parseXftDpi(string(r.Value)))
}

func scaleFromXftDpi(dpi float32) float32 {
	if dpi <= 0 {
		return 1
	}
	scale := dpi / 96
	if scale < 0.5 || scale > 10 { // guard against nonsensical resource values
		return 1
	}
	return scale
}

// applyLiveDPI updates every live window when RESOURCE_MANAGER changes at runtime.
func applyLiveDPI(newScale float32) {
	if newScale <= 0 {
		newScale = 1
	}
	for _, w := range liveWindows() {
		if w.windowScale == newScale {
			continue
		}
		leave := enterWindow(w)
		w.windowScale = newScale
		w.ui.Host.WindowScale = newScale
		imeInvalidateCursor(w)
		updateWindowPosition(w)
		w.dirty = true
		leave()
	}
}

// parseXftDpi pulls the Xft.dpi value out of an X resource database dump. Entries
// are newline-separated "Name:\tvalue" lines, e.g. "Xft.dpi:\t192".
func parseXftDpi(db string) float32 {
	const key = "Xft.dpi:"
	for _, line := range strings.Split(db, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, key) {
			continue
		}
		v := strings.TrimSpace(line[len(key):])
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			return float32(f)
		}
	}
	return 0
}
