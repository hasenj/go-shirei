package widgets

import . "go.hasen.dev/shirei"

// TreeSelection reuses TableSelection for single- and multi-row tree selection.
type TreeSelection = TableSelection

// TreeNodeInfo describes one flattened visible row passed to TreeAttrs.OnNode.
type TreeNodeInfo struct {
	Depth       int
	HasChildren bool
	Expanded    bool
	Selected    bool
}

// TreeAttrs configures TreeViewExt and TreeViewStyled.
type TreeAttrs[T any] struct {
	RowHeight  f32  // 0 -> comfort(24)
	Indent     f32  // per-depth indent in logical px; 0 -> comfort(16)
	ShowGuides bool // draw 1px vertical indent guide lines at ancestor levels

	// Expanded, when non-nil, stores caller-owned expansion state keyed by
	// nodeKey(node) (true = expanded). Lazy-allocated if *Expanded == nil.
	// When nil, TreeView retains expansion state internally via Use.
	Expanded *map[any]bool

	// HasChildren optionally reports whether node is expandable without calling
	// children(node) while collapsed (enables lazy-loaded trees). When nil,
	// len(children(node)) > 0 is used.
	HasChildren func(node T) bool

	// OnExpand runs after a branch is expanded or collapsed via chevron click or
	// Left/Right keys (ideal for lazy-loading children on demand).
	OnExpand func(node T, expanded bool)

	// OnNode, when set, runs inside each visible row container before indent,
	// chevron, and cell — strictly child-free for ModAttrs, ContextMenu,
	// Tooltip, or AssignAccess overrides.
	OnNode func(index int, node T, info TreeNodeInfo)

	// Selection enables caller-controlled single or multi-selection. When nil,
	// TreeView uses an internal single-select TreeSelection so click & keyboard
	// navigation work out of the box.
	Selection     *TreeSelection
	ScrollOffset  *f32
	ScrollOffsetX *f32
	ContentWidth  f32 // >0 enables 2D horizontal scrolling via VirtualListView
}

// TreeViewStyle supplies literal surface, selection, guide, chevron, focus,
// and scrollbar colors for TreeViewStyled.
type TreeViewStyle struct {
	Surface   SurfaceColors // background, default text, optional border
	Selected  SurfaceColors // selected row background & text
	Hovered   Vec4          // row hover fill
	Guide     Vec4          // vertical indent guide hairline
	Chevron   Vec4          // disclosure icon color (zero -> Surface.Text @ 0.65 alpha)
	FocusRing Vec4
	ScrollBar ScrollBarStyle
}

// TreeViewStyleForScheme derives TreeViewStyle from an explicit ColorScheme.
func TreeViewStyleForScheme(s ColorScheme) TreeViewStyle {
	guide := s.Divider
	if guide == (Vec4{}) {
		guide = s.Surfaces.Panel.Border
	}
	chevron := s.MutedText
	if chevron == (Vec4{}) {
		chevron = s.Table.Body.Text
	}
	return TreeViewStyle{
		Surface:   s.Table.Body,
		Selected:  s.Table.Selected,
		Hovered:   s.Table.Hovered,
		Guide:     guide,
		Chevron:   chevron,
		FocusRing: s.FocusRing,
		ScrollBar: s.ScrollBar,
	}
}

type treeFlatRow[T any] struct {
	node        T
	key         any
	depth       int
	parentIdx   int // index in flat slice; -1 for root nodes
	hasChildren bool
	expanded    bool
}

type treeRuntimeState[T any] struct {
	flat          []treeFlatRow[T]
	visiting      map[any]bool
	lastActiveIdx int
	lastAnchorIdx int
	inputEpoch    int64
	scrollOwner   *f32
	scrollXOwn    *f32
}

const treeMaxDepth = 256

// TreeView renders a virtualized hierarchical tree view with single-select,
// internal expansion state, and keyboard navigation using CurrentColorScheme.
func TreeView[T any](key any, roots []T, children func(T) []T, nodeKey func(T) any, cell func(T)) {
	TreeViewExt(key, TreeAttrs[T]{}, roots, children, nodeKey, cell)
}

// TreeViewExt renders a virtualized tree view with explicit attributes resolved
// against CurrentColorScheme. Returns (node, true) on frames where Enter, Space,
// or primary double-click activates the active node.
func TreeViewExt[T any](key any, attrs TreeAttrs[T], roots []T, children func(T) []T, nodeKey func(T) any, cell func(T)) (activated T, ok bool) {
	return treeViewImpl(key, attrs, roots, children, nodeKey, cell, TreeViewStyleForScheme(CurrentColorScheme), ScrollBars)
}

// TreeViewStyled renders a virtualized tree view with literal supplied colors
// (never reads CurrentColorScheme). Returns (node, true) on activation frames.
func TreeViewStyled[T any](key any, attrs TreeAttrs[T], roots []T, children func(T) []T, nodeKey func(T) any, cell func(T), style TreeViewStyle) (activated T, ok bool) {
	return treeViewImpl(key, attrs, roots, children, nodeKey, cell, style, scrollBarWithStyle(style.ScrollBar))
}

func treeSetExpanded(expMap *map[any]bool, key any, expanded bool) {
	if expanded {
		if *expMap == nil {
			*expMap = make(map[any]bool)
		}
		(*expMap)[key] = true
	} else if *expMap != nil {
		delete(*expMap, key)
	}
}

func treeViewImpl[T any](key any, attrs TreeAttrs[T], roots []T, children func(T) []T, nodeKey func(T) any, cell func(T), style TreeViewStyle, scrollBar ScrollBarFn) (activatedNode T, activatedOk bool) {
	rootAttrs := Attrs(Viewport, BackgroundVec(style.Surface.Background), AmendTextStyle(TextColorVec(style.Surface.Text)))
	if style.Surface.Border[3] > 0 {
		rootAttrs = AttrsWith(rootAttrs, BorderWidth(1), BorderColorVec(style.Surface.Border))
	}

	ContainerWithKey(key, rootAttrs, func() {
		rt := UseWithInit[treeRuntimeState[T]]("tree-state", func() *treeRuntimeState[T] {
			return &treeRuntimeState[T]{
				lastActiveIdx: -1,
				lastAnchorIdx: -1,
			}
		})
		bodyKey := any(rt)

		expMap := attrs.Expanded
		if expMap == nil {
			expMap = Use[map[any]bool]("tree-expanded")
		}

		sel := attrs.Selection
		if sel == nil {
			sel = Use[TreeSelection]("tree-selection")
		}

		if epoch := InputEpoch(); rt.inputEpoch != epoch {
			rt.inputEpoch = epoch
			sel.Changed = false
			sel.Activated = false
		}

		// Depth-first flattening into reusable slice with active-ancestor cycle guard.
		rt.flat = rt.flat[:0]
		if rt.visiting == nil {
			rt.visiting = make(map[any]bool)
		} else {
			clear(rt.visiting)
		}
		var walk func(nodes []T, depth, parentIdx int)
		walk = func(nodes []T, depth, parentIdx int) {
			for i := range nodes {
				node := nodes[i]
				var rk any
				if nodeKey != nil {
					rk = nodeKey(node)
				}
				if rk != nil && rt.visiting[rk] {
					continue
				}
				isExp := *expMap != nil && (*expMap)[rk]
				var kids []T
				var hasKids bool
				if attrs.HasChildren != nil {
					hasKids = attrs.HasChildren(node)
					if hasKids && isExp && children != nil {
						kids = children(node)
					}
				} else if children != nil {
					kids = children(node)
					hasKids = len(kids) > 0
				}
				expanded := hasKids && isExp
				myIdx := len(rt.flat)
				rt.flat = append(rt.flat, treeFlatRow[T]{
					node:        node,
					key:         rk,
					depth:       depth,
					parentIdx:   parentIdx,
					hasChildren: hasKids,
					expanded:    expanded,
				})
				if expanded && depth < treeMaxDepth && len(kids) > 0 {
					if rk != nil {
						rt.visiting[rk] = true
					}
					walk(kids, depth+1, myIdx)
					if rk != nil {
						delete(rt.visiting, rk)
					}
				}
			}
		}
		walk(roots, 0, -1)

		rowH := attrs.RowHeight
		if rowH <= 0 {
			rowH = comfort(24)
		}
		if rowH < 1 {
			rowH = 1
		}
		indent := attrs.Indent
		if indent <= 0 {
			indent = comfort(16)
		}
		chevronW := comfort(18)
		const padL f32 = 6
		const padR f32 = 6

		itemId := func(i int) any { return rt.flat[i].key }
		itemHeight := func(i int, width f32) f32 { return rowH }

		var bodyId ContainerId
		var bodyVisibleFocus bool

		onViewport := func() {
			bodyId = CurrentId()
			ModAttrs(Focusable)
			ProcessAccessAction(AccessFocus, false)
			// Inherit any caller-set NextAccessName/Label set before TreeView.
			NextAccessRole("tree")
			AssignAccess()

			if IsHoveredDirectly() && GetFrameInput().Mouse.Has(MouseClick) && GetInputState().MouseButton == MousePrimary {
				FocusImmediateOn(bodyId)
			}

			bodyVisibleFocus = HasVisibleFocus()

			if HasFocus() {
				k := GetFrameInput().Key
				mods := GetInputState().Modifiers
				size := GetResolvedSize()
				maxScrollX := max(f32(0), attrs.ContentWidth-size[0])
				var bottomGutter f32
				if len(rt.flat) > 0 && maxScrollX > scrollOverflowEps && size[0] > 0 {
					bottomGutter = SCROLLBAR_WIDTH
				}

				if len(rt.flat) > 0 {
					pageRows := max(1, int((size[1]-bottomGutter)/rowH)-1)
					if actIdx, _ := handleSelectionNavKeys(sel, len(rt.flat), pageRows, itemId, &rt.lastActiveIdx, &rt.lastAnchorIdx, bodyKey); actIdx >= 0 {
						activatedNode = rt.flat[actIdx].node
						activatedOk = true
					}

					// Tree expand/collapse/parent navigation on unmodified Left/Right.
					k = GetFrameInput().Key
					if (k == KeyRight || k == KeyLeft) && mods == 0 {
						curIdx := findSelectionRowIndex(sel.Active, len(rt.flat), itemId, &rt.lastActiveIdx)
						if curIdx >= 0 {
							row := rt.flat[curIdx]
							if k == KeyRight {
								if row.hasChildren && !row.expanded {
									treeSetExpanded(expMap, row.key, true)
									if attrs.OnExpand != nil {
										attrs.OnExpand(row.node, true)
									}
									ShowFocusIndicator()
									GetFrameInput().Key = 0
									RequestNextFrame()
								} else if row.hasChildren && row.expanded && curIdx+1 < len(rt.flat) && rt.flat[curIdx+1].parentIdx == curIdx {
									nextIdx := curIdx + 1
									sel.Select(rt.flat[nextIdx].key)
									rt.lastActiveIdx = nextIdx
									rt.lastAnchorIdx = nextIdx
									sel.Changed = true
									ShowFocusIndicator()
									GetFrameInput().Key = 0
									VirtualListScrollIntoViewIndex(bodyKey, nextIdx)
								}
							} else {
								if row.hasChildren && row.expanded {
									treeSetExpanded(expMap, row.key, false)
									if attrs.OnExpand != nil {
										attrs.OnExpand(row.node, false)
									}
									ShowFocusIndicator()
									GetFrameInput().Key = 0
									RequestNextFrame()
								} else if row.parentIdx >= 0 {
									pIdx := row.parentIdx
									sel.Select(rt.flat[pIdx].key)
									rt.lastActiveIdx = pIdx
									rt.lastAnchorIdx = pIdx
									sel.Changed = true
									ShowFocusIndicator()
									GetFrameInput().Key = 0
									VirtualListScrollIntoViewIndex(bodyKey, pIdx)
								}
							}
						}
					}
				}

				k = GetFrameInput().Key
				if (k == KeyLeft || k == KeyRight) && mods == ModShift && maxScrollX > scrollOverflowEps {
					step := max(f32(48), size[0]*0.5)
					if k == KeyLeft {
						step = -step
					}
					VirtualListView_ScrollByX(bodyKey, step)
					GetFrameInput().Key = 0
				}
			}
		}

		afterViewport := func(size Vec2) {
			if bodyVisibleFocus {
				Container(Attrs(Float(0, 0), FixSizeVec(size), InFront, ClickThrough, NoAnimate), func() {
					widgetFocusBorder(size, 0, style.FocusRing)
				})
			}
		}

		chevronBaseColor := style.Chevron
		if chevronBaseColor == (Vec4{}) {
			chevronBaseColor = style.Surface.Text
			chevronBaseColor[3] *= 0.65
		}

		itemView := func(i int, width f32) {
			row := rt.flat[i]
			rk := row.key
			Container(Attrs(Row, Expand, CrossMid, FixHeight(rowH), Pad4(0, padR+SCROLLBAR_WIDTH, 0, padL)), func() {
				chevronId := Use[ContainerId]("tree-chevron")
				onChevron := row.hasChildren && *chevronId != nil && IdIsHovered(*chevronId)

				if processSelectionRowEvents(sel, i, len(rt.flat), rk, itemId, &rt.lastActiveIdx, &rt.lastAnchorIdx, bodyId, onChevron) {
					activatedNode = row.node
					activatedOk = true
				}

				selected := sel.IsSelected(rk)
				if IsActive() && !onChevron {
					if selected {
						ModAttrs(BackgroundVec(pressedFillFromHover(style.Selected.Background, style.Selected.Background, style.Selected.Text)), AmendTextStyle(TextColorVec(style.Selected.Text)))
					} else {
						ModAttrs(BackgroundVec(pressedFillFromHover(style.Surface.Background, style.Hovered, style.Surface.Text)))
					}
				} else if selected {
					ModAttrs(BackgroundVec(style.Selected.Background), AmendTextStyle(TextColorVec(style.Selected.Text)))
				} else if IsHovered() {
					ModAttrs(BackgroundVec(style.Hovered))
				}
				if sel.Multi && bodyVisibleFocus && sel.Active == rk {
					ModAttrs(BorderWidth(1), BorderColorVec(style.FocusRing))
				}

				NextAccessRole("treeitem")
				NextAccessSelected(selected)
				if attrs.OnNode != nil {
					attrs.OnNode(i, row.node, TreeNodeInfo{
						Depth:       row.depth,
						HasChildren: row.hasChildren,
						Expanded:    row.expanded,
						Selected:    selected,
					})
				}
				AssignAccessDefault()

				if attrs.ShowGuides && style.Guide[3] > 0 && row.depth > 0 {
					for d := range row.depth {
						gx := padL + f32(d)*indent + chevronW/2
						Element(Attrs(Float(gx, 0), FixSize(1, rowH), BackgroundVec(style.Guide), ClickThrough, NoAnimate))
					}
				}

				if row.depth > 0 {
					Element(Attrs(FixSize(f32(row.depth)*indent, 1), ClickThrough))
				}

				Container(Attrs(FixSize(chevronW, rowH), Center), func() {
					if row.hasChildren {
						pillSize := min(chevronW, rowH)
						Container(Attrs(FixSize(chevronW, pillSize), Corners(3), Center, Cursor(CursorPointer)), func() {
							*chevronId = CurrentId()
							btn := GetInputState().MouseButton
							if btn == MousePrimary || IsActive() {
								if PressAction() {
									nextExp := !row.expanded
									treeSetExpanded(expMap, rk, nextExp)
									if attrs.OnExpand != nil {
										attrs.OnExpand(row.node, nextExp)
									}
									RequestNextFrame()
								}
							}
							ico := IcoChevronRight
							if row.expanded {
								ico = IcoChevronDown
							}
							icoColor := chevronBaseColor
							if selected {
								icoColor = style.Selected.Text
							}
							if IsActive() {
								wash := icoColor
								wash[3] = 0.20
								ModAttrs(BackgroundVec(wash))
							} else if IsHovered() {
								wash := icoColor
								wash[3] = 0.10
								ModAttrs(BackgroundVec(wash))
							}
							Icon(ico, FontSize(comfort(12)), TextColorVec(icoColor))
						})
					} else {
						*chevronId = nil
					}
				})

				Container(Attrs(Row, Grow(1), CrossMid, Clip), func() {
					if cell != nil {
						cell(row.node)
					}
				})
			})
		}

		if attrs.ScrollOffset != nil {
			if rt.scrollOwner != attrs.ScrollOffset {
				rt.scrollOwner = attrs.ScrollOffset
				VirtualListView_ScrollTo(bodyKey, *attrs.ScrollOffset)
			}
		} else {
			rt.scrollOwner = nil
		}
		if attrs.ScrollOffsetX != nil {
			if rt.scrollXOwn != attrs.ScrollOffsetX {
				rt.scrollXOwn = attrs.ScrollOffsetX
				VirtualListView_ScrollToX(bodyKey, *attrs.ScrollOffsetX)
			}
		} else {
			rt.scrollXOwn = nil
		}

		virtualListViewWithHooks(bodyKey, VirtualListAttrs{
			ItemCount:        len(rt.flat),
			ItemKey:          itemId,
			ItemHeight:       itemHeight,
			ItemView:         itemView,
			ContentWidth:     attrs.ContentWidth,
			OutScrollOffset:  attrs.ScrollOffset,
			OutScrollOffsetX: attrs.ScrollOffsetX,
			KeyboardScroll:   false,
		}, scrollBar, vlistHooks{
			onViewport:    onViewport,
			afterViewport: afterViewport,
			focusRing:     style.FocusRing,
		})
	})

	return activatedNode, activatedOk
}
