//go:build darwin && !ios

package cocoabackend

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"go.hasen.dev/shirei"
)

func TestNSRectLayout(t *testing.T) {
	if g, w := unsafe.Sizeof(nsRect{}), uintptr(32); g != w {
		t.Fatalf("nsRect size %d, want %d", g, w)
	}
	if g, w := unsafe.Sizeof(nsRange{}), uintptr(16); g != w {
		t.Fatalf("nsRange size %d, want %d", g, w)
	}
}

func TestEnsureAppkit(t *testing.T) {
	if err := ensureAppkit(); err != nil {
		t.Fatal(err)
	}
	if viewClass == 0 {
		t.Fatal("ShireiView class not registered")
	}
	if appDelegateClass == 0 {
		t.Fatal("ShireiAppDelegate class not registered")
	}
	if kIOSurfaceWidth == 0 || nsPasteboardTypeString == 0 || kCAGravityResize == 0 {
		t.Fatal("AppKit/IOSurface constants not loaded")
	}
	if objc.GetProtocol("NSTextInputClient") == nil {
		t.Fatal("NSTextInputClient protocol missing after AppKit load")
	}
}

func TestMouseLeaveAndDragMotionNoSpike(t *testing.T) {
	ui := shirei.NewUI()
	w := newWindowState(ui)
	leave := enterWindow(w)
	defer leave()

	// Normal move inside window.
	w.mouseInside = true
	onMousePointNoJump(100, 120)
	onMouse(110, 130, mouseMove, 0)
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{10, 10}) {
		t.Fatalf("initial move Motion = %v, want {10 10}", got)
	}

	// Leave with no button held: parks at (-1, -1) with zero added Motion.
	shirei.GetFrameInput().Motion = shirei.Vec2{}
	onMouseLeave()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{-1, -1}) {
		t.Fatalf("after leave MousePoint = %v, want {-1 -1}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("after leave Motion = %v, want {0 0}", got)
	}

	// Re-entry and first move should not emit a jump from (-1, -1).
	w.mouseInside = true
	onMouse(200, 250, mouseMove, 0)
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{200, 250}) {
		t.Fatalf("after re-entry MousePoint = %v, want {200 250}", got)
	}
	if got := shirei.GetFrameInput().Motion; got != (shirei.Vec2{}) {
		t.Fatalf("re-entry Motion = %v, want {0 0}", got)
	}

	// Active drag exiting window must not clobber MousePoint.
	w.mouseDownMask = 1 << uint(shirei.MousePrimary)
	onMouse(210, 260, mouseDown, int(shirei.MousePrimary))
	onMouseLeave()
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{210, 260}) {
		t.Fatalf("leave while dragging clobbered MousePoint = %v, want {210 260}", got)
	}

	// Release outside keeps release coords for the release frame and marks pendingMousePark.
	onMouseUpEvent(250, 300, int(shirei.MousePrimary))
	if got := shirei.GetInputState().MousePoint; got != (shirei.Vec2{250, 300}) {
		t.Fatalf("release outside MousePoint = %v, want {250 300}", got)
	}
	if !w.pendingMousePark {
		t.Fatalf("expected pendingMousePark=true after outside release")
	}
}
