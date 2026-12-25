package widgets

import (
	"fmt"
	"math"

	. "go.hasen.dev/shirei"
)

// SplitPaneAttrs configures SplitPaneExt and SplitPaneStyled.
type SplitPaneAttrs struct {
	Vertical     bool // false = left | right (CursorEWResize); true = top / bottom (CursorNSResize)
	DefaultRatio f32  // initial & double-click reset ratio in [0, 1]; zero → 0.5
	MinFirst     f32  // minimum size of first pane in logical px
	MinSecond    f32  // minimum size of second pane in logical px
	SashSize     f32  // interactive drag hit thickness in logical px; zero → 8
	DividerSize  f32  // visible seam gap between panes in logical px; zero → 1
	Width        f32  // optional fixed outer width; zero → Expand/Grow(1) from parent
	Height       f32  // optional fixed outer height; zero → Expand/Grow(1) from parent
	Accent       Vec4 // optional sash hover/active/focus accent override
}

// SplitPaneStyle supplies literal colors for the divider seam, interactive sash
// highlight, optional grip, and keyboard focus bar.
type SplitPaneStyle struct {
	Divider    Vec4
	SashHover  Vec4
	SashActive Vec4
	Grip       Vec4
	FocusRing  Vec4
}

// SplitPaneStyleForScheme resolves SplitPane paint from an explicit ColorScheme.
func SplitPaneStyleForScheme(s ColorScheme) SplitPaneStyle {
	divider := s.Divider
	if divider == (Vec4{}) {
		divider = s.Surfaces.Panel.Border
	}
	hover := s.Table.ResizeHandle
	if hover == (Vec4{}) && s.FocusRing[3] > 0 {
		hover = Vec4{s.FocusRing[0], s.FocusRing[1], s.FocusRing[2], 0.45}
	}
	active := s.FocusRing
	if active == (Vec4{}) {
		active = s.Tones.Accent.Solid
	}
	grip := s.MutedText
	if grip[3] > 0 {
		grip[3] *= 0.45
	}
	return SplitPaneStyle{
		Divider:    divider,
		SashHover:  hover,
		SashActive: active,
		Grip:       grip,
		FocusRing:  s.FocusRing,
	}
}

// SplitPane renders a horizontal two-pane resizable split container filling its
// parent. If ratio is nil, SplitPane retains its split ratio internally.
func SplitPane(ratio *float32, first, second func()) {
	SplitPaneExt(ratio, SplitPaneAttrs{}, first, second)
}

// SplitPaneExt renders a resizable split container with explicit attributes
// resolved against CurrentColorScheme.
func SplitPaneExt(ratio *float32, attrs SplitPaneAttrs, first, second func()) {
	style := SplitPaneStyleForScheme(CurrentColorScheme)
	if attrs.Accent != (Vec4{}) {
		style.SashHover = Vec4{attrs.Accent[0], attrs.Accent[1], attrs.Accent[2], 0.55}
		style.SashActive = attrs.Accent
		style.FocusRing = attrs.Accent
	}
	SplitPaneStyled(ratio, attrs, style, first, second)
}

type splitDragState struct {
	touchId       uint32
	startMouse    f32
	startFirstLen f32
}

// SplitPaneStyled renders a resizable split container using only literal
// supplied colors. Accent in attrs is ignored.
func SplitPaneStyled(ratio *float32, attrs SplitPaneAttrs, style SplitPaneStyle, first, second func()) {
	defaultRatio := attrs.DefaultRatio
	if defaultRatio <= 0 {
		defaultRatio = 0.5
	}
	if defaultRatio > 1 {
		defaultRatio = 1
	}

	parentAttrs := GetAttrs()
	parentRow := parentAttrs.Row
	outer := Attrs(RowF(!attrs.Vertical), Extrinsic, Clip, NoAnimate)
	if attrs.Width > 0 {
		outer = AttrsWith(outer, FixWidth(attrs.Width))
	} else if parentRow {
		outer = AttrsWith(outer, Grow(1))
	} else {
		outer = AttrsWith(outer, Expand)
	}
	if attrs.Height > 0 {
		outer = AttrsWith(outer, FixHeight(attrs.Height))
	} else if !parentRow {
		outer = AttrsWith(outer, Grow(1))
	} else {
		outer = AttrsWith(outer, Expand)
	}

	Container(outer, func() {
		effectiveRatio := ratio
		if effectiveRatio == nil {
			effectiveRatio = UseWithDefault[f32]("split-ratio", defaultRatio)
		}

		avail := GetAvailableSize()
		if attrs.Width > 0 {
			avail[0] = attrs.Width
		} else if !parentRow && parentAttrs.MinSize[0] > 0 && parentAttrs.MinSize[0] == parentAttrs.MaxSize[0] {
			avail[0] = max(f32(0), parentAttrs.MinSize[0]-parentAttrs.Padding[PAD_LEFT]-parentAttrs.Padding[PAD_RIGHT])
		}
		if attrs.Height > 0 {
			avail[1] = attrs.Height
		} else if parentRow && parentAttrs.MinSize[1] > 0 && parentAttrs.MinSize[1] == parentAttrs.MaxSize[1] {
			avail[1] = max(f32(0), parentAttrs.MinSize[1]-parentAttrs.Padding[PAD_TOP]-parentAttrs.Padding[PAD_BOTTOM])
		}

		mainAxis, crossAxis := MainCrossAxes(!attrs.Vertical)
		dividerSize := attrs.DividerSize
		if dividerSize <= 0 {
			dividerSize = 1
		}
		if avail[mainAxis] > 0 && dividerSize > avail[mainAxis] {
			dividerSize = avail[mainAxis]
		} else if avail[mainAxis] <= 0 {
			dividerSize = 0
		}
		usable := max(f32(0), avail[mainAxis]-dividerSize)

		minFirst := max(f32(0), attrs.MinFirst)
		minSecond := max(f32(0), attrs.MinSecond)

		// Compute clamped pane lengths passively without mutating *effectiveRatio,
		// so temporarily shrinking a window below MinFirst+MinSecond preserves the
		// user's preferred ratio when the window expands again.
		r := max(f32(0), min(*effectiveRatio, f32(1)))
		var minLen, maxLen, firstLen, secondLen f32
		if usable > 0 {
			if minFirst+minSecond > usable {
				firstLen = usable * (minFirst / (minFirst + minSecond))
				minLen = firstLen
				maxLen = firstLen
			} else {
				minLen = minFirst
				maxLen = usable - minSecond
				firstLen = max(minLen, min(r*usable, maxLen))
			}
			secondLen = usable - firstLen
		}

		var pane1Size, pane2Size, divSize Vec2
		pane1Size[mainAxis] = firstLen
		pane1Size[crossAxis] = avail[crossAxis]
		pane2Size[mainAxis] = secondLen
		pane2Size[crossAxis] = avail[crossAxis]
		divSize[mainAxis] = dividerSize
		divSize[crossAxis] = avail[crossAxis]

		ContainerWithKey("pane1", Attrs(FixSizeVec(pane1Size), Extrinsic, Clip, NoAnimate), func() {
			if first != nil {
				first()
			}
		})

		if dividerSize >= 4 && style.Grip[3] > 0 {
			Container(Attrs(FixSizeVec(divSize), Center, BackgroundVec(style.Divider), NoAnimate), func() {
				var gripSize Vec2
				gripSize[mainAxis] = min(f32(2), max(f32(1), dividerSize-2))
				gripSize[crossAxis] = min(f32(24), max(f32(0), avail[crossAxis]-8))
				if gripSize[crossAxis] > 0 {
					Element(Attrs(FixSizeVec(gripSize), Corners(gripSize[mainAxis]*0.5), BackgroundVec(style.Grip), NoAnimate))
				}
			})
		} else {
			Element(Attrs(FixSizeVec(divSize), BackgroundVec(style.Divider), NoAnimate))
		}

		sashSize := attrs.SashSize
		if sashSize <= 0 {
			sashSize = 8
		}
		sashSize = max(sashSize, dividerSize)
		if avail[mainAxis] > 0 && sashSize > avail[mainAxis] {
			sashSize = avail[mainAxis]
		}
		seamCenter := firstLen + dividerSize*0.5
		sashOffset := max(f32(0), min(seamCenter-sashSize*0.5, max(f32(0), avail[mainAxis]-sashSize)))
		var sashFloat, sashBox Vec2
		sashFloat[mainAxis] = sashOffset
		sashBox[mainAxis] = sashSize
		sashBox[crossAxis] = avail[crossAxis]

		cursor := CursorEWResize
		if attrs.Vertical {
			cursor = CursorNSResize
		}

		ContainerWithKey("sash", Attrs(FloatVec(sashFloat), FixSizeVec(sashBox), InFront, Focusable, Cursor(cursor), Center, NoAnimate), func() {
			drag := Use[splitDragState]("split-drag")
			FocusOnClick()

			minRatio, maxRatio := f32(0), f32(1)
			displayRatio := r
			if usable > 0 {
				minRatio = minLen / usable
				maxRatio = maxLen / usable
				displayRatio = firstLen / usable
			}

			applyLen := func(targetLen f32) {
				if usable <= 0 {
					return
				}
				clamped := max(minLen, min(targetLen, maxLen))
				nextRatio := clamped / usable
				if nextRatio != *effectiveRatio {
					*effectiveRatio = nextRatio
					RequestStabilize()
				}
			}

			applyRatio := func(targetRatio f32) {
				if usable <= 0 {
					clamped := max(f32(0), min(targetRatio, f32(1)))
					if clamped != *effectiveRatio {
						*effectiveRatio = clamped
						RequestStabilize()
					}
					return
				}
				clamped := max(minRatio, min(targetRatio, maxRatio))
				if clamped != *effectiveRatio {
					*effectiveRatio = clamped
					RequestStabilize()
				}
			}

			action, requested := ProcessAccessAction(AccessFocus|AccessIncrement|AccessDecrement|AccessSetValue, false)
			if requested {
				switch action.Kind {
				case AccessIncrement:
					applyRatio(displayRatio + 0.02)
				case AccessDecrement:
					applyRatio(displayRatio - 0.02)
				case AccessSetValue:
					if !math.IsNaN(float64(action.Value)) && !math.IsInf(float64(action.Value), 0) {
						applyRatio(action.Value)
					}
				}
			}

			NextAccessRole("slider")
			NextAccessValue(fmt.Sprintf("%.0f%%", displayRatio*100))
			NextAccessRange(displayRatio, minRatio, maxRatio, 0.02)
			AssignAccess()

			var active bool

			// Touch drag (latched contact continues even if finger leaves sash).
			if drag.touchId != 0 {
				if ti, ok := TouchById(drag.touchId); ok {
					active = true
					applyLen(drag.startFirstLen + (ti.Pos[mainAxis] - drag.startMouse))
				} else {
					drag.touchId = 0
				}
			}
			if drag.touchId == 0 && IsTouched() {
				ids := TouchingIds(nil)
				if len(ids) > 0 {
					if ti, ok := TouchById(ids[0]); ok {
						drag.touchId = ids[0]
						drag.startMouse = ti.Pos[mainAxis]
						drag.startFirstLen = firstLen
						active = true
					}
				}
			}

			// Mouse double-click reset & drag-locked PressAction.
			if drag.touchId == 0 && !GetInputState().MouseFromTouch {
				in := GetInputState()
				if IsDoubleClicked() && in.MouseButton == MousePrimary && in.Modifiers == 0 {
					applyRatio(defaultRatio)
				} else if in.MouseButton == MousePrimary || IsActive() {
					wasActive := IsActive()
					PressAction()
					nowActive := IsActive()
					if !wasActive && nowActive {
						drag.startMouse = in.MousePoint[mainAxis]
						drag.startFirstLen = firstLen
					}
					if nowActive {
						active = true
						applyLen(drag.startFirstLen + (in.MousePoint[mainAxis] - drag.startMouse))
					}
				}
			}

			// Keyboard nudging when sash holds focus.
			if HasFocus() {
				fi := GetFrameInput()
				step := f32(16)
				if GetInputState().Modifiers&ModShift != 0 {
					step = 4
				}
				handled := false
				targetLen := firstLen
				if !attrs.Vertical {
					switch fi.Key {
					case KeyLeft:
						targetLen = firstLen - step
						handled = true
					case KeyRight:
						targetLen = firstLen + step
						handled = true
					case KeyHome:
						targetLen = minLen
						handled = true
					case KeyEnd:
						targetLen = maxLen
						handled = true
					}
				} else {
					switch fi.Key {
					case KeyUp:
						targetLen = firstLen - step
						handled = true
					case KeyDown:
						targetLen = firstLen + step
						handled = true
					case KeyHome:
						targetLen = minLen
						handled = true
					case KeyEnd:
						targetLen = maxLen
						handled = true
					}
				}
				if handled {
					ShowFocusIndicator()
					fi.Key = KeyCodeNone
					applyLen(targetLen)
				}
			}

			var barColor Vec4
			switch {
			case active:
				barColor = style.SashActive
			case HasVisibleFocus():
				barColor = style.FocusRing
			case IsHovered():
				barColor = style.SashHover
			}
			if barColor[3] > 0 {
				var barSize Vec2
				barSize[mainAxis] = min(sashSize, max(f32(3), dividerSize))
				barSize[crossAxis] = avail[crossAxis]
				Element(Attrs(FixSizeVec(barSize), BackgroundVec(barColor), NoAnimate, ClickThrough))
			}
		})

		ContainerWithKey("pane2", Attrs(FixSizeVec(pane2Size), Extrinsic, Clip, NoAnimate), func() {
			if second != nil {
				second()
			}
		})
	})
}
