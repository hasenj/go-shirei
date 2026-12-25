package main

import (
	"bytes"
	"image"
	"io"
	"os"
	"strings"
	"testing"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func imageHasContrast(img *image.RGBA) bool {
	if img == nil || len(img.Pix) < 8 {
		return false
	}
	r0, g0, b0, a0 := img.Pix[0], img.Pix[1], img.Pix[2], img.Pix[3]
	for i := 4; i+3 < len(img.Pix); i += 4 {
		if img.Pix[i] != r0 || img.Pix[i+1] != g0 || img.Pix[i+2] != b0 || img.Pix[i+3] != a0 {
			return true
		}
	}
	return false
}

func imagesDiffer(a, b *image.RGBA) bool {
	if a == nil || b == nil || len(a.Pix) != len(b.Pix) {
		return true
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return true
		}
	}
	return false
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	old := os.Stderr
	os.Stderr = w
	var buf bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()
	defer func() {
		os.Stderr = old
		_ = r.Close()
	}()

	fn()

	_ = w.Close()
	os.Stderr = old
	<-done
	return buf.String()
}

func TestWorkbenchHeadlessRender(t *testing.T) {
	w := newWorkbenchState()

	allTabs := []struct {
		flagName string
		label    string
	}{
		{"table", "Table"},
		{"scroll", "2DScroll"},
		{"controls", "ControlsAndSplit"},
		{"tabs", "TabStrips"},
		{"text", "TextAndEditor"},
		{"rich", "RichWidgets"},
		{"cursors", "CursorsAndPopups"},
		{"layout", "LayoutLab"},
		{"drawing", "DrawingLab"},
		{"prod", "SliceProd"},
		{"notes", "RunbookNote"},
	}

	stderrOut := captureStderr(t, func() {
		var lightFrames []*image.RGBA
		for _, tc := range allTabs {
			if !selectTabByName(w, tc.flagName) {
				t.Fatalf("selectTabByName(%q) returned false", tc.flagName)
			}
			w.showModal = false
			w.showConfirm = false
			w.showAlert = false

			w.darkMode = false
			lightImg := RenderToImage(1120, 740, w.render)
			if !imageHasContrast(lightImg) {
				t.Fatalf("tab %s (light) rendered blank image", tc.label)
			}

			w.darkMode = true
			darkImg := RenderToImage(1120, 740, w.render)
			if !imageHasContrast(darkImg) {
				t.Fatalf("tab %s (dark) rendered blank image", tc.label)
			}
			if !imagesDiffer(lightImg, darkImg) {
				t.Fatalf("tab %s: dark mode did not change rendered image", tc.label)
			}

			lightFrames = append(lightFrames, lightImg)
		}

		// Verify consecutive primary sections produce distinct settled frames.
		for i := 1; i < 9; i++ {
			if !imagesDiffer(lightFrames[i-1], lightFrames[i]) {
				t.Fatalf("switching tabs %s -> %s did not change rendered frame", allTabs[i-1].label, allTabs[i].label)
			}
		}

		// Verify 10,000-row table mode, Modal Test, ConfirmDialog (ToneDanger), and AlertDialog.
		selectTabByName(w, "table")
		w.rebuildDataset(10000)
		w.darkMode = true
		baseDark := RenderToImage(1120, 740, w.render)
		if !imageHasContrast(baseDark) {
			t.Fatalf("10,000-row dark table rendered blank")
		}

		w.showModal = true
		modalImg := RenderToImage(1120, 740, w.render)
		if !imagesDiffer(baseDark, modalImg) {
			t.Fatalf("opening Modal Test did not change rendered image")
		}
		w.showModal = false

		w.openConfirm(ToneDanger, "Purge Local Cache?", "Confirm test message.", "Purge")
		confirmImg := RenderToImage(1120, 740, w.render)
		if !imagesDiffer(baseDark, confirmImg) {
			t.Fatalf("opening ConfirmDialog did not change rendered image")
		}
		w.showConfirm = false

		w.openAlert(ToneAccent, "Alert Test", "Alert test message.")
		alertImg := RenderToImage(1120, 740, w.render)
		if !imagesDiffer(baseDark, alertImg) {
			t.Fatalf("opening AlertDialog did not change rendered image")
		}
		w.showAlert = false

		// Verify nested ScrollIntoView jump on 2D Scroll tab settles cleanly.
		selectTabByName(w, "scroll")
		w.pendingBoardReveal = "nested-18"
		scrollImg := RenderToImage(1120, 740, w.render)
		if !imageHasContrast(scrollImg) {
			t.Fatalf("2D Scroll tab after ScrollIntoView rendered blank")
		}
		if w.pendingBoardReveal != "" {
			t.Fatalf("pendingBoardReveal was not consumed during 2D Scroll render")
		}

		// Verify Controls tab paused-animations mode & Layout Lab fixed-width mode settle cleanly.
		selectTabByName(w, "controls")
		w.ctrlAnimateBusy = false
		if !imageHasContrast(RenderToImage(1120, 740, w.render)) {
			t.Fatalf("Controls tab with animations paused rendered blank")
		}

		selectTabByName(w, "layout")
		w.layoutAutoFill = false
		w.layoutWidth = 640
		if !imageHasContrast(RenderToImage(1120, 740, w.render)) {
			t.Fatalf("Layout Lab at fixed width 640 rendered blank")
		}
	})

	if strings.Contains(stderrOut, "layout warning:") {
		t.Fatalf("unexpected shirei layout warning(s) emitted:\n%s", stderrOut)
	}
}

func TestWorkbenchDroppedFilesStatus(t *testing.T) {
	w := newWorkbenchState()
	u := NewUI()
	u.Host.WindowSize = Vec2{1120, 740}
	u.Host.WindowScale = 1
	u.Host.HeadlessRender = true
	defer EnterUI(u)()

	u.Host.FrameInput.DroppedFiles = []string{"/tmp/example-trace.json", "/tmp/report.csv"}
	RunFrameFnLocked(w.render)

	if len(w.lastDroppedFiles) != 2 || w.lastDroppedFiles[0] != "/tmp/example-trace.json" {
		t.Fatalf("lastDroppedFiles = %v, want 2 dropped paths", w.lastDroppedFiles)
	}
	if !strings.Contains(w.statusText, "/tmp/example-trace.json") {
		t.Fatalf("statusText = %q, expected dropped file path", w.statusText)
	}
}
