//go:build linux || (darwin && x11darwin)

package x11backend

import (
	"fmt"
	"os"

	"github.com/cli/browser"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/internal/urilist"
)

// clipDebugf logs clipboard/selection activity when SHIREI_X11_DEBUG=1.
func clipDebugf(format string, args ...any) {
	if x11Debug {
		fmt.Fprintf(os.Stderr, "[x11/clip] "+format+"\n", args...)
	}
}

// atomLabel gives a short readable name for the selection atoms we care about.
func atomLabel(a xproto.Atom) string {
	switch a {
	case atomTargets:
		return "TARGETS"
	case atomUTF8:
		return "UTF8_STRING"
	case xproto.AtomString:
		return "STRING"
	case atomIncr:
		return "INCR"
	case 0:
		return "None"
	}
	return fmt.Sprintf("atom#%d", a)
}

// X11 clipboard via selections (ICCCM). X has no clipboard "store": the app that
// copied keeps owning the CLIPBOARD selection and hands the text to whoever asks.
//
//   - Copy: become owner of CLIPBOARD and answer the SelectionRequest events that
//     other clients send when they paste (handleSelectionRequest).
//   - Paste: ConvertSelection asks the current owner to write the text onto a
//     property of our window; the owner replies asynchronously with a
//     SelectionNotify, at which point we read the property. Because that round
//     trip can't complete within the requesting frame, the result is stashed and
//     injected at the start of the next frame — exactly like cocoabackend's
//     pendingPaste.
//
// INCR (chunked transfer of very large selections) is not handled; ordinary text
// pastes fit in a single property.

var (
	atomClipboard xproto.Atom // CLIPBOARD selection
	atomUTF8      xproto.Atom // UTF8_STRING target
	atomTargets   xproto.Atom // TARGETS meta-target
	atomIncr      xproto.Atom // INCR (chunked transfer; we only detect it)
	atomPasteProp xproto.Atom // property on our window the selection lands on

	atomXdndAware      xproto.Atom
	atomXdndEnter      xproto.Atom
	atomXdndPosition   xproto.Atom
	atomXdndStatus     xproto.Atom
	atomXdndLeave      xproto.Atom
	atomXdndDrop       xproto.Atom
	atomXdndFinished   xproto.Atom
	atomXdndSelection  xproto.Atom
	atomXdndActionCopy xproto.Atom
	atomXdndTypeList   xproto.Atom
	atomTextURIList    xproto.Atom
	atomXdndProp       xproto.Atom

	clipboardText string // text we currently offer as CLIPBOARD owner

	lastEventTime xproto.Timestamp // most recent server timestamp, for selection ops
)

// initClipboard interns the atoms the selection protocol needs. Called from Run
// after the window exists.
func initClipboard() {
	atomClipboard = internAtom("CLIPBOARD")
	atomUTF8 = internAtom("UTF8_STRING")
	atomTargets = internAtom("TARGETS")
	atomIncr = internAtom("INCR")
	atomPasteProp = internAtom("SHIREI_SELECTION")

	atomXdndAware = internAtom("XdndAware")
	atomXdndEnter = internAtom("XdndEnter")
	atomXdndPosition = internAtom("XdndPosition")
	atomXdndStatus = internAtom("XdndStatus")
	atomXdndLeave = internAtom("XdndLeave")
	atomXdndDrop = internAtom("XdndDrop")
	atomXdndFinished = internAtom("XdndFinished")
	atomXdndSelection = internAtom("XdndSelection")
	atomXdndActionCopy = internAtom("XdndActionCopy")
	atomXdndTypeList = internAtom("XdndTypeList")
	atomTextURIList = internAtom("text/uri-list")
	atomXdndProp = internAtom("SHIREI_XDND_SELECTION")
}

// openURL opens url in the system browser (FrameOutputData.OpenURL). Errors ignored.
func openURL(url string) {
	if url == "" {
		return
	}
	_ = browser.OpenURL(url)
}

// setClipboard records the text and takes ownership of CLIPBOARD so other clients
// fetch it from us on demand. Mirrors the explicit-copy semantics of the Windows
// and macOS backends (the system "clipboard", not the X PRIMARY selection).
func setClipboard(s string) {
	clipboardText = s
	xproto.SetSelectionOwner(X, mainWindow.win, atomClipboard, lastEventTime)
	if x11Debug {
		X.Sync() // make the request take effect before we query ownership
		owner, _ := xproto.GetSelectionOwner(X, atomClipboard).Reply()
		got := xproto.Window(0)
		if owner != nil {
			got = owner.Owner
		}
		clipDebugf("copy: %d bytes, SetSelectionOwner(win=%#x, time=%d); now owner=%#x",
			len(s), mainWindow.win, lastEventTime, got)
	}
}

// requestPaste asks the current CLIPBOARD owner to convert its selection to UTF-8
// onto our paste property. The reply arrives later as a SelectionNotify.
func requestPaste() {
	clipDebugf("paste: ConvertSelection(CLIPBOARD -> UTF8_STRING, time=%d)", lastEventTime)
	xproto.ConvertSelection(X, currentWindow.win, atomClipboard, atomUTF8, atomPasteProp, lastEventTime)
}

// handleSelectionRequest answers another client that is pasting our CLIPBOARD: we
// write the requested representation onto its window and confirm with a
// SelectionNotify (or refuse with property None for targets we don't support).
func handleSelectionRequest(e xproto.SelectionRequestEvent) {
	reply := xproto.SelectionNotifyEvent{
		Time:      e.Time,
		Requestor: e.Requestor,
		Selection: e.Selection,
		Target:    e.Target,
		Property:  0, // None = refused, unless we fill it in below
	}

	prop := e.Property
	if prop == 0 {
		prop = e.Target // obsolete clients send Property=None; ICCCM says use Target
	}

	clipDebugf("SelectionRequest from=%#x target=%s prop=%d (have %d bytes)",
		e.Requestor, atomLabel(e.Target), e.Property, len(clipboardText))

	switch e.Target {
	case atomTargets:
		// Advertise the representations we can provide.
		offered := []xproto.Atom{atomTargets, atomUTF8, xproto.AtomString}
		buf := make([]byte, 0, len(offered)*4)
		for _, a := range offered {
			buf = append(buf, byte(a), byte(a>>8), byte(a>>16), byte(a>>24))
		}
		xproto.ChangeProperty(X, xproto.PropModeReplace, e.Requestor, prop,
			xproto.AtomAtom, 32, uint32(len(offered)), buf)
		reply.Property = prop

	case atomUTF8, xproto.AtomString:
		data := []byte(clipboardText)
		xproto.ChangeProperty(X, xproto.PropModeReplace, e.Requestor, prop,
			e.Target, 8, uint32(len(data)), data)
		reply.Property = prop
	}

	clipDebugf("  -> answered target=%s prop=%s", atomLabel(e.Target), atomLabel(reply.Property))
	xproto.SendEvent(X, false, e.Requestor, 0, string(reply.Bytes()))
	X.Sync()
}

// handleSelectionNotify reads the converted selection off our property and stashes
// it for injection next frame. Reports whether a frame should run.
func handleSelectionNotify(e xproto.SelectionNotifyEvent) bool {
	if atomXdndSelection != 0 && e.Selection == atomXdndSelection {
		return handleXdndSelectionNotify(e)
	}
	if e.Property == 0 {
		clipDebugf("SelectionNotify: property None (no owner / target refused)")
		return false // no owner, or the owner refused the UTF8_STRING target
	}
	// Delete=true clears the property after reading, per ICCCM. LongLength is in
	// 4-byte units; 1<<22 covers up to 16 MiB, far beyond any real text paste.
	r, err := xproto.GetProperty(X, true, currentWindow.win, e.Property,
		xproto.GetPropertyTypeAny, 0, 1<<22).Reply()
	if err != nil || r == nil {
		return false
	}
	if r.Type == atomIncr {
		clipDebugf("SelectionNotify: INCR (huge selection) — unsupported")
		return false // chunked transfer (huge selection) — unsupported for now
	}
	clipDebugf("SelectionNotify: read %d bytes (type=%s)", len(r.Value), atomLabel(r.Type))
	currentWindow.pendingPaste = string(r.Value)
	currentWindow.hasPendingPaste = true
	return true
}

func xdndStatusMessage(target, source xproto.Window, accepted bool, action xproto.Atom) xproto.ClientMessageEvent {
	var flags, act uint32
	if accepted {
		flags = 1 // accept drop; bit 1 = 0 so source keeps sending XdndPosition
		act = uint32(action)
	}
	return xproto.ClientMessageEvent{
		Format: 32,
		Window: source,
		Type:   atomXdndStatus,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{uint32(target), flags, 0, 0, act}),
	}
}

func xdndFinishedMessage(target, source xproto.Window, accepted bool, action xproto.Atom) xproto.ClientMessageEvent {
	var flags, act uint32
	if accepted {
		flags = 1
		act = uint32(action)
	}
	return xproto.ClientMessageEvent{
		Format: 32,
		Window: source,
		Type:   atomXdndFinished,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{uint32(target), flags, act, 0, 0}),
	}
}

func xdndPositionCoords(packed uint32) (int16, int16) {
	return int16(packed >> 16), int16(packed & 0xffff)
}

func xdndHasAtom(atoms []uint32, want xproto.Atom) bool {
	if want == 0 {
		return false
	}
	for _, a := range atoms {
		if xproto.Atom(a) == want {
			return true
		}
	}
	return false
}

func handleXdndClientMessage(e xproto.ClientMessageEvent) bool {
	if e.Format != 32 {
		return false
	}
	switch e.Type {
	case atomXdndEnter:
		if atomXdndEnter == 0 {
			return false
		}
		source := xproto.Window(e.Data.Data32[0])
		ver := (e.Data.Data32[1] >> 24) & 0xff
		if ver > 5 {
			ver = 5
		}
		has := xdndHasAtom(e.Data.Data32[2:5], atomTextURIList)
		if !has && e.Data.Data32[1]&1 != 0 && atomXdndTypeList != 0 && X != nil {
			if r, err := xproto.GetProperty(X, false, source, atomXdndTypeList, xproto.AtomAtom, 0, 1024).Reply(); err == nil && r != nil {
				for i := 0; i+4 <= len(r.Value); i += 4 {
					if xproto.Atom(xgb.Get32(r.Value[i:])) == atomTextURIList {
						has = true
						break
					}
				}
			}
		}
		currentWindow.xdnd = xdndState{
			source:     source,
			version:    ver,
			hasURIList: has,
		}
		return false

	case atomXdndPosition:
		if atomXdndPosition == 0 {
			return false
		}
		source := xproto.Window(e.Data.Data32[0])
		if source == 0 || source != currentWindow.xdnd.source {
			return false
		}
		rootX, rootY := xdndPositionCoords(e.Data.Data32[2])
		scale := currentWindow.windowScale
		if scale <= 0 {
			scale = 1
		}
		if !shirei.GetHost().WindowPositionKnown {
			updateWindowPosition(currentWindow)
		}
		if shirei.GetHost().WindowPositionKnown {
			wp := shirei.GetHost().WindowPosition
			shirei.GetInputState().MousePoint = shirei.Vec2{
				float32(rootX)/scale - wp[0],
				float32(rootY)/scale - wp[1],
			}
		}
		if X != nil {
			reply := xdndStatusMessage(currentWindow.win, source, currentWindow.xdnd.hasURIList, atomXdndActionCopy)
			xproto.SendEvent(X, false, source, 0, string(reply.Bytes()))
			X.Sync()
		}
		return currentWindow.xdnd.hasURIList

	case atomXdndLeave:
		if atomXdndLeave == 0 {
			return false
		}
		if xproto.Window(e.Data.Data32[0]) == currentWindow.xdnd.source && !currentWindow.xdnd.awaitingDrop {
			currentWindow.xdnd = xdndState{}
			shirei.GetInputState().MousePoint = shirei.Vec2{-1, -1}
			return true
		}
		return false

	case atomXdndDrop:
		if atomXdndDrop == 0 {
			return false
		}
		source := xproto.Window(e.Data.Data32[0])
		ts := xproto.Timestamp(e.Data.Data32[2])
		if !currentWindow.xdnd.hasURIList || source == 0 || source != currentWindow.xdnd.source {
			if currentWindow.xdnd.version >= 2 && source != 0 && X != nil {
				reply := xdndFinishedMessage(currentWindow.win, source, false, 0)
				xproto.SendEvent(X, false, source, 0, string(reply.Bytes()))
				X.Sync()
			}
			currentWindow.xdnd = xdndState{}
			return false
		}
		currentWindow.xdnd.awaitingDrop = true
		if X != nil {
			xproto.ConvertSelection(X, currentWindow.win, atomXdndSelection, atomTextURIList, atomXdndProp, ts)
			X.Sync()
		}
		return false
	}
	return false
}

func handleXdndSelectionNotify(e xproto.SelectionNotifyEvent) bool {
	st := currentWindow.xdnd
	currentWindow.xdnd = xdndState{}
	var paths []string
	if e.Property != 0 && X != nil {
		r, err := xproto.GetProperty(X, true, currentWindow.win, e.Property,
			xproto.GetPropertyTypeAny, 0, 1<<22).Reply()
		if err == nil && r != nil && r.Type != atomIncr {
			paths = urilist.Parse(string(r.Value))
		}
	}
	if len(paths) > 0 {
		currentWindow.pendingDroppedFiles = append(currentWindow.pendingDroppedFiles, paths...)
	}
	if st.source != 0 && X != nil {
		reply := xdndFinishedMessage(currentWindow.win, st.source, len(paths) > 0, atomXdndActionCopy)
		xproto.SendEvent(X, false, st.source, 0, string(reply.Bytes()))
		X.Sync()
	}
	return len(paths) > 0
}

func flushPendingDroppedFiles() {
	if len(currentWindow.pendingDroppedFiles) == 0 {
		return
	}
	shirei.GetFrameInput().DroppedFiles = append(shirei.GetFrameInput().DroppedFiles, currentWindow.pendingDroppedFiles...)
	currentWindow.pendingDroppedFiles = nil
}

// injectPendingPaste delivers a previously-read paste as typed text at the start
// of a frame, before frameFn runs (FrameInput is reset at the end of each frame).
// injectPendingPaste folds a clipboard read into the pending committed-text
// buffer so flushPendingText delivers paste and IME/typed text together.
func injectPendingPaste() {
	if currentWindow.hasPendingPaste {
		appendPendingText(currentWindow.pendingPaste)
		currentWindow.pendingPaste = ""
		currentWindow.hasPendingPaste = false
	}
}
