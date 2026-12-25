package shirei

import "testing"

func TestCursorResolutionInheritanceAndBarriers(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	view := func() {
		ModAttrs(NoAnimate)
		// Outer parent sets CursorText; children test inheritance, reset barrier,
		// DefaultCursor precedence, and ClickThrough transparency.
		Container(Attrs(Row, FixSize(300, 100), Cursor(CursorText)), func() {
			// [0..60): inherits CursorText from parent.
			Element(Attrs(FixSize(60, 100)))
			// [60..120): explicit Cursor(CursorDefault) stops inheritance.
			Element(Attrs(FixSize(60, 100), Cursor(CursorDefault)))
			// [120..180): explicit Cursor wins over subsequent DefaultCursor.
			Container(Attrs(FixSize(60, 100), Cursor(CursorGrab)), func() {
				ModAttrs(DefaultCursor(CursorPointer))
			})
			// [180..240): DefaultCursor applies when no explicit Cursor was set.
			Container(Attrs(FixSize(60, 100)), func() {
				ModAttrs(DefaultCursor(CursorPointer))
			})
			// [240..300): raw AttrSet{Cursor: ...} without cursorSet flag works.
			Element(AttrSet{MinSize: Vec2{60, 100}, MaxSize: Vec2{60, 100}, Cursor: CursorCrosshair})
		})
		// ClickThrough overlay covering the entire first row must NOT steal cursor,
		// while a NoClickThrough island inside it DOES resolve its own cursor.
		Container(Attrs(Float(0, 0), FixSize(300, 100), ClickThrough, Cursor(CursorNotAllowed)), func() {
			Element(Attrs(Float(10, 60), FixSize(40, 30), NoClickThrough, Cursor(CursorMove)))
		})
	}

	step := func(p Vec2) FrameOutputData {
		ui.Host.WindowSize = Vec2{400, 200}
		ui.Host.Input.MousePoint = p
		return RunFrameFn(view)
	}

	// Warm layout & verify SurfacesHash stays identical across pure cursor transitions.
	warm := step(Vec2{350, 150})
	if warm.Cursor != CursorDefault {
		t.Fatalf("outside widgets: got %v, want CursorDefault", warm.Cursor)
	}
	baseHash := warm.SurfacesHash

	cases := []struct {
		name string
		pt   Vec2
		want CursorShape
	}{
		{"inherited from parent", Vec2{30, 30}, CursorText},
		{"explicit CursorDefault barrier", Vec2{90, 30}, CursorDefault},
		{"explicit Cursor beats DefaultCursor", Vec2{150, 30}, CursorGrab},
		{"DefaultCursor applies when unset", Vec2{210, 30}, CursorPointer},
		{"raw AttrSet Cursor field", Vec2{270, 30}, CursorCrosshair},
		{"NoClickThrough island inside ClickThrough overlay", Vec2{25, 75}, CursorMove},
		{"ClickThrough overlay passes through to parent", Vec2{30, 10}, CursorText},
	}

	for _, tc := range cases {
		out := step(tc.pt)
		if out.Cursor != tc.want {
			t.Errorf("%s at %v: got %v, want %v", tc.name, tc.pt, out.Cursor, tc.want)
		}
		if out.SurfacesHash != baseHash || out.FrameHasChanges {
			t.Errorf("%s: cursor change invalidated SurfacesHash (hash=%x base=%x changed=%v)",
				tc.name, out.SurfacesHash, baseHash, out.FrameHasChanges)
		}
	}
}

func TestCursorActiveCaptureUnmountAndOverride(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	mountHandle := true
	override := false
	overrideShape := CursorWait

	view := func() {
		ModAttrs(NoAnimate)
		Container(Attrs(Row, FixSize(300, 100)), func() {
			if mountHandle {
				ContainerWithKey("resize-handle", Attrs(FixSize(12, 100), Cursor(CursorEWResize)), func() {
					PressAction()
				})
			}
			Element(Attrs(FixSize(200, 100), Cursor(CursorText)))
		})
		if override {
			SetCursor(CursorProgress)
			SetCursor(overrideShape) // last call wins
		}
	}

	step := func(p Vec2, act MouseAction) CursorShape {
		ui.Host.WindowSize = Vec2{400, 200}
		ui.Host.Input.MousePoint = p
		ui.Host.FrameInput.Mouse = act
		return RunFrameFn(view).Cursor
	}

	// Hover handle, then press to capture.
	if got := step(Vec2{6, 50}, 0); got != CursorEWResize {
		t.Fatalf("hover handle: got %v, want CursorEWResize", got)
	}
	if got := step(Vec2{6, 50}, MouseClick); got != CursorEWResize {
		t.Fatalf("press handle: got %v, want CursorEWResize", got)
	}

	// Drag off the thin handle onto the CursorText sibling and even off-window:
	// active capture must keep CursorEWResize locked.
	if got := step(Vec2{100, 50}, 0); got != CursorEWResize {
		t.Fatalf("drag over CursorText sibling: got %v, want CursorEWResize", got)
	}
	if got := step(Vec2{-50, -50}, 0); got != CursorEWResize {
		t.Fatalf("drag off-window: got %v, want CursorEWResize", got)
	}

	// SetCursor overrides even active capture (last call wins), and clears next frame.
	override = true
	if got := step(Vec2{100, 50}, 0); got != CursorWait {
		t.Fatalf("SetCursor override during active capture: got %v, want CursorWait", got)
	}
	override = false
	if got := step(Vec2{100, 50}, 0); got != CursorEWResize {
		t.Fatalf("after SetCursor cleared: got %v, want CursorEWResize", got)
	}

	// Releasing while over the CursorText sibling immediately restores CursorText.
	if got := step(Vec2{100, 50}, MouseRelease); got != CursorText {
		t.Fatalf("release over CursorText sibling: got %v, want CursorText", got)
	}

	// Unmounting the active container mid-drag must fall back to hoverables cleanly.
	step(Vec2{6, 50}, 0)
	step(Vec2{6, 50}, MouseClick)
	mountHandle = false
	if got := step(Vec2{100, 50}, 0); got != CursorText {
		t.Fatalf("active unmounted mid-drag: got %v, want CursorText", got)
	}
}

func TestCursorFrame1PopupOcclusion(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	showPopup := false
	view := func() {
		ModAttrs(NoAnimate)
		Element(Attrs(FixSize(300, 200), Cursor(CursorText)))
		if showPopup {
			Popup(func() {
				// Full scrim resets cursor to default; inner card offers pointer.
				Container(Attrs(Float(0, 0), FixSize(300, 200), Cursor(CursorDefault)), func() {
					Element(Attrs(Float(40, 40), FixSize(80, 40), Cursor(CursorPointer)))
				})
			})
		}
	}

	ui.Host.WindowSize = Vec2{300, 200}
	ui.Host.Input.MousePoint = Vec2{10, 10}
	if got := RunFrameFn(view).Cursor; got != CursorText {
		t.Fatalf("before popup: got %v, want CursorText", got)
	}

	// On the very first frame the popup mounts, end-of-frame hoverables must
	// immediately occlude the underlying CursorText container.
	showPopup = true
	if got := RunFrameFn(view).Cursor; got != CursorDefault {
		t.Fatalf("popup scrim frame 1: got %v, want CursorDefault", got)
	}

	ui.Host.Input.MousePoint = Vec2{60, 60}
	if got := RunFrameFn(view).Cursor; got != CursorPointer {
		t.Fatalf("popup inner card: got %v, want CursorPointer", got)
	}
}
