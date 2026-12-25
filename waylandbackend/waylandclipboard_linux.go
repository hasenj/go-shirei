//go:build linux

package waylandbackend

import (
	"io"
	"os"
	"time"

	"github.com/cli/browser"
	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/internal/urilist"
	"go.hasen.dev/shirei/internal/wayland/wl"
	"go.hasen.dev/shirei/internal/wayland/wlclient"
)

// openURL opens url in the system browser (FrameOutputData.OpenURL). Errors ignored.
func openURL(url string) {
	if url == "" {
		return
	}
	_ = browser.OpenURL(url)
}

// Clipboard via wl_data_device.
//
// Copy: own the selection with a wl_data_source advertising text mime types, and
// answer data_source.send by writing our text to the fd the requester passes. The
// send event arrives on the dispatch loop, so the write is synchronous (fine for
// normal clipboard sizes — they fit the pipe buffer). cancelled means another
// client took the selection, so we drop our source.
//
// Paste: track the data_offer behind the current selection (data_device.selection)
// and, on request, read it over a pipe. If we still own the selection we shortcut
// to our own text (serving our own source on this same thread would deadlock);
// otherwise the owner is another process, so a synchronous read (with a deadline)
// is safe. The result is injected as typed text at the start of the next frame.

var (
	dataDevMgr      *wl.DataDeviceManager
	dataDevMgrVer   uint32
	dataDevice      *wl.DataDevice
	clipboardSource *wl.DataSource
	clipboardText   string
	lastSerial      uint32 // most recent keyboard/button serial, for set_selection

	currentOffer *wl.DataOffer // the offer backing the current selection (for paste)

	pendingOffers   = map[*wl.DataOffer]*dndOfferState{}
	activeDndOffer  *dndOfferState
	activeDndWindow *windowState
	dndEnterSerial  uint32
)

const dndURIListMime = "text/uri-list"

type dndOfferState struct {
	offer          *wl.DataOffer
	hasURIList     bool
	sourceActions  uint32
	selectedAction uint32
}

func (s *dndOfferState) HandleDataOfferOffer(ev wl.DataOfferOfferEvent) {
	if ev.MimeType == dndURIListMime {
		s.hasURIList = true
		if activeDndOffer == s {
			syncDndOfferAccept()
		}
	}
}

func (s *dndOfferState) HandleDataOfferSourceActions(ev wl.DataOfferSourceActionsEvent) {
	s.sourceActions = ev.SourceActions
	if activeDndOffer == s {
		syncDndOfferAccept()
	}
}

func (s *dndOfferState) HandleDataOfferAction(ev wl.DataOfferActionEvent) {
	s.selectedAction = ev.DndAction
}

// clipMimes are the representations we offer, UTF-8 text first.
var clipMimes = []string{"text/plain;charset=utf-8", "text/plain", "UTF8_STRING", "STRING", "TEXT"}

func bindDataDeviceManager(name, version uint32) {
	dataDevMgrVer = version
	dataDevMgr = wlclient.RegistryBindDataDeviceManagerInterface(registry, name, version)
	ensureDataDevice()
}

// ensureDataDevice creates the data device once the manager and seat both exist.
func ensureDataDevice() {
	if dataDevice != nil || dataDevMgr == nil || seat == nil {
		return
	}
	if dd, err := dataDevMgr.GetDataDevice(seat); err == nil {
		dataDevice = dd
		wlclient.DataDeviceAddListener(dataDevice, h) // track the selection for paste
	}
}

// setClipboard takes ownership of the selection, offering text.
func setClipboard(text string) {
	if dataDevMgr == nil || dataDevice == nil {
		return
	}
	clipboardText = text
	if clipboardSource != nil {
		clipboardSource.Destroy()
		clipboardSource = nil
	}
	src, err := dataDevMgr.CreateDataSource()
	if err != nil {
		return
	}
	wlclient.DataSourceAddListener(src, &clipboardHandler{source: src, text: text})
	for _, m := range clipMimes {
		src.Offer(m)
	}
	dataDevice.SetSelection(src, lastSerial)
	clipboardSource = src
}

// --- wl_data_source events ---

// Each source keeps its own text and identity while its events are queued.
type clipboardHandler struct {
	source *wl.DataSource
	text   string
}

// HandleDataSourceSend: a client is pasting our selection; write the text to the
// fd it provided.
func (c *clipboardHandler) HandleDataSourceSend(ev wl.DataSourceSendEvent) {
	f := os.NewFile(ev.Fd, "wl-clipboard")
	if f == nil {
		return
	}
	f.WriteString(c.text)
	f.Close()
}

// HandleDataSourceCancelled: we lost the selection (another client copied).
func (c *clipboardHandler) HandleDataSourceCancelled(wl.DataSourceCancelledEvent) {
	if clipboardSource == c.source {
		clipboardSource.Destroy()
		clipboardSource = nil
		clipboardText = ""
	}
}

func (*clipboardHandler) HandleDataSourceTarget(wl.DataSourceTargetEvent)                     {}
func (*clipboardHandler) HandleDataSourceDndDropPerformed(wl.DataSourceDndDropPerformedEvent) {}
func (*clipboardHandler) HandleDataSourceDndFinished(wl.DataSourceDndFinishedEvent)           {}
func (*clipboardHandler) HandleDataSourceAction(wl.DataSourceActionEvent)                     {}

// --- paste: wl_data_device selection tracking + reading a data_offer ---

// HandleDataDeviceSelection records the offer backing the current clipboard (nil
// when the selection is cleared).
func (*handler) HandleDataDeviceSelection(ev wl.DataDeviceSelectionEvent) {
	if ev.Id != nil {
		delete(pendingOffers, ev.Id)
	}
	if currentOffer != nil && currentOffer != ev.Id {
		currentOffer.Destroy()
	}
	currentOffer = ev.Id
}

func (*handler) HandleDataDeviceDataOffer(ev wl.DataDeviceDataOfferEvent) {
	if ev.Id == nil {
		return
	}
	st := &dndOfferState{offer: ev.Id}
	pendingOffers[ev.Id] = st
	wlclient.DataOfferAddListener(ev.Id, st)
}

func syncDndOfferAccept() {
	if activeDndOffer == nil || activeDndOffer.offer == nil {
		return
	}
	if activeDndWindow != nil && !activeDndWindow.closed && activeDndOffer.hasURIList {
		_ = activeDndOffer.offer.Accept(dndEnterSerial, dndURIListMime)
		if dataDevMgrVer >= 3 {
			_ = activeDndOffer.offer.SetActions(wl.DataDeviceManagerDndActionCopy, wl.DataDeviceManagerDndActionCopy)
		}
	} else {
		_ = activeDndOffer.offer.Reject(dndEnterSerial)
		if dataDevMgrVer >= 3 {
			_ = activeDndOffer.offer.SetActions(wl.DataDeviceManagerDndActionNone, wl.DataDeviceManagerDndActionNone)
		}
	}
}

func (*handler) HandleDataDeviceEnter(ev wl.DataDeviceEnterEvent) {
	if activeDndOffer != nil && activeDndOffer.offer != nil && activeDndOffer.offer != ev.Id {
		_ = activeDndOffer.offer.Destroy()
	}
	activeDndOffer = nil
	activeDndWindow = windowsBySurface[ev.Surface]
	dndEnterSerial = ev.Serial
	if ev.Id != nil {
		st := pendingOffers[ev.Id]
		delete(pendingOffers, ev.Id)
		if st == nil {
			st = &dndOfferState{offer: ev.Id}
			wlclient.DataOfferAddListener(ev.Id, st)
		}
		activeDndOffer = st
	}
	if activeDndWindow != nil && !activeDndWindow.closed {
		leave := enterWindow(activeDndWindow)
		shirei.GetInputState().MousePoint = shirei.Vec2{ev.X, ev.Y}
		activeDndWindow.dirty = true
		leave()
	}
	syncDndOfferAccept()
}

func (*handler) HandleDataDeviceMotion(ev wl.DataDeviceMotionEvent) {
	if activeDndWindow != nil && !activeDndWindow.closed {
		leave := enterWindow(activeDndWindow)
		shirei.GetInputState().MousePoint = shirei.Vec2{ev.X, ev.Y}
		activeDndWindow.dirty = true
		leave()
	}
	syncDndOfferAccept()
}

func (*handler) HandleDataDeviceLeave(wl.DataDeviceLeaveEvent) {
	if activeDndOffer != nil && activeDndOffer.offer != nil {
		_ = activeDndOffer.offer.Destroy()
	}
	activeDndOffer = nil
	if activeDndWindow != nil && !activeDndWindow.closed {
		leave := enterWindow(activeDndWindow)
		shirei.GetInputState().MousePoint = shirei.Vec2{-1, -1}
		activeDndWindow.dirty = true
		leave()
	}
	activeDndWindow = nil
}

func (*handler) HandleDataDeviceDrop(wl.DataDeviceDropEvent) {
	st := activeDndOffer
	target := activeDndWindow
	activeDndOffer = nil
	activeDndWindow = nil
	if st == nil || st.offer == nil {
		return
	}
	defer st.offer.Destroy()
	if !st.hasURIList || target == nil || target.closed {
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	_ = st.offer.Receive(dndURIListMime, w.Fd())
	w.Close()
	r.SetReadDeadline(time.Now().Add(time.Second))
	data, _ := io.ReadAll(r)
	r.Close()
	if dataDevMgrVer >= 3 && st.selectedAction != wl.DataDeviceManagerDndActionNone {
		_ = st.offer.Finish()
	}
	paths := urilist.Parse(string(data))
	if len(paths) > 0 && !target.closed {
		leave := enterWindow(target)
		target.pendingDroppedFiles = append(target.pendingDroppedFiles, paths...)
		target.dirty = true
		leave()
	}
}

// requestPaste fetches the current selection as text and stashes it for injection
// next frame.
func requestPaste() {
	// If we still own the selection, paste our own text directly: serving our own
	// data_source.send runs on this same dispatch thread, so a pipe round-trip
	// would deadlock.
	if clipboardSource != nil {
		stashPaste(clipboardText)
		return
	}
	if currentOffer == nil {
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	currentOffer.Receive(clipMimes[0], w.Fd()) // request UTF-8 text (sent immediately)
	w.Close()                                  // keep only the read end; the owner writes
	// Synchronous read is safe: the owner is a separate process dispatching on its
	// own. The deadline guards against an owner that never writes.
	r.SetReadDeadline(time.Now().Add(time.Second))
	data, _ := io.ReadAll(r)
	r.Close()
	stashPaste(string(data))
}

func stashPaste(s string) {
	currentWindow.pendingPaste = s
	currentWindow.hasPendingPaste = true
	currentWindow.dirty = true // ensure a frame runs to inject it
}

// injectPendingPaste folds a read selection into the pending committed-text
// buffer so flushPendingText delivers paste and IME/typed text together
// without either assigning over the other.
func injectPendingPaste() {
	if currentWindow.hasPendingPaste {
		appendPendingText(currentWindow.pendingPaste)
		currentWindow.pendingPaste = ""
		currentWindow.hasPendingPaste = false
	}
}
