package shirei

import (
	"cmp"
	"hash/maphash"
	"math"
	"slices"
	"sync"
	"time"

	"go.hasen.dev/generic"
	g "go.hasen.dev/generic"
)

var mutex sync.Mutex

var (
	postMu sync.Mutex
	posted []func()
)

// Post queues fn to run on the UI thread at the start of the next frame,
// while holding the frame lock, and requests a frame. Safe to call from any
// goroutine — including inside RunFrameFn (button handlers, widget bodies) —
// without risk of self-deadlock or blocking background workers on the UI.
//
// Callbacks run in FIFO order before frame building begins. A callback posted
// while a frame is running (or from another Post callback) runs on the
// following frame.
func Post(fn func()) {
	if fn == nil {
		return
	}
	postMu.Lock()
	posted = append(posted, fn)
	postMu.Unlock()
	RequestNextFrame()
	wakeBackend()
}

// FlushPosted drains all currently queued Post callbacks under the frame lock.
// Intended for tests and headless callers without a running event loop.
// Do not call from inside RunFrameFn.
func FlushPosted() {
	WithFrameLock(func() {
		for drainPostedLocked() {
		}
		drainFreedImages()
	})
}

func drainPostedLocked() bool {
	postMu.Lock()
	if len(posted) == 0 {
		postMu.Unlock()
		return false
	}
	batch := posted
	posted = nil
	postMu.Unlock()
	for _, fn := range batch {
		fn()
	}
	return true
}

// WithFrameLock runs fn synchronously while holding the frame lock, serializing
// it against the render loop. Prefer Post for updating UI state from background
// goroutines — Post never deadlocks when called from the UI thread or while the
// UI thread waits on a worker.
//
// Do not call WithFrameLock from code that already runs inside RunFrameFn
// (button handlers, widget bodies, layout): the frame lock is already held
// by that goroutine, and a nested Lock deadlocks the whole app.
func WithFrameLock(fn func()) {
	mutex.Lock()
	defer mutex.Unlock()

	fn()
}

type FrameFn func()

// RequestNextFrame asks the backend to render another frame after this one, even
// if no input arrives — used by animations and by state that settles over
// several frames.
func RequestNextFrame() {
	traceRequestNextFrame()
	activeUI.Load().Host.NextFrame.Store(true)
	forEachWindowUI(func(u *UI) { u.RequestFrame() })
}

// FrameTime returns the timestamp captured at the start of the current frame pass.
func FrameTime() time.Time {
	return ui.frameStart
}

// RequestNextFrameAfter schedules a single wake-up frame after delay d without
// spinning on intermediate frames. Calling with d <= 0 is equivalent to
// RequestNextFrame. Multiple positive calls in one frame coalesce to the
// shortest delay; stopping calls on a later frame cancels the pending timer.
func RequestNextFrameAfter(d time.Duration) {
	if d <= 0 {
		RequestNextFrame()
		return
	}
	if ui.pendingWakeDelay == 0 || d < ui.pendingWakeDelay {
		ui.pendingWakeDelay = d
	}
}

func cancelWakeTimer(u *UI) {
	u.wakeGen.Add(1)
	if u.wakeTimer != nil {
		u.wakeTimer.Stop()
		u.wakeTimer = nil
	}
}

func frameHasTransientInput() bool {
	fi := ui.Host.FrameInput
	return fi.AccessAction.Kind != 0 || fi.Mouse != 0 || fi.Key != 0 || fi.Text != "" ||
		len(fi.DroppedFiles) > 0 ||
		fi.Scroll != (Vec2{}) || fi.ScrollDirect != (Vec2{}) || fi.ScrollPhase != 0 ||
		fi.Motion != (Vec2{}) ||
		fi.TouchesBeganCount > 0 || fi.TouchesEndedCount > 0
}

// SetBackendWake registers a function the input-command kernel calls after
// injecting a frame of input, so a quiet/non-key window still produces.
// The callback must be safe from a non-UI goroutine (typically bounce to
// the backend's UI thread).
var backendWake func()

func SetBackendWake(fn func()) { backendWake = fn }

func wakeBackend() {
	if backendWake != nil {
		backendWake()
	}
}

// FrameRequested reports whether another frame has been requested; backends
// check it to decide whether to keep rendering or go idle.
func FrameRequested() bool {
	return ui.Host.NextFrame.Load()
}

func RequestStabilize() {
	ui.stabilizeRequested = true
}

type MouseButton uint8

// mirrors the values in gioui
const (
	MousePrimary MouseButton = iota
	MouseSecondary
	MouseTertiary
)

type MouseAction uint8

// MouseClick and MouseRelease are independent bits. A frame may set both
// when a press and a release are sampled together. Readers use Has; a
// burst still collapses to these two bits rather than a queue of clicks.
const (
	MouseClick MouseAction = 1 << iota
	MouseRelease
)

// Has reports whether flag is set on a.
func (a MouseAction) Has(flag MouseAction) bool {
	return a&flag != 0
}

type Modifiers uint32

// mirrors the values in gioui
const (
	ModCtrl Modifiers = 1 << iota
	ModCmd
	ModShift
	ModAlt
	ModSuper
)

const ModNone Modifiers = 0

// MaxTouches is the fixed capacity of ui.Host.Input.Touches and ui.Host.FrameInput
// began/ended id lists. Enough for phone and typical iPad multi-touch;
// backends drop contacts beyond this.
const MaxTouches = 10

// TouchTapSlop is the maximum Euclidean travel distance in logical points
// within which a touch contact remains eligible to complete a tap/click.
const TouchTapSlop float32 = 10

// TouchInfo is one contact in ui.Host.Input.Touches (or FrameInput.EndedTouches).
type TouchInfo struct {
	Active    bool
	Id        uint32  // stable for the life of this contact; new value next contact
	Pos       Vec2    // logical points, same space as MousePoint
	Origin    Vec2    // logical point where this contact began
	Vel       Vec2    // recency-weighted finger velocity (pt/s)
	MaxTravel float32 // max Euclidean distance (pt) from Origin during this contact
	Cancelled bool    // true on EndedTouches when the OS cancelled the contact
	Claimed   bool    // true when a gesture recognizer claimed this contact via ClaimTouch
}

// ContainerTouchInfo is one entry in the per-frame touchingList: a touch id
// over a container (direct hit or ancestor), rebuilt with hoverList.
type ContainerTouchInfo struct {
	TouchId uint32
	Target  *identNode
	Direct  bool
}

// Double-click detection tunables (package-level process knobs, not per-UI).
var (
	DoubleClickInterval         = 400 * time.Millisecond
	DoubleClickSlop     float32 = 6
)

// Host I/O lives entirely on ui.Host (see host.go). Accessors: GetHost,
// GetInputState, GetFrameInput, ActiveUI. WantKeyboard / RequestTextCopy /
// RequestPaste / RequestOpenURL are convenience writers for core→backend Host fields.

// WantKeyboard marks that this frame wants platform text entry active.
func WantKeyboard() {
	ui.Host.WantsKeyboard = true
}

// RequestTextCopy places text on the system clipboard at the end of the frame.
func RequestTextCopy(text string) {
	ui.Host.Copy = text
}

// RequestPaste requests the system clipboard's text, delivered as input on a
// subsequent frame.
func RequestPaste() {
	ui.Host.Paste = true
}

// RequestOpenURL asks the backend to open url in the system browser (or the
// scheme's handler) after the frame. Empty url is ignored; last write wins.
// Errors are ignored for now (backends may later report via Host if needed).
func RequestOpenURL(url string) {
	if url != "" {
		ui.Host.OpenURL = url
	}
}

// Frame clock (FrameNumber, timeDelta, …) lives on *UI.

type FrameOutputData struct {
	// Access is the final pass's source-ordered semantic snapshot. Its storage
	// is valid until the next RunFrameFn; retaining backends copy the slice.
	Access        []AccessNode
	AccessChanged bool // independent of paint changes

	Surfaces []Surface

	Copy    string      // things we want to put into the clipboard
	Paste   bool        // to request a clipboard read!
	OpenURL string      // open in system browser / scheme handler after the frame
	Cursor  CursorShape // resolved mouse cursor shape (outside SurfacesHash)

	NextFrameRequested bool
	NextFrameDelay     time.Duration
	FrameHasChanges    bool

	// SurfacesHash is the content hash of this frame's surface list (what
	// FrameHasChanges is derived from). A backend can compare it against the hash
	// of the frame currently on screen to decide there is nothing to present —
	// robust to produce/present not being 1:1 (tear-defer, collapsed produces),
	// where FrameHasChanges (produced-vs-produced) would be misleading.
	SurfacesHash uint64

	// Glyph bitmap cache deltas for this frame (only populated when
	// ui.Host.GlyphCacheBudgetBytes > 0). The backend keeps a plain map of platform
	// handles that these two lists keep mirrored with core's cache: free the
	// evicted, upload the added (via GlyphBitmap). See glyphcache.go.
	GlyphsAdded   []GlyphKey
	GlyphsEvicted []GlyphKey

	// GlyphRuns holds screen-space glyphs for surfaces without GlyphData.
	// Backends retaining a frame copy this buffer and Surfaces. Shared GlyphData
	// stays alive through the copied surfaces and does not need a deep copy.
	GlyphRuns []GlyphRun

	// ContainerCount is the live layout tree after the last pass (one node per
	// Container/Element). Glyph stamps are not containers. ContainerBuilt is
	// ContainerWithKey calls on this UI this pass, plus nested Measure trees.
	ContainerCount int
	ContainerBuilt int
}

// RunFrame is meant to be called by the app & rendering backend
func RunFrameFn(frameFn FrameFn) FrameOutputData {
	// absolutely necessary or this mutex would be useless!
	mutex.Lock()
	defer mutex.Unlock()

	return RunFrameFnLocked(frameFn)
}

// RunFrameFnLocked produces a frame for the active UI. The backend must hold
// the frame lock (for example through EnterUI). It must not nest frame builds.
func RunFrameFnLocked(frameFn FrameFn) FrameOutputData {
	ui.FrameTimings = FrameTimings{ProduceStart: time.Now()}
	ui.frameInProgress = true
	ui.runFirstFrame = ui.FrameNumber + 1
	drainPostedLocked()
	drainFreedImages()
	for _, fn := range frameStarts {
		fn()
	}

	// Build the frame; if the build queried geometry that had no answer yet
	// (see geometryQueryMissed), or hit previous-frame sizes whose layout
	// target moved this pass (resize / reflow — see
	// commitLayoutSizeAndDetectStale), the layout is known-incomplete —
	// run one more pass so the backend never presents it. Each pass is a
	// complete frame (FrameNumber advances; input is consumed by the first
	// pass only), so the second pass reads the first's resolved geometry.
	// One extra pass settles the direct-dependency case; longer chains keep
	// converging across presented frames via FrameHasChanges below. Output
	// (surfaces, glyph deltas, hashes, clipboard) is harvested once, from
	// the final pass — glyph deltas or a copy request harvested from a
	// discarded pass would be lost to the backend.
	var anyRequested bool
	var hadInput bool
	for pass := 0; ; pass++ {
		// ======== begin frame pass ========
		ui.FrameNumber++
		res.imageFrameClock.Add(1)
		ui.stabilizeRequested = false
		flushStaleCommands()

		ui.containerBuilt = 0
		ui.treeCount = 0
		ui.anyFocusable = false
		ui.anyTabAfter = false
		ui.anyAccess = false
		if pass == 0 {
			// Normalize Shift+vertical wheel into horizontal scroll when no
			// other modifier is held and the horizontal delta is zero. This
			// leaves OS/browser pre-translated Shift+Wheel (macOS discrete
			// wheel, Chrome) and 2D diagonal trackpad gestures untouched.
			mods := ui.Host.Input.Modifiers
			if mods&ModShift != 0 && mods&(ModCtrl|ModCmd|ModAlt|ModSuper) == 0 {
				if ui.Host.FrameInput.Scroll[0] == 0 && ui.Host.FrameInput.Scroll[1] != 0 {
					ui.Host.FrameInput.Scroll[0] = ui.Host.FrameInput.Scroll[1]
					ui.Host.FrameInput.Scroll[1] = 0
				}
				if ui.Host.FrameInput.ScrollDirect[0] == 0 && ui.Host.FrameInput.ScrollDirect[1] != 0 {
					ui.Host.FrameInput.ScrollDirect[0] = ui.Host.FrameInput.ScrollDirect[1]
					ui.Host.FrameInput.ScrollDirect[1] = 0
				}
			}
			reconcileTouchTrackingLocked()
			hadInput = frameHasTransientInput()
		}

		// reset frame variables
		ui.frameFocusTrap = nil
		ui.buildingFocusTrap = nil
		ui.trapMountedThisFrame = false
		ui.nextAccess = AccessAttrs{}
		// Earn-its-keep: must be re-asserted by TextInput / app each pass.
		ui.Host.WantsKeyboard = false
		ui.activeContainer = [3]*_Container{}
		ui.cursorOverride = CursorDefault
		ui.hasCursorOverride = false
		ui.pendingWakeDelay = 0

		prevFrameStart := ui.frameStart
		ui.frameStart = time.Now()
		if !ui.pinnedTimeDelta {
			ui.timeDelta = float32(ui.frameStart.Sub(prevFrameStart).Milliseconds()) / 1e3
		}

		// click-streak detection (double clicks and beyond): a click close in
		// time and space to the previous one on the same button continues the streak
		if ui.Host.FrameInput.Mouse.Has(MouseClick) {
			d := Vec2Sub(ui.Host.Input.MousePoint, ui.lastClickPoint)
			near := d[0]*d[0]+d[1]*d[1] <= DoubleClickSlop*DoubleClickSlop
			if near && ui.Host.Input.MouseButton == ui.lastClickButton && ui.frameStart.Sub(ui.lastClickTime) <= DoubleClickInterval {
				ui.clickStreak++
			} else {
				ui.clickStreak = 1
			}
			ui.Host.FrameInput.ClickCount = ui.clickStreak
			ui.lastClickTime = ui.frameStart
			ui.lastClickPoint = ui.Host.Input.MousePoint
			ui.lastClickButton = ui.Host.Input.MouseButton
		}

		// Tab cycles the source-order focus ring for whatever is focused
		// (or the first/last stop if nothing is).
		ui.prevFocused = ui.focused
		ui.focused = ui.nextFocused
		_cycleFocusOnTab(ui.focused)

		// detect hovers based on last frame artifacts
		ui.directHovered = nil
		g.ResetSlice(&ui.hoverList)
		for _, hoverable := range slices.Backward(ui.hoverables) {
			if RectContainsPoint(hoverable.Rect, ui.Host.Input.MousePoint) {
				c := hoverable.Container
				ui.directHovered = c.node
				for c != nil {
					if !c.ClickThrough {
						g.Append(&ui.hoverList, c.node)
					}
					c = c.parent
				}
				break
			}
		}

		// touch hit chains (same timing and geometry as hover, per contact)
		g.ResetSlice(&ui.touchingList)
		for i := range ui.Host.Input.Touches {
			t := &ui.Host.Input.Touches[i]
			if !t.Active {
				continue
			}
			for _, hoverable := range slices.Backward(ui.hoverables) {
				if !RectContainsPoint(hoverable.Rect, t.Pos) {
					continue
				}
				c := hoverable.Container
				direct := true
				for c != nil {
					if !c.ClickThrough {
						g.Append(&ui.touchingList, ContainerTouchInfo{
							TouchId: t.Id,
							Target:  c.node,
							Direct:  direct,
						})
						direct = false
					}
					c = c.parent
				}
				break
			}
		}

		ui.Host.NextFrame.Store(false)

		// root container (pooled; the swap recycles containers from two
		// passes ago — this pass's hover detection above already consumed
		// the previous pass's hoverables)
		swapContainerSlab()
		root := newContainer()
		ui.current = root
		root.node = ui.identRoot
		ui.currentIdent = ui.identRoot
		rootSize := ui.Host.WindowSize
		ui.current.resolvedSize = rootSize
		ui.current.MinSize = rootSize
		ui.current.MaxSize = rootSize
		ui.current.Clip = true
		if ui.identRoot.rdFrame == ui.FrameNumber-1 {
			ui.current.ScrollOffset = ui.identRoot.scrollOffset
		}
		// Root enables all animation channels so children inherit via &= cascade
		// (a zero root would zero every descendant).
		ui.current.Animations = AnimAll
		// Current text style environment: always defined from root downward.
		// Non-zero so children that leave TextStyle unset inherit via cascade.
		ui.current.TextStyle = DefaultTextStyle()

		// Backend chrome (Wayland/js CSD titlebar, Android's keyboard accessory
		// bar) is not core's concern: backends that inject it wrap frameFn
		// before Run and do their own WindowSize bookkeeping inside the
		// wrapper (see waylandbackend.wrapFrame / jsbackend.wrapFrame /
		// androidbackend.wrapFrame). CSD wrappers size the root from the full
		// surface, then leave Host.WindowSize as the content/client size.
		frameFn()
		PopupsHost()
		restoreUnmountedFocusTraps()
		DebugPanel()
		warnLeftoverAccess()
		for _, cleanup := range frameCleanups {
			cleanup()
		}

		resolveSizeFromInside(root)

		// ======== begin layout ========
		// note: "current" is the root container when we arrive here
		// Pre-animation outside sizing runs across the whole tree (including
		// AspectRatio unwind reflows) before resolveLayout animates and places
		// boxes; root preamble commits the root's own pre-animation target.
		resolveTreeSizesFromOutside(ui.current)
		commitLayoutSizeAndDetectStale(ui.current)
		// Clip to the root's layout size, not Host.WindowSize: with CSD those
		// differ (root = surface, WindowSize = content below the titlebar).
		resolveLayout(ui.current, Rect{Size: ui.current.resolvedSize})
		revealScrollPorts(pass)

		// ======== begin rendering surfaces ========
		g.ResetSlice(&ui.hoverables)
		ui.hasActivePopup = false
		g.ResetSlice(&ui.focusables)
		if ui.anyFocusable {
			collectFocusables(ui.current)
		}
		g.ResetSlice(&ui.tabAfterSpecs)
		if ui.anyTabAfter {
			gatherTabAfter(ui.current, &ui.tabAfterSpecs)
		}
		applyTabAfter(ui.tabAfterSpecs)
		focusTrapFirstStop()
		tabAfterFirstStop(ui.tabAfterSpecs)

		// Intermediate passes supply interaction geometry to the next build.
		// Only the final pass publishes paint output.
		finalPass := !ui.stabilizeRequested || pass >= 1
		if finalPass {
			if layoutWarnings && ui.Host.WindowSize[0] > 0 && ui.Host.WindowSize[1] > 0 {
				warnCollapsedLayout(ui.current)
			}
			clear(ui.surfaces) // Drop glyph-data references before reusing the frame buffer.
			g.ResetSlice(&ui.surfaces)
			g.ResetSlice(&ui.glyphRuns)
			clear(ui.offscreenGlyphData)
			g.ResetSlice(&ui.offscreenGlyphData)
			g.ResetSlice(&ui.offscreenGlyphKeys)
		}
		ui.accessPaintOrder = 0
		collectFrameArtifacts(ui.current, Rect{Size: ui.current.resolvedSize}, finalPass)
		collectAccessTree(ui.current)
		ui.SurfaceCount = len(ui.surfaces)
		ui.ContainerCount = ui.treeCount + 1
		ui.ContainerBuilt = ui.containerBuilt

		// DEBUG
		// count push and pop items
		/*
			var pushes, pops int
			for _, s := range surfaces {
				if s.PushClip {
					pushes++
				}
				pops += s.PopCount
			}
			fmt.Println("Pushes:", pushes, "Pops:", pops)
		*/
		// ======== end rendering surfaces ========
		// ======== end layout ========

		generic.Reset(&ui.Host.FrameInput)
		// ======== end frame pass ========

		anyRequested = anyRequested || ui.Host.NextFrame.Load()
		if finalPass {
			break
		}
	}
	ui.pendingReveals = ui.pendingReveals[:0]

	// Prune identity nodes whose key wasn't claimed for a few frames —
	// AFTER the final pass, so a forward-referenced key that was built
	// late in the frame is already stamped and never looks stale
	// (identity.go, retention sweep).
	maybeSweepIdentTree()

	// Reclaim image registry + IM file/dir caches not touched this window.
	// Same N: contentCachePruneAfterFrames. Placement matches identity sweep.
	maybeSweepImages()
	maybeSweepContentCaches()

	var output FrameOutputData

	output.Access = ui.access
	output.AccessChanged = !slices.Equal(ui.access, ui.publishedAccess)
	ui.publishedAccess = append(ui.publishedAccess[:0], ui.access...)
	output.Surfaces = ui.surfaces
	output.GlyphRuns = ui.glyphRuns
	output.ContainerCount = ui.ContainerCount
	output.ContainerBuilt = ui.ContainerBuilt

	if ui.Host.GlyphCacheBudgetBytes > 0 {
		output.GlyphsAdded, output.GlyphsEvicted = updateGlyphCacheWithOffscreen(ui.surfaces, ui.glyphRuns, ui.offscreenGlyphData, ui.offscreenGlyphKeys)
	}

	// Shape + raster are done. File-backed faces unused for
	// parsedFontIdleFrames can drop; shape and glyph caches still draw.
	unloadFileBackedParsedFonts()

	var newSurfacesHash = computeSurfacesHash(ui.surfaces, ui.glyphRuns)
	output.SurfacesHash = newSurfacesHash
	if ui.surfaceHash != newSurfacesHash {
		output.FrameHasChanges = true
	}
	pending := pendingCommandNeedsNextFrame()
	// A pass that saw pointer/key/text/wheel/touch requests exactly one
	// follow-up produce (empty FrameInput, DownKeys/pointer left as they
	// were). Then idle unless something else asked. Same for OS input and
	// drive injects.
	output.NextFrameRequested = anyRequested || output.FrameHasChanges || pending || hadInput
	output.NextFrameDelay = ui.pendingWakeDelay
	if ui.pendingWakeDelay > 0 && !output.NextFrameRequested && !ui.Host.HeadlessRender {
		gen := ui.wakeGen.Add(1)
		if ui.wakeTimer != nil {
			ui.wakeTimer.Stop()
		}
		targetUI := ui
		ui.wakeTimer = time.AfterFunc(ui.pendingWakeDelay, func() {
			if targetUI.wakeGen.Load() == gen {
				targetUI.RequestFrame()
				wakeBackend()
			}
		})
	} else {
		cancelWakeTimer(ui)
	}
	traceFrameWake(output.FrameHasChanges, anyRequested, pending)
	ui.surfaceHash = newSurfacesHash

	ui.frameInProgress = false

	output.Copy = ui.Host.Copy
	output.Paste = ui.Host.Paste
	output.OpenURL = ui.Host.OpenURL
	output.Cursor = resolveFrameCursor()
	ui.lastCopy = ui.Host.Copy
	ui.Host.Copy = ""
	ui.Host.Paste = false
	ui.Host.OpenURL = ""

	ui.FrameTimings.ProduceEnd = time.Now()
	ui.Host.LayoutTime = ui.FrameTimings.ProduceEnd.Sub(ui.FrameTimings.ProduceStart)

	return output
}

// LastFrameSurfaces returns a copy of the most recently produced surface list.
// Behavior-test drivers are the intended consumer.
//
// During a build, including settle passes, the list holds the previous
// RunFrameFn call's output. Only the final pass emits surfaces after the build.
// From any other goroutine,
// serialize with WithFrameLock or the read races with the render stage.
func LastFrameSurfaces() []Surface {
	return append([]Surface(nil), ui.surfaces...)
}

// -----------------------------------------------------------------------------
//      Surfaces
// -----------------------------------------------------------------------------
// Surfaces are the basic building blocks. A surface represents a rectangle with
// rounded corners, background color, potentially some text or even an arbitrary
// shape. All UI is built by composing surfaces in different ways.

type f32 = float32

type Vec2 = [2]f32
type Vec4 = [4]f32

// N4 returns a Vec4 with all four components set to v — handy for uniform
// padding, corner radii, or grayscale colors.
func N4(v f32) Vec4 {
	return [4]f32{v, v, v, v}
}

type Rect struct {
	Origin Vec2
	Size   Vec2
}

// RectContainsPoint reports whether p lies inside r, with the left and top edges
// inclusive and the right and bottom edges exclusive.
func RectContainsPoint(r Rect, p Vec2) bool {
	tl := r.Origin                  // top left
	br := Vec2Add(r.Origin, r.Size) // bottom right
	// TODO: a version that can also do it for rounded corners! where corners are Vec4
	return p[0] >= tl[0] && p[0] < br[0] && p[1] >= tl[1] && p[1] < br[1]
}

// RectIntersect returns the overlapping region of two rectangles.
func RectIntersect(r1 Rect, r2 Rect) Rect {
	// min points
	min1 := r1.Origin
	min2 := r2.Origin

	// min result
	var min3 Vec2

	min3[0] = max(min1[0], min2[0])
	min3[1] = max(min1[1], min2[1])

	// max points
	max1 := Vec2Add(r1.Origin, r1.Size)
	max2 := Vec2Add(r2.Origin, r2.Size)

	var max3 Vec2
	max3[0] = min(max1[0], max2[0])
	max3[1] = min(max1[1], max2[1])

	var r3 Rect
	r3.Origin = min3
	r3.Size = Vec2Sub(max3, min3)
	if r3.Size[0] < 0 || r3.Size[1] < 0 {
		return Rect{}
	} else {
		return r3
	}
}

type ClipStackOp int

const (
	_ ClipStackOp = iota
	ClipPush
	ClipPop
)

type BorderStyle uint8

const (
	BorderSolid BorderStyle = iota
	BorderDashed
	BorderDotted
)

type GradType uint8

const (
	GradLinear GradType = iota // 0: linear; GradAngle 0 = top-to-bottom (+Y)
	GradRadial                 // 1: elliptical radial from center + GradOffset to rect edges
)

type ImageFit uint8

const (
	ImageFitAuto    ImageFit = iota // 0: preserves legacy ImageScale behavior
	ImageFitContain                 // uniform scale to fit inside rect, preserving aspect ratio
	ImageFitCover                   // uniform scale to cover rect, cropping excess
	ImageFitStretch                 // non-uniform scale to exact rect
	ImageFitFill                    // non-uniform fill to exact rect (CSS fill semantics)
)

type Surface struct {
	Rect    Rect
	Color1  Vec4
	Color2  Vec4
	Corners Vec4 // corner radius

	Stroke4    Vec4 // per-side border widths (top, right, bottom, left); zero when uniform Stroke applies
	ImageUV    Rect // normalized [0..1] source crop rect (zero = full image)
	ImageSlice Vec4 // 9-slice insets (top, right, bottom, left) in source px; zero = disabled

	GradOffset  Vec2 // normalized center offset from (0.5, 0.5) for GradRadial
	ImageAlign  Vec2 // offset from center (-0.5..+0.5) for Contain/Cover (0,0 = centered)
	GlyphOffset Vec2

	GradAngle       float32 // radians clockwise from +Y (0 = top->bottom, pi/2 = left->right)
	Stroke          float32 // uniform border width (or max(Stroke4) when asymmetric)
	ImageSliceScale float32 // source pixels per logical pt for 9-slice (0 -> 1.0)
	ImageId         ImageId
	FontId          FontId
	GlyphId         GlyphId
	Transparency    float32

	// Pack 1-byte visual flags contiguously (4 bytes) to avoid padding gaps in surface hashing.
	GradType    GradType
	BorderStyle BorderStyle
	ImageFit    ImageFit
	ImageScale  bool // legacy height-fit flag when ImageFit == ImageFitAuto

	Clip ClipStackOp

	// GlyphRunCount is the number of text glyphs. With GlyphData set, it is
	// GlyphData.Len(), Rect.Origin places the line, and nonzero Color1 overrides
	// glyph colors. Otherwise First/Count index screen-space FrameOutputData.GlyphRuns.
	// First is storage location, not content.
	GlyphRunFirst int32
	GlyphRunCount int32

	PopTransparency bool

	// GlyphData owns immutable line-relative geometry. Keep this pointer last:
	// surface hashing reads the pointer-free prefix and its cached content hash.
	GlyphData *GlyphRunData
}

// GlyphRun is one glyph in a GlyphRunCount span. Same fields a per-glyph
// Surface used to carry (rect, font, color, offset).
type GlyphRun struct {
	Rect        Rect
	Color       Vec4
	FontId      FontId
	GlyphId     GlyphId
	GlyphOffset Vec2
}

// Vec2Add returns the component-wise sum v1 + v2.
func Vec2Add(v1 Vec2, v2 Vec2) Vec2 {
	return Vec2{
		v1[0] + v2[0],
		v1[1] + v2[1],
	}
}

// Vec2Sub returns the component-wise difference v1 - v2.
func Vec2Sub(v1 Vec2, v2 Vec2) Vec2 {
	return Vec2{
		v1[0] - v2[0],
		v1[1] - v2[1],
	}
}

// Vec2Mul returns v1 scaled by the scalar f.
func Vec2Mul(v1 Vec2, f float32) Vec2 {
	return Vec2{
		v1[0] * f,
		v1[1] * f,
	}
}

// Vec4Add returns the component-wise sum v1 + v2.
func Vec4Add(v1 Vec4, v2 Vec4) Vec4 {
	return Vec4{
		v1[0] + v2[0],
		v1[1] + v2[1],
		v1[2] + v2[2],
		v1[3] + v2[3],
	}
}

// Vec4Sub returns the component-wise difference v1 - v2.
func Vec4Sub(v1 Vec4, v2 Vec4) Vec4 {
	return Vec4{
		v1[0] - v2[0],
		v1[1] - v2[1],
		v1[2] - v2[2],
		v1[3] - v2[3],
	}
}

func ClampColorVec(v *Vec4) {
	g.Clamp(0, &v[0], 360)
	g.Clamp(0, &v[1], 100)
	g.Clamp(0, &v[2], 100)
	g.Clamp(0, &v[3], 1)
}

func pushSurface(s Surface) {
	g.Append(&ui.surfaces, s)
}

var surfaceHashSeed = maphash.MakeSeed()

func computeSurfacesHash(ss []Surface, runs []GlyphRun) uint64 {
	var h maphash.Hash
	h.SetSeed(surfaceHashSeed)
	write := func(b []byte) { h.Write(b) }
	for i := range ss {
		writeSurfaceHash(write, &ss[i], runs)
	}
	return h.Sum64()
}

// -----------------------------------------------------------------------------
//      Containers
// -----------------------------------------------------------------------------
// Containers are the basic units of layout. They let you layout surfaces with
// flex-box like way. Although not exactly the same, they are similar in spirit.

// Note: when Vec4 is used as color, the convention is HLSA with
// H: 0-360
// S: 0-100
// L: 0-100
// A: 0-1

const (
	HUE        = 0
	SATURATION = 1
	LIGHT      = 2
	ALPHA      = 3
)

type Border struct {
	BorderColor  Vec4
	BorderWidth  f32         // uniform shorthand (kept for struct literals & RenderData compat)
	BorderWidths Vec4        // top, right, bottom, left; zero when uniform BorderWidth is used
	BorderStyle  BorderStyle // BorderSolid (0), BorderDashed (1), BorderDotted (2)
}

func resolveBorderWidths(b Border) Vec4 {
	if b.BorderWidths != (Vec4{}) {
		return b.BorderWidths
	}
	if b.BorderWidth > 0 {
		return N4(b.BorderWidth)
	}
	return Vec4{}
}

func effectiveBorderWidths(b Border) (t, r, bot, l float32, any bool) {
	w := resolveBorderWidths(b)
	t = max(float32(0), w[0])
	r = max(float32(0), w[1])
	bot = max(float32(0), w[2])
	l = max(float32(0), w[3])
	any = t > 0 || r > 0 || bot > 0 || l > 0
	return
}

type Alignment int

const (
	AlignUnset Alignment = iota

	AlignStart
	AlignMiddle
	AlignEnd
	AlignSpaceBetween
	AlignSpaceAround
	AlignSpaceEvenly
)

// alignFactor is the leftover-space multiplier for single-item alignment (and
// fallback when a space-* alignment is used on a single item or text run).
var alignFactor = [7]float32{
	AlignUnset:        0,
	AlignStart:        0,
	AlignMiddle:       0.5,
	AlignEnd:          1,
	AlignSpaceBetween: 0,
	AlignSpaceAround:  0.5,
	AlignSpaceEvenly:  0.5,
}

func alignF(a Alignment) float32 {
	if uint(a) < uint(len(alignFactor)) {
		return alignFactor[a]
	}
	return 0
}

// distributeSpace computes the leading offset and extra inter-item gap for
// aligning count items occupying content within avail.
func distributeSpace(align Alignment, avail, content float32, count int) (lead, between float32) {
	extra := avail - content
	switch align {
	case AlignSpaceBetween:
		if count <= 1 || extra <= 0 {
			return 0, 0
		}
		return 0, extra / float32(count-1)
	case AlignSpaceAround:
		if count <= 0 || extra <= 0 {
			return max(float32(0), extra) * 0.5, 0
		}
		step := extra / float32(count)
		return step * 0.5, step
	case AlignSpaceEvenly:
		if count <= 0 || extra <= 0 {
			return max(float32(0), extra) * 0.5, 0
		}
		step := extra / float32(count+1)
		return step, step
	default:
		return extra * alignF(align), 0
	}
}

// TrackKind selects how a 2D grid column track determines its width.
type TrackKind uint8

const (
	TrackKindAuto  TrackKind = iota // sizes to widest content in column
	TrackKindFixed                  // exact logical pixel width (Value)
	TrackKindFr                     // fractional share of remaining width (Value = weight)
)

// Track defines a single column track for GridTracks.
type Track struct {
	Kind  TrackKind
	Value float32
}

// FloatAnchor selects which edge or corner of the parent container a floating
// child's Float offset is measured from. The zero value (FloatAnchorTopLeft)
// preserves Float(x, y) top-left behavior.
type FloatAnchor uint8

const (
	FloatAnchorTopLeft FloatAnchor = iota
	FloatAnchorTopRight
	FloatAnchorBottomLeft
	FloatAnchorBottomRight
	FloatAnchorTopCenter
	FloatAnchorBottomCenter
	FloatAnchorLeftCenter
	FloatAnchorRightCenter
	FloatAnchorCenter
)

type AttrSet struct {

	// padding order is: top right bottom left
	Padding Vec4

	Gap         float32
	CrossGap    float32
	crossGapSet bool // distinguishes explicit CrossGap(0) from unset (falls back to Gap)

	// 0 means opaque, 1 means transperant (opacity = 1)
	// using this instead of opacity because the zero value is the good default
	Transparency float32

	MainAlign  Alignment
	CrossAlign Alignment

	// properties for self with respect to parent!
	Grow        float32
	Shrink      float32 // opt-in flex-shrink weight (default 0: never shrink)
	AspectRatio float32 // width / height ratio (> 0); <= 0 or non-finite ignored
	SelfAlign   Alignment // override the parent's cross-align setting

	// 2D Grid layout (parent: GridCols / GridTracks; child: ColSpan)
	GridCols   int     // > 0: uniform N x TrackFr(1) columns
	GridTracks []Track // non-empty: explicit track definitions (overrides GridCols)
	ColSpan    int     // grid child column span (<= 1 means 1; clamped to column count)

	MinSize Vec2
	MaxSize Vec2

	Float       Vec2
	FloatAnchor FloatAnchor
	Offset      Vec2 // in-flow visual/hit-test shift applied after packing (CSS relative)

	// Sticky positioning (bitmask of 1<<PAD_TOP/RIGHT/BOTTOM/LEFT + edge insets)
	StickyMask  uint8
	StickyInset Vec4

	Background Vec4
	Gradient   Vec4 // diff applied to background
	GradOffset Vec2 // normalized center offset from (0.5, 0.5) for GradRadial
	GradAngle  f32  // radians clockwise from +Y (0 = top->bottom, pi/2 = left->right)
	GradType   GradType

	Image           ImageId
	ImageUV         Rect // normalized [0..1] crop (zero = full)
	ImageSlice      Vec4 // 9-slice insets (top, right, bottom, left) in source px
	ImageSliceScale f32  // source px per logical pt (0 -> 1)
	ImageAlign      Vec2 // offset from center (-0.5..+0.5)
	ImageFit        ImageFit

	Border

	Shadow

	// css order: top-left, top-right, bottom-right, bottom-left
	Corners Vec4

	// flags
	// Layout things ..
	Row          bool
	Wrap         bool
	ExpandAcross bool
	Floats       bool
	// size is not determined by content but by size constraints, flex growth, and cross axis expansion
	ExtrinsicSize bool
	// per-axis extrinsic flags (0 = width, 1 = height); ExtrinsicSize enables both
	ExtrinsicAxis [2]bool

	// z-index
	Z    f32
	zSet bool // explicit Z / Behind / InFront; lets Sticky default Z=1 without clobbering Z(0)

	// Event things
	ClickThrough bool
	// clickThroughSet: ClickThrough / NoClickThrough was applied. Open-time
	// cascade from a ClickThrough parent skips this container when set (same
	// role as animationsSet for YesAnimate), so a hit-testable card can sit
	// inside a ClickThrough overlay.
	clickThroughSet bool
	// SecondaryTarget marks this container as handling secondary (right-click)
	// clicks so web backends suppress the native browser context menu over it.
	// Does not cascade to children.
	SecondaryTarget bool
	Cursor          CursorShape
	cursorSet       bool
	Focusable       bool // items that can receive focus via clicking or tab-cycling
	AcceptTab       bool // plain Tab belongs to the focused control; Shift+Tab still cycles
	FocusTrap       bool // this container wants to be a focus trap (only for modals)
	// TabAfter, when set, orders this container's focusable subtree immediately
	// after that id in the tab ring. Source-order collect still runs; a post-pass
	// splices the run. Unset (nil) leaves the subtree where it was collected.
	TabAfter ContainerId

	// Clip constrains children (drawing and pointer events) to this container's
	// bounds. Attrs() defaults Clip to true; opt out with NoClip. Raw AttrSet{}
	// leaves Clip false. Does not cascade — each container chooses independently.
	// Ancestor clip still applies via resolveLayout's inherited clip rect.
	Clip bool

	// Animations selects which channels ease toward new values between frames.
	// Enable bits (1 = animate that channel). Default from Attrs() is AnimAll
	// with animationsSet false (inherits parent via cascade). Explicit setters
	// (NoAnimate, YesAnimate, AnimateOnly, Viewport) set animationsSet so the
	// open-time cascade does not rewrite the mask — Attrs(YesAnimate) works
	// under Viewport without ModAttrs.
	Animations    AnimFlags
	animationsSet bool // unexported: true if Animations was set explicitly

	// maxCrossUnset: UnsetMaxCross was applied. Open-time cross-axis MaxSize
	// cascade skips this container (same role as animationsSet for YesAnimate).
	// Attrs(UnsetMaxCross) and ModAttrs(UnsetMaxCross) both stick.
	maxCrossUnset bool

	// Paragraph text style for this subtree (cascades to descendants).
	// Wholesale cascade only: zero value means unset — parent.TextStyle is
	// cloned at container open. Root is initialized to DefaultTextStyle() each
	// frame. Amend with AmendTextStyle; reset with SetTextStyle.
	TextStyle TextStyleAttrs
}

func (a *AttrSet) isExtrinsic(axis int) bool {
	return a.ExtrinsicSize || a.ExtrinsicAxis[axis]
}

func (a *AttrSet) effectiveCrossGap() float32 {
	if a.crossGapSet || a.CrossGap > 0 {
		return a.CrossGap
	}
	return a.Gap
}

func (a *AttrSet) isGrid() bool {
	return a.GridCols > 0 || len(a.GridTracks) > 0
}

func (a *AttrSet) gridColCount() int {
	if len(a.GridTracks) > 0 {
		return len(a.GridTracks)
	}
	if a.GridCols > 0 {
		return a.GridCols
	}
	return 0
}

func (a *AttrSet) gridTrackAt(idx int) Track {
	if len(a.GridTracks) > 0 {
		return a.GridTracks[idx]
	}
	return Track{Kind: TrackKindFr, Value: 1}
}

type Shadow struct {
	Offset Vec2
	Blur   f32
	Alpha  f32
	Color  Vec4 // HSLA; zero value defaults to black {0, 0, 0, 1} scaled by Alpha
	Inset  bool // true = inner shadow masked inside container's rounded rect
}

const PAD_TOP = 0
const PAD_RIGHT = 1
const PAD_BOTTOM = 2
const PAD_LEFT = 3

// PaddingVH builds a padding Vec4 from a vertical (top and bottom) and a
// horizontal (left and right) amount.
func PaddingVH(v float32, h float32) Vec4 {
	return Vec4{v, h, v, h}
}

// PadSize returns the space a padding Vec4 consumes: combined left+right padding
// in x, combined top+bottom padding in y.
func PadSize(padding Vec4) Vec2 {
	var size Vec2
	size[0] = padding[PAD_LEFT] + padding[PAD_RIGHT]
	size[1] = padding[PAD_TOP] + padding[PAD_BOTTOM]
	return size
}

type Handle int32

type _Container struct {
	AttrSet

	// image!
	imageId ImageId

	// text!
	fontId      FontId
	glyphId     GlyphId
	glyphOffset Vec2

	// Optional paint lists for a text line: one layout box, many glyphs.
	// glyphData shares immutable geometry and any span colors. glyphRunColor
	// overrides every glyph's color when nonzero.
	glyphData     *GlyphRunData
	glyphRunColor Vec4
	paintRects    []paintRect
	textRunWidth  float32 // shaped line width; used with MainAlign to place runs
	textRunEm     float32 // max glyph em on the line; the run surface height

	resolvedSize   Vec2
	insideSize     Vec2 // pre-outside intrinsic size from resolveSizeFromInside (used on AspectRatio unwind reflow)
	relativeOrigin Vec2
	resolvedOrigin Vec2

	ScreenRect Rect // resolved size / origin clipped by parent clipping region

	ScrollOffset Vec2
	// scrollOnInput: ScrollOnInput ran on this container this pass — it is a
	// scrollport. Focus reveal only pans these, not every Clip.
	scrollOnInput bool
	// scrollSet: SetScrollOffset / SetScrollOffsetOf ran on this container
	// this pass; qualifies it as a Sticky scrollport alongside scrollOnInput.
	scrollSet bool
	// fromDismissablePopup: built while draining a dismissable popup callback
	// (Modal, MenuButton, PopupPanel, ContextMenu — not Toast or Tooltip).
	fromDismissablePopup bool

	// wrapping & grid info!
	wrapLines           []_WrapLine
	gridColWidths       []float32 // pooled column track widths on grid parents
	gridCol             int       // 0-based starting column assigned to this grid child
	gridNextCol         int       // open-time cursor for Grid MaxSize[0] cascade
	preCascadeMaxW      float32   // caller's MaxSize[0] before Grid open-time cascade
	gridMaxCascaded     bool      // true if MaxSize[0] was written by Grid open-time cascade
	packedMaxMain       float32   // outer MaxSize[mainAxis] used during inside-pass pack
	packedAvail         float32   // inner availMain used during outside-pass Wrap reflow
	hasPackedAvail      bool      // true once outside-pass Wrap reflow packed against packedAvail
	anyFlexOrAspect     bool      // in-flow child with Grow/ExpandAcross/Shrink/AspectRatio, or parent isGrid
	hasReflowDescendant bool      // this container or any descendant has AspectRatio or Wrap reflow
	ContentSize         Vec2      // used for scrolling

	access        AccessAttrs
	accessSet     bool
	accessText    string
	accessActions AccessActionKind
	accessOrder   int

	spanHovered any
	spanClicked any
	spanStamped bool

	parent   *_Container
	children []*_Container

	// node is this container's stable cross-frame identity in the identity
	// tree (identity.go), holding its render data, hooks, and interaction
	// state.
	node *identNode
}

// glyphStamp is the per-glyph layout datum kept alongside a line's
// precomputed GlyphRuns: advance for decoration bands (selection, span
// background/underline/strike) and cluster for mapping glyphs back to rune
// ranges (span colors, selection). Paint geometry lives in the runs.
type glyphStamp struct {
	Advance float32
	Cluster int32
}

// paintRect is a decoration band (selection, span background, underline, strike)
// in line-container-local coordinates.
type paintRect struct {
	Origin Vec2
	Size   Vec2
	Color  Vec4
}

type _WrapLine struct {
	size Vec2
	// slice into the parent container's children
	start, end  int
	inFlowCount int
}

// RenderData is last-pass layout committed onto the identity node: resolved
// geometry and the channels AnimSize / AnimPos / AnimPad / AnimCorners /
// AnimBorder / AnimAlpha ease from. Scroll lives on the identity node
// (GetScrollOffset / GetScrollOffsetOf). Visual attributes live on AttrSet
// / GetAttrs for the container currently being built.
type RenderData struct {
	ResolvedSize   Vec2
	RelativeOrigin Vec2
	ResolvedOrigin Vec2
	ContentSize    Vec2
	screenRect     Rect
	Padding        Vec4
	Corners        Vec4
	BorderWidth    f32
	BorderWidths   Vec4
	Transparency   float32
}

// Container opens a container with the given attributes, runs builder to
// populate its children, closes it, and returns a handle to it. This is the
// primary building block; the returned ContainerId can be passed to the query
// functions (focus, hover, screen-rect, popup anchors). Use ContainerWithKey
// when the container needs an explicit reconciliation key.
func Container(attrs AttrSet, builder func()) ContainerId {
	return ContainerWithKey(nil, attrs, builder)
}

// ContainerWithKey opens a container, runs builder inside it, and closes it,
// returning the container's identity node — a stable handle usable
// anywhere an id is accepted (focus, hover, screen-rect queries, popup
// anchors).
//
// The id contract (see identity.go for the full reconciliation rule):
//
//   - nil id: the container is matched positionally by (component type,
//     per-type ordinal), where the component type is the builder's func
//     literal. This is right for fixed structure and for loops whose
//     membership doesn't change.
//   - explicit id: matched by Go value equality (pointers by pointer,
//     strings by content — dynamic strings are fine), SCOPED to the
//     parent: the same id under two parents is two distinct containers.
//     Ids must be unique among siblings within a frame; duplicates are
//     reported (see claimChild). Use explicit ids for dynamic collections
//     (rows keyed by row data) and wherever cross-frame continuity must
//     survive structural change.
func ContainerWithKey(key any, attrs AttrSet, builder func()) ContainerId {
	parentIdent := ui.currentIdent
	node := parentIdent.claimChild(key, funcCodePtr(builder))

	// cascade some special attributes
	// caller can override this by using `ModAttrs` inside the builder function
	// note: current is still the parent at this point in the function
	// Animations: if the child left the mask unset, intersect with the parent
	// (Viewport/NoAnimate zero the unset subtree so scroll doesn't ease). An
	// explicit Attrs(YesAnimate) / AnimateOnly / NoAnimate sets animationsSet
	// and is left alone — no ModAttrs required to re-enable under Viewport.
	if !attrs.animationsSet {
		attrs.Animations &= ui.current.Animations
	}
	if ui.current.ClickThrough && !attrs.clickThroughSet {
		attrs.ClickThrough = true
	}
	// Cross-axis MaxSize cascade: a column's MaxWidth (or a row's MaxHeight)
	// clamps each non-fixed child's max downward on that axis. Padding on the
	// parent is peeled off so the child's budget is the content-box offer.
	// Fixed axes (Min == Max > 0, e.g. FixWidth inside a horizontal scrollport)
	// are left alone. Main-axis max is not cascaded (a wrapping row's MaxWidth
	// must not cap every button). Grid parents cascade the child's column track
	// budget onto MaxSize[0] so text wraps on frame 1.
	// Opt out with UnsetMaxCross (in Attrs or ModAttrs — maxCrossUnset blocks
	// cascade like animationsSet; Attrs(UnsetMaxCross, MaxWidth(N)) keeps N).
	preCascadeMaxW := attrs.MaxSize[0]
	gridMaxCascaded := false
	if ui.current.isGrid() {
		if !attrs.maxCrossUnset && !axisFixed(&attrs, 0) {
			if maxW := gridCascadeMaxWidth(ui.current, attrs.ColSpan, attrs.Floats); maxW > 0 {
				if attrs.MaxSize[0] == 0 || maxW < attrs.MaxSize[0] {
					attrs.MaxSize[0] = maxW
					gridMaxCascaded = true
				}
			}
		}
	} else {
		_, crossAxis := MainCrossAxes(ui.current.Row)
		if !attrs.maxCrossUnset && !axisFixed(&attrs, crossAxis) && ui.current.MaxSize[crossAxis] > 0 {
			var pad = PadSize(ui.current.Padding)
			avail := ui.current.MaxSize[crossAxis] - pad[crossAxis]
			if avail > 0 && (attrs.MaxSize[crossAxis] == 0 || avail < attrs.MaxSize[crossAxis]) {
				attrs.MaxSize[crossAxis] = avail
			}
		}
	}
	// Text style cascade: wholesale inherit when the child left TextStyle
	// zero. A plain copy shares the parent's interned family list pointer.
	// Parent always has a non-zero style once root is initialized each frame.
	if generic.IsZeroBytes(&attrs.TextStyle) {
		attrs.TextStyle = ui.current.TextStyle
	}

	applyPopupZ(&attrs)
	applyStickyZ(&attrs)

	ui.containerBuilt++
	ui.treeCount++
	var c = newContainer()
	generic.Append(&ui.current.children, c)
	c.node = node
	node.frameContainer = c
	node.frameContainerNum = ui.FrameNumber
	c.fromDismissablePopup = ui.inDismissablePopup
	c.preCascadeMaxW = preCascadeMaxW
	c.gridMaxCascaded = gridMaxCascaded
	for b := range ui.active {
		if ui.active[b] != nil && node == ui.active[b] {
			ui.activeContainer[b] = c
		}
	}
	c.AttrSet = attrs
	c.parent = ui.current
	ui.current = c
	ui.currentIdent = node
	if node.rdFrame == ui.FrameNumber-1 {
		c.ScrollOffset = node.scrollOffset
	}

	if attrs.FocusTrap {
		prevBuilding := ui.buildingFocusTrap
		ui.buildingFocusTrap = c.node
		ui.frameFocusTrap = c.node
		defer func() {
			ui.buildingFocusTrap = prevBuilding
		}()
		// NOTE: timing sensitive: FirstRender assumes `current` is set properly
		// in this case, it is set, so this should work, but something to be
		// aware of
		stealFocusOnMount()
	} else if attrs.TabAfter != nil && ui.buildingFocusTrap == nil {
		// Queued popups are not layout children of a FocusTrap. Inherit the
		// TabAfter target's trap so the spliced run is still in the ring.
		if t := resolveIdent(attrs.TabAfter); t != nil && t.focusTrapOwner != nil {
			prevBuilding := ui.buildingFocusTrap
			ui.buildingFocusTrap = t.focusTrapOwner
			defer func() {
				ui.buildingFocusTrap = prevBuilding
			}()
		}
	}
	c.node.focusTrapOwner = ui.buildingFocusTrap // the focus trap is its own focus trap owner

	if builder != nil {
		builder()
	}

	if c.Focusable {
		ui.anyFocusable = true
	}
	if c.TabAfter != nil {
		ui.anyTabAfter = true
	}

	resolveSizeFromInside(c)

	// Advance parent grid's open-time column cursor after builder() so
	// ModAttrs(ColSpan(n)) and ModAttrs(Float(...)) are reflected.
	if c.parent.isGrid() && !c.Floats {
		K := c.parent.gridColCount()
		span := clampSpan(c.ColSpan, K)
		col := c.parent.gridNextCol
		if col > 0 && col+span > K {
			col = 0
		}
		c.parent.gridNextCol = (col + span) % K
	}

	ui.current = c.parent
	ui.currentIdent = parentIdent
	return ContainerId(node)
}

func applyStickyZ(a *AttrSet) {
	if a.StickyMask != 0 && !a.zSet && a.Z == 0 {
		a.Z = 1
	}
}

func clampSpan(span, cols int) int {
	if span <= 1 {
		return 1
	}
	if span > cols {
		return cols
	}
	return span
}

// gridCascadeMaxWidth returns the open-time MaxSize[0] budget for the next
// child opening inside grid, or 0 when the slot is unbounded.
func gridCascadeMaxWidth(grid *_Container, colSpan int, floats bool) float32 {
	K := grid.gridColCount()
	if K <= 0 {
		return 0
	}
	colGap := grid.Gap
	padW := grid.Padding[PAD_LEFT] + grid.Padding[PAD_RIGHT]
	hasGridMax := grid.MaxSize[0] > 0
	var availGridMaxW float32
	if hasGridMax {
		availGridMaxW = max(float32(0), grid.MaxSize[0]-padW)
	}
	if floats {
		return availGridMaxW
	}
	span := clampSpan(colSpan, K)
	col := grid.gridNextCol
	if col > 0 && col+span > K {
		col = 0
	}
	// Uniform Grid(cols)
	if len(grid.GridTracks) == 0 {
		if !hasGridMax {
			return 0
		}
		perCol := max(float32(0), (availGridMaxW-float32(K-1)*colGap)/float32(K))
		return perCol*float32(span) + float32(span-1)*colGap
	}
	// Explicit GridTracks: if every spanned track is Fixed, its exact width is
	// known even when the grid itself has no MaxWidth.
	allFixed := true
	var sumFixedSpan float32
	for c := col; c < col+span; c++ {
		t := grid.gridTrackAt(c)
		if t.Kind != TrackKindFixed {
			allFixed = false
			break
		}
		sumFixedSpan += t.Value
	}
	if allFixed {
		return sumFixedSpan + float32(span-1)*colGap
	}
	if !hasGridMax {
		return 0
	}
	// When no TrackAuto exists, all Fr track widths are known exactly from
	// availGridMaxW minus Fixed tracks and column gaps.
	hasAuto := false
	var totalFixed, totalFr, fixedOutside float32
	for c := range K {
		t := grid.gridTrackAt(c)
		switch t.Kind {
		case TrackKindAuto:
			hasAuto = true
		case TrackKindFixed:
			totalFixed += t.Value
			if c < col || c >= col+span {
				fixedOutside += t.Value
			}
		case TrackKindFr:
			totalFr += t.Value
		}
	}
	if !hasAuto {
		rem := max(float32(0), availGridMaxW-float32(K-1)*colGap-totalFixed)
		w := float32(span-1) * colGap
		for c := col; c < col+span; c++ {
			t := grid.gridTrackAt(c)
			if t.Kind == TrackKindFixed {
				w += t.Value
			} else if t.Kind == TrackKindFr && totalFr > 0 {
				w += rem * (t.Value / totalFr)
			}
		}
		return w
	}
	return max(float32(0), availGridMaxW-fixedOutside-float32(K-span)*colGap)
}

// small helper to make code look cleaner
func Element(attrs AttrSet) ContainerId {
	return ContainerWithKey(nil, attrs, nil)
}

// ElementWithKey adds a childless (leaf) container with an explicit
// reconciliation key — the keyed form of Element.
func ElementWithKey(key any, attrs AttrSet) ContainerId {
	return ContainerWithKey(key, attrs, nil)
}

// Nil adds an empty container that draws nothing.
func Nil() {
	ContainerWithKey(nil, AttrSet{}, nil)
}

// Void adds an empty floating container pinned far behind everything: it draws
// nothing and takes no space in the normal layout flow.
func Void() {
	ContainerWithKey(nil, AttrSet{Floats: true, Z: -10000000}, nil)
}

// ModAttrs applies setters to the current container's attributes. It must be
// called before any child is added; modifying attributes once children exist
// panics.
func ModAttrs(fns ...func(*AttrSet)) {
	if len(ui.current.children) > 0 {
		panic("ATTRS SHOULD BE CHANGED **BEFORE** ADD CHILD ELEMENTS!")
	}
	prevMaxW := ui.current.MaxSize[0]
	prevSpan := ui.current.ColSpan
	prevFloats := ui.current.Floats
	for _, fn := range fns {
		fn(&ui.current.AttrSet)
	}
	if ui.current.MaxSize[0] != prevMaxW {
		ui.current.preCascadeMaxW = ui.current.MaxSize[0]
		ui.current.gridMaxCascaded = false
	} else if ui.current.parent != nil && ui.current.parent.isGrid() &&
		!ui.current.maxCrossUnset &&
		(ui.current.ColSpan != prevSpan || ui.current.Floats != prevFloats) {
		baseMax := ui.current.preCascadeMaxW
		fixed := ui.current.MinSize[0] > 0 && baseMax == ui.current.MinSize[0]
		if !fixed {
			maxW := gridCascadeMaxWidth(ui.current.parent, ui.current.ColSpan, ui.current.Floats)
			if maxW > 0 && (baseMax == 0 || maxW < baseMax) {
				ui.current.MaxSize[0] = maxW
				ui.current.gridMaxCascaded = true
			} else {
				ui.current.MaxSize[0] = baseMax
				ui.current.gridMaxCascaded = false
			}
		}
	}
	applyPopupZ(&ui.current.AttrSet)
	applyStickyZ(&ui.current.AttrSet)
	if ui.current.Focusable {
		ui.anyFocusable = true
	}
	if ui.current.TabAfter != nil {
		ui.anyTabAfter = true
	}
}

// GetAttrs returns the current container's attribute set.
func GetAttrs() AttrSet {
	return ui.current.AttrSet
}

// CapBelow lowers *v to c when it exceeds c, so *v ends up no greater than c.
func CapBelow[T cmp.Ordered](v *T, c T) {
	*v = min(*v, c)
}

// CapAbove raises *v to f when it is below f, so *v ends up no less than f.
func CapAbove[T cmp.Ordered](v *T, f T) {
	*v = max(*v, f)
}

// ScrollOnInput scrolls the current container by this frame's wheel input when
// it is hovered, clamped to the container's scrollable range.
func ScrollOnInput() {
	ui.current.scrollOnInput = true
	if IsHovered() {
		// Wheel input scrolls what's on screen, so clamping against the
		// previous frame eagerly is right here — unlike SetScrollOffset,
		// which records a target for this frame's layout to reconcile.
		desired := Vec2Add(ui.current.ScrollOffset, ui.Host.FrameInput.Scroll)

		var paddingSize Vec2
		paddingSize[0] = ui.current.Padding[PAD_LEFT] + ui.current.Padding[PAD_RIGHT]
		paddingSize[1] = ui.current.Padding[PAD_TOP] + ui.current.Padding[PAD_BOTTOM]

		prevRD, _ := ui.current.node.prevRenderData()
		scrollableSize := Vec2Sub(prevRD.ContentSize, Vec2Sub(prevRD.ResolvedSize, paddingSize))
		CapAbove(&scrollableSize[0], 0)
		CapAbove(&scrollableSize[1], 0)

		g.Clamp(0, &desired[0], scrollableSize[0])
		g.Clamp(0, &desired[1], scrollableSize[1])
		ui.current.ScrollOffset = desired
	}
}

// GetScrollOffset returns the current container's live scroll offset
// (this pass, including ScrollOnInput / SetScrollOffset so far).
func GetScrollOffset() Vec2 {
	return ui.current.ScrollOffset
}

// GetScrollOffsetOf returns the last presented scroll offset of the
// container with the given handle. Missing identity or a node not
// presented last pass yields zero (and requests settle while building).
func GetScrollOffsetOf(id ContainerId) Vec2 {
	n := resolveIdent(id)
	if n == nil {
		if ui.frameInProgress {
			ui.stabilizeRequested = true
		}
		return Vec2{}
	}
	want := ui.FrameNumber
	if ui.frameInProgress {
		want = ui.FrameNumber - 1
	}
	if n.rdFrame != want {
		if ui.frameInProgress && !n.detached {
			ui.stabilizeRequested = true
		}
		return Vec2{}
	}
	return n.scrollOffset
}

// GetFrameNumber returns the current frame-pass counter (advances on every
// RunFrameFn pass, including settle). Useful for per-frame caches on hooks.
func GetFrameNumber() int64 {
	return ui.FrameNumber
}

// InputEpoch is constant for every pass of one RunFrameFn (including settle)
// and changes at the next RunFrameFn. Keyboard press-release uses it so a
// settle pass does not look like a key-up.
func InputEpoch() int64 {
	return ui.runFirstFrame
}

// SetScrollOffset records the desired scroll offset as-is; layout clamps it
// against THIS frame's content and available size once both are known (see
// resolveLayout), and the clamped value is what the frame renders with and
// commits. Clamping here would have to use previous-frame data — which
// silently wiped offsets restored onto containers whose previous frame had
// no content yet (a list rebuilt on tab switch).
func SetScrollOffset(offset Vec2) {
	ui.current.ScrollOffset = offset
	ui.current.scrollSet = true
}

// SetScrollOffsetOf updates the scroll offset of the container identified by
// id. When called during a frame after id has already been built, it updates
// that live container's ScrollOffset before resolveLayout runs (zero-lag
// same-frame sync, e.g. sticky table header synced to its scrolling body).
func SetScrollOffsetOf(id ContainerId, offset Vec2) {
	n := resolveIdent(id)
	if n == nil || n.detached {
		return
	}
	if ui.frameInProgress && n.frameContainer != nil && n.frameContainerNum == ui.FrameNumber {
		n.frameContainer.ScrollOffset = offset
		n.frameContainer.scrollSet = true
	}
	n.scrollOffset = offset
}

// PressAction reports a completed primary-button click gesture on the current
// container: it becomes active on primary mouse-down while hovered and returns
// true when the primary button is released while still hovered.
func PressAction() bool {
	return PressActionButton(MousePrimary)
}

// PressActionButton reports a completed click gesture for mouse button btn on
// the current container. Each button tracks its own independent capture slot so
// a secondary click does not disturb an in-progress primary drag.
func PressActionButton(btn MouseButton) bool {
	if !validMouseButton(btn) {
		return false
	}
	if btn == MouseSecondary {
		ui.current.SecondaryTarget = true
	}
	var action bool
	mouse := ui.Host.FrameInput.Mouse
	if ui.Host.Input.MouseButton == btn {
		if IsHovered() && mouse.Has(MouseClick) {
			setActiveButton(btn)
		}
		if IsActiveButton(btn) && mouse.Has(MouseRelease) {
			unsetActiveButton(btn)
			action = IsHovered() // if released while over the target!
		}
	}
	if action {
		RequestNextFrame()
	}
	return action
}

// FocusOnClick takes focus on a primary pointer press over the current container
// and clears its ordinary focus indicator. A primary press elsewhere schedules a
// blur. Secondary/tertiary clicks do not steal or drop keyboard focus.
func FocusOnClick() {
	if ui.Host.FrameInput.Mouse.Has(MouseClick) && ui.Host.Input.MouseButton == MousePrimary {
		if IsHovered() {
			focusImmediate()
		} else if ui.focused == ui.current.node && !IsHovered() {
			// blur.
			//
			// this should not conflict with any other element trying to grab
			// focus on input (e.g. by running this very function)
			Blur()
		}
	}
}

// ReceivedFocusNow reports whether the current container gained focus on this
// frame — it is focused now but was not on the previous frame.
func ReceivedFocusNow() bool {
	return ui.focused == ui.current.node && ui.prevFocused != ui.current.node
}

// IdReceivedFocusNow reports whether the container with the given handle gained
// focus on this frame.
func IdReceivedFocusNow(id ContainerId) bool {
	n := resolveIdent(id)
	return n != nil && ui.focused == n && ui.prevFocused != n
}

// MainCrossAxes returns the Vec component indices of the main and cross axes:
// (0, 1) for a row layout, (1, 0) for a column.
func MainCrossAxes(row bool) (int, int) {
	if row {
		return 0, 1
	} else {
		return 1, 0
	}
}

// Absf32 returns the absolute value of x.
func Absf32(x float32) float32 {
	return math.Float32frombits(math.Float32bits(x) &^ (1 << 31))
}

// Roundf32 rounds x to the nearest integer, returned as a float32.
func Roundf32(x f32) f32 {
	return f32(math.Round(float64(x)))
}

func animate(value float32, target float32, rate float32, cutoff float32) float32 {
	diff := Absf32(target - value)
	if diff < cutoff {
		return target
	} else {
		return value + (target-value)*rate
	}
}

// returns true if there was a change! (meaning we still need to animate so should request a frame)
func animateFrom(value *float32, prev float32, rate float32, cutoff float32) {
	*value = animate(prev, *value, rate, cutoff)
}

func animateVec2From(value *Vec2, prev Vec2, rate float32, cutoff float32) {
	animateFrom(&value[0], prev[0], rate, cutoff)
	animateFrom(&value[1], prev[1], rate, cutoff)
}

func animateVec4From(value *Vec4, prev Vec4, rate float32, cutoff float32) {
	animateFrom(&value[0], prev[0], rate, cutoff)
	animateFrom(&value[1], prev[1], rate, cutoff)
	animateFrom(&value[2], prev[2], rate, cutoff)
	animateFrom(&value[3], prev[3], rate, cutoff)
}

// layoutSizeSettleEps: subpixel noise must not force a settle pass; half a
// logical pixel is enough for resize/reflow while ignoring float chatter.
const layoutSizeSettleEps float32 = 0.5

// commitLayoutSizeAndDetectStale records the node's pre-animation layout
// targets and, when a public query hit this pass, requests a settle if a
// queried outer/content dimension changed. Comparing layout targets
// (not rd.ResolvedSize) keeps AnimSize easing from looking like instability:
// the ease changes presented size while the target stays put. resolveLayout
// runs it for each child before that child's animate block; the root (never
// animated) gets it from the layout preamble at the call sites.
func commitLayoutSizeAndDetectStale(c *_Container) {
	n := c.node
	if n == nil {
		return
	}
	contentSize := Vec2Sub(c.resolvedSize, PadSize(c.Padding))
	if n.geometryQueryFrame == ui.FrameNumber && n.layoutSizeFrame == ui.FrameNumber-1 {
		for axis := range 2 {
			outerChanged := n.geometryQueryMask&(queryWidth<<axis) != 0 &&
				Absf32(c.resolvedSize[axis]-n.layoutSize[axis]) > layoutSizeSettleEps
			contentChanged := n.geometryQueryMask&(queryContentWidth<<axis) != 0 &&
				Absf32(contentSize[axis]-n.layoutContentSize[axis]) > layoutSizeSettleEps
			if outerChanged || contentChanged {
				ui.stabilizeRequested = true
			}
		}
	}
	n.layoutSize = c.resolvedSize
	n.layoutContentSize = contentSize
	n.layoutSizeFrame = ui.FrameNumber
}

// resolveLayout is the single geometry walk. For container — whose own
// origin, size, and animations are final on entry (its parent's loop below
// assigned and animated them; the root's are fixed by the caller) — it
// resolves the screen rect against the clip chain, clamps the scroll offset,
// positions the children, and commits render data. Outside sizing has already
// run across the whole tree in resolveTreeSizesFromOutside. Per child, order
// is load-bearing:
//
//  1. commit the pre-animation layout target (settle detection must compare
//     animation-independent targets),
//  2. packing math (flex/wrap/grid + Offset) against pre-animation child sizes,
//  3. the animate block eases presented values,
//  4. resolvedOrigin from post-animation relativeOrigin + Sticky clamp (zero
//     scroll lag), then recurse against the presented rect.
func resolveLayout(container *_Container, clipRect Rect) {
	// The screen rect is the resolved rect punched through the ancestor clip
	// chain — what the container actually shows through. Children clip to it
	// unless this container opts out.
	container.ScreenRect = RectIntersect(clipRect, Rect{
		Origin: container.resolvedOrigin,
		Size:   container.resolvedSize,
	})
	nextClipRect := container.ScreenRect
	if !container.Clip {
		nextClipRect = clipRect
	}

	// Zero offset is already in range (SetScrollOffset of a negative is
	// non-zero and still clamps). Skip the rest of packing when there are
	// no children: wrapLines is empty and there is nothing to place.
	if container.ScrollOffset != (Vec2{}) {
		var paddingSize Vec2
		paddingSize[0] = container.Padding[PAD_LEFT] + container.Padding[PAD_RIGHT]
		paddingSize[1] = container.Padding[PAD_TOP] + container.Padding[PAD_BOTTOM]
		availableSize := Vec2Sub(container.resolvedSize, paddingSize)
		scrollableSize := Vec2Sub(container.ContentSize, availableSize)
		CapAbove(&scrollableSize[0], 0)
		CapAbove(&scrollableSize[1], 0)
		g.Clamp(0, &container.ScrollOffset[0], scrollableSize[0])
		g.Clamp(0, &container.ScrollOffset[1], scrollableSize[1])
	}

	if len(container.children) > 0 {
		var paddingSize Vec2
		paddingSize[0] = container.Padding[PAD_LEFT] + container.Padding[PAD_RIGHT]
		paddingSize[1] = container.Padding[PAD_TOP] + container.Padding[PAD_BOTTOM]

		availableSize := Vec2Sub(container.resolvedSize, paddingSize)

		var nextLineOrigin Vec2
		nextLineOrigin[0] += container.Padding[PAD_LEFT]
		nextLineOrigin[1] += container.Padding[PAD_TOP]

		nextLineOrigin = Vec2Sub(nextLineOrigin, container.ScrollOffset)

		if container.isGrid() {
			K := container.gridColCount()
			colW := container.gridColWidths
			colGap := container.Gap
			rowGap := container.effectiveCrossGap()
			totalTrackW := container.ContentSize[0]

			rowLead, rowExtraGap := distributeSpace(container.CrossAlign, availableSize[1], container.ContentSize[1], len(container.wrapLines))
			colLead, colExtraGap := distributeSpace(container.MainAlign, availableSize[0], totalTrackW, K)

			var colXBuf [16]float32
			var colX []float32
			if K <= len(colXBuf) {
				colX = colXBuf[:K]
			} else {
				colX = make([]float32, K)
			}
			var cxAcc float32
			for c := range K {
				colX[c] = cxAcc
				cxAcc += colW[c] + colGap + colExtraGap
			}

			nextLineOrigin[1] += rowLead
			for i := range container.wrapLines {
				wrapLine := &container.wrapLines[i]
				rowH := wrapLine.size[1]
				for j := wrapLine.start; j < wrapLine.end; j++ {
					child := container.children[j]
					commitLayoutSizeAndDetectStale(child)

					if child.Floats {
						child.relativeOrigin = resolveFloatOrigin(container.resolvedSize, child.resolvedSize, child.FloatAnchor, child.Float)
					} else {
						col := child.gridCol
						span := clampSpan(child.ColSpan, K)
						cellW := float32(span-1) * (colGap + colExtraGap)
						for c := col; c < col+span; c++ {
							cellW += colW[c]
						}
						cx := nextLineOrigin[0] + colLead + colX[col]
						crossAlign := container.CrossAlign
						if child.SelfAlign != AlignUnset {
							crossAlign = child.SelfAlign
						}
						child.relativeOrigin[0] = cx + max(float32(0), cellW-child.resolvedSize[0])*alignF(container.MainAlign)
						child.relativeOrigin[1] = nextLineOrigin[1] + max(float32(0), rowH-child.resolvedSize[1])*alignF(crossAlign)
					}

					finishChildLayout(container, child, nextClipRect)
				}
				nextLineOrigin[1] += rowH + rowGap + rowExtraGap
			}
		} else {
			mainAxis, crossAxis := MainCrossAxes(container.Row)
			crossGap := container.effectiveCrossGap()

			// cross alignment works on two levels: first we apply it to the wrap lines, then we apply it inside each wrap line!
			lineLead, lineExtraGap := distributeSpace(container.CrossAlign, availableSize[crossAxis], container.ContentSize[crossAxis], len(container.wrapLines))
			nextLineOrigin[crossAxis] += lineLead

			for i := range container.wrapLines {
				nextItemOrigin := nextLineOrigin
				wrapLine := &container.wrapLines[i]
				crossSize := wrapLine.size[crossAxis]

				itemLead, itemExtraGap := distributeSpace(container.MainAlign, availableSize[mainAxis], wrapLine.size[mainAxis], wrapLine.inFlowCount)
				nextItemOrigin[mainAxis] += itemLead

				// Floating children do not participate in main-axis packing or gaps
				// (see resolveSizeFromInside: inFlowOnLine). Origins still walk the
				// full child index range so floats can sit between in-flow siblings.
				for j := wrapLine.start; j < wrapLine.end; j++ {
					child := container.children[j]

					// Pre-animation bookkeeping: target commit before the animate
					// block eases child.resolvedSize.
					commitLayoutSizeAndDetectStale(child)

					// floating items are positioned by their designated floating position!
					if child.Floats {
						child.relativeOrigin = resolveFloatOrigin(container.resolvedSize, child.resolvedSize, child.FloatAnchor, child.Float)
					} else {
						child.relativeOrigin = nextItemOrigin
						crossAlign := container.CrossAlign
						if child.SelfAlign != AlignUnset {
							crossAlign = child.SelfAlign
						}
						childCrossSize := child.resolvedSize[crossAxis]
						child.relativeOrigin[crossAxis] += max(0, crossSize-childCrossSize) * alignF(crossAlign)
						nextItemOrigin[mainAxis] += child.resolvedSize[mainAxis] + container.Gap + itemExtraGap
					}

					finishChildLayout(container, child, nextClipRect)
				}

				// wrap lines are traversed on the cross axis
				nextLineOrigin[crossAxis] += wrapLine.size[crossAxis] + crossGap + lineExtraGap
			}
		}
	}

	rd := RenderData{
		ResolvedSize:   container.resolvedSize,
		RelativeOrigin: container.relativeOrigin,
		ResolvedOrigin: container.resolvedOrigin,
		ContentSize:    container.ContentSize,
		screenRect:     container.ScreenRect,
		Padding:        container.Padding,
		Corners:        container.Corners,
		BorderWidth:    container.BorderWidth,
		BorderWidths:   resolveBorderWidths(container.Border),
		Transparency:   container.Transparency,
	}
	if container.node.rdFrame != ui.FrameNumber-1 {
		container.node.bornFrame = ui.FrameNumber
	}
	container.node.rd = rd
	container.node.rdFrame = ui.FrameNumber
	container.node.scrollOffset = container.ScrollOffset
}

func resolveFloatOrigin(parentSize, childSize Vec2, anchor FloatAnchor, inset Vec2) Vec2 {
	switch anchor {
	case FloatAnchorTopRight:
		return Vec2{parentSize[0] - childSize[0] - inset[0], inset[1]}
	case FloatAnchorBottomLeft:
		return Vec2{inset[0], parentSize[1] - childSize[1] - inset[1]}
	case FloatAnchorBottomRight:
		return Vec2{parentSize[0] - childSize[0] - inset[0], parentSize[1] - childSize[1] - inset[1]}
	case FloatAnchorTopCenter:
		return Vec2{(parentSize[0]-childSize[0])*0.5 + inset[0], inset[1]}
	case FloatAnchorBottomCenter:
		return Vec2{(parentSize[0]-childSize[0])*0.5 + inset[0], parentSize[1] - childSize[1] - inset[1]}
	case FloatAnchorLeftCenter:
		return Vec2{inset[0], (parentSize[1]-childSize[1])*0.5 + inset[1]}
	case FloatAnchorRightCenter:
		return Vec2{parentSize[0] - childSize[0] - inset[0], (parentSize[1]-childSize[1])*0.5 + inset[1]}
	case FloatAnchorCenter:
		return Vec2{(parentSize[0]-childSize[0])*0.5 + inset[0], (parentSize[1]-childSize[1])*0.5 + inset[1]}
	default:
		return inset
	}
}

func finishChildLayout(container, child *_Container, nextClipRect Rect) {
	// In-flow relative Offset shifts visual/hit-test origin before AnimPos.
	if child.Offset != (Vec2{}) {
		child.relativeOrigin = Vec2Add(child.relativeOrigin, child.Offset)
	}

	// :animate: :apply-animations:
	// bornFrame gate: a node born during this RunFrameFn call has never been
	// presented — its only previous data is a discarded settle pass, laid out
	// from unanswered geometry queries. Animating from that (at the settle
	// pass's ~zero timeDelta) would freeze the node at the wrong rect; snap it
	// instead. Nodes that predate the call animate normally: pass 1 already
	// advanced them by the real timeDelta, and the settle pass's ~zero rate
	// simply holds that value.
	//
	// Channel selection: child.Animations enable bits (see AnimFlags).
	// resolvedOrigin is not animated — it is recomputed from the parent's
	// origin + relativeOrigin below.
	if child.Animations != 0 {
		prev, ok := child.node.prevRenderData()
		if ok && child.node.bornFrame < ui.runFirstFrame {
			var rate = min(1, ui.timeDelta*20)
			var distCutoff float32 = 1
			var clrCutoff float32 = 0.01
			af := child.Animations
			if af&AnimSize != 0 {
				animateVec2From(&child.resolvedSize, prev.ResolvedSize, rate, distCutoff)
			}
			if af&AnimPos != 0 {
				animateVec2From(&child.relativeOrigin, prev.RelativeOrigin, rate, distCutoff)
			}
			if af&AnimPad != 0 {
				animateVec4From(&child.Padding, prev.Padding, rate, distCutoff)
			}
			if af&AnimCorners != 0 {
				animateVec4From(&child.Corners, prev.Corners, rate, distCutoff)
			}
			if af&AnimBorder != 0 {
				curW := resolveBorderWidths(child.Border)
				prevW := prev.BorderWidths
				if prevW == (Vec4{}) && prev.BorderWidth > 0 {
					prevW = N4(prev.BorderWidth)
				}
				animateVec4From(&curW, prevW, rate, distCutoff)
				if curW[0] == curW[1] && curW[1] == curW[2] && curW[2] == curW[3] {
					child.BorderWidth = curW[0]
					child.BorderWidths = Vec4{}
				} else {
					child.BorderWidths = curW
					child.BorderWidth = 0
				}
			}
			if af&AnimAlpha != 0 {
				animateFrom(&child.Transparency, prev.Transparency, rate, clrCutoff)
			}
			// Color channels (Background / Gradient / BorderColor) remain off
			// until someone needs them; add AnimColor then.
		}
	}

	// Apply the relative origin **after** animations, before recursing (the
	// recursion positions the subtree against it).
	child.resolvedOrigin = Vec2Add(container.resolvedOrigin, child.relativeOrigin)

	// Sticky clamping runs after AnimPos directly onto resolvedOrigin so
	// pinning is instant (zero wheel lag) while relativeOrigin stays un-pinned.
	if !child.Floats && child.StickyMask != 0 {
		applySticky(container, child)
	}

	resolveLayout(child, nextClipRect)
}

var (
	stickyPadMin = [2]int{PAD_LEFT, PAD_TOP}
	stickyPadMax = [2]int{PAD_RIGHT, PAD_BOTTOM}
)

func canScrollAxis(a *_Container, axis int) bool {
	if a.ScrollOffset[axis] != 0 {
		return true
	}
	if !a.scrollOnInput && !a.scrollSet {
		return false
	}
	pad := PadSize(a.Padding)
	avail := a.resolvedSize[axis] - pad[axis]
	return a.ContentSize[axis] > avail+0.5
}

func findScrollAncestor(child *_Container, axis int) *_Container {
	for prev, a := child, child.parent; a != nil; prev, a = a, a.parent {
		if prev.Floats {
			continue
		}
		if canScrollAxis(a, axis) {
			return a
		}
	}
	return nil
}

func applySticky(container, child *_Container) {
	for a := range 2 {
		pMin := stickyPadMin[a]
		pMax := stickyPadMax[a]
		minBit := uint8(1 << pMin)
		maxBit := uint8(1 << pMax)
		if child.StickyMask&(minBit|maxBit) == 0 {
			continue
		}
		scrollAnc := findScrollAncestor(child, a)
		if scrollAnc == nil {
			continue
		}
		var boundMin, boundMax float32
		if container == scrollAnc {
			boundMin = container.resolvedOrigin[a] + container.Padding[pMin] - container.ScrollOffset[a]
			contentSpan := max(container.ContentSize[a], container.resolvedSize[a]-(container.Padding[pMin]+container.Padding[pMax]))
			boundMax = boundMin + contentSpan
		} else {
			boundMin = container.resolvedOrigin[a] + container.Padding[pMin]
			boundMax = container.resolvedOrigin[a] + container.resolvedSize[a] - container.Padding[pMax]
		}
		viewMin := scrollAnc.resolvedOrigin[a]
		viewMax := scrollAnc.resolvedOrigin[a] + scrollAnc.resolvedSize[a]

		pos := child.resolvedOrigin[a]
		childSize := child.resolvedSize[a]
		if child.StickyMask&minBit != 0 {
			pos = max(pos, viewMin+child.StickyInset[pMin])
		}
		if child.StickyMask&maxBit != 0 {
			pos = min(pos, viewMax-child.StickyInset[pMax]-childSize)
		}
		if child.StickyMask&minBit != 0 {
			pos = max(pos, viewMin+child.StickyInset[pMin])
		}
		maxOrigin := max(boundMin, boundMax-childSize)
		if pos < boundMin {
			pos = boundMin
		} else if pos > maxOrigin {
			pos = maxOrigin
		}
		child.resolvedOrigin[a] = pos
	}
}

func findContainerByNode(c *_Container, n *identNode) *_Container {
	if c == nil || n == nil {
		return nil
	}
	if c.node == n {
		return c
	}
	for _, ch := range c.children {
		if found := findContainerByNode(ch, n); found != nil {
			return found
		}
	}
	return nil
}

// ScrollIntoView pans any ScrollOnInput ancestors of id (in both X and Y) by
// the minimal amount needed to bring id's laid-out rectangle inside each
// ancestor's content area. Safe no-op if id is nil, detached, or not built on
// the frame. Virtualized unbuilt items in VirtualListView still use
// VirtualListScrollIntoView.
func ScrollIntoView(id ContainerId) {
	n := resolveIdent(id)
	if n == nil || n.detached {
		return
	}
	enqueueReveal(n)
	if !ui.frameInProgress {
		RequestNextFrame()
	}
}

func enqueueReveal(n *identNode) {
	if n == nil || n.detached {
		return
	}
	for _, existing := range ui.pendingReveals {
		if existing == n {
			return
		}
	}
	ui.pendingReveals = append(ui.pendingReveals, n)
}

func containerContentBox(a *_Container) Rect {
	pad := a.Padding
	return Rect{
		Origin: Vec2{
			a.resolvedOrigin[0] + pad[PAD_LEFT],
			a.resolvedOrigin[1] + pad[PAD_TOP],
		},
		Size: Vec2{
			max(float32(0), a.resolvedSize[0]-pad[PAD_LEFT]-pad[PAD_RIGHT]),
			max(float32(0), a.resolvedSize[1]-pad[PAD_TOP]-pad[PAD_BOTTOM]),
		},
	}
}

// revealDelta is the amount to add to ScrollOffset so [f0,f1] sits in [v0,v1].
// Increasing ScrollOffset moves content up/left (resolved origin decreases).
func revealDelta(f0, f1, v0, v1 float32) float32 {
	vs := v1 - v0
	if vs <= 0 {
		return 0
	}
	fs := f1 - f0
	if fs >= vs {
		return f0 - v0
	}
	if f0 < v0 {
		return f0 - v0
	}
	if f1 > v1 {
		return f1 - v1
	}
	return 0
}

const revealScrollEps float32 = 0.5

// revealScrollPorts pans ScrollOnInput ancestors for newly focused nodes and
// explicit ScrollIntoView requests. Offsets are written onto this pass's node
// so a settle pass restores them. On pass 0, changes request stabilization; on
// later passes they request a follow-up frame.
func revealScrollPorts(pass int) {
	if pass == 0 && ui.focused != nil && ui.focused != ui.prevFocused {
		enqueueReveal(ui.focused)
	}
	if len(ui.pendingReveals) == 0 {
		return
	}

	changed := false
	unresolved := false
	for _, n := range ui.pendingReveals {
		c, u := revealNodeInScrollPorts(n)
		changed = changed || c
		unresolved = unresolved || u
	}

	if changed {
		if pass < 1 {
			ui.stabilizeRequested = true
		} else {
			RequestNextFrame()
		}
	}
	if !unresolved || pass >= 1 {
		ui.pendingReveals = ui.pendingReveals[:0]
	}
}

func revealNodeInScrollPorts(n *identNode) (changed, unresolved bool) {
	leaf := findContainerByNode(ui.current, n)
	if leaf == nil {
		return false, true
	}
	F := Rect{Origin: leaf.resolvedOrigin, Size: leaf.resolvedSize}
	for prev, a := leaf, leaf.parent; a != nil; prev, a = a, a.parent {
		// Floating children are positioned by Float relative to a, not
		// a.ScrollOffset; still continue to a's ancestors since they move a.
		if prev.Floats {
			continue
		}
		if !a.scrollOnInput {
			continue
		}
		V := containerContentBox(a)
		if V.Size[0] <= 0 && V.Size[1] <= 0 {
			unresolved = true
			continue
		}
		dx := revealDelta(F.Origin[0], F.Origin[0]+F.Size[0], V.Origin[0], V.Origin[0]+V.Size[0])
		dy := revealDelta(F.Origin[1], F.Origin[1]+F.Size[1], V.Origin[1], V.Origin[1]+V.Size[1])
		if Absf32(dx) < revealScrollEps {
			dx = 0
		}
		if Absf32(dy) < revealScrollEps {
			dy = 0
		}
		if dx == 0 && dy == 0 {
			continue
		}
		maxScroll := Vec2{
			max(float32(0), a.ContentSize[0]-V.Size[0]),
			max(float32(0), a.ContentSize[1]-V.Size[1]),
		}
		newOff := Vec2{
			max(float32(0), min(a.ScrollOffset[0]+dx, maxScroll[0])),
			max(float32(0), min(a.ScrollOffset[1]+dy, maxScroll[1])),
		}
		applied := Vec2Sub(newOff, a.ScrollOffset)
		if applied == (Vec2{}) {
			continue
		}
		a.ScrollOffset = newOff
		if a.node != nil {
			a.node.scrollOffset = newOff
		}
		F.Origin = Vec2Sub(F.Origin, applied)
		changed = true
	}
	return changed, unresolved
}

func isValidRatio(r float32) bool {
	return r > 0 && !math.IsNaN(float64(r)) && !math.IsInf(float64(r), 0)
}

func clampAxis(v, minV, maxV float32) float32 {
	if minV > 0 {
		v = max(v, minV)
	}
	if maxV > 0 {
		v = min(v, maxV)
	}
	return v
}

func axisFixed(attrs *AttrSet, axis int) bool {
	return attrs.MinSize[axis] > 0 && attrs.MaxSize[axis] == attrs.MinSize[axis]
}

func applyInsideAspectRatio(attrs *AttrSet, preMin, preMax, size Vec2) Vec2 {
	r := attrs.AspectRatio
	var constrained [2]bool
	for a := range 2 {
		constrained[a] = axisFixed(attrs, a) ||
			(attrs.MinSize[a] > 0 && preMin[a] <= attrs.MinSize[a]) ||
			(attrs.MaxSize[a] > 0 && preMax[a] >= attrs.MaxSize[a])
	}
	switch {
	case constrained[0] && !constrained[1]:
		size[1] = clampAxis(size[0]/r, attrs.MinSize[1], attrs.MaxSize[1])
	case constrained[1] && !constrained[0]:
		size[0] = clampAxis(size[1]*r, attrs.MinSize[0], attrs.MaxSize[0])
	case !constrained[0] && !constrained[1]:
		if size[0] > 0 || size[1] > 0 {
			if size[0] < size[1]*r {
				size[0] = clampAxis(size[1]*r, attrs.MinSize[0], attrs.MaxSize[0])
			} else {
				size[1] = clampAxis(size[0]/r, attrs.MinSize[1], attrs.MaxSize[1])
			}
		}
	}
	return size
}

func clampSizeWithAspect(attrs *AttrSet, size Vec2) Vec2 {
	preMin := size
	size[0] = max(size[0], attrs.MinSize[0])
	size[1] = max(size[1], attrs.MinSize[1])
	preMax := size
	if attrs.MaxSize[0] > 0 {
		size[0] = min(size[0], attrs.MaxSize[0])
	}
	if attrs.MaxSize[1] > 0 {
		size[1] = min(size[1], attrs.MaxSize[1])
	}
	if isValidRatio(attrs.AspectRatio) {
		size = applyInsideAspectRatio(attrs, preMin, preMax, size)
	}
	return size
}

func applyOutsideAspectRatio(child *_Container, drivenAxis int) bool {
	if !isValidRatio(child.AspectRatio) {
		return false
	}
	other := 1 - drivenAxis
	if axisFixed(&child.AttrSet, other) {
		return false
	}
	r := child.AspectRatio
	var derived float32
	if drivenAxis == 0 {
		derived = child.resolvedSize[0] / r
	} else {
		derived = child.resolvedSize[1] * r
	}
	derived = clampAxis(derived, child.MinSize[other], child.MaxSize[other])
	if derived != child.resolvedSize[other] {
		child.resolvedSize[other] = derived
		return true
	}
	return false
}

// packContainerChildren builds wrapLines (and gridColWidths for Grid parents),
// updates ContentSize, and flags anyFlexOrAspect / hasReflowDescendant from
// children's current resolvedSizes. Shared by resolveSizeFromInside and
// outside-pass unwind reflow.
func packContainerChildren(container *_Container) {
	mainAxis, _ := MainCrossAxes(container.Row)
	maxMain := container.MaxSize[mainAxis]
	container.packedMaxMain = maxMain
	container.hasPackedAvail = false
	container.packedAvail = 0
	packContainerChildrenLimit(container, maxMain, false)
}

func packContainerChildrenAvail(container *_Container, availMain float32) {
	container.hasPackedAvail = true
	container.packedAvail = availMain
	packContainerChildrenLimit(container, availMain, true)
}

func packContainerChildrenLimit(container *_Container, limit float32, innerBudget bool) {
	container.wrapLines = container.wrapLines[:0]
	if container.isGrid() {
		packGridChildren(container)
		return
	}

	var padStart Vec2
	padStart[0] = container.Padding[PAD_LEFT]
	padStart[1] = container.Padding[PAD_TOP]

	mainAxis, crossAxis := MainCrossAxes(container.Row)
	if container.Wrap && len(container.children) > 0 {
		container.hasReflowDescendant = true
	}

	var lineStart int
	var lineSize Vec2
	// Count in-flow children on the current line — not raw child index.
	// A leading float (e.g. menu hover highlight) used to make the first
	// real child look "not first" (i != lineStart) and pick up an extra Gap.
	var inFlowOnLine int
	for i, child := range container.children {
		if child.hasReflowDescendant || isValidRatio(child.AspectRatio) {
			container.hasReflowDescendant = true
		}
		if child.Floats {
			continue
		}
		if child.Grow != 0 || child.ExpandAcross || child.Shrink > 0 || isValidRatio(child.AspectRatio) {
			container.anyFlexOrAspect = true
		}
		var gap = container.Gap
		if inFlowOnLine == 0 {
			gap = 0
		}
		used := lineSize[mainAxis] + gap + child.resolvedSize[mainAxis]
		wrapExceeds := false
		if innerBudget {
			wrapExceeds = used > limit+1e-3
		} else {
			wrapExceeds = padStart[mainAxis]+used > limit
		}
		if inFlowOnLine > 0 && limit > 0 && container.Wrap && wrapExceeds {
			generic.Append(&container.wrapLines, _WrapLine{
				size:        lineSize,
				start:       lineStart,
				end:         i,
				inFlowCount: inFlowOnLine,
			})
			lineStart = i
			lineSize = Vec2{}
			inFlowOnLine = 0
			gap = 0
		}

		lineSize[mainAxis] += gap + child.resolvedSize[mainAxis]
		lineSize[crossAxis] = max(child.resolvedSize[crossAxis], lineSize[crossAxis])
		inFlowOnLine++
	}
	generic.Append(&container.wrapLines, _WrapLine{
		size:        lineSize,
		start:       lineStart,
		end:         len(container.children),
		inFlowCount: inFlowOnLine,
	})

	var contentSize Vec2
	crossGap := container.effectiveCrossGap()
	for i, wrapLine := range container.wrapLines {
		var gap float32
		if i > 0 {
			gap = crossGap
		}
		contentSize[mainAxis] = max(contentSize[mainAxis], wrapLine.size[mainAxis])
		contentSize[crossAxis] += gap + wrapLine.size[crossAxis]
	}
	container.ContentSize = contentSize
}

func packGridChildren(container *_Container) {
	K := container.gridColCount()
	colGap := container.Gap
	rowGap := container.effectiveCrossGap()
	container.anyFlexOrAspect = true

	var lineStart, curCol int
	for i, child := range container.children {
		if child.hasReflowDescendant || isValidRatio(child.AspectRatio) {
			container.hasReflowDescendant = true
		}
		if child.Floats {
			continue
		}
		span := clampSpan(child.ColSpan, K)
		if curCol > 0 && curCol+span > K {
			generic.Append(&container.wrapLines, _WrapLine{
				start:       lineStart,
				end:         i,
				inFlowCount: K,
			})
			lineStart = i
			curCol = 0
		}
		child.gridCol = curCol
		curCol += span
	}
	generic.Append(&container.wrapLines, _WrapLine{
		start:       lineStart,
		end:         len(container.children),
		inFlowCount: K,
	})

	colW := container.gridColWidths[:0]
	if cap(colW) >= K {
		colW = colW[:K]
		clear(colW)
	} else {
		colW = make([]float32, K)
	}
	container.gridColWidths = colW

	var frMinBuf [16]float32
	var frMin []float32
	if K <= len(frMinBuf) {
		frMin = frMinBuf[:K]
	} else {
		frMin = make([]float32, K)
	}

	for c := range K {
		if t := container.gridTrackAt(c); t.Kind == TrackKindFixed {
			colW[c] = t.Value
		}
	}

	// Pass 1: single-column children determine intrinsic Auto and Fr-min widths.
	hasMultiSpan := false
	for _, child := range container.children {
		if child.Floats {
			continue
		}
		span := clampSpan(child.ColSpan, K)
		if span > 1 {
			hasMultiSpan = true
			continue
		}
		c := child.gridCol
		t := container.gridTrackAt(c)
		w := child.resolvedSize[0]
		switch t.Kind {
		case TrackKindAuto:
			colW[c] = max(colW[c], w)
		case TrackKindFr:
			frMin[c] = max(frMin[c], w)
		}
	}

	// Pass 2: multi-column spanning children distribute any width deficit into
	// spanned Fr tracks (or spanned Auto tracks if none are Fr).
	if hasMultiSpan {
		for _, child := range container.children {
			if child.Floats {
				continue
			}
			span := clampSpan(child.ColSpan, K)
			if span <= 1 {
				continue
			}
			col := child.gridCol
			curSpanW := float32(span-1) * colGap
			var sumSpanFr float32
			var countSpanAuto int
			for c := col; c < col+span; c++ {
				t := container.gridTrackAt(c)
				switch t.Kind {
				case TrackKindFixed:
					curSpanW += colW[c]
				case TrackKindAuto:
					curSpanW += colW[c]
					countSpanAuto++
				case TrackKindFr:
					curSpanW += frMin[c]
					sumSpanFr += t.Value
				}
			}
			if deficit := child.resolvedSize[0] - curSpanW; deficit > 0 {
				if sumSpanFr > 0 {
					for c := col; c < col+span; c++ {
						if t := container.gridTrackAt(c); t.Kind == TrackKindFr && t.Value > 0 {
							frMin[c] += deficit * (t.Value / sumSpanFr)
						}
					}
				} else if countSpanAuto > 0 {
					share := deficit / float32(countSpanAuto)
					for c := col; c < col+span; c++ {
						if container.gridTrackAt(c).Kind == TrackKindAuto {
							colW[c] += share
						}
					}
				}
			}
		}
	}

	// Pass 3: Fr intrinsic sizing for content-sized grids preserves ratios.
	var frUnit float32
	for c := range K {
		if t := container.gridTrackAt(c); t.Kind == TrackKindFr && t.Value > 0 {
			frUnit = max(frUnit, frMin[c]/t.Value)
		}
	}
	for c := range K {
		if t := container.gridTrackAt(c); t.Kind == TrackKindFr {
			colW[c] = frUnit * t.Value
		}
	}

	totalTrackW := float32(max(0, K-1)) * colGap
	for c := range K {
		totalTrackW += colW[c]
	}

	var contentH float32
	for r := range container.wrapLines {
		wl := &container.wrapLines[r]
		var maxH float32
		for j := wl.start; j < wl.end; j++ {
			ch := container.children[j]
			if !ch.Floats {
				maxH = max(maxH, ch.resolvedSize[1])
			}
		}
		wl.size = Vec2{totalTrackW, maxH}
		if r > 0 {
			contentH += rowGap
		}
		contentH += maxH
	}
	container.ContentSize = Vec2{totalTrackW, contentH}
}

// called during the build up of the layout
func resolveSizeFromInside(container *_Container) {
	attrs := &container.AttrSet
	// Leaves depend only on padding, size constraints, and AspectRatio; they
	// have no child packing, orientation, or wrapping to resolve.
	if len(container.children) == 0 {
		size := clampSizeWithAspect(attrs, PadSize(attrs.Padding))
		container.resolvedSize = size
		container.insideSize = size
		container.ContentSize = Vec2{}
		return
	}

	packContainerChildren(container)

	var size Vec2
	if !attrs.isExtrinsic(0) {
		size[0] = container.ContentSize[0]
	}
	if !attrs.isExtrinsic(1) {
		size[1] = container.ContentSize[1]
	}
	size[0] += attrs.Padding[PAD_LEFT] + attrs.Padding[PAD_RIGHT]
	size[1] += attrs.Padding[PAD_TOP] + attrs.Padding[PAD_BOTTOM]

	size = clampSizeWithAspect(attrs, size)
	container.resolvedSize = size
	container.insideSize = size
}

func axisDrivenByParent(c *_Container, axis int) bool {
	p := c.parent
	if p == nil || c.Floats {
		return false
	}
	if p.isGrid() {
		if axis == 0 {
			return c.ExpandAcross
		}
		return c.Grow > 0
	}
	_, crossA := MainCrossAxes(p.Row)
	if axis == crossA {
		return c.ExpandAcross
	}
	return c.Grow > 0 || c.Shrink > 0
}

func parentConstrainsAxis(p *_Container, axis int) bool {
	if p == nil {
		return true
	}
	if p.isExtrinsic(axis) || axisFixed(&p.AttrSet, axis) {
		return true
	}
	if p.MaxSize[axis] > 0 && p.resolvedSize[axis] >= p.MaxSize[axis]-1e-3 {
		return true
	}
	return axisDrivenByParent(p, axis)
}

func repackContainerChildren(c *_Container) {
	if c.hasPackedAvail {
		packContainerChildrenAvail(c, c.packedAvail)
	} else {
		packContainerChildren(c)
	}
}

// reflowWrapFromOutside re-packs a wrapping non-grid container when its
// outside-resolved main-axis budget differs from the inside-pass pack
// (e.g. Row + Grow(1) + ExtrinsicWidth + Wrap).
func reflowWrapFromOutside(c *_Container) bool {
	if !c.Wrap || c.isGrid() || len(c.children) == 0 {
		return false
	}
	mainAxis, _ := MainCrossAxes(c.Row)
	pad := PadSize(c.Padding)
	availMain := c.resolvedSize[mainAxis] - pad[mainAxis]
	if availMain <= 0 {
		return false
	}
	if c.hasPackedAvail {
		if Absf32(availMain-c.packedAvail) <= 1e-3 {
			return false
		}
		if availMain > c.packedAvail && len(c.wrapLines) <= 1 {
			return false
		}
		if availMain < c.packedAvail && c.ContentSize[mainAxis] <= availMain+1e-3 {
			return false
		}
	} else {
		if c.packedMaxMain > 0 && Absf32(c.resolvedSize[mainAxis]-c.packedMaxMain) <= 1e-3 {
			return false
		}
		needsWrap := c.ContentSize[mainAxis] > availMain+1e-3
		mayUnwrap := len(c.wrapLines) > 1 && c.packedMaxMain > 0 && c.resolvedSize[mainAxis] > c.packedMaxMain+1e-3
		if !needsWrap && !mayUnwrap {
			return false
		}
	}
	packContainerChildrenAvail(c, availMain)
	return true
}

// resolveTreeSizesFromOutside runs pre-animation outside sizing across the
// layout tree. Subtrees without AspectRatio or Wrap reflow take the direct
// top-down fast path; subtrees with either perform bounded bottom-up unwind
// reflow when a content-sized parent's ContentSize changes.
func resolveTreeSizesFromOutside(c *_Container) bool {
	if !c.hasReflowDescendant {
		resolveSizesFromOutside(c)
		for _, child := range c.children {
			resolveTreeSizesFromOutside(child)
		}
		return false
	}
	return resolveTreeSizesFromOutsideReflow(c)
}

func resolveTreeSizesFromOutsideReflow(c *_Container) bool {
	contentDirty := reflowWrapFromOutside(c)
	if resolveSizesFromOutside(c) {
		contentDirty = true
	}

	var beforeBuf [32]Vec2
	var beforeSizes []Vec2
	for iter := 0; iter < 2; iter++ {
		anyChildChanged := false
		for i, child := range c.children {
			if iter > 0 && child.resolvedSize == beforeSizes[i] {
				continue
			}
			if resolveTreeSizesFromOutside(child) {
				anyChildChanged = true
			}
		}
		if !anyChildChanged {
			break
		}
		contentDirty = true
		if iter == 1 {
			for _, child := range c.children {
				child.resolvedSize = child.insideSize
			}
			repackContainerChildren(c)
			resolveSizesFromOutside(c)
			break
		}
		n := len(c.children)
		if n <= len(beforeBuf) {
			beforeSizes = beforeBuf[:n]
		} else {
			beforeSizes = make([]Vec2, n)
		}
		for i, child := range c.children {
			beforeSizes[i] = child.resolvedSize
			child.resolvedSize = child.insideSize
		}
		repackContainerChildren(c)
		resolveSizesFromOutside(c)
	}

	if !contentDirty || (c.isExtrinsic(0) && c.isExtrinsic(1)) {
		return false
	}

	var baseSize Vec2
	if !c.isExtrinsic(0) {
		baseSize[0] = c.ContentSize[0]
	}
	if !c.isExtrinsic(1) {
		baseSize[1] = c.ContentSize[1]
	}
	baseSize = Vec2Add(baseSize, PadSize(c.Padding))
	newInside := clampSizeWithAspect(&c.AttrSet, baseSize)
	c.insideSize = newInside

	selfChanged := false
	if c.parent == nil {
		if Absf32(newInside[0]-c.resolvedSize[0]) > 1e-3 || Absf32(newInside[1]-c.resolvedSize[1]) > 1e-3 {
			c.resolvedSize = newInside
			selfChanged = true
		}
	} else {
		hasOwnAspect := isValidRatio(c.AspectRatio)
		for a := range 2 {
			if c.isExtrinsic(a) {
				continue
			}
			if axisDrivenByParent(c, a) {
				if newInside[a] > c.resolvedSize[a]+1e-3 && c.Shrink == 0 && (!c.ExpandAcross || !parentConstrainsAxis(c.parent, a)) {
					c.resolvedSize[a] = newInside[a]
					selfChanged = true
				}
				continue
			}
			if hasOwnAspect {
				continue
			}
			if Absf32(newInside[a]-c.resolvedSize[a]) > 1e-3 {
				c.resolvedSize[a] = newInside[a]
				selfChanged = true
			}
		}
	}

	if selfChanged && c.anyFlexOrAspect {
		n := len(c.children)
		if n <= len(beforeBuf) {
			beforeSizes = beforeBuf[:n]
		} else {
			beforeSizes = make([]Vec2, n)
		}
		for i, child := range c.children {
			beforeSizes[i] = child.resolvedSize
		}
		resolveSizesFromOutside(c)
		for i, child := range c.children {
			if child.resolvedSize != beforeSizes[i] {
				resolveTreeSizesFromOutside(child)
			}
		}
	}
	return selfChanged
}

// resolveSizesFromOutside distributes container's resolved box to its
// children: cross-axis expansion, main-axis flex-grow/shrink, AspectRatio
// derivation, and 2D Grid track sizing, then rebuilds ContentSize from the
// updated lines. Returns true if AspectRatio modified any child dimension.
func resolveSizesFromOutside(container *_Container) bool {
	if !container.anyFlexOrAspect {
		return false
	}
	if container.isGrid() {
		return resolveGridSizesFromOutside(container)
	}

	mainAxis, crossAxis := MainCrossAxes(container.Row)

	var paddingSize Vec2
	paddingSize[0] = container.Padding[PAD_LEFT] + container.Padding[PAD_RIGHT]
	paddingSize[1] = container.Padding[PAD_TOP] + container.Padding[PAD_BOTTOM]

	availableSize := Vec2Sub(container.resolvedSize, paddingSize)

	// items expand across to the cross size of their own wrap line; when
	// there is a single line, the line occupies the full available cross
	// size, so expansion reaches the container's content edge
	singleLine := len(container.wrapLines) == 1
	aspectChanged := false

	for i := range container.wrapLines {
		wrapLine := &container.wrapLines[i]
		var growthRequest float32
		var anyShrink bool
		acrossSize := wrapLine.size[crossAxis]
		if singleLine {
			acrossSize = availableSize[crossAxis]
		}

		// Step 1: ExpandAcross + AspectRatio (updates wrapLine.size[mainAxis]
		// before roomForGrowth so Grow/Shrink siblings see post-AspectRatio size).
		for j := wrapLine.start; j < wrapLine.end; j++ {
			child := container.children[j]
			if child.Floats {
				continue
			}

			growthRequest += child.Grow
			if child.Shrink > 0 {
				anyShrink = true
			}
			if child.ExpandAcross {
				target := acrossSize
				if child.MaxSize[crossAxis] > 0 && target > child.MaxSize[crossAxis] {
					target = child.MaxSize[crossAxis]
				}
				child.resolvedSize[crossAxis] = target
				wrapLine.size[crossAxis] = max(wrapLine.size[crossAxis], target)
				if child.Grow == 0 && isValidRatio(child.AspectRatio) {
					oldMain := child.resolvedSize[mainAxis]
					if applyOutsideAspectRatio(child, crossAxis) {
						wrapLine.size[mainAxis] += child.resolvedSize[mainAxis] - oldMain
						aspectChanged = true
					}
				}
			}
		}

		roomForGrowth := availableSize[mainAxis] - wrapLine.size[mainAxis]
		crossChanged := false

		// Step 2: main-axis Grow or opt-in water-filling Shrink.
		if roomForGrowth > 0 && growthRequest > 0 {
			growthFactor := roomForGrowth / growthRequest
			for j := wrapLine.start; j < wrapLine.end; j++ {
				child := container.children[j]
				if child.Floats {
					continue
				}
				growthAmount := child.AttrSet.Grow * growthFactor
				child.resolvedSize[mainAxis] += growthAmount
				wrapLine.size[mainAxis] += growthAmount
				if child.AttrSet.Grow > 0 && !child.ExpandAcross && applyOutsideAspectRatio(child, mainAxis) {
					crossChanged = true
					aspectChanged = true
				}
			}
		} else if roomForGrowth < 0 && anyShrink {
			deficit := -roomForGrowth
			lineLen := wrapLine.end - wrapLine.start
			var baseBuf [32]float32
			var baseSizes []float32
			if lineLen <= len(baseBuf) {
				baseSizes = baseBuf[:lineLen]
			} else {
				baseSizes = make([]float32, lineLen)
			}
			for idx := range lineLen {
				baseSizes[idx] = container.children[wrapLine.start+idx].resolvedSize[mainAxis]
			}

			var totalAbsorbed float32
			for deficit > 1e-4 {
				var totalWeight float32
				for idx := range lineLen {
					child := container.children[wrapLine.start+idx]
					if child.Floats || child.Shrink <= 0 {
						continue
					}
					minFloor := max(float32(0), child.MinSize[mainAxis])
					if child.resolvedSize[mainAxis] > minFloor {
						totalWeight += child.Shrink * baseSizes[idx]
					}
				}
				if totalWeight <= 0 {
					break
				}
				var absorbed float32
				clampedAny := false
				for idx := range lineLen {
					child := container.children[wrapLine.start+idx]
					if child.Floats || child.Shrink <= 0 {
						continue
					}
					minFloor := max(float32(0), child.MinSize[mainAxis])
					cur := child.resolvedSize[mainAxis]
					if cur <= minFloor {
						continue
					}
					delta := deficit * (child.Shrink * baseSizes[idx] / totalWeight)
					if cur-delta <= minFloor {
						absorbed += cur - minFloor
						child.resolvedSize[mainAxis] = minFloor
						clampedAny = true
					} else {
						absorbed += delta
						child.resolvedSize[mainAxis] = cur - delta
					}
				}
				totalAbsorbed += absorbed
				deficit -= absorbed
				if !clampedAny || absorbed <= 0 {
					break
				}
			}
			wrapLine.size[mainAxis] -= totalAbsorbed

			for idx := range lineLen {
				child := container.children[wrapLine.start+idx]
				if child.Floats || child.Shrink <= 0 || child.ExpandAcross {
					continue
				}
				if child.resolvedSize[mainAxis] != baseSizes[idx] && applyOutsideAspectRatio(child, mainAxis) {
					crossChanged = true
					aspectChanged = true
				}
			}
		}

		if crossChanged {
			var maxCross float32
			for j := wrapLine.start; j < wrapLine.end; j++ {
				child := container.children[j]
				if !child.Floats {
					maxCross = max(maxCross, child.resolvedSize[crossAxis])
				}
			}
			wrapLine.size[crossAxis] = maxCross
			if !singleLine && maxCross > acrossSize {
				for j := wrapLine.start; j < wrapLine.end; j++ {
					child := container.children[j]
					if !child.Floats && child.ExpandAcross {
						target := maxCross
						if child.MaxSize[crossAxis] > 0 && target > child.MaxSize[crossAxis] {
							target = child.MaxSize[crossAxis]
						}
						child.resolvedSize[crossAxis] = target
					}
				}
			}
		}
	}

	// rebuild the content size from the updated wrap lines, so that the
	// alignment computations in resolveLayout work with the post-expansion
	// post-growth/shrink sizes
	{
		var contentSize Vec2
		crossGap := container.effectiveCrossGap()
		for i := range container.wrapLines {
			var gap float32
			if i > 0 {
				gap = crossGap
			}
			wrapLine := &container.wrapLines[i]
			contentSize[mainAxis] = max(contentSize[mainAxis], wrapLine.size[mainAxis])
			contentSize[crossAxis] += gap + wrapLine.size[crossAxis]
		}
		container.ContentSize = contentSize
	}
	return aspectChanged
}

func resolveGridSizesFromOutside(container *_Container) bool {
	K := container.gridColCount()
	colW := container.gridColWidths
	if K <= 0 || len(colW) < K {
		return false
	}
	colGap := container.Gap
	rowGap := container.effectiveCrossGap()
	availableSize := Vec2Sub(container.resolvedSize, PadSize(container.Padding))

	var sumFixed, sumAuto, totalFr float32
	for c := range K {
		t := container.gridTrackAt(c)
		switch t.Kind {
		case TrackKindFixed:
			colW[c] = t.Value
			sumFixed += t.Value
		case TrackKindAuto:
			sumAuto += colW[c]
		case TrackKindFr:
			totalFr += t.Value
		}
	}
	if totalFr > 0 {
		rem := max(float32(0), availableSize[0]-float32(max(0, K-1))*colGap-sumFixed-sumAuto)
		for c := range K {
			if t := container.gridTrackAt(c); t.Kind == TrackKindFr {
				colW[c] = rem * (t.Value / totalFr)
			}
		}
	}

	totalTrackW := float32(max(0, K-1)) * colGap
	for c := range K {
		totalTrackW += colW[c]
	}
	_, colExtraGap := distributeSpace(container.MainAlign, availableSize[0], totalTrackW, K)

	numRows := len(container.wrapLines)
	var rowGrowBuf [32]float32
	var rowGrow []float32
	if numRows <= len(rowGrowBuf) {
		rowGrow = rowGrowBuf[:numRows]
	} else {
		rowGrow = make([]float32, numRows)
	}

	// Pass A: X-stretch (Expand) + AspectRatio, compute row heights & rowGrow.
	aspectChanged := false
	var sumRowGrow, totalRowsH float32
	for r := range numRows {
		wl := &container.wrapLines[r]
		var maxH, rGrow float32
		for j := wl.start; j < wl.end; j++ {
			ch := container.children[j]
			if ch.Floats {
				continue
			}
			span := clampSpan(ch.ColSpan, K)
			cellW := float32(span-1) * (colGap + colExtraGap)
			for c := ch.gridCol; c < ch.gridCol+span; c++ {
				cellW += colW[c]
			}
			if ch.ExpandAcross {
				target := cellW
				if ch.MaxSize[0] > 0 && target > ch.MaxSize[0] {
					target = ch.MaxSize[0]
				}
				ch.resolvedSize[0] = target
				if ch.Grow == 0 && applyOutsideAspectRatio(ch, 0) {
					aspectChanged = true
				}
			}
			maxH = max(maxH, ch.resolvedSize[1])
			if ch.Grow > rGrow {
				rGrow = ch.Grow
			}
		}
		wl.size = Vec2{totalTrackW, maxH}
		rowGrow[r] = rGrow
		sumRowGrow += rGrow
		if r > 0 {
			totalRowsH += rowGap
		}
		totalRowsH += maxH
	}

	// Pass B: distribute extra vertical space across growing rows.
	if extraH := availableSize[1] - totalRowsH; extraH > 0 && sumRowGrow > 0 {
		for r := range numRows {
			if rowGrow[r] > 0 {
				container.wrapLines[r].size[1] += extraH * (rowGrow[r] / sumRowGrow)
			}
		}
	}

	// Pass C: Y-stretch (Grow > 0) + AspectRatio.
	for r := range numRows {
		wl := &container.wrapLines[r]
		rowH := wl.size[1]
		for j := wl.start; j < wl.end; j++ {
			ch := container.children[j]
			if ch.Floats || ch.Grow <= 0 {
				continue
			}
			ch.resolvedSize[1] = rowH
			if !ch.ExpandAcross && applyOutsideAspectRatio(ch, 1) {
				aspectChanged = true
			}
		}
	}

	var contentH float32
	for r := range numRows {
		if r > 0 {
			contentH += rowGap
		}
		contentH += container.wrapLines[r].size[1]
	}
	container.ContentSize = Vec2{totalTrackW, contentH}
	return aspectChanged
}

type HoverableArtifacts struct {
	Rect      Rect
	Container *_Container
}

// Interaction focus graph lives on *UI (ui.active, ui.focused, …).

// collectFrameArtifacts collects hoverables in paint order and, when paint is
// true, emits surfaces in the same walk. Intermediate settle passes collect
// interaction geometry without emitting paint. Focusables are collected
// separately in source order (collectFocusables).
//
// clipRect is the ancestor clip (same chain as resolveLayout). A container
// whose ScreenRect is empty is fully outside that clip. If it also Clips,
// descendants cannot paint and the subtree is skipped. If it does not Clip,
// children can still sit in the visible range (overflow, floats) and are
// visited against the same ancestor clip.
func collectContainerOffscreenArtifact(c *_Container) {
	if c.glyphData != nil && c.glyphData.Len() > 0 {
		ui.offscreenGlyphData = append(ui.offscreenGlyphData, c.glyphData)
	} else if c.fontId > 0 && c.glyphId > 0 {
		if key, ok := glyphKeyAt(c.fontId, c.glyphId, c.resolvedSize[1]); ok {
			ui.offscreenGlyphKeys = append(ui.offscreenGlyphKeys, key)
		}
	}
	if imgId := c.imageId; imgId != 0 {
		touchImage(imgId)
	} else if c.Image != 0 {
		touchImage(c.Image)
	}
}

func collectOffscreenArtifacts(c *_Container) {
	collectContainerOffscreenArtifact(c)
	for _, ch := range c.children {
		collectOffscreenArtifacts(ch)
	}
}

func collectFrameArtifacts(container *_Container, clipRect Rect, paint bool) {
	container.accessOrder = ui.accessPaintOrder
	ui.accessPaintOrder++
	screen := container.ScreenRect
	screenEmpty := screen.Size[0] <= 0 || screen.Size[1] <= 0

	nextClip := clipRect
	if container.Clip {
		nextClip = screen
	}
	skipChildren := len(container.children) == 0 || (container.Clip && screenEmpty)

	// Outer shadow is drawn before this container's own clip and can spill into
	// view from an otherwise empty ScreenRect. Inset shadows stay inside the box.
	// A transparency group must still wrap visible descendants when this box
	// itself is off-screen.
	_, shadowActive := resolvedShadowColor(container.Shadow)
	outerShadow := shadowActive && !container.Shadow.Inset
	insetShadow := shadowActive && container.Shadow.Inset
	skipOwn := screenEmpty && !outerShadow &&
		(skipChildren || container.Transparency == 0)
	if skipOwn && skipChildren {
		if paint {
			collectOffscreenArtifacts(container)
		}
		return
	}
	if paint && skipOwn {
		collectContainerOffscreenArtifact(container)
	}

	imgId := container.imageId
	legacyImg := imgId != 0
	if imgId == 0 {
		imgId = container.Image
	}
	if !skipOwn && imgId != 0 {
		touchImage(imgId)
	}

	var resolvedRect Rect
	var clip2 ClipStackOp
	var needPop, openedTransparency bool
	var bt, br, bb, bl float32
	var hasBorder bool
	if paint && !skipOwn {
		bt, br, bb, bl, hasBorder = effectiveBorderWidths(container.Border)
		// Clip constrains later surfaces (text, descendants), not this node's
		// own fill — ClipPush is applied after the fill is drawn. A childless
		// node with no text has nothing to clip. Fill is skipped when it would
		// not paint and is not needed as a clip/transparency opener.
		emitKids := !skipChildren && len(container.children) > 0
		hasText := container.glyphData != nil || len(container.paintRects) > 0
		needClip := container.Clip && (emitKids || hasText)
		hasBg := container.Background[3] > 0 || container.Gradient != (Vec4{})
		hasImg := imgId != 0
		hasGlyph := container.fontId > 0 && container.glyphId > 0
		fillVisual := hasBg || hasImg || hasGlyph
		needFill := fillVisual || needClip || (container.Transparency > 0 && (emitKids || hasText || insetShadow))
		openedTransparency = container.Transparency > 0 && needFill
		needPop = needClip || openedTransparency || hasBorder

		var clip1 ClipStackOp
		if needClip {
			clip1 = ClipPush
			clip2 = ClipPop
		}

		resolvedRect = Rect{
			Origin: container.resolvedOrigin,
			Size:   container.resolvedSize,
		}
		if outerShadow {
			blur := container.Shadow.Blur
			unpadded := resolvedRect.Size
			shRect := resolvedRect
			shRect.Origin = Vec2Add(shRect.Origin, container.Shadow.Offset)
			// Shadow image is the card plus blur*2 padding on each side.
			shRect.Origin = Vec2Add(shRect.Origin, Vec2{-blur * 2, -blur * 2})
			shRect.Size = Vec2{unpadded[0] + blur*4, unpadded[1] + blur*4}

			pushSurface(Surface{
				Rect:       shRect,
				ImageId:    _IMBlurShadowSpec(unpadded, container.Corners, container.Shadow),
				ImageScale: false,
			})
		}

		if needFill {
			if hasImg && !hasBg && !hasGlyph {
				pushSurface(Surface{
					Rect:            resolvedRect,
					Corners:         container.Corners,
					ImageId:         imgId,
					ImageScale:      legacyImg,
					ImageFit:        container.ImageFit,
					ImageUV:         container.ImageUV,
					ImageAlign:      container.ImageAlign,
					ImageSlice:      container.ImageSlice,
					ImageSliceScale: container.ImageSliceScale,
					Clip:            clip1,
					Transparency:    container.Transparency,
				})
			} else {
				// a bit of tolerance for when values in Gradient cause values in color2 to overshoot or undershoot
				color2 := Vec4Add(container.Background, container.Gradient)
				ClampColorVec(&color2)

				pushSurface(Surface{
					Rect:         resolvedRect,
					Color1:       container.Background,
					Color2:       color2,
					GradType:     container.GradType,
					GradAngle:    container.GradAngle,
					GradOffset:   container.GradOffset,
					Corners:      container.Corners,
					FontId:       container.fontId,
					GlyphId:      container.glyphId,
					GlyphOffset:  container.glyphOffset,
					Clip:         clip1,
					Transparency: container.Transparency,
				})
				if hasImg {
					// When needClip is true, the parent ClipPush already clips this
					// surface to (resolvedRect, container.Corners); omit redundant Corners.
					imgCorners := container.Corners
					if needClip {
						imgCorners = Vec4{}
					}
					pushSurface(Surface{
						Rect:            resolvedRect,
						Corners:         imgCorners,
						ImageId:         imgId,
						ImageScale:      legacyImg,
						ImageFit:        container.ImageFit,
						ImageUV:         container.ImageUV,
						ImageAlign:      container.ImageAlign,
						ImageSlice:      container.ImageSlice,
						ImageSliceScale: container.ImageSliceScale,
					})
				}
			}
		}

		if insetShadow {
			pushSurface(Surface{
				Rect:       resolvedRect,
				ImageId:    _IMBlurShadowSpec(resolvedRect.Size, container.Corners, container.Shadow),
				ImageScale: false,
			})
		}

		emitTextRuns(container)
	}

	if !skipOwn && !container.ClickThrough {
		if container.fromDismissablePopup {
			ui.hasActivePopup = true
		}
		g.Append(&ui.hoverables, HoverableArtifacts{
			Rect:      container.ScreenRect,
			Container: container,
		})
	}

	if !skipChildren {
		// Children are emitted in Z order. Z is rarely set, so almost every list
		// is already non-decreasing — walk it in place and only clone+sort when
		// an out-of-order pair shows up (a stable sort of an already-ordered
		// list is the identity, so skipping it is behavior-identical).
		children := container.children
		for i := 1; i < len(children); i++ {
			if children[i].Z < children[i-1].Z {
				children = slices.Clone(children)
				slices.SortStableFunc(children, func(a, b *_Container) int {
					if a.Z > b.Z {
						return 1
					} else if a.Z == b.Z {
						return 0
					} else {
						return -1
					}
				})
				break
			}
		}

		for _, child := range children {
			collectFrameArtifacts(child, nextClip, paint)
		}
	} else if paint {
		for _, child := range container.children {
			collectOffscreenArtifacts(child)
		}
	}

	if needPop {
		// A zero-width surface is a fill, so clip/transparency closers carry
		// no paint unless this container has a visible border.
		var borderColor Vec4
		var stroke float32
		var stroke4 Vec4
		var borderStyle BorderStyle
		if hasBorder {
			borderColor = container.BorderColor
			borderStyle = container.BorderStyle
			if bt == br && br == bb && bb == bl {
				stroke = bt
			} else {
				stroke = max(max(bt, br), max(bb, bl))
				stroke4 = Vec4{bt, br, bb, bl}
			}
		}
		pushSurface(Surface{
			Rect:            resolvedRect,
			Color1:          borderColor,
			Color2:          borderColor,
			Corners:         container.Corners,
			Stroke:          stroke,
			Stroke4:         stroke4,
			BorderStyle:     borderStyle,
			Clip:            clip2,
			PopTransparency: openedTransparency,
		})
	}
}

func emitTextRuns(c *_Container) {
	if len(c.paintRects) == 0 && c.glyphData == nil {
		return
	}
	origin := c.resolvedOrigin
	padL := c.Padding[PAD_LEFT]
	padR := c.Padding[PAD_RIGHT]
	avail := c.resolvedSize[0] - padL - padR
	runW := c.textRunWidth
	if runW <= 0 && c.glyphData != nil {
		for i := range c.glyphData.glyphs {
			runW += c.glyphData.glyphs[i].Rect.Size[0]
		}
	}
	alignX := (avail - runW) * alignF(c.MainAlign)
	for i := range c.paintRects {
		r := &c.paintRects[i]
		pushSurface(Surface{
			Rect:   Rect{Origin: Vec2{origin[0] + alignX + r.Origin[0], origin[1] + r.Origin[1]}, Size: r.Size},
			Color1: r.Color,
			Color2: r.Color,
		})
	}
	if c.glyphData == nil || c.glyphData.Len() == 0 {
		return
	}
	padT := c.Padding[PAD_TOP]
	x := padL - c.ScrollOffset[0] + alignX
	y := padT - c.ScrollOffset[1]
	ox := origin[0] + x
	oy := origin[1] + y
	pushSurface(Surface{
		Rect: Rect{
			Origin: Vec2{ox, oy},
			Size:   Vec2{runW, c.textRunEm},
		},
		Color1:        c.glyphRunColor,
		GlyphRunCount: int32(c.glyphData.Len()),
		GlyphData:     c.glyphData,
	})
}

// Focus requests keyboard focus for the current container; the change takes
// effect as the frame is committed. It clears the ordinary focus indicator;
// keyboard-driven callers can follow it with ShowFocusIndicator().
func Focus() {
	ui.focusVisible = false
	ui.nextFocused = ui.current.node
}

func focusImmediate() {
	ui.focusVisible = false
	ui.focused = ui.current.node
	ui.nextFocused = ui.current.node
}

// FocusImmediateOn moves keyboard focus to the container with the given handle
// immediately (this frame), if the handle is valid. It clears the ordinary focus
// indicator; keyboard-driven callers can follow it with ShowFocusIndicator().
func FocusImmediateOn(id ContainerId) {
	n := resolveIdent(id)
	if n == nil {
		return
	}
	ui.focusVisible = false
	ui.focused = n
	ui.nextFocused = n
}

// Blur gives up the current container's pending focus, unless another container
// has already requested focus this frame.
func Blur() {
	// do not blur if something else already requested focus!
	if ui.nextFocused == ui.current.node {
		ui.nextFocused = nil
	}
}

// ClearFocus drops keyboard focus immediately (this frame). Use when a parent
// wants to dismiss child focus (e.g. Escape blurring a field).
func ClearFocus() {
	ui.focusVisible = false
	ui.focused = nil
	ui.nextFocused = nil
}

// grab focus if this is our first render and nothing else is focused
func AutoFocus() {
	if FirstRender() && ui.nextFocused == nil {
		Focus()
	}
}

// AutoFocusOn requests focus for id on its first render when no focus target
// has been claimed this frame (e.g. letting an AutoFocus body field win over
// a dialog's default button).
func AutoFocusOn(id ContainerId) {
	n := resolveIdent(id)
	if n != nil && n.rdFrame != ui.FrameNumber-1 && ui.nextFocused == nil {
		ui.focusVisible = false
		ui.nextFocused = n
	}
}

func stealFocusOnMount() {
	if FirstRender() {
		restore := ui.nextFocused
		if restore == nil {
			restore = ui.focused
		}
		ui.focusTrapStack = append(ui.focusTrapStack, focusTrapEntry{
			trap:         ui.current.node,
			restore:      restore,
			focusVisible: ui.focusVisible,
		})
		ui.focused = nil
		ui.nextFocused = nil
		ui.trapMountedThisFrame = true
	}
}

func restoreUnmountedFocusTraps() {
	if len(ui.focusTrapStack) == 0 {
		return
	}
	popped := false
	var candidate *focusTrapEntry
	for len(ui.focusTrapStack) > 0 {
		topIdx := len(ui.focusTrapStack) - 1
		top := ui.focusTrapStack[topIdx]
		if !top.trap.detached && top.trap.visitFrame == ui.FrameNumber {
			break
		}
		ui.focusTrapStack[topIdx] = focusTrapEntry{}
		ui.focusTrapStack = ui.focusTrapStack[:topIdx]
		popped = true
		if top.restore != nil && !top.restore.detached &&
			top.restore.frameContainerNum == ui.FrameNumber &&
			top.restore.frameContainer != nil && top.restore.frameContainer.Focusable &&
			(ui.frameFocusTrap == nil || top.restore.focusTrapOwner == ui.frameFocusTrap) {
			entry := top
			candidate = &entry
		}
	}
	if !popped {
		return
	}
	if ui.nextFocused != nil && !ui.nextFocused.detached &&
		ui.nextFocused.frameContainerNum == ui.FrameNumber &&
		(ui.frameFocusTrap == nil || ui.nextFocused.focusTrapOwner == ui.frameFocusTrap) {
		return
	}
	if candidate != nil {
		ui.focused = candidate.restore
		ui.nextFocused = candidate.restore
		ui.focusVisible = candidate.focusVisible
		RequestNextFrame()
		return
	}
	if ui.focused != nil && (ui.focused.detached || ui.focused.frameContainerNum != ui.FrameNumber) {
		ui.focused = nil
		ui.nextFocused = nil
		ui.focusVisible = false
	}
}

// collectFocusables walks the layout tree in source order (not Z-sorted
// paint order) and fills ui.focusables. InFront/Behind therefore do not
// scramble tab order relative to reading order.
func collectFocusables(container *_Container) {
	container.node.acceptTab = container.AcceptTab
	if container.Focusable {
		if ui.frameFocusTrap == nil ||
			container.node.focusTrapOwner == ui.frameFocusTrap {
			g.Append(&ui.focusables, container.node)
		}
	}
	for _, child := range container.children {
		collectFocusables(child)
	}
}

func nodeInside(n, root *identNode) bool {
	for x := n; x != nil; x = x.parent {
		if x == root {
			return true
		}
	}
	return false
}

func gatherTabAfter(c *_Container, out *[]*_Container) {
	for _, ch := range c.children {
		gatherTabAfter(ch, out)
	}
	if c.TabAfter != nil {
		*out = append(*out, c)
	}
}

// applyTabAfter reorders ui.focusables so each TabAfter subtree sits
// immediately after its target id. Inner specs run first.
func applyTabAfter(specs []*_Container) {
	for _, spec := range specs {
		after := resolveIdent(spec.TabAfter)
		if after == nil {
			continue
		}
		if slices.Index(ui.focusables, after) < 0 {
			continue
		}
		var run, rest []*identNode
		afterInRun := false
		for _, n := range ui.focusables {
			if nodeInside(n, spec.node) {
				if n == after {
					afterInRun = true
				}
				run = append(run, n)
			} else {
				rest = append(rest, n)
			}
		}
		if afterInRun || len(run) == 0 {
			continue
		}
		i := slices.Index(rest, after)
		if i < 0 {
			continue
		}
		out := make([]*identNode, 0, len(ui.focusables))
		out = append(out, rest[:i+1]...)
		out = append(out, run...)
		out = append(out, rest[i+1:]...)
		ui.focusables = out
	}
}

// tabAfterFirstStop focuses the first stop in a newly mounted TabAfter
// subtree unless something inside it already requested focus.
func tabAfterFirstStop(specs []*_Container) {
	for i := len(specs) - 1; i >= 0; i-- {
		spec := specs[i]
		if spec.node.bornFrame != ui.FrameNumber {
			continue
		}
		var first *identNode
		for _, n := range ui.focusables {
			if nodeInside(n, spec.node) {
				first = n
				break
			}
		}
		if first == nil {
			continue
		}
		if ui.nextFocused != nil && nodeInside(ui.nextFocused, spec.node) {
			continue
		}
		target := resolveIdent(spec.TabAfter)
		// Only steal when the trigger has (or is about to have) focus —
		// not when a persistent TabAfter subtree is born on an empty ring.
		if ui.nextFocused != target && ui.focused != target {
			continue
		}
		ui.nextFocused = first
	}
}

// focusTrapFirstStop puts keyboard focus on the first control inside a
// newly mounted FocusTrap when nothing inside the trap has requested it
// (AutoFocus on a field still wins). Takes effect next frame, like Focus().
func focusTrapFirstStop() {
	if !ui.trapMountedThisFrame || ui.frameFocusTrap == nil || len(ui.focusables) == 0 {
		return
	}
	if ui.nextFocused != nil && ui.nextFocused.focusTrapOwner == ui.frameFocusTrap {
		return
	}
	ui.nextFocused = ui.focusables[0]
}

// dir should be 1 or -1, but an arbitrary number should work too ..
func cycleFocus(dir int) {
	cycleFocusFrom(ui.focused, dir)
}

func cycleFocusFrom(from *identNode, dir int) {
	if len(ui.focusables) == 0 {
		return
	}

	idx := slices.Index(ui.focusables, from)
	if idx == -1 {
		// special case
		if dir < 0 {
			idx = len(ui.focusables)
		}
	}
	nextIdx := (idx + dir) % len(ui.focusables)
	if nextIdx < 0 {
		nextIdx += len(ui.focusables)
	}
	ui.nextFocused = ui.focusables[nextIdx]
	ShowFocusIndicator()
}

// Tab steps the tab ring from the current focus (or to the first/last
// focusable if nothing is focused). Same rule as the frame-loop Tab key.
// Uses last frame's source-order ring; the move takes effect next frame.
func Tab() {
	dir := 1
	if ui.Host.Input.Modifiers&ModShift != 0 {
		dir = -1
	}
	cycleFocus(dir)
}

// TabFrom steps the tab ring as if Tab (or Shift+Tab) was pressed while id
// held focus. Uses last frame's source-order ring. The move takes effect
// next frame, like Focus(). Menus use this so Tab can dismiss the popup and
// land on the next page control even when the filter field held focus.
func TabFrom(id ContainerId) {
	n := resolveIdent(id)
	if n == nil {
		return
	}
	dir := 1
	if ui.Host.Input.Modifiers&ModShift != 0 {
		dir = -1
	}
	cycleFocusFrom(n, dir)
}

func _cycleFocusOnTab(currentNode *identNode) {
	// if has focus && tab key is pressed: cycle focus

	if ui.focused != currentNode {
		return
	}

	if ui.Host.FrameInput.Key == KeyTab {
		if currentNode != nil && currentNode.acceptTab && ui.Host.Input.Modifiers == 0 {
			return
		}
		var dir = 1
		if ui.Host.Input.Modifiers&ModShift != 0 {
			dir = -1
		}
		cycleFocus(dir)
	}
}

// FirstRender is true when this node was not presented on the previous
// pass (rdFrame is not FrameNumber-1). One-time setup goes here. A settle
// pass sees the first pass's rd, so this is false then. A node that was
// unbuilt for a frame and comes back is FirstRender again.
func FirstRender() bool {
	return ui.current.node.rdFrame != ui.FrameNumber-1
}

// HasFocus reports whether the current container holds keyboard focus.
func HasFocus() bool {
	return ui.focused == ui.current.node
}

// ShowFocusIndicator enables the ordinary focus indicator for this UI's current
// or pending keyboard focus. Call after requesting focus from keyboard navigation
// or an accessibility action. Focus and FocusImmediateOn clear this flag; Tab
// and TabFrom enable it. Pointer motion and unrelated keys do not change it.
func ShowFocusIndicator() {
	if !ui.focusVisible {
		ui.focusVisible = true
		RequestNextFrame()
	}
}

// HasVisibleFocus reports whether the current container has keyboard focus and
// its ordinary focus indicator is enabled. Use HasFocus for keyboard behavior
// and for text editors' caret and focused editing appearance.
func HasVisibleFocus() bool {
	return HasFocus() && ui.focusVisible
}

// IdHasVisibleFocus is HasVisibleFocus for the container with the given handle.
func IdHasVisibleFocus(id ContainerId) bool {
	return IdHasFocus(id) && ui.focusVisible
}

// IdHasFocus reports whether the container with the given handle holds keyboard
// focus.
func IdHasFocus(id ContainerId) bool {
	n := resolveIdent(id)
	return n != nil && ui.focused == n
}

// FocusedId is the handle of the container that holds keyboard focus, or nil.
func FocusedId() ContainerId {
	return ContainerId(ui.focused)
}

// IdHasFocusWithin reports whether the container with the given handle, or any
// of its descendants, holds keyboard focus.
func IdHasFocusWithin(id ContainerId) bool {
	n := resolveIdent(id)
	if n == nil {
		return false
	}
	for x := ui.focused; x != nil; x = x.parent {
		if x == n {
			return true
		}
	}
	return false
}

// isChildNode reports whether target is current or a descendant of current,
// walking the identity tree's parent chain.
func isChildNode(target *identNode) bool {
	for n := target; n != nil; n = n.parent {
		if n == ui.current.node {
			return true
		}
	}
	return false
}

// HasFocusWithin reports whether the current container, or any of its
// descendants, holds keyboard focus.
func HasFocusWithin() bool {
	return isChildNode(ui.focused)
}

// IdIsHovered reports whether the pointer is over the container with the given
// handle (anywhere in its hover stack, not necessarily on top).
func IdIsHovered(id ContainerId) bool {
	n := resolveIdent(id)
	return n != nil && slices.Contains(ui.hoverList, n)
}

// IdHoverDepth returns the 0-based depth of id in the current hover stack
// (0 = topmost/innermost directly hovered container, 1 = its parent, ...), or
// -1 if id is not currently hovered.
func IdHoverDepth(id ContainerId) int {
	n := resolveIdent(id)
	if n == nil {
		return -1
	}
	return slices.Index(ui.hoverList, n)
}

// IsIdHoveredDirectly reports whether the container with the given handle is the
// topmost hovered container — nothing else is drawn over it at the pointer.
func IsIdHoveredDirectly(id ContainerId) bool {
	n := resolveIdent(id)
	return n != nil && len(ui.hoverList) > 0 && ui.hoverList[0] == n
}

// IsHovered reports whether the pointer is over the current container
// (including when it is only under a child). Prefer this over
// IsHoveredDirectly for ordinary hit-testing.
func IsHovered() bool {
	return slices.Contains(ui.hoverList, ui.current.node)
}

// IsHoveredDirectly reports whether the current container is the topmost
// hovered container — nothing is drawn over it at the pointer. Rare: use
// when you care about the "whitespace" of this box specifically (e.g. a
// modal backdrop), not the default for buttons/keys with child chrome.
func IsHoveredDirectly() bool {
	return len(ui.hoverList) > 0 && ui.hoverList[0] == ui.current.node
}

// IsTouched reports whether any active touch's hit chain includes the
// current container (direct hit or ancestor). Same idea as IsHovered:
// children (labels, chips) do not steal the touch from their parent.
// Prefer this for almost all multi-touch hit-testing.
func IsTouched() bool {
	n := ui.current.node
	for i := range ui.touchingList {
		if ui.touchingList[i].Target == n {
			return true
		}
	}
	return false
}

// IsTouchedDirectly reports whether the current container is the frontmost
// hit for at least one active touch (no child or sibling on top). Rare —
// same niche as IsHoveredDirectly (e.g. "did they touch the empty backdrop,
// not a control drawn on it?"). Default to IsTouched.
func IsTouchedDirectly() bool {
	n := ui.current.node
	for i := range ui.touchingList {
		if ui.touchingList[i].Target == n && ui.touchingList[i].Direct {
			return true
		}
	}
	return false
}

// TouchingIds appends to dst the ids of touches whose hit chain includes the
// current container (direct or ancestor). Pass dst[:0] to reuse a buffer.
func TouchingIds(dst []uint32) []uint32 {
	n := ui.current.node
	for i := range ui.touchingList {
		if ui.touchingList[i].Target == n {
			dst = append(dst, ui.touchingList[i].TouchId)
		}
	}
	return dst
}

// TouchingIdsDirect appends to dst the ids of touches for which the current
// container is the frontmost hit.
func TouchingIdsDirect(dst []uint32) []uint32 {
	n := ui.current.node
	for i := range ui.touchingList {
		if ui.touchingList[i].Target == n && ui.touchingList[i].Direct {
			dst = append(dst, ui.touchingList[i].TouchId)
		}
	}
	return dst
}

// TouchById returns the active contact with the given id, if any.
func TouchById(id uint32) (TouchInfo, bool) {
	for i := range ui.Host.Input.Touches {
		t := ui.Host.Input.Touches[i]
		if t.Active && t.Id == id {
			return t, true
		}
	}
	return TouchInfo{}, false
}

func validMouseButton(btn MouseButton) bool {
	return btn <= MouseTertiary
}

// MarkSecondaryTarget marks the container identified by id (or the current
// container when id is nil) as handling secondary (right-click) input this
// frame so HasSecondaryTargetAt suppresses browser native context menus over it.
// Safe to call after children are added (unlike ModAttrs).
func MarkSecondaryTarget(id ContainerId) {
	if id == nil {
		if ui.current != nil {
			ui.current.SecondaryTarget = true
		}
		return
	}
	if n := resolveIdent(id); n != nil && n.frameContainer != nil && n.frameContainerNum == ui.FrameNumber {
		n.frameContainer.SecondaryTarget = true
	}
}

// HasSecondaryTargetAt reports whether a secondary click at pt targets a
// container marked SecondaryTarget (e.g. via ContextMenu or secondary click
// helpers) or arrives while a dismissable popup (Modal, MenuButton, PopupPanel,
// ContextMenu) is active. Web backends use this in their contextmenu listener.
func HasSecondaryTargetAt(pt Vec2) bool {
	if ui.hasActivePopup {
		return true
	}
	for _, hoverable := range slices.Backward(ui.hoverables) {
		if RectContainsPoint(hoverable.Rect, pt) {
			for c := hoverable.Container; c != nil; c = c.parent {
				if !c.ClickThrough && c.SecondaryTarget {
					return true
				}
			}
			return false
		}
	}
	return false
}

// IsClicked reports whether the current container received a primary mouse click
// this frame — it is hovered and the primary mouse button went down.
func IsClicked() bool {
	return IsClickedButton(MousePrimary)
}

// IsClickedButton reports whether the current container received a mouse-down
// event for btn this frame while hovered.
func IsClickedButton(btn MouseButton) bool {
	if btn == MouseSecondary {
		ui.current.SecondaryTarget = true
	}
	return IsHovered() && ui.Host.FrameInput.Mouse.Has(MouseClick) && ui.Host.Input.MouseButton == btn
}

// IsSecondaryClicked reports whether the current container received a secondary
// (right-button) mouse-down event this frame while hovered.
func IsSecondaryClicked() bool {
	return IsClickedButton(MouseSecondary)
}

// IsDoubleClicked reports whether this frame's click is the second (or
// later) primary click of a streak on the current container. Note the first click
// of the pair fires IsClicked on its own frame — the standard select-then-
// escalate pattern (click selects, double-click acts) needs no special
// handling for that.
func IsDoubleClicked() bool {
	return IsDoubleClickedButton(MousePrimary)
}

// IsDoubleClickedButton reports whether this frame's click is the second (or
// later) click of a same-button streak for btn on the current container.
func IsDoubleClickedButton(btn MouseButton) bool {
	if btn == MouseSecondary {
		ui.current.SecondaryTarget = true
	}
	return IsHovered() && ui.Host.FrameInput.Mouse.Has(MouseClick) &&
		ui.Host.Input.MouseButton == btn && ui.Host.FrameInput.ClickCount >= 2
}

// IdIsClicked reports whether the container with the given handle received a
// primary mouse click this frame.
func IdIsClicked(id ContainerId) bool {
	return IdIsClickedButton(id, MousePrimary)
}

// IdIsClickedButton reports whether the container with the given handle received
// a mouse-down event for btn this frame.
func IdIsClickedButton(id ContainerId, btn MouseButton) bool {
	if btn == MouseSecondary {
		MarkSecondaryTarget(id)
	}
	return IdIsHovered(id) && ui.Host.FrameInput.Mouse.Has(MouseClick) && ui.Host.Input.MouseButton == btn
}

func setActiveButton(btn MouseButton) {
	if !validMouseButton(btn) {
		return
	}
	ui.active[btn] = ui.current.node
	ui.activeContainer[btn] = ui.current
}

func unsetActiveButton(btn MouseButton) {
	if !validMouseButton(btn) {
		return
	}
	ui.active[btn] = nil
	ui.activeContainer[btn] = nil
}

// IsActive reports whether the current container holds primary mouse capture —
// the target that captured the primary button on mouse-down until release.
func IsActive() bool {
	return IsActiveButton(MousePrimary)
}

// IsActiveButton reports whether the current container holds mouse capture for
// button btn.
func IsActiveButton(btn MouseButton) bool {
	if !validMouseButton(btn) {
		return false
	}
	return ui.active[btn] != nil && ui.active[btn] == ui.current.node
}

// CurrentId returns the current container's identity handle: an opaque, stable,
// comparable token accepted anywhere a ContainerId is (focus, hover, screen-rect
// queries, popup anchors).
func CurrentId() ContainerId {
	return ContainerId(ui.current.node)
}

// GetLastId returns the identity handle of the current container's last
// child (like CurrentId's, for the child just built).
func GetLastId() ContainerId {
	if len(ui.current.children) == 0 {
		return nil
	}
	return ContainerId(generic.Last(ui.current.children).node)
}

// should be considered a low level function
// it returns the resolved *intrinsic* size of the last child of the current container
func GetLastSize() Vec2 {
	if len(ui.current.children) == 0 {
		return Vec2{}
	}
	return generic.Last(ui.current.children).resolvedSize
}

// The current-container accessors read from the identity node; the ...Of
// variants take a ContainerId handle and read the same data for that container.
// An unknown or not-yet-built handle yields zero values.

func idRenderData(id ContainerId, query geometryQuery) RenderData {
	n := resolveIdent(id)
	if n == nil {
		// an id can be legitimately unregistered here: a forward reference
		// to a container built later this frame. The settle pass resolves it.
		if ui.frameInProgress {
			ui.stabilizeRequested = true
		}
		return RenderData{}
	}
	return queriedRenderData(n, query)
}

// GetRenderData returns the current container's last-pass layout: resolved
// geometry, padding, and animation-channel values. Scroll is
// GetScrollOffset (live) / GetScrollOffsetOf (last presented).
func GetRenderData() RenderData {
	return queriedRenderData(ui.current.node, queryResolvedSize)
}

// GetRenderDataOf returns the render data of the container with the given handle.
func GetRenderDataOf(id ContainerId) RenderData {
	return idRenderData(id, queryResolvedSize)
}

// Get the screen rect of the current element from the previous frame data
func GetScreenRect() Rect {
	return queriedRenderData(ui.current.node, queryResolvedSize).screenRect
}

// GetScreenRectOf returns the on-screen rectangle (after clipping) of the
// container with the given handle.
func GetScreenRectOf(target ContainerId) Rect {
	return idRenderData(target, queryResolvedSize).screenRect
}

// GetResolvedRectOf returns the laid-out rectangle (resolved origin and size,
// before clipping) of the container with the given handle.
func GetResolvedRectOf(target ContainerId) Rect {
	rd := idRenderData(target, queryResolvedSize)
	return Rect{
		Origin: rd.ResolvedOrigin,
		Size:   rd.ResolvedSize,
	}
}

// GetResolvedWidth returns the current container's last-pass outer width.
// Only a width target change requests a settle pass; height is independent.
func GetResolvedWidth() float32 {
	return queriedRenderData(ui.current.node, queryWidth).ResolvedSize[0]
}

// GetResolvedHeight returns the current container's last-pass outer height.
// Only a height target change requests a settle pass; width is independent.
func GetResolvedHeight() float32 {
	return queriedRenderData(ui.current.node, queryHeight).ResolvedSize[1]
}

// GetResolvedSize returns the current container's resolved (laid-out) size.
// It tracks both dimensions. Use GetResolvedWidth or GetResolvedHeight when
// only one dimension affects the build.
func GetResolvedSize() Vec2 {
	return queriedRenderData(ui.current.node, queryResolvedSize).ResolvedSize
}

// GetContentWidth returns the last-pass outer width minus horizontal padding.
// It tracks that content-area width, including changes caused by padding.
// It does not return the width of overflowing or scrollable children.
func GetContentWidth() float32 {
	rd := queriedRenderData(ui.current.node, queryContentWidth)
	return rd.ResolvedSize[0] - (rd.Padding[PAD_LEFT] + rd.Padding[PAD_RIGHT])
}

// GetContentHeight returns the last-pass outer height minus vertical padding.
// It tracks that content-area height, including changes caused by padding.
// It does not return the height of overflowing or scrollable children.
func GetContentHeight() float32 {
	rd := queriedRenderData(ui.current.node, queryContentHeight)
	return rd.ResolvedSize[1] - (rd.Padding[PAD_TOP] + rd.Padding[PAD_BOTTOM])
}

// GetAvailableSize returns the size of the current container's content area —
// its resolved size minus padding. It tracks both content dimensions; use
// GetContentWidth or GetContentHeight when only one affects the build.
func GetAvailableSize() Vec2 {
	rd := queriedRenderData(ui.current.node, queryContentSize)
	return Vec2Sub(rd.ResolvedSize, PadSize(rd.Padding))
}

// GetContentRect returns the current container's content rectangle: its resolved
// rectangle inset by padding.
func GetContentRect() Rect {
	return contentRectOf(queriedRenderData(ui.current.node, queryResolvedSize|queryContentSize))
}

// GetContentRectOf returns the content rectangle (resolved rect inset by padding)
// of the container with the given handle.
func GetContentRectOf(id ContainerId) Rect {
	return contentRectOf(idRenderData(id, queryResolvedSize|queryContentSize))
}

func contentRectOf(rd RenderData) Rect {
	var paddingSize Vec2
	paddingSize[0] = rd.Padding[PAD_LEFT] + rd.Padding[PAD_RIGHT]
	paddingSize[1] = rd.Padding[PAD_TOP] + rd.Padding[PAD_BOTTOM]

	var paddingOffset Vec2
	paddingOffset[0] = rd.Padding[PAD_LEFT]
	paddingOffset[1] = rd.Padding[PAD_TOP]

	size := Vec2Sub(rd.ResolvedSize, paddingSize)
	origin := Vec2Add(rd.ResolvedOrigin, paddingOffset)
	return Rect{
		Origin: origin,
		Size:   size,
	}
}
