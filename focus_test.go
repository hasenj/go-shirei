package shirei

import "testing"

func TestFocusIndicatorRequests(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()
	var first, second ContainerId
	var visibleInside bool
	var request func()
	var deferredFocus bool
	view := func() {
		if request != nil {
			request()
			request = nil
		}
		first = Container(Attrs(Focusable, FixSize(40, 30)), func() {
			FocusOnClick()
			if deferredFocus {
				Focus()
				deferredFocus = false
			}
			visibleInside = HasVisibleFocus()
		})
		second = Container(Attrs(Focusable, FixSize(40, 30)), func() {
			FocusOnClick()
		})
	}
	for range 3 {
		focusTestFrame(view)
	}
	check := func(id ContainerId, visible bool) {
		t.Helper()
		focusTestFrame(view)
		if !IdHasFocus(id) || IdHasVisibleFocus(id) != visible {
			t.Fatalf("focus=%v visible=%v, want focused with visible=%v", IdHasFocus(id), IdHasVisibleFocus(id), visible)
		}
		if visibleInside != IdHasVisibleFocus(first) {
			t.Fatal("current-container and ID visibility queries disagree")
		}
	}
	request = func() { FocusImmediateOn(first) }
	check(first, false)
	focusTestTab(view, false)
	check(second, true)
	focusTestTab(view, true)
	check(first, true)

	// Clicking the same focused control suppresses the cue without blurring it.
	ui.Host.Input.MousePoint = Vec2{10, 10}
	ui.Host.FrameInput.Mouse = MouseClick
	check(first, false)
	ui.Host.FrameInput.Mouse = MouseRelease
	check(first, false)
	ui.Host.FrameInput.Key = KeyA
	check(first, false) // unrelated keys do not decide how focus is presented
	ShowFocusIndicator()
	check(first, true)
	ui.Host.FrameInput.Motion = Vec2{10, 0}
	ui.Host.FrameInput.Scroll = Vec2{0, 5}
	check(first, true)

	request = func() { FocusImmediateOn(second) }
	check(second, false)
	request = func() {
		FocusImmediateOn(first)
		ShowFocusIndicator()
	}
	check(first, true)
	request = func() { FocusImmediateOn(first) }
	check(first, false) // every explicit request clears the flag, even for this target
	TabFrom(first)
	check(second, true)
	deferredFocus = true
	focusTestFrame(view)
	check(first, false)
	ResetInputSession()
	if ui.focusVisible {
		t.Fatal("focus visibility leaks into a fresh input session")
	}
}

func TestRunFrameTabWithNoFocusableControls(t *testing.T) {
	tests := []struct {
		name      string
		modifiers Modifiers
	}{
		{name: "Tab"},
		{name: "Shift+Tab", modifiers: ModShift},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ResetInputSession()
			RunFrameFn(func() {}) // establish an empty previous frame

			ui.Host.Input.Modifiers = tt.modifiers
			ui.Host.FrameInput.Key = KeyTab
			RunFrameFn(func() {})

			if ui.nextFocused != nil {
				t.Fatal("Tab with no focusable controls scheduled focus")
			}
		})
	}
}

func focusTestFrame(view FrameFn) {
	ui.Host.WindowSize = Vec2{400, 300}
	RunFrameFn(view)
}

func focusTestTab(view FrameFn, shift bool) {
	if shift {
		ui.Host.Input.Modifiers = ModShift
	}
	ui.Host.FrameInput.Key = KeyTab
	focusTestFrame(view)
	ui.Host.Input.Modifiers = 0
}

func TestTabCyclesFocusableInSourceOrder(t *testing.T) {
	ResetInputSession()
	var a, b, c ContainerId
	view := func() {
		a = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		b = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		c = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
	}
	focusTestFrame(view)

	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(a) {
		t.Fatal("Tab from nothing should land on the first focusable")
	}

	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(b) {
		t.Fatal("Tab should move to the second focusable")
	}

	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(c) {
		t.Fatal("Tab should move to the third focusable")
	}

	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(a) {
		t.Fatal("Tab should wrap to the first focusable")
	}

	focusTestTab(view, true)
	focusTestFrame(view)
	if !IdHasFocus(c) {
		t.Fatal("Shift+Tab should wrap to the last focusable")
	}
}

func TestTabOrderIgnoresZ(t *testing.T) {
	ResetInputSession()
	var first, second ContainerId
	view := func() {
		first = Container(Attrs(Focusable, InFront, FixSize(10, 10)), func() {})
		second = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
	}
	focusTestFrame(view)
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(first) {
		t.Fatal("Tab order follows source order, not InFront paint order")
	}
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(second) {
		t.Fatal("second source-order sibling should be next, even if first paints in front")
	}
}

func TestModalTrapExcludesBackground(t *testing.T) {
	ResetInputSession()
	var bg, inner ContainerId
	open := true
	view := func() {
		bg = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
		if open {
			Modal(200, func() { open = false }, func() {
				inner = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
			})
		}
	}

	focusTestFrame(view) // trap mounts, steals, first-stop schedules inner
	focusTestFrame(view) // first-stop lands
	if IdHasFocus(bg) {
		t.Fatal("background must not keep focus while the modal is open")
	}
	if !IdHasFocus(inner) {
		t.Fatal("newly mounted modal should move focus to its first focusable")
	}

	focusTestTab(view, false)
	focusTestFrame(view)
	if IdHasFocus(bg) {
		t.Fatal("Tab must not leave the modal trap for the background")
	}
	if !IdHasFocus(inner) {
		t.Fatal("sole trap focusable should keep focus across Tab")
	}

	open = false
	focusTestFrame(view)
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(bg) {
		t.Fatal("after dismiss, Tab should reach the background control")
	}
}

func TestTabAfterSplicesSubtreeAfterTarget(t *testing.T) {
	ResetInputSession()
	var a, b, c, d ContainerId
	view := func() {
		a = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		b = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		Container(Attrs(TabAfter(a), Gap(2)), func() {
			c = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
			d = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		})
	}
	focusTestFrame(view)

	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(a) {
		t.Fatal("Tab from nothing should land on a")
	}
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(c) {
		t.Fatal("TabAfter(a) should put c immediately after a, not b")
	}
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(d) {
		t.Fatal("Tab should continue through the TabAfter subtree")
	}
	focusTestTab(view, false)
	focusTestFrame(view)
	if !IdHasFocus(b) {
		t.Fatal("after the TabAfter run, Tab should reach b")
	}
}

func TestTabAfterFirstStopOnMount(t *testing.T) {
	ResetInputSession()
	var trigger, inner, page ContainerId
	open := false
	view := func() {
		trigger = Container(Attrs(Focusable, FixSize(10, 10)), func() {
			if FirstRender() {
				Focus()
			}
		})
		page = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
		if open {
			Container(Attrs(TabAfter(trigger)), func() {
				inner = Container(Attrs(Focusable, FixSize(10, 10)), func() {})
			})
		}
	}
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(trigger) {
		t.Fatal("setup: trigger should have focus")
	}
	open = true
	focusTestFrame(view) // TabAfter mounts, first-stop schedules inner
	focusTestFrame(view)
	if !IdHasFocus(inner) {
		t.Fatal("newly mounted TabAfter subtree should take focus from the trigger")
	}
	if IdHasFocus(page) {
		t.Fatal("first-stop should not land on the page control")
	}
}

func TestTabAfterInheritsFocusTrap(t *testing.T) {
	ResetInputSession()
	var bg, trigger, inner ContainerId
	open := true
	panel := false
	view := func() {
		bg = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
		if open {
			Modal(200, func() { open = false }, func() {
				trigger = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
				if panel {
					Popup(func() {
						Container(Attrs(TabAfter(trigger)), func() {
							inner = Container(Attrs(Focusable, FixSize(20, 20)), func() {})
						})
					})
				}
			})
		}
	}
	focusTestFrame(view)
	focusTestFrame(view)
	if IdHasFocus(bg) {
		t.Fatal("setup: modal should trap focus")
	}
	panel = true
	focusTestFrame(view)
	focusTestFrame(view)
	if inner == nil {
		t.Fatal("setup: panel inner was not built")
	}
	if !IdHasFocus(inner) && !IdHasFocus(trigger) {
		t.Fatal("panel inner must be allowed in the modal trap (TabAfter inherits trap owner)")
	}
	// From trigger, Tab should reach inner, not wrap to trigger-only or leak to bg.
	if IdHasFocus(trigger) {
		focusTestTab(view, false)
		focusTestFrame(view)
	}
	if IdHasFocus(bg) {
		t.Fatal("Tab must not leak to the background through a TabAfter popup")
	}
	if !IdHasFocus(inner) && !IdHasFocus(trigger) {
		t.Fatal("focus should stay on trigger or inner, not leave the trap")
	}
}

func TestIdHasFocusWithin(t *testing.T) {
	ResetInputSession()
	var root, child ContainerId
	view := func() {
		root = Container(Attrs(Pad(4)), func() {
			child = Container(Attrs(Focusable, FixSize(10, 10)), func() {
				if FirstRender() {
					Focus()
				}
			})
		})
	}
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(child) {
		t.Fatal("setup: child should have focus")
	}
	if !IdHasFocusWithin(root) {
		t.Fatal("IdHasFocusWithin(root) when a descendant is focused")
	}
	if !IdHasFocusWithin(child) {
		t.Fatal("IdHasFocusWithin includes the node itself")
	}
}

func TestModalFocusTrapRestoresFocusAndVisibility(t *testing.T) {
	ResetInputSession()
	defer ResetInputSession()

	var bg1, bg2, innerA, innerB ContainerId
	bg1Enabled := true
	bg1Mounted := true
	openA := false
	openB := false
	var onFrame func()

	view := func() {
		if onFrame != nil {
			fn := onFrame
			onFrame = nil
			fn()
		}
		if bg1Mounted {
			a := Attrs(FixSize(40, 24))
			if bg1Enabled {
				a = AttrsWith(a, Focusable)
			}
			bg1 = ContainerWithKey("bg1", a, func() {
				NextAccessName("bg1")
				AssignAccess()
				if bg1Enabled {
					FocusOnClick()
				}
			})
		}
		bg2 = ContainerWithKey("bg2", Attrs(Focusable, FixSize(40, 24)), func() {
			NextAccessName("bg2")
			AssignAccess()
			FocusOnClick()
		})
		if openA {
			Modal(240, func() { openA = false }, func() {
				innerA = ContainerWithKey("innerA", Attrs(Focusable, FixSize(40, 24)), func() {})
				if openB {
					Modal(180, func() { openB = false }, func() {
						innerB = ContainerWithKey("innerB", Attrs(Focusable, FixSize(40, 24)), func() {})
					})
				}
			})
		}
	}

	focusTestFrame(view)

	// 1. Mouse-focused background control (focusVisible == false) restores cleanly.
	ui.Host.Input.MousePoint = Vec2{10, 10}
	ui.Host.FrameInput.Mouse = MouseClick
	focusTestFrame(view)
	ui.Host.FrameInput.Mouse = MouseRelease
	focusTestFrame(view)
	if !IdHasFocus(bg1) || IdHasVisibleFocus(bg1) {
		t.Fatalf("setup mouse focus: focused=%v visible=%v, want true/false", IdHasFocus(bg1), IdHasVisibleFocus(bg1))
	}

	openA = true
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(innerA) {
		t.Fatal("ModalA should move focus to innerA")
	}

	openA = false
	out := RunFrameFn(view)
	if !IdHasFocus(bg1) || IdHasVisibleFocus(bg1) {
		t.Fatalf("after ModalA unmount (mouse-opened): focused=%v visible=%v, want true/false", IdHasFocus(bg1), IdHasVisibleFocus(bg1))
	}
	foundFocused := false
	for _, n := range out.Access {
		if n.Name == "bg1" && n.KeyboardFocused {
			foundFocused = true
		}
	}
	if !foundFocused {
		t.Fatal("AccessNode.KeyboardFocused should reflect restored focus immediately on unmount frame")
	}

	// 2. Keyboard-focused background control (focusVisible == true) restores focusVisible == true,
	//    and nested modals (ModalA -> ModalB) pop one level at a time.
	focusTestTab(view, false) // moves to bg2 with focusVisible == true
	focusTestFrame(view)
	if !IdHasFocus(bg2) || !IdHasVisibleFocus(bg2) {
		t.Fatalf("setup kb focus on bg2: focused=%v visible=%v, want true/true", IdHasFocus(bg2), IdHasVisibleFocus(bg2))
	}

	openA = true
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(innerA) {
		t.Fatal("ModalA should focus innerA")
	}
	openB = true
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(innerB) {
		t.Fatal("nested ModalB should focus innerB")
	}

	// Close only ModalB -> focus restores to innerA inside ModalA.
	openB = false
	focusTestFrame(view)
	if !IdHasFocus(innerA) {
		t.Fatal("closing nested ModalB must restore focus to ModalA's innerA")
	}

	// Re-open ModalB, then close BOTH ModalB and ModalA on the same frame -> restores bg2 with focusVisible == true.
	openB = true
	focusTestFrame(view)
	focusTestFrame(view)
	if !IdHasFocus(innerB) {
		t.Fatal("re-opened ModalB should focus innerB")
	}
	openB = false
	openA = false
	focusTestFrame(view)
	if !IdHasFocus(bg2) || !IdHasVisibleFocus(bg2) {
		t.Fatalf("closing both nested modals must restore bg2 with visible focus: focused=%v visible=%v", IdHasFocus(bg2), IdHasVisibleFocus(bg2))
	}

	// 3. Explicit focus override during dismiss is NOT clobbered.
	openA = true
	focusTestFrame(view)
	focusTestFrame(view)
	openA = false
	onFrame = func() { FocusImmediateOn(bg1) }
	focusTestFrame(view)
	if !IdHasFocus(bg1) {
		t.Fatal("explicit FocusImmediateOn during dismiss should win over restored bg2")
	}

	// 4. Disabled or unmounted prior control does NOT regain focus.
	openA = true
	focusTestFrame(view)
	focusTestFrame(view)
	bg1Enabled = false
	openA = false
	focusTestFrame(view)
	if IdHasFocus(bg1) || FocusedId() != nil {
		t.Fatalf("disabled prior control must not regain focus: bg1Focused=%v focused=%v", IdHasFocus(bg1), FocusedId())
	}

	bg1Enabled = true
	focusTestFrame(view)
	onFrame = func() { FocusImmediateOn(bg1) }
	focusTestFrame(view)
	openA = true
	focusTestFrame(view)
	focusTestFrame(view)
	bg1Mounted = false
	openA = false
	focusTestFrame(view)
	if FocusedId() != nil {
		t.Fatalf("unmounted prior control must not regain focus: focused=%v", FocusedId())
	}
}
