package widgets

import (
	"fmt"
	"testing"

	"go.hasen.dev/shirei"
	. "go.hasen.dev/shirei"
)

type testTreeNode struct {
	ID       string
	Name     string
	Children []*testTreeNode
}

func TestTreeViewLazyExpandChevronIsolationAndCycleGuard(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	childA1 := &testTreeNode{ID: "a1", Name: "Alpha One"}
	childA2 := &testTreeNode{ID: "a2", Name: "Alpha Two"}
	rootA := &testTreeNode{ID: "a", Name: "Alpha", Children: []*testTreeNode{childA1, childA2}}
	rootB := &testTreeNode{ID: "b", Name: "Beta"}
	// Cycle: cyclicA -> cyclicB -> cyclicA
	cyclicA := &testTreeNode{ID: "cyc-a", Name: "Cycle A"}
	cyclicB := &testTreeNode{ID: "cyc-b", Name: "Cycle B", Children: []*testTreeNode{cyclicA}}
	cyclicA.Children = []*testTreeNode{cyclicB}

	roots := []*testTreeNode{rootA, rootB, cyclicA}

	var sel TreeSelection
	var expanded map[any]bool
	childrenCalls := map[string]int{}
	var expandEvents []string
	var activatedID string
	var alphaRowId ContainerId

	view := func() {
		Container(Attrs(Viewport, FixSize(360, 260)), func() {
			NextAccessName("files-tree")
			act, ok := TreeViewExt("lazy-tree", TreeAttrs[*testTreeNode]{
				RowHeight:  24,
				ShowGuides: true,
				Expanded:   &expanded,
				Selection:  &sel,
				HasChildren: func(n *testTreeNode) bool {
					return len(n.Children) > 0
				},
				OnExpand: func(n *testTreeNode, exp bool) {
					expandEvents = append(expandEvents, fmt.Sprintf("%s:%v", n.ID, exp))
				},
				OnNode: func(_ int, n *testTreeNode, _ TreeNodeInfo) {
					NextAccessName("node-" + n.ID)
					if n.ID == "a" {
						alphaRowId = CurrentId()
					}
				},
			}, roots, func(n *testTreeNode) []*testTreeNode {
				childrenCalls[n.ID]++
				return n.Children
			}, func(n *testTreeNode) any {
				return n.ID
			}, func(n *testTreeNode) {
				Label(n.Name)
			})
			if ok {
				activatedID = act.ID
			}
		})
	}

	win := Vec2{360, 260}
	for range 3 {
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = Vec2{-10, -10}
		}, view)
	}

	// Lazy HasChildren: children() must NOT have been called while collapsed.
	if childrenCalls["a"] != 0 || childrenCalls["cyc-a"] != 0 {
		t.Fatalf("lazy children() called while collapsed: %+v", childrenCalls)
	}

	treeNode, ok := QueryContainer("files-tree")
	if !ok || treeNode.Role != "tree" {
		t.Fatalf("expected role=tree on files-tree, got ok=%v node=%+v", ok, treeNode)
	}
	alphaAccess, ok := QueryContainer("files-tree node-a")
	if !ok || alphaAccess.Role != "treeitem" || alphaAccess.Label != "Alpha" {
		t.Fatalf("expected treeitem label='Alpha', got ok=%v node=%+v", ok, alphaAccess)
	}

	// Select Beta first, then click Alpha's chevron in a single MouseClick|MouseRelease frame:
	// chevron must expand Alpha WITHOUT changing selection away from Beta or activating Alpha!
	sel.Select("b")
	runTableFrame(win, nil, view)

	alphaRect := GetScreenRectOf(alphaRowId)
	// Chevron sits at padL (6) + chevronW/2 (9) = 15px from row left.
	chevronPt := Vec2{alphaRect.Origin[0] + 15, alphaRect.Origin[1] + alphaRect.Size[1]/2}
	// Hover chevron first so hover stack settles, then single-frame click|release.
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = chevronPt
	}, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = chevronPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
		fi.ClickCount = 2 // even double-click on chevron must NOT activate row
	}, view)
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
		in.MousePoint = Vec2{-10, -10}
	}, view)

	if !expanded["a"] {
		t.Fatalf("clicking chevron did not expand Alpha; expanded=%v", expanded)
	}
	if len(expandEvents) != 1 || expandEvents[0] != "a:true" {
		t.Fatalf("OnExpand events = %v, want [a:true]", expandEvents)
	}
	if sel.Active != "b" {
		t.Fatalf("clicking chevron stole selection: active=%v, want b", sel.Active)
	}
	if activatedID != "" {
		t.Fatalf("double-clicking chevron activated row %q", activatedID)
	}
	if _, ok := QueryContainer("files-tree node-a1"); !ok {
		t.Fatal("expanded child Alpha One not rendered")
	}

	// Click Alpha's label area (far right of chevron) -> selects Alpha.
	bodyPt := Vec2{alphaRect.Origin[0] + 80, alphaRect.Origin[1] + alphaRect.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = bodyPt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = bodyPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
		fi.ClickCount = 1
	}, view)
	if sel.Active != "a" || !sel.IsSelected("a") {
		t.Fatalf("clicking row body did not select Alpha: active=%v", sel.Active)
	}

	// Double-click Alpha's body -> activates Alpha.
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = bodyPt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
		fi.ClickCount = 2
	}, view)
	if activatedID != "a" || !sel.Activated {
		t.Fatalf("double-clicking row body did not activate Alpha: activatedID=%q sel.Activated=%v", activatedID, sel.Activated)
	}

	// Expand cyclic branch: must terminate cleanly without infinite recursion.
	expanded["cyc-a"] = true
	expanded["cyc-b"] = true
	runTableFrame(win, nil, view)
	if _, ok := QueryContainer("files-tree node-cyc-b"); !ok {
		t.Fatal("cyclic child cyc-b should render once without infinite loop")
	}
}

func TestTreeViewKeyboardNavAndVirtualScroll(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	deepLeaf := &testTreeNode{ID: "deep-leaf", Name: "Deep Leaf"}
	subDir := &testTreeNode{ID: "sub", Name: "SubDir", Children: []*testTreeNode{deepLeaf}}
	kids := make([]*testTreeNode, 0, 1201)
	kids = append(kids, subDir)
	for i := range 1200 {
		kids = append(kids, &testTreeNode{ID: fmt.Sprintf("item-%04d", i), Name: fmt.Sprintf("Item %04d", i)})
	}
	root := &testTreeNode{ID: "root", Name: "Root", Children: kids}
	roots := []*testTreeNode{root}

	var sel TreeSelection
	expanded := map[any]bool{}
	var scrollY f32
	var activatedID string

	view := func() {
		Container(Attrs(Viewport, FixSize(340, 200)), func() {
			NextAccessName("big-tree")
			act, ok := TreeViewExt("big-tree", TreeAttrs[*testTreeNode]{
				RowHeight:    24,
				Expanded:     &expanded,
				Selection:    &sel,
				ScrollOffset: &scrollY,
			}, roots, func(n *testTreeNode) []*testTreeNode {
				return n.Children
			}, func(n *testTreeNode) any {
				return n.ID
			}, func(n *testTreeNode) {
				Label(n.Name)
			})
			if ok {
				activatedID = act.ID
			}
		})
	}

	win := Vec2{340, 200}
	for range 3 {
		runTableFrame(win, nil, view)
	}
	treeNode, ok := QueryContainer("big-tree")
	if !ok {
		t.Fatal("missing big-tree")
	}
	FocusImmediateOn(treeNode.Container)
	runTableFrame(win, nil, view)

	sendKey := func(k KeyCode, mods Modifiers) {
		runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			fi.Key = k
			in.Modifiers = mods
		}, view)
	}

	// Down selects first node ("root").
	sendKey(KeyDown, 0)
	if sel.Active != "root" {
		t.Fatalf("Down from none: active=%v, want root", sel.Active)
	}
	// Right expands "root" while keeping selection on "root".
	sendKey(KeyRight, 0)
	if !expanded["root"] || sel.Active != "root" {
		t.Fatalf("Right on collapsed root: expanded=%v active=%v", expanded["root"], sel.Active)
	}
	// Second Right moves into first child ("sub").
	sendKey(KeyRight, 0)
	if sel.Active != "sub" {
		t.Fatalf("Right on expanded root: active=%v, want sub", sel.Active)
	}
	// Expand "sub" and step into "deep-leaf".
	sendKey(KeyRight, 0)
	sendKey(KeyRight, 0)
	if sel.Active != "deep-leaf" {
		t.Fatalf("Right into sub: active=%v, want deep-leaf", sel.Active)
	}
	// Left on leaf jumps O(1) to parent "sub".
	sendKey(KeyLeft, 0)
	if sel.Active != "sub" || !expanded["sub"] {
		t.Fatalf("Left on leaf: active=%v expanded[sub]=%v, want sub / true", sel.Active, expanded["sub"])
	}
	// Second Left collapses "sub".
	sendKey(KeyLeft, 0)
	if expanded["sub"] || sel.Active != "sub" {
		t.Fatalf("Left on expanded sub: active=%v expanded[sub]=%v, want sub / false", sel.Active, expanded["sub"])
	}

	// End jumps to item-1199 and scrolls virtual list down.
	sendKey(KeyEnd, 0)
	runTableFrame(win, nil, view)
	if sel.Active != "item-1199" {
		t.Fatalf("End: active=%v, want item-1199", sel.Active)
	}
	if scrollY < 20000 {
		t.Fatalf("End on 1200+ nodes did not scroll into view: scrollY=%.1f", scrollY)
	}

	// Enter activates item-1199.
	sendKey(KeyEnter, 0)
	if activatedID != "item-1199" {
		t.Fatalf("Enter activation: got %q, want item-1199", activatedID)
	}

	// Home scrolls back to root.
	sendKey(KeyHome, 0)
	runTableFrame(win, nil, view)
	if sel.Active != "root" || scrollY > 1 {
		t.Fatalf("Home: active=%v scrollY=%.1f, want root / 0", sel.Active, scrollY)
	}
}

func TestTreeViewMultiSelectAndContextMenu(t *testing.T) {
	initFontsOnce.Do(shirei.InitFontSubsystem)
	ResetInputSession()
	defer ResetInputSession()

	roots := []*testTreeNode{
		{ID: "n0", Name: "Zero"},
		{ID: "n1", Name: "One"},
		{ID: "n2", Name: "Two"},
		{ID: "n3", Name: "Three"},
	}

	sel := TreeSelection{Multi: true}
	rowIds := map[string]ContainerId{}
	var ctxPicked string

	view := func() {
		Container(Attrs(Viewport, FixSize(320, 220)), func() {
			TreeViewExt("multi-tree", TreeAttrs[*testTreeNode]{
				RowHeight: 26,
				Selection: &sel,
				OnNode: func(_ int, n *testTreeNode, _ TreeNodeInfo) {
					rowIds[n.ID] = CurrentId()
					ContextMenu(func() {
						if MenuItem(NoIcon, "Delete "+n.Name) {
							ctxPicked = n.ID
						}
					})
				},
			}, roots, nil, func(n *testTreeNode) any { return n.ID }, func(n *testTreeNode) {
				Label(n.Name)
			})
		})
	}

	win := Vec2{320, 220}
	for range 3 {
		runTableFrame(win, nil, view)
	}

	clickRow := func(id string, btn MouseButton, mods Modifiers) FrameOutputData {
		r := GetScreenRectOf(rowIds[id])
		pt := Vec2{r.Origin[0] + 60, r.Origin[1] + r.Size[1]/2}
		runTableFrame(win, func(_ *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.Modifiers = mods
		}, view)
		return runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
			in.MousePoint = pt
			in.MouseButton = btn
			in.Modifiers = mods
			fi.Mouse = MouseClick | MouseRelease
			fi.ClickCount = 1
		}, view)
	}

	// Plain click n0, Shift+Click n2 -> {n0, n1, n2}.
	clickRow("n0", MousePrimary, 0)
	clickRow("n2", MousePrimary, ModShift)
	if sel.Count() != 3 || !sel.IsSelected("n0") || !sel.IsSelected("n1") || !sel.IsSelected("n2") {
		t.Fatalf("Shift+Click range failed: count=%d selected=%v", sel.Count(), sel.Selected)
	}

	// PrimaryMod+Click n1 toggles it off -> {n0, n2}.
	clickRow("n1", MousePrimary, PrimaryMod())
	if sel.Count() != 2 || sel.IsSelected("n1") {
		t.Fatalf("PrimaryMod+Click toggle failed: count=%d selected=%v", sel.Count(), sel.Selected)
	}

	// Right-click already-selected n2 -> preserves multi-selection {n0, n2} and opens ContextMenu!
	out := clickRow("n2", MouseSecondary, 0)
	if sel.Count() != 2 || !sel.IsSelected("n0") || !sel.IsSelected("n2") {
		t.Fatalf("right-click on selected row should preserve multi-selection: %v", sel.Selected)
	}
	if _, ok := findMenuItemNode(out.Access, "Delete Two"); !ok {
		t.Fatalf("ContextMenu did not open on right-clicked tree row; items=%v", findMenuItems(out.Access))
	}

	// Right-click unselected n3 -> pre-selects n3 before OnNode and opens n3's ContextMenu!
	// Dismiss first via Escape, then right-click n3.
	runTableFrame(win, func(fi *FrameInputData, _ *InputStateData) { fi.Key = KeyEscape }, view)
	out = clickRow("n3", MouseSecondary, 0)
	if sel.Count() != 1 || !sel.IsSelected("n3") {
		t.Fatalf("right-click on unselected n3 should select n3: count=%d selected=%v", sel.Count(), sel.Selected)
	}
	delItem, ok := findMenuItemNode(out.Access, "Delete Three")
	if !ok {
		t.Fatalf("ContextMenu for n3 did not open; items=%v", findMenuItems(out.Access))
	}
	// Click the menu item.
	pt := Vec2{delItem.Bounds.Origin[0] + delItem.Bounds.Size[0]/2, delItem.Bounds.Origin[1] + delItem.Bounds.Size[1]/2}
	runTableFrame(win, func(_ *FrameInputData, in *InputStateData) { in.MousePoint = pt }, view)
	runTableFrame(win, func(fi *FrameInputData, in *InputStateData) {
		in.MousePoint = pt
		in.MouseButton = MousePrimary
		fi.Mouse = MouseClick | MouseRelease
	}, view)
	if ctxPicked != "n3" {
		t.Fatalf("ContextMenu action picked=%q, want n3", ctxPicked)
	}
}
