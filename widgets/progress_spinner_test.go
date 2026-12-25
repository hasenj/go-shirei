package widgets

import (
	"testing"
	"time"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

func TestProgressBarDeterminateIdleAndIndeterminateAnimation(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	win := Vec2{400, 200}
	frac := f32(0.5)
	indet := false
	show := true

	view := func() {
		Container(Attrs(Pad(16)), func() {
			if show {
				NextAccessName("prog")
				ProgressBarExt(frac, ProgressBarAttrs{Width: 160, Indeterminate: indet})
			}
		})
	}

	// Warm up determinate bar: must stabilize to zero idle work and identical SurfacesHash.
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out1 := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	out2 := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if out2.NextFrameRequested {
		t.Fatal("determinate ProgressBar must not request idle frames")
	}
	if out1.SurfacesHash != out2.SurfacesHash {
		t.Fatalf("determinate ProgressBar SurfacesHash drifted: %x vs %x", out1.SurfacesHash, out2.SurfacesHash)
	}
	node, ok := QueryContainer("prog")
	if !ok || node.Role != "progressbar" || node.Value != "0.5" {
		t.Fatalf("determinate progress access = %+v, want role=progressbar value='0.5'", node)
	}

	// Switch to indeterminate via frac < 0 -> must request next frame and advance over time.
	frac = -1
	outA := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !outA.NextFrameRequested {
		t.Fatal("indeterminate ProgressBar (frac < 0) must request next frame")
	}
	node, _ = QueryContainer("prog")
	if node.Value != "indeterminate" {
		t.Fatalf("indeterminate progress access value = %q, want 'indeterminate'", node.Value)
	}

	time.Sleep(25 * time.Millisecond)
	outB := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !outB.NextFrameRequested {
		t.Fatal("indeterminate ProgressBar must keep requesting frames while mounted")
	}
	if outA.SurfacesHash == outB.SurfacesHash {
		t.Fatal("indeterminate ProgressBar pill did not advance across FrameTime")
	}

	// Also verify explicit Indeterminate: true with non-negative frac.
	frac = 0.25
	indet = true
	outC := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !outC.NextFrameRequested {
		t.Fatal("ProgressBarAttrs.Indeterminate=true must request next frame")
	}

	// Switching back to determinate stops animation immediately after settle.
	indet = false
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	outD := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if outD.NextFrameRequested {
		t.Fatal("switching ProgressBar back to determinate should stop requesting frames")
	}

	// Hiding indeterminate bar stops requesting frames immediately.
	indet = true
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	show = false
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	outHidden := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if outHidden.NextFrameRequested {
		t.Fatal("unmounted indeterminate ProgressBar must not request frames")
	}
}

func TestSpinnerDotRingAnimationUnmountIdleAndStyledIsolation(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	shirei.ResetInputSession()
	defer shirei.ResetInputSession()

	prevScheme := CurrentColorScheme
	defer func() { CurrentColorScheme = prevScheme }()

	win := Vec2{300, 160}
	mounted := true
	literalColor := Vec4{120, 70, 45, 1}
	literalTrack := Vec4{120, 70, 45, 0.2}

	view := func() {
		Container(Attrs(Pad(16)), func() {
			if mounted {
				NextAccessName("spin")
				SpinnerStyled(SpinnerAttrs{Size: 20, Label: "Loading"}, literalColor, literalTrack)
			}
		})
	}

	out1 := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !out1.NextFrameRequested {
		t.Fatal("mounted Spinner must request next frame")
	}
	node, ok := QueryContainer("spin")
	if !ok || node.Role != "progressbar" || node.Value != "Loading" {
		t.Fatalf("spinner access = %+v, want role=progressbar value='Loading'", node)
	}

	// Count dot surfaces (rounded 4x4 elements inside the 20x20 spinner box).
	dotCount := 0
	for _, s := range out1.Surfaces {
		if s.Rect.Size[0] > 0 && s.Rect.Size[0] == s.Rect.Size[1] && s.Corners[0] > 0 && s.Color1[0] == literalColor[0] {
			dotCount++
		}
	}
	if dotCount != 8 {
		t.Fatalf("expected 8 orbital dot surfaces, found %d", dotCount)
	}

	// Advance time and verify opacity/color phase animates (distinct SurfacesHash).
	time.Sleep(30 * time.Millisecond)
	out2 := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if !out2.NextFrameRequested {
		t.Fatal("mounted Spinner must continue requesting frames")
	}
	if out1.SurfacesHash == out2.SurfacesHash {
		t.Fatal("Spinner phase did not change across FrameTime")
	}

	// SpinnerStyled must ignore CurrentColorScheme swaps (hue stays literalColor[0]).
	CurrentColorScheme = DarkColorScheme()
	outDark := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	darkDots := 0
	for _, s := range outDark.Surfaces {
		if s.Rect.Size[0] > 0 && s.Rect.Size[0] == s.Rect.Size[1] && s.Corners[0] > 0 && s.Color1[0] == literalColor[0] {
			darkDots++
		}
	}
	if darkDots != 8 {
		t.Fatalf("SpinnerStyled should ignore CurrentColorScheme swap, found %d matching dots", darkDots)
	}

	// Unmounting Spinner stops frame requests completely.
	mounted = false
	runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	outIdle := runCtrlFrame(win, offscreen, 0, 0, 0, "", view)
	if outIdle.NextFrameRequested {
		t.Fatal("unmounted Spinner must not request idle frames")
	}
}
