// Workbench demo: unified interactive showcase for Shirei Batches 1–5 —
// Table upgrades, 2D Scroll + TabStrip, Native Cursors & Popups,
// Controls/Menus/Dialogs/SplitPane/Select/Spinner, Text/RichText/Editor+Find,
// TreeView/SpinBox/ColorPicker/Calendar/DatePicker, Layout Lab (Grid, AspectRatio,
// Shrink, Space*, Gap2, Offset, Sticky), and Drawing Lab (Borders, Gradients,
// Shadows, ImageFit, 9-Slice, Animated GIF, Vector DrawCanvas).
//
//	go run .
//	go run . --dark
//	go run . --tab controls
//	go run . --tab drawing --png workbench.png
package main

import (
	"flag"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"time"

	"go.hasen.dev/shirei/app"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

type workbenchPage uint8

const (
	pageTable workbenchPage = iota
	pageScroll
	pageControls
	pageTabs
	pageText
	pageRich
	pageCursors
	pageLayout
	pageDrawing
)

type serviceRow struct {
	ID        int
	Name      string
	Status    string
	Service   string
	Env       string
	Region    string
	Owner     string
	LatencyMs float32
	RPS       int
	Notes     string
	Pinned    bool
}

type cursorSpec struct {
	shape CursorShape
	name  string
	desc  string
}

var allCursorSpecs = []cursorSpec{
	{CursorDefault, "CursorDefault", "Standard arrow pointer"},
	{CursorPointer, "CursorPointer", "Pointing hand for links, buttons, and interactive controls"},
	{CursorText, "CursorText", "I-beam for editable or selectable text"},
	{CursorCrosshair, "CursorCrosshair", "Precision crosshair for targeting or selection"},
	{CursorMove, "CursorMove", "Four-way move / pan indicator"},
	{CursorGrab, "CursorGrab", "Open hand over a draggable item"},
	{CursorGrabbing, "CursorGrabbing", "Closed hand during an active drag"},
	{CursorNotAllowed, "CursorNotAllowed", "Forbidden action or disabled drop target"},
	{CursorEWResize, "CursorEWResize", "Horizontal column / split resize (↔)"},
	{CursorNSResize, "CursorNSResize", "Vertical row / split resize (↕)"},
	{CursorNESWResize, "CursorNESWResize", "Diagonal NE-SW resize (↗↙)"},
	{CursorNWSEResize, "CursorNWSEResize", "Diagonal NW-SE resize (↖↘)"},
	{CursorWait, "CursorWait", "Blocking busy cursor"},
	{CursorProgress, "CursorProgress", "Background-busy arrow with spinner"},
}

type workbenchState struct {
	darkMode   bool
	showModal  bool
	modalInput string
	statusText string

	activePage workbenchPage

	// Tab Strips showcase state (horizontal & vertical TabStrip)
	hTabs        []stripTab
	activeHTabID int
	nextHTabID   int
	vTabs        []stripTab
	activeVTabID int
	nextVTabID   int

	// Table dataset & filter cache
	rows        []*serviceRow
	nextRowID   int
	datasetSize int // 500 or 10000
	rowsGen     int

	tableFilter     string
	filterCacheGen  int
	filterCacheText string
	filteredRows    []*serviceRow

	colWidths    []float32
	tableSel     TableSelection
	tableScrollY float32
	tableScrollX float32

	// 2D Scroll board state
	pendingBoardReveal string
	selectedCard       string
	starredCards       map[string]bool

	// Cursors & Popups tab state
	dragStartMouseX float32
	dragStartPos    float32
	dragHandlePos   float32
	sampleCheck     bool
	sampleToggle    bool
	sampleSlider    float32
	sampleInput     string
	sampleArea      string
	sampleDoc       TextDocument

	// Global toolbar menu, dialogs & file drops (Batches 2A, 2B, 4B)
	menuAutoRefresh    bool
	menuShowGuides     bool
	menuDensity        string
	showConfirm        bool
	confirmTone        ToneRole
	confirmTitle       string
	confirmMessage     string
	confirmButtonLabel string
	showAlert          bool
	alertTone          ToneRole
	alertTitle         string
	alertMessage       string
	lastDroppedFiles   []string

	// Tab 4: Controls & Split (Batches 2A + 2B)
	ctrlSplitH            float32
	ctrlSplitV            float32
	ctrlDisableAll        bool
	ctrlTelemetry         bool
	ctrlAutoSave          bool
	ctrlPlan              string
	ctrlToggleOn          bool
	ctrlSegment           string
	ctrlSlider            float32
	ctrlSearchText        string
	ctrlSlugText          string
	ctrlReadOnlyText      string
	ctrlNotesText         string
	ctrlChannel           string
	ctrlRegion            string
	ctrlProgIndeterminate bool
	ctrlProgValue         float32
	ctrlAnimateBusy       bool

	// Tab 5: Text & Editor (Batches 3A + 3B)
	textSplitH     float32
	lastClickedTag string
	largeLogBlob   string
	editorWrap     bool
	editorReadOnly bool
	editorDoc      TextDocument

	// Tab 6: Rich Widgets (Batch 4A)
	richSplitH     float32
	treeRoots      []*repoNode
	treeExpanded   map[any]bool
	treeSel        TreeSelection
	treeScrollY    float32
	treeStarred    map[string]bool
	spinPort       int
	spinScale      float64
	spinPercent    int
	spinReadOnly   int
	spinDisabled   int
	pickedColor    Vec4
	selectedDate   time.Time
	editableDate   time.Time
	calMondayFirst bool

	// Tab 7: Layout Lab (Batch 5A)
	layoutAutoFill   bool
	layoutWidth      float32
	layoutGridToggle bool
	layoutGridCheck  bool
	layoutGridRole   string
	layoutGridNote   string
	layoutGridWeight float32
	offsetX          float32
	offsetY          float32

	// Tab 8: Drawing Lab (Batch 5B)
	gradAngleDeg  float32
	sliceW        float32
	sliceH        float32
	gifPaused     bool
	vectorWaveAmp float32
	vectorPhase   float32
	patternImg    *image.RGBA
	sliceImg      *image.RGBA
	animGifBytes  []byte
}

func newWorkbenchState() *workbenchState {
	refDate := time.Date(2026, time.May, 14, 0, 0, 0, 0, time.UTC)
	w := &workbenchState{
		statusText:    "Ready — explore Batches 1–5 across all tabs, drag files onto the window, or open the Menu & Dialogs.",
		modalInput:    "Right-click the card below or hover the button",
		datasetSize:   500,
		tableSel:      TableSelection{Multi: true},
		selectedCard:  "H5",
		starredCards:  map[string]bool{"A1": true, "E4": true, "H5": true},
		dragHandlePos: 120,
		sampleCheck:   true,
		sampleToggle:  true,
		sampleSlider:  64,
		sampleInput:   "Select part of this text, then right-click to test focus preservation",
		sampleArea:    "Multiline TextArea cursor check.\nHover shows CursorText; right-click keeps focus.",

		menuAutoRefresh: true,
		menuShowGuides:  true,
		menuDensity:     "standard",

		ctrlSplitH:            0.54,
		ctrlSplitV:            0.56,
		ctrlTelemetry:         true,
		ctrlAutoSave:          true,
		ctrlPlan:              "pro",
		ctrlToggleOn:          true,
		ctrlSegment:           "balanced",
		ctrlSlider:            62,
		ctrlSearchText:        "shirei-workbench",
		ctrlSlugText:          "Bad Slug!",
		ctrlReadOnlyText:      "sha256:9f86d081884c7d659a2feaa0c55ad015 (ReadOnly — copyable)",
		ctrlNotesText:         "Scrollable TextArea with word wrap.\nLine 2: Enter inserts a newline without triggering outer dialog submit.\nLine 3: Toggle 'Disable All' above to verify disabled state parity.\nLine 4: Tab navigates cleanly between controls.\nLine 5: Extra line to trigger vertical scrolling inside TextArea.",
		ctrlChannel:           "stable",
		ctrlRegion:            "us-east-1",
		ctrlProgIndeterminate: true,
		ctrlProgValue:         0.68,
		ctrlAnimateBusy:       true,

		textSplitH:     0.46,
		lastClickedTag: "(click @mention, #tag, or LinkSpan)",
		editorWrap:     true,

		richSplitH:     0.38,
		treeExpanded:   map[any]bool{"shirei": true, "shirei/widgets": true, "shirei/gpurender": true, "shirei/demos": true},
		treeSel:        TreeSelection{Multi: false},
		treeStarred:    map[string]bool{"shirei/shirei.go": true, "shirei/widgets/tree.go": true},
		spinPort:       8080,
		spinScale:      1.50,
		spinPercent:    75,
		spinReadOnly:   42,
		spinDisabled:   10,
		pickedColor:    Vec4{215, 82, 54, 1},
		selectedDate:   refDate,
		editableDate:   refDate.AddDate(0, 0, 7),
		calMondayFirst: true,

		layoutAutoFill:   true,
		layoutWidth:      860,
		layoutGridToggle: true,
		layoutGridCheck:  true,
		layoutGridRole:   "primary",
		layoutGridNote:   "Grid cell input",
		layoutGridWeight: 72,
		offsetX:          14,
		offsetY:          -10,

		gradAngleDeg:  135,
		sliceW:        176,
		sliceH:        84,
		gifPaused:     false,
		vectorWaveAmp: 26,
		vectorPhase:   0.35,
	}
	w.sampleDoc.SetText(
		"// TextEditor cursor & selection check\n" +
			"func greet(name string) string {\n" +
			"\treturn \"Hello, \" + name + \"!\"\n" +
			"}\n" +
			"// Hover over code for CursorText; scrollbars adapt to theme.\n",
	)
	w.initTextTabData()
	w.treeRoots = buildSampleRepoTree()
	w.initDrawingAssets()
	w.rebuildDataset(w.datasetSize)
	w.initTabStripsData()
	w.activePage = pageTable
	return w
}

func (w *workbenchState) rebuildDataset(count int) {
	services := []string{"Payments", "Auth", "Search", "Billing", "Ledger", "Ingest", "Notify", "Analytics"}
	envs := []string{"prod", "prod", "staging", "dev"}
	regions := []string{"us-east-1", "us-west-2", "eu-west-1", "ap-northeast-1"}
	statuses := []string{"Healthy", "Healthy", "Healthy", "Healthy", "Warning", "Degraded", "Down"}
	owners := []string{"Core Infra", "Platform", "Payments Eng", "Search Team", "Data Eng", "SRE"}
	notes := []string{
		"Primary cluster serving live edge traffic",
		"Autoscaler active — steady CPU headroom",
		"Elevated tail latency after cache warm-up; double-click column edge to auto-fit this full note",
		"Scheduled rolling deploy window at 03:00 UTC",
		"Canary shard with tracing enabled",
		"Read replica synced with 12ms replication lag",
	}

	w.rows = make([]*serviceRow, count)
	for i := range count {
		svc := services[i%len(services)]
		env := envs[(i/3)%len(envs)]
		region := regions[(i/5)%len(regions)]
		status := statuses[(i*5+2)%len(statuses)]
		owner := owners[(i*5+1)%len(owners)]
		note := notes[(i*3+2)%len(notes)]
		latency := float32(8 + ((i * 37) % 240))
		if status == "Degraded" {
			latency += 180
		} else if status == "Down" {
			latency = 0
		}
		rps := 120 + ((i * 193) % 4800)
		if status == "Down" {
			rps = 0
		}
		w.rows[i] = &serviceRow{
			ID:        i + 1,
			Name:      fmt.Sprintf("%s-%s-%04d", strings.ToLower(svc), env[:3], i+1),
			Status:    status,
			Service:   svc,
			Env:       env,
			Region:    region,
			Owner:     owner,
			LatencyMs: latency,
			RPS:       rps,
			Notes:     note,
			Pinned:    i < 2,
		}
	}
	w.datasetSize = count
	w.nextRowID = count + 1
	w.rowsGen++
	w.tableSel.Clear()
}

func (w *workbenchState) getFilteredRows() []*serviceRow {
	if w.filterCacheGen == w.rowsGen && w.filterCacheText == w.tableFilter {
		return w.filteredRows
	}
	q := strings.ToLower(strings.TrimSpace(w.tableFilter))
	if q == "" {
		w.filteredRows = w.rows
	} else {
		out := make([]*serviceRow, 0, min(len(w.rows), 128))
		for _, r := range w.rows {
			if strings.Contains(strings.ToLower(r.Name), q) ||
				strings.Contains(strings.ToLower(r.Service), q) ||
				strings.Contains(strings.ToLower(r.Status), q) ||
				strings.Contains(strings.ToLower(r.Env), q) ||
				strings.Contains(strings.ToLower(r.Region), q) ||
				strings.Contains(strings.ToLower(r.Owner), q) ||
				strings.Contains(strings.ToLower(r.Notes), q) {
				out = append(out, r)
			}
		}
		w.filteredRows = out
	}
	w.filterCacheGen = w.rowsGen
	w.filterCacheText = w.tableFilter
	return w.filteredRows
}

func (w *workbenchState) sliceRows(sliceKind string) []*serviceRow {
	out := make([]*serviceRow, 0, len(w.rows)/3)
	for _, r := range w.rows {
		switch sliceKind {
		case "prod", "staging":
			if r.Env == sliceKind {
				out = append(out, r)
			}
		case "degraded":
			if r.Status == "Degraded" || r.Status == "Down" {
				out = append(out, r)
			}
		default:
			if r.Region == sliceKind {
				out = append(out, r)
			}
		}
	}
	return out
}

func (w *workbenchState) addSampleRow() {
	id := w.nextRowID
	w.nextRowID++
	row := &serviceRow{
		ID:        id,
		Name:      fmt.Sprintf("custom-node-%04d", id),
		Status:    "Healthy",
		Service:   "Payments",
		Env:       "prod",
		Region:    "us-east-1",
		Owner:     "Core Infra",
		LatencyMs: 24,
		RPS:       1450,
		Notes:     "Added from outer table container context menu",
	}
	w.rows = append([]*serviceRow{row}, w.rows...)
	w.rowsGen++
	w.tableSel.Select(row.ID)
	w.statusText = fmt.Sprintf("Added row #%d (%s)", row.ID, row.Name)
}

func (w *workbenchState) duplicateRow(src *serviceRow, sel *TableSelection) {
	id := w.nextRowID
	w.nextRowID++
	cp := *src
	cp.ID = id
	cp.Name = src.Name + "-copy"
	cp.Pinned = false

	idx := slices.Index(w.rows, src)
	if idx >= 0 {
		w.rows = slices.Insert(w.rows, idx+1, &cp)
	} else {
		w.rows = append(w.rows, &cp)
	}
	w.rowsGen++
	if sel != nil {
		sel.Select(cp.ID)
	}
	w.statusText = fmt.Sprintf("Duplicated %s → %s (#%d)", src.Name, cp.Name, cp.ID)
}

func (w *workbenchState) deleteRows(target *serviceRow, sel *TableSelection) {
	toDelete := make(map[int]bool)
	if sel != nil && sel.IsSelected(target.ID) && sel.Count() > 1 {
		for k, on := range sel.Selected {
			if on {
				if id, ok := k.(int); ok {
					toDelete[id] = true
				}
			}
		}
	} else {
		toDelete[target.ID] = true
	}

	kept := w.rows[:0]
	removed := 0
	for _, r := range w.rows {
		if toDelete[r.ID] {
			removed++
			continue
		}
		kept = append(kept, r)
	}
	w.rows = kept
	w.rowsGen++
	if sel != nil {
		sel.Clear()
	}
	if removed == 1 {
		w.statusText = fmt.Sprintf("Deleted row #%d (%s)", target.ID, target.Name)
	} else {
		w.statusText = fmt.Sprintf("Deleted %d selected rows", removed)
	}
}

func statusBadgeTone(status string) (IconGlyph, ToneRole) {
	switch status {
	case "Healthy":
		return IcoCheck, ToneSuccess
	case "Warning":
		return IcoBell, ToneWarning
	case "Degraded":
		return IcoInfo, ToneAccent
	default:
		return IcoX, ToneDanger
	}
}

func (w *workbenchState) tableColumns() []TableColumn[*serviceRow] {
	return []TableColumn[*serviceRow]{
		{
			Label: "ID", AccessName: "col_id", Width: 68, Alignment: AlignEnd, Resizable: true,
			Cell: func(r *serviceRow) { Label(fmt.Sprintf("%d", r.ID), FontSize(12), MutedText) },
			Less: func(a, b *serviceRow) bool { return a.ID < b.ID },
		},
		{
			Label: "Instance", AccessName: "col_instance", Width: 190, Resizable: true,
			Cell: func(r *serviceRow) {
				Container(Attrs(Row, CrossMid, Gap(5)), func() {
					if r.Pinned {
						Icon(IcoPin, FontSize(11), ToneText(ToneAccent))
					}
					Label(r.Name, FontSize(12), FontWeight(WeightMedium))
				})
			},
			Less: func(a, b *serviceRow) bool { return a.Name < b.Name },
		},
		{
			Label: "Status", AccessName: "col_status", Width: 112, Resizable: true,
			Cell: func(r *serviceRow) {
				ico, tone := statusBadgeTone(r.Status)
				Badge(ico, r.Status, tone)
				TooltipFor(GetLastId(), fmt.Sprintf("%s — p95 %.0f ms · %d req/s", r.Status, r.LatencyMs, r.RPS))
			},
			Less: func(a, b *serviceRow) bool { return a.Status < b.Status },
		},
		{
			Label: "Service", AccessName: "col_service", Width: 108, Resizable: true,
			Cell: func(r *serviceRow) { Label(r.Service, FontSize(12)) },
			Less: func(a, b *serviceRow) bool { return a.Service < b.Service },
		},
		{
			Label: "Env", AccessName: "col_env", Width: 82, Resizable: true,
			Cell: func(r *serviceRow) { Label(r.Env, FontSize(12), MutedText) },
			Less: func(a, b *serviceRow) bool { return a.Env < b.Env },
		},
		{
			Label: "Region", AccessName: "col_region", Width: 122, Resizable: true,
			Cell: func(r *serviceRow) { Label(r.Region, FontSize(12)) },
			Less: func(a, b *serviceRow) bool { return a.Region < b.Region },
		},
		{
			Label: "Owner", AccessName: "col_owner", Width: 126, Resizable: true,
			Cell: func(r *serviceRow) { Label(r.Owner, FontSize(12)) },
			Less: func(a, b *serviceRow) bool { return a.Owner < b.Owner },
		},
		{
			Label: "p95 ms", AccessName: "col_latency", Width: 88, Alignment: AlignEnd, Resizable: true, DefaultDesc: true,
			Cell: func(r *serviceRow) { Label(fmt.Sprintf("%.0f ms", r.LatencyMs), FontSize(12)) },
			Less: func(a, b *serviceRow) bool { return a.LatencyMs < b.LatencyMs },
		},
		{
			Label: "Req/s", AccessName: "col_rps", Width: 88, Alignment: AlignEnd, Resizable: true, DefaultDesc: true,
			Cell: func(r *serviceRow) { Label(fmt.Sprintf("%d", r.RPS), FontSize(12)) },
			Less: func(a, b *serviceRow) bool { return a.RPS < b.RPS },
		},
		{
			Label: "Notes", AccessName: "col_notes", Width: 320, Resizable: true,
			Cell: func(r *serviceRow) {
				Container(Attrs(Row, UnsetMaxCross, MaxWidth(4000)), func() {
					Label(r.Notes, FontSize(12), MutedText)
				})
			},
			Less: func(a, b *serviceRow) bool { return a.Notes < b.Notes },
		},
	}
}

func (w *workbenchState) openConfirm(tone ToneRole, title, message, confirmLabel string) {
	w.confirmTone = tone
	w.confirmTitle = title
	w.confirmMessage = message
	w.confirmButtonLabel = confirmLabel
	w.showConfirm = true
}

func (w *workbenchState) openAlert(tone ToneRole, title, message string) {
	w.alertTone = tone
	w.alertTitle = title
	w.alertMessage = message
	w.showAlert = true
}

func (w *workbenchState) render() {
	if files := GetFrameInput().DroppedFiles; len(files) > 0 {
		w.lastDroppedFiles = append([]string(nil), files...)
		w.statusText = fmt.Sprintf("Dropped %d file(s): %s", len(files), strings.Join(files, ", "))
	}

	SetDarkMode(w.darkMode)
	ModAttrs(UseSurface(SurfaceCanvas))

	Container(Attrs(Viewport), func() {
		w.renderTopToolbar()
		HDivider()

		// Main body: left NavList sidebar + active page content.
		Container(Attrs(Row, Grow(1), Expand, Extrinsic, Clip), func() {
			w.renderSidebar()
			Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
				pageAttrs := Attrs(Grow(1), Expand, Extrinsic, Clip)
				if cw := GetResolvedWidth(); cw > 0 {
					pageAttrs = AttrsWith(pageAttrs, MaxWidth(cw))
				}
				Container(pageAttrs, func() {
					switch w.activePage {
					case pageTable:
						w.renderTableTab(w.getFilteredRows(), &w.tableSel, &w.tableScrollY, &w.tableScrollX, true, "workbench-table")
					case pageScroll:
						w.renderScrollBoardTab()
					case pageControls:
						w.renderControlsAndSplitTab()
					case pageTabs:
						w.renderTabStripsTab()
					case pageText:
						w.renderTextAndEditorTab()
					case pageRich:
						w.renderRichWidgetsTab()
					case pageCursors:
						w.renderCursorsAndPopupsTab()
					case pageLayout:
						w.renderLayoutLabTab()
					case pageDrawing:
						w.renderDrawingLabTab()
					}
				})
			})
		})

		HDivider()
		w.renderStatusStrip()

		if w.showModal {
			w.renderModalTest()
		}

		if ConfirmDialogExt(&w.showConfirm, w.confirmTitle, w.confirmMessage, DialogAttrs{
			Tone:         w.confirmTone,
			ConfirmLabel: w.confirmButtonLabel,
			CancelLabel:  "Cancel",
		}) {
			w.statusText = fmt.Sprintf("Confirmed dialog: %q (focus restored to trigger)", w.confirmTitle)
		}

		if AlertDialogExt(&w.showAlert, w.alertTitle, w.alertMessage, DialogAttrs{
			Tone:         w.alertTone,
			ConfirmLabel: "Got It",
		}) {
			w.statusText = fmt.Sprintf("Acknowledged alert: %q (focus restored to trigger)", w.alertTitle)
		}
	})
}

func (w *workbenchState) renderTopToolbar() {
	Container(Attrs(UseSurface(SurfaceToolbar), Row, Expand, CrossMid, Pad2(7, 12), Gap(8)), func() {
		Icon(IcoLayers, FontSize(15), ToneText(ToneAccent))
		Label("Shirei Workbench", FontSize(13), FontWeight(WeightSemibold))
		Badge(NoIcon, "Batches 1–5", ToneAccent)
		VDivider()

		// Batch 2A showcase MenuButton: Check/Radio items, right-aligned shortcuts,
		// disabled item, and 2-level cascading SubMenu.
		NextAccessName("toolbar_menu_btn")
		MenuButton(IcoMenu, "Menu", func() {
			if MenuCheckItem("Auto-refresh Metrics", w.menuAutoRefresh) {
				w.menuAutoRefresh = !w.menuAutoRefresh
				w.statusText = fmt.Sprintf("Menu check: Auto-refresh Metrics = %v", w.menuAutoRefresh)
			}
			if MenuItemWith("Show Tree Guides", MenuItemAttrs{
				Kind:     MenuItemCheck,
				Checked:  w.menuShowGuides,
				Shortcut: "⌘G",
			}) {
				w.menuShowGuides = !w.menuShowGuides
				w.statusText = fmt.Sprintf("Menu check: Show Tree Guides = %v", w.menuShowGuides)
			}
			MenuSeparator()
			for _, d := range []struct{ key, label string }{
				{"compact", "Density: Compact"},
				{"standard", "Density: Standard"},
				{"comfortable", "Density: Comfortable"},
			} {
				if MenuRadioItem(d.label, w.menuDensity == d.key) {
					w.menuDensity = d.key
					w.statusText = "Menu radio: " + d.label
				}
			}
			MenuSeparator()
			if MenuItemWith("Export Snapshot...", MenuItemAttrs{Icon: IcoDownload, Shortcut: "⇧⌘E"}) {
				w.statusText = "Menu action: Export Snapshot (⇧⌘E)"
			}
			MenuItemWith("Admin Lock (Disabled)", MenuItemAttrs{Icon: IcoLock, Disabled: true, Shortcut: "⌘L"})
			MenuSeparator()
			SubMenu("Workspace Tools", func() {
				if MenuItemWith("Reset All Split Ratios", MenuItemAttrs{Icon: IcoRotateCcw, Shortcut: "⌥⌘0"}) {
					w.ctrlSplitH = 0.54
					w.ctrlSplitV = 0.56
					w.textSplitH = 0.46
					w.richSplitH = 0.38
					w.statusText = "SubMenu action: reset all SplitPane ratios to defaults"
				}
				if MenuItemWith("Toggle Animations", MenuItemAttrs{
					Kind:     MenuItemCheck,
					Checked:  w.ctrlAnimateBusy,
					Shortcut: "⌥A",
				}) {
					w.ctrlAnimateBusy = !w.ctrlAnimateBusy
					w.gifPaused = !w.ctrlAnimateBusy
					w.statusText = fmt.Sprintf("SubMenu: animations enabled = %v", w.ctrlAnimateBusy)
				}
				MenuSeparator()
				SubMenu("Jump to Section", func() {
					for _, jump := range []struct {
						page  workbenchPage
						icon  IconGlyph
						label string
					}{
						{pageControls, IcoSliders, "Controls & Split"},
						{pageTabs, IcoPanelTop, "Tab Strips"},
						{pageText, IcoType, "Text & Editor"},
						{pageRich, IcoPalette, "Rich Widgets"},
						{pageLayout, IcoLayoutGrid, "Layout Lab"},
						{pageDrawing, IcoImage, "Drawing Lab"},
					} {
						if MenuItem(jump.icon, jump.label) {
							w.activePage = jump.page
							w.statusText = "Level-2 SubMenu → jumped to " + jump.label
						}
					}
				})
			})
		})
		TooltipFor(GetLastId(), "Batch 2A MenuButton: check/radio items, shortcuts, disabled row, and 2-level cascading SubMenu")

		Filler(1)

		NextAccessName("toolbar_confirm_btn")
		if Button(IcoTriangleAlert, "Confirm") {
			w.openConfirm(
				ToneDanger,
				"Purge Local Cache?",
				"This exercises ConfirmDialog with ToneDanger (default focus lands on Cancel) and restores focus to this button when closed.",
				"Purge Cache",
			)
		}
		TooltipFor(GetLastId(), "Open Batch 2B ToneDanger ConfirmDialog (Cancel focused by default; restores focus via FocusTrap)")

		NextAccessName("toolbar_alert_btn")
		if Button(IcoBell, "Alert") {
			w.openAlert(
				ToneAccent,
				"Batch 2B Alert Dialog",
				"Single-action AlertDialog with FocusTrap keyboard isolation. Press Enter or Escape to dismiss and restore focus.",
			)
		}
		TooltipFor(GetLastId(), "Open Batch 2B AlertDialog (verifies FocusTrap focus restoration)")

		NextAccessName("modal_test_btn")
		if Button(IcoMaximize, "Modal Test") {
			w.showModal = true
			w.statusText = "Opened Modal Test — try the tooltip and right-click ContextMenu inside it."
		}
		TooltipFor(GetLastId(), "Open a Modal containing a tooltipped button and a right-click ContextMenu target (verifies RegisterOverlayPopup above Modal)")

		themeIcon := IcoMoon
		themeLabel := "Dark"
		if w.darkMode {
			themeIcon = IcoSun
			themeLabel = "Light"
		}
		NextAccessName("theme_toggle_btn")
		if Button(themeIcon, themeLabel) {
			w.darkMode = !w.darkMode
			mode := "Light"
			if w.darkMode {
				mode = "Dark"
			}
			w.statusText = "Switched color scheme to " + mode + " mode"
			RequestNextFrame()
		}
		TooltipFor(GetLastId(), "Toggle Light / Dark color scheme live via widgets.SetDarkMode")

		// Right-edge button with TooltipRight so auto-flip is easy to verify.
		NextButtonType(ButtonGhost)
		if Button(IcoInfo, "") {
			w.statusText = "Right-edge toolbar button clicked (hover it to verify right-edge tooltip flip)"
		}
		TooltipExt("Right-edge tooltip (Placement: TooltipRight) — automatically flips left so it stays inside the window.", TooltipAttrs{
			Target:    GetLastId(),
			Placement: TooltipRight,
		})
	})
}

func (w *workbenchState) renderSidebar() {
	rowBadge := fmt.Sprintf("%d", len(w.rows))
	if len(w.rows) >= 1000 {
		rowBadge = fmt.Sprintf("%dk", len(w.rows)/1000)
	}
	navItem := func(page workbenchPage, icon IconGlyph, label string, trailing func()) {
		if NavItemExt(page, label, w.activePage == page, NavItemAttrs{
			Icon:     icon,
			Trailing: trailing,
		}) {
			w.activePage = page
			w.statusText = fmt.Sprintf("Switched section to %q", label)
		}
	}

	NavListExt(NavListAttrs{
		Width: 212,
		Footer: func() {
			Container(Attrs(Row, CrossMid, Gap(6)), func() {
				Icon(IcoCompass, FontSize(12), SubtleText)
				Label("↑/↓ Navigate · Home/End", FontSize(10.5), SubtleText, MaxLines(1), TextEllipsis())
			})
		},
	}, func() {
		NavSection("Data & Scroll")
		navItem(pageTable, IcoTable, "Table", func() {
			Badge(NoIcon, rowBadge, ToneNeutral)
		})
		navItem(pageScroll, IcoScroll, "2D Scroll", nil)

		NavSection("Controls & Text")
		navItem(pageControls, IcoSliders, "Controls & Split", nil)
		navItem(pageTabs, IcoPanelTop, "Tab Strips", func() {
			Label(fmt.Sprintf("%d", len(w.hTabs)), FontSize(11), MutedText)
		})
		navItem(pageText, IcoType, "Text & Editor", nil)
		navItem(pageRich, IcoPalette, "Rich Widgets", nil)
		navItem(pageCursors, IcoMouse, "Cursors & Popups", nil)

		NavSection("Primitives")
		navItem(pageLayout, IcoLayoutGrid, "Layout Lab", nil)
		navItem(pageDrawing, IcoImage, "Drawing Lab", nil)
	})
}

func (w *workbenchState) renderTableTab(rows []*serviceRow, sel *TableSelection, scrollY, scrollX *float32, mainTab bool, tableKey string) {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(12), Gap(10)), func() {
		// Controls bar
		Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(10)), func() {
			if mainTab {
				filterAttrs := DefaultTextInputAttrs()
				filterAttrs.Placeholder = "Filter name, service, region, owner, notes..."
				filterAttrs.MinWidth = 260
				filterAttrs.NoAutoFocus = true
				NextAccessName("table_filter")
				TextInputExt(&w.tableFilter, filterAttrs)
				if w.tableFilter != "" {
					NextButtonType(ButtonGhost)
					if Button(IcoX, "Clear") {
						w.tableFilter = ""
					}
				}

				sizeChoice := w.datasetSize
				SegmentedControl(&sizeChoice, func() {
					SegmentedCell("500 rows", 500)
					SegmentedCell("10,000 rows", 10000)
				})
				if sizeChoice != w.datasetSize {
					w.rebuildDataset(sizeChoice)
					w.statusText = fmt.Sprintf("Switched dataset to %d rows", sizeChoice)
				}
			} else {
				Label(fmt.Sprintf("Filtered workspace slice (%d rows)", len(rows)), FontSize(12), FontWeight(WeightSemibold))
			}

			wasMulti := sel.Multi
			CheckBox(&sel.Multi, "Multi-select")
			if sel.Multi != wasMulti {
				if sel.Multi && sel.Active != nil {
					sel.Select(sel.Active)
				} else if !sel.Multi {
					clear(sel.Selected)
				}
				mode := "Single"
				if sel.Multi {
					mode = "Multi"
				}
				w.statusText = "Table selection mode: " + mode
			}

			if Button(IcoSliders, "Reset widths") {
				clear(w.colWidths)
				w.colWidths = nil
				w.statusText = "Reset caller-owned ColumnWidths to column defaults"
			}
			TooltipFor(GetLastId(), "Clear caller-owned ColumnWidths overrides")

			if sel.Count() > 0 {
				NextButtonType(ButtonSubtle)
				if Button(IcoX, fmt.Sprintf("Clear (%d)", sel.Count())) {
					sel.Clear()
					w.statusText = "Cleared table row selection"
				}
			}

			Filler(1)
			Label("Drag headers to resize · Double-click edge to auto-fit · Shift+Wheel for X · Right-click rows", FontSize(11), MutedText)
		})

		// Outer panel with its own ContextMenu (verifies innermost-wins vs row ContextMenu).
		Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
			ContextMenu(func() {
				if MenuItem(IcoPlus, "Add Sample Row") {
					w.addSampleRow()
				}
				if MenuItem(IcoSliders, "Reset Column Widths") {
					clear(w.colWidths)
					w.colWidths = nil
					w.statusText = "Reset column widths from outer container ContextMenu"
				}
				MenuSeparator()
				if sel.Multi && MenuItem(IcoCheck, fmt.Sprintf("Select All Visible (%d)", len(rows))) {
					if sel.Selected == nil {
						sel.Selected = make(map[any]bool, len(rows))
					}
					clear(sel.Selected)
					for _, r := range rows {
						sel.Selected[r.ID] = true
					}
					if len(rows) > 0 {
						sel.Active = rows[0].ID
						sel.Anchor = rows[0].ID
					}
					w.statusText = fmt.Sprintf("Selected all %d visible rows", len(rows))
				}
				if MenuItem(IcoX, "Clear Selection") {
					sel.Clear()
					w.statusText = "Cleared selection from outer container ContextMenu"
				}
			})

			cols := w.tableColumns()
			activated, ok := TableExt(tableKey, TableAttrs[*serviceRow]{
				RowHeight:     30,
				ColumnWidths:  &w.colWidths,
				Selection:     sel,
				ScrollOffset:  scrollY,
				ScrollOffsetX: scrollX,
				OnRow: func(_ int, row *serviceRow) {
					ContextMenu(func() {
						if MenuItem(IcoEye, fmt.Sprintf("Inspect %s", row.Name)) {
							w.statusText = fmt.Sprintf("Inspect %s (#%d · %s · %s · %.0f ms)", row.Name, row.ID, row.Status, row.Region, row.LatencyMs)
						}
						if MenuItem(IcoCopy, "Duplicate") {
							w.duplicateRow(row, sel)
						}
						pinLabel := "Pin Row"
						if row.Pinned {
							pinLabel = "Unpin Row"
						}
						if MenuItem(IcoPin, pinLabel) {
							row.Pinned = !row.Pinned
							action := "Pinned"
							if !row.Pinned {
								action = "Unpinned"
							}
							w.statusText = fmt.Sprintf("%s %s (#%d)", action, row.Name, row.ID)
						}
						MenuSeparator()
						delLabel := "Delete Row"
						if sel.IsSelected(row.ID) && sel.Count() > 1 {
							delLabel = fmt.Sprintf("Delete %d Selected Rows", sel.Count())
						}
						if MenuItem(IcoTrash, delLabel) {
							w.deleteRows(row, sel)
						}
					})
				},
			}, cols, rows, func(r *serviceRow) any { return r.ID })

			if ok {
				w.statusText = fmt.Sprintf("Activated row #%d (%s — %s in %s)", activated.ID, activated.Name, activated.Status, activated.Region)
			} else if sel.Changed {
				w.statusText = fmt.Sprintf("Selection changed: %d selected (active key: %v)", sel.Count(), sel.Active)
			}
		})
	})
}

func (w *workbenchState) renderScrollBoardTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(12), Gap(10)), func() {
		Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
			Label("ScrollIntoView:", FontSize(12), FontWeight(WeightSemibold))
			jumpBtn := func(label, target, tip string) {
				if Button(IcoCompass, label) {
					w.pendingBoardReveal = target
					w.selectedCard = target
					w.statusText = fmt.Sprintf("ScrollIntoView(%q) requested", target)
				}
				TooltipFor(GetLastId(), tip)
			}
			jumpBtn("Top-Left (A1)", "A1", "Pan 2D board to top-left card A1")
			jumpBtn("Center (E4)", "E4", "Pan 2D board to center card E4")
			jumpBtn("Bottom-Right (J7)", "J7", "Pan 2D board to bottom-right card J7")
			jumpBtn("Target (H5)", "H5", "Pan 2D board to highlighted target card H5")
			NextButtonType(ButtonPrimary)
			jumpBtn("Nested Item #18", "nested-18", "Pan both inner nested scroll list and outer 2D board to Nested Item #18 inside card F4")
			Filler(1)
			Label("2200×1600 board · 2D ScrollBars with corner gap · Shift+Wheel for horizontal pan", FontSize(11), MutedText)
		})

		// Outer 2D scrollable canvas
		Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
			ScrollOnInput()
			ScrollBars()

			ContextMenu(func() {
				if MenuItem(IcoCompass, "Jump to Top-Left (A1)") {
					w.pendingBoardReveal = "A1"
					w.selectedCard = "A1"
					w.statusText = "Board menu → Jump to A1"
				}
				if MenuItem(IcoCompass, "Jump to Center (E4)") {
					w.pendingBoardReveal = "E4"
					w.selectedCard = "E4"
					w.statusText = "Board menu → Jump to E4"
				}
				if MenuItem(IcoCompass, "Jump to Bottom-Right (J7)") {
					w.pendingBoardReveal = "J7"
					w.selectedCard = "J7"
					w.statusText = "Board menu → Jump to J7"
				}
				MenuSeparator()
				if MenuItem(IcoLayers, "Jump to Nested Item #18 (in F4)") {
					w.pendingBoardReveal = "nested-18"
					w.selectedCard = "nested-18"
					w.statusText = "Board menu → ScrollIntoView nested item #18"
				}
			})

			const numRows, numCols = 7, 10
			const cardW, cardH float32 = 200, 204
			Container(Attrs(FixSize(2200, 1600), Pad(20), Gap(16)), func() {
				for r := range numRows {
					Container(Attrs(Row, Gap(16)), func() {
						for c := range numCols {
							code := fmt.Sprintf("%c%d", 'A'+c, r+1)
							isTarget := code == "H5" || code == w.selectedCard
							isNestedHost := code == "F4"
							starred := w.starredCards[code]

							cardSurface := UseSurface(SurfaceCanvas)
							if isTarget {
								cardSurface = UseTone(ToneAccent)
							} else if isNestedHost {
								cardSurface = UseTone(ToneSuccess)
							}

							ContainerWithKey(code, Attrs(cardSurface, FixSize(cardW, cardH), Pad(10), Gap(6), Corners(8), BorderWidth(1), Cursor(CursorPointer)), func() {
								if w.pendingBoardReveal == code {
									ScrollIntoView(CurrentId())
									w.pendingBoardReveal = ""
								}
								if PressAction() {
									w.selectedCard = code
									w.statusText = fmt.Sprintf("Selected 2D board card %s (row %d, col %d)", code, r+1, c+1)
								}

								Tooltip(fmt.Sprintf("Card %s (row %d, col %d) — right-click for card menu (innermost wins over board menu)", code, r+1, c+1))

								ContextMenu(func() {
									if MenuItem(IcoCheck, fmt.Sprintf("Select Card %s", code)) {
										w.selectedCard = code
										w.statusText = fmt.Sprintf("Card menu → Selected %s", code)
									}
									starLabel := "Star Card"
									if starred {
										starLabel = "Unstar Card"
									}
									if MenuItem(IcoStar, starLabel) {
										w.starredCards[code] = !starred
										w.statusText = fmt.Sprintf("Card menu → %s %s", starLabel, code)
									}
									MenuSeparator()
									opp := "J7"
									if r >= numRows/2 && c >= numCols/2 {
										opp = "A1"
									}
									if MenuItem(IcoCompass, fmt.Sprintf("Jump to %s", opp)) {
										w.pendingBoardReveal = opp
										w.selectedCard = opp
										w.statusText = fmt.Sprintf("Card %s menu → Jump to %s", code, opp)
									}
								})

								Container(Attrs(Row, Expand, CrossMid, Gap(6)), func() {
									Label(code, FontSize(14), FontWeight(WeightSemibold))
									if starred {
										Icon(IcoStar, FontSize(12), ToneText(ToneWarning))
									}
									Filler(1)
									Label(fmt.Sprintf("r%d·c%d", r+1, c+1), FontSize(11), MutedText)
								})

								if isNestedHost {
									Label("Nested Scroll Test", FontSize(11), FontWeight(WeightMedium))
									Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(6), BorderWidth(1), Pad(4)), func() {
										ScrollOnInput()
										ScrollBars()
										for item := 1; item <= 24; item++ {
											itemKey := fmt.Sprintf("nested-%d", item)
											rowAttr := Attrs(Row, Expand, CrossMid, Pad2(3, 6), Corners(4))
											if item == 18 {
												rowAttr = AttrsWith(rowAttr, UseTone(ToneAccent))
											}
											ContainerWithKey(itemKey, rowAttr, func() {
												if w.pendingBoardReveal == itemKey {
													ScrollIntoView(CurrentId())
													w.pendingBoardReveal = ""
												}
												Label(fmt.Sprintf("Nested Item #%02d", item), FontSize(11))
											})
										}
									})
								} else {
									if code == "H5" {
										Badge(IcoSparkles, "Target", ToneAccent)
									}
									Label(fmt.Sprintf("Tile #%02d on 2200×1600 canvas", r*numCols+c+1), FontSize(11), MutedText)
									Filler(1)
									Label("Right-click or hover", FontSize(10), SubtleText)
								}
							})
						}
					})
				}
			})
		})
	})
}

func (w *workbenchState) renderCursorsAndPopupsTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(10)), func() {
			// 1. All 14 CursorShape values
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(8), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoMouse, FontSize(14), ToneText(ToneAccent))
					Label("All 14 Native Cursor Shapes (CursorDefault → CursorProgress)", FontSize(13), FontWeight(WeightSemibold))
					Filler(1)
					Label("Hover each tile to inspect its native OS cursor & tooltip", FontSize(11), MutedText)
				})
				Container(Attrs(Row, Wrap, Expand, Gap(6)), func() {
					for i, spec := range allCursorSpecs {
						ContainerWithKey(spec.name, Attrs(
							UseSurface(SurfaceCanvas),
							FixSize(144, 44),
							Pad2(6, 9),
							Gap(1),
							Corners(6),
							BorderWidth(1),
							Cursor(spec.shape),
						), func() {
							if IsHovered() {
								ModAttrs(UseTone(ToneAccent))
							}
							if PressAction() {
								w.statusText = fmt.Sprintf("Clicked cursor tile #%d: %s", i, spec.name)
							}
							Tooltip(fmt.Sprintf("#%d %s — %s", i, spec.name, spec.desc))
							Label(spec.name, FontSize(11.5), FontWeight(WeightSemibold))
							Label(fmt.Sprintf("enum %d", i), FontSize(10), MutedText)
						})
					}
				})
			})

			// 2. Drag-Lock Cursor Test
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(8), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoMove, FontSize(14), ToneText(ToneAccent))
					Label("Drag-Lock Cursor Capture Test", FontSize(13), FontWeight(WeightSemibold))
					Label("Press & drag handle far outside its box — active capture locks the cursor.", FontSize(11), MutedText)
					Filler(1)
					Label(fmt.Sprintf("Offset: %.0f px", w.dragHandlePos), FontSize(11), MutedText)
				})

				Container(Attrs(UseSurface(SurfaceCanvas), Row, CrossMid, Expand, FixHeight(40), Pad2(4, 10), Corners(6), BorderWidth(1)), func() {
					// Left flexible track before handle
					leftW := max(float32(0), min(w.dragHandlePos, 560))
					Element(Attrs(FixSize(leftW, 4), Corners(2), UseTone(ToneAccent)))

					ContainerWithKey("drag-lock-handle", Attrs(
						UseTone(ToneAccent),
						Row, CrossMid, Gap(6),
						Pad2(5, 12),
						Corners(6),
						BorderWidth(1),
						Cursor(CursorEWResize),
					), func() {
						wasActive := IsActive()
						PressAction()
						nowActive := IsActive()
						if nowActive {
							ModAttrs(Cursor(CursorGrabbing), UseSolidTone(ToneAccent))
							if !wasActive {
								w.dragStartMouseX = GetInputState().MousePoint[0]
								w.dragStartPos = w.dragHandlePos
								w.statusText = "Drag-lock active (CursorGrabbing) — drag outside the handle to verify cursor stays locked"
							} else {
								delta := GetInputState().MousePoint[0] - w.dragStartMouseX
								w.dragHandlePos = max(0, min(560, w.dragStartPos+delta))
							}
						} else if wasActive {
							w.statusText = fmt.Sprintf("Drag-lock released at %.0f px", w.dragHandlePos)
						}
						Tooltip("Press & drag horizontally (CursorEWResize → CursorGrabbing locked on capture)")
						Icon(IcoMove, FontSize(12))
						Label("Drag Handle", FontSize(12), FontWeight(WeightSemibold))
					})
				})
			})

			// 3. Standard Widget Cursors & Focus Preservation
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(10), Corners(8), BorderWidth(1)), func() {
				Label("Standard Widget Cursors & TextInput ContextMenu Focus Preservation", FontSize(13), FontWeight(WeightSemibold))

				Container(Attrs(Row, Wrap, CrossMid, Gap(12)), func() {
					if Button(IcoSparkles, "Action") {
						w.statusText = "Standard widget Button clicked"
					}
					TooltipFor(GetLastId(), "Button uses CursorPointer")

					NextButtonDisabled(true)
					Button(NoIcon, "Disabled")
					TooltipFor(GetLastId(), "Disabled Button uses CursorNotAllowed")

					Link("Shirei Docs Link", "https://go.hasen.dev/shirei")
					TooltipFor(GetLastId(), "Link uses CursorPointer")

					CheckBox(&w.sampleCheck, "CheckBox")
					ToggleSwitch(&w.sampleToggle)
					Slider(&w.sampleSlider, SliderAttrs{Max: 100, Step: 1, Width: 150})
					Label(fmt.Sprintf("%.0f%%", w.sampleSlider), FontSize(11), MutedText)
				})

				Container(Attrs(Row, Expand, Gap(12)), func() {
					Container(Attrs(Grow(1), Expand, Gap(6)), func() {
						Label("TextInput (select text, then right-click — focus & selection stay intact):", FontSize(11), MutedText)
						inAttrs := DefaultTextInputAttrs()
						inAttrs.NoAutoFocus = true
						TextInputExt(&w.sampleInput, inAttrs)
						ContextMenuFor(GetLastId(), func() {
							if MenuItem(IcoCopy, "Uppercase Text") {
								w.sampleInput = strings.ToUpper(w.sampleInput)
								w.statusText = "ContextMenu action on TextInput: converted to uppercase (focus preserved)"
							}
							if MenuItem(IcoSparkles, "Reset Sample Text") {
								w.sampleInput = "Select part of this text, then right-click to test focus preservation"
								w.statusText = "ContextMenu action on TextInput: reset text"
							}
						})

						Label("TextArea (CursorText):", FontSize(11), MutedText)
						areaAttrs := DefaultMultilineTextInputAttrs()
						areaAttrs.NoAutoFocus = true
						areaAttrs.Rows = 2
						TextInputExt(&w.sampleArea, areaAttrs)
					})

					Container(Attrs(FixWidth(440), Gap(6)), func() {
						Label("TextEditor (CursorText + themed scrollbars):", FontSize(11), MutedText)
						Container(Attrs(UseSurface(SurfaceCanvas), Expand, FixHeight(112), Extrinsic, Clip, Corners(6), BorderWidth(1)), func() {
							TextEditorExt(&w.sampleDoc, TextEditorAttrs{
								TextStyle:   TextStyle(Fonts(Monospace...), FontSize(12)),
								LineNumbers: true,
								NoAutoFocus: true,
							})
						})
					})
				})
			})

			// 4. Four-Corner Edge-Flip Placement Playground
			Container(Attrs(UseSurface(SurfacePanel), Expand, Pad(12), Gap(8), Corners(8), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Label("Edge-Flip Placement Playground (MenuButton · Tooltip · ContextMenu)", FontSize(13), FontWeight(WeightSemibold))
					Filler(1)
					Label("Test hover, click, and right-click near all 4 edges", FontSize(11), MutedText)
				})

				renderCornerCluster := func(cornerName string, tipPlacement TooltipPlacement) {
					Container(Attrs(UseSurface(SurfaceCanvas), Row, CrossMid, Gap(8), Pad(8), Corners(6), BorderWidth(1)), func() {
						ContextMenu(func() {
							if MenuItem(IcoCompass, cornerName+": Primary Action") {
								w.statusText = cornerName + " ContextMenu → Primary Action"
							}
							if MenuItem(IcoInfo, cornerName+": Inspect Placement") {
								w.statusText = cornerName + " ContextMenu → Inspect Placement"
							}
							MenuSeparator()
							if MenuItem(IcoCheck, cornerName+": Done") {
								w.statusText = cornerName + " ContextMenu → Done"
							}
						})
						MenuButton(MenuIcon, cornerName, func() {
							if MenuItem(IcoSparkles, cornerName+" Item 1") {
								w.statusText = cornerName + " MenuButton → Item 1"
							}
							if MenuItem(IcoCode, cornerName+" Item 2") {
								w.statusText = cornerName + " MenuButton → Item 2"
							}
							if MenuItem(IcoTerminal, cornerName+" Item 3") {
								w.statusText = cornerName + " MenuButton → Item 3"
							}
						})
						Badge(IcoInfo, "Tip / R-Click", ToneNeutral)
						TooltipExt(fmt.Sprintf("%s edge tooltip — auto-flips when clipped by window edges.", cornerName), TooltipAttrs{
							Target:    GetLastId(),
							Placement: tipPlacement,
						})
					})
				}

				Container(Attrs(Row, Expand, CrossMid), func() {
					renderCornerCluster("Top-Left", TooltipLeft)
					Filler(1)
					renderCornerCluster("Top-Right", TooltipRight)
				})
				Container(Attrs(Row, Expand, CrossMid), func() {
					renderCornerCluster("Bottom-Left", TooltipBottom)
					Filler(1)
					renderCornerCluster("Bottom-Right", TooltipBottom)
				})
			})
		})
	})
}

func (w *workbenchState) renderModalTest() {
	Modal(420, func() {
		w.showModal = false
		w.statusText = "Dismissed Modal Test"
	}, func() {
		Label("Modal Overlay Layering Test", FontSize(15), FontWeight(WeightSemibold))
		Label("Tooltips and ContextMenus inside this Modal render at a higher popup layer via RegisterOverlayPopup.", FontSize(12), MutedText)

		inAttrs := DefaultTextInputAttrs()
		inAttrs.MinWidth = 372
		inAttrs.NoAutoFocus = true
		TextInputExt(&w.modalInput, inAttrs)

		Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad(12), Gap(4), Corners(6), BorderWidth(1), Cursor(CursorPointer)), func() {
			Tooltip("Hover tooltip above Modal — verified via RegisterOverlayPopup")
			ContextMenu(func() {
				if MenuItem(IcoSparkles, "Trigger Modal Context Action") {
					w.statusText = "Triggered ContextMenu item from inside Modal!"
				}
				if MenuItem(IcoSun, "Toggle Dark Mode") {
					w.darkMode = !w.darkMode
					w.statusText = "Toggled dark mode from Modal ContextMenu"
					RequestNextFrame()
				}
				MenuSeparator()
				if MenuItem(IcoX, "Close Modal") {
					w.showModal = false
					w.statusText = "Closed Modal from its own ContextMenu"
				}
			})
			Label("Right-Click ContextMenu Target", FontSize(12), FontWeight(WeightSemibold))
			Label("Right-click anywhere on this card — the ContextMenu appears cleanly above the Modal.", FontSize(11), MutedText)
		})

		Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
			if Button(IcoInfo, "Hover Me") {
				w.statusText = "Clicked tooltipped button inside Modal"
			}
			TooltipFor(GetLastId(), "Tooltip rendered above Modal backdrop and dialog card")
			Filler(1)
			NextButtonType(ButtonPrimary)
			if Button(NoIcon, "Done") {
				w.showModal = false
				w.statusText = "Closed Modal Test"
			}
		})
	})
}

func (w *workbenchState) renderStatusStrip() {
	mode := "Light"
	if w.darkMode {
		mode = "Dark"
	}
	selCount := w.tableSel.Count()
	shownRows := len(w.getFilteredRows())
	if w.activePage == pageTabs {
		if tab := findStripTab(w.hTabs, &w.activeHTabID); tab != nil && tab.kind == stripTabSlice {
			selCount = tab.sel.Count()
			shownRows = len(w.sliceRows(tab.sliceKind))
		}
	}

	Container(Attrs(UseSurface(SurfaceToolbar), Row, Expand, CrossMid, Pad2(5, 12), Gap(12)), func() {
		Icon(IcoTerminal, FontSize(12), MutedText)
		Container(Attrs(Grow(1), Clip), func() {
			Label(w.statusText, FontSize(11), MaxLines(1), TextEllipsis())
		})
		if len(w.lastDroppedFiles) > 0 {
			VDivider()
			Badge(IcoUpload, fmt.Sprintf("Dropped: %s", w.lastDroppedFiles[0]), ToneSuccess)
			TooltipFor(GetLastId(), "DroppedFiles:\n"+strings.Join(w.lastDroppedFiles, "\n"))
		} else {
			VDivider()
			Label("Drop files anywhere", FontSize(11), SubtleText)
		}
		VDivider()
		Label(fmt.Sprintf("Selected: %d", selCount), FontSize(11), MutedText)
		Label(fmt.Sprintf("Rows: %d/%d", shownRows, len(w.rows)), FontSize(11), MutedText)
		Label("Theme: "+mode, FontSize(11), MutedText)
	})
}

var workbench = newWorkbenchState()

func RootView() {
	workbench.render()
}

func selectTabByName(w *workbenchState, name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "table":
		w.activePage = pageTable
	case "scroll":
		w.activePage = pageScroll
	case "controls":
		w.activePage = pageControls
	case "tabs":
		w.activePage = pageTabs
		w.activeHTabID = 1
	case "text":
		w.activePage = pageText
	case "rich":
		w.activePage = pageRich
	case "cursors":
		w.activePage = pageCursors
	case "layout":
		w.activePage = pageLayout
	case "drawing":
		w.activePage = pageDrawing
	case "prod", "production":
		w.activePage = pageTabs
		w.activeHTabID = 2
	case "notes", "runbook":
		w.activePage = pageTabs
		w.activeHTabID = 3
	default:
		return false
	}
	return true
}

func main() {
	pngPath := flag.String("png", "", "write one settled frame to PATH and exit")
	tabFlag := flag.String("tab", "table", "initial section: table, scroll, controls, tabs, text, rich, cursors, layout, drawing")
	flag.BoolVar(&workbench.darkMode, "dark", false, "start in dark mode")
	flag.Parse()

	if !selectTabByName(workbench, *tabFlag) {
		fmt.Fprintf(os.Stderr, "unknown --tab %q (valid: table, scroll, controls, tabs, text, rich, cursors, layout, drawing)\n", *tabFlag)
		os.Exit(2)
	}

	if *pngPath != "" {
		if err := RenderToPNG(*pngPath, 1120, 740, RootView); err != nil {
			fmt.Println("render failed:", err)
			os.Exit(1)
		}
		return
	}

	app.SetupWindow("Shirei Workbench", 1120, 740)
	app.SetupDrive()
	app.Run(RootView)
}
