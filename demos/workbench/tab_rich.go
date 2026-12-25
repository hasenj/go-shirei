package main

import (
	"fmt"
	"time"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

type repoNode struct {
	Path     string
	Name     string
	Kind     string // "dir", "go", "md", "shader"
	SizeText string
	Children []*repoNode
}

func buildSampleRepoTree() []*repoNode {
	dir := func(path, name string, children ...*repoNode) *repoNode {
		return &repoNode{Path: path, Name: name, Kind: "dir", Children: children}
	}
	file := func(path, name, kind, size string) *repoNode {
		return &repoNode{Path: path, Name: name, Kind: kind, SizeText: size}
	}
	return []*repoNode{
		dir("shirei", "shirei",
			file("shirei/shirei.go", "shirei.go", "go", "124 KB"),
			file("shirei/attrs.go", "attrs.go", "go", "38 KB"),
			file("shirei/text.go", "text.go", "go", "62 KB"),
			file("shirei/vector.go", "vector.go", "go", "31 KB"),
			file("shirei/softrender.go", "softrender.go", "go", "44 KB"),
			file("shirei/images.go", "images.go", "go", "34 KB"),
			dir("shirei/widgets", "widgets",
				file("shirei/widgets/table.go", "table.go", "go", "29 KB"),
				file("shirei/widgets/menu.go", "menu.go", "go", "26 KB"),
				file("shirei/widgets/select.go", "select.go", "go", "14 KB"),
				file("shirei/widgets/splitpane.go", "splitpane.go", "go", "13 KB"),
				file("shirei/widgets/dialog.go", "dialog.go", "go", "10 KB"),
				file("shirei/widgets/tree.go", "tree.go", "go", "19 KB"),
				file("shirei/widgets/spinbox.go", "spinbox.go", "go", "18 KB"),
				file("shirei/widgets/colorpicker.go", "colorpicker.go", "go", "22 KB"),
				file("shirei/widgets/calendar.go", "calendar.go", "go", "21 KB"),
				file("shirei/widgets/texteditor.go", "texteditor.go", "go", "71 KB"),
			),
			dir("shirei/gpurender", "gpurender",
				file("shirei/gpurender/drawlist.go", "drawlist.go", "go", "24 KB"),
				file("shirei/gpurender/atlas.go", "atlas.go", "go", "15 KB"),
				file("shirei/gpurender/metal_common.m", "metal_common.m", "shader", "11 KB"),
				file("shirei/gpurender/gles_shader.go", "gles_shader.go", "shader", "9 KB"),
				file("shirei/gpurender/d3d11_windows.go", "d3d11_windows.go", "go", "18 KB"),
			),
			dir("shirei/backends", "backends",
				dir("shirei/backends/cocoa", "cocoabackend",
					file("shirei/backends/cocoa/cocoa_darwin.go", "cocoa_darwin.go", "go", "28 KB"),
					file("shirei/backends/cocoa/cocoa_appkit_darwin.go", "cocoa_appkit_darwin.go", "go", "22 KB"),
				),
				dir("shirei/backends/win32", "win32backend",
					file("shirei/backends/win32/win32backend_windows.go", "win32backend_windows.go", "go", "35 KB"),
				),
				dir("shirei/backends/wayland", "waylandbackend",
					file("shirei/backends/wayland/waylandclipboard_linux.go", "waylandclipboard_linux.go", "go", "16 KB"),
				),
				dir("shirei/backends/x11", "x11backend",
					file("shirei/backends/x11/x11input.go", "x11input.go", "go", "19 KB"),
				),
				dir("shirei/backends/js", "jsbackend",
					file("shirei/backends/js/input.go", "input.go", "go", "24 KB"),
				),
			),
			dir("shirei/demos", "demos",
				dir("shirei/demos/workbench", "workbench",
					file("shirei/demos/workbench/main.go", "main.go", "go", "41 KB"),
					file("shirei/demos/workbench/tab_controls.go", "tab_controls.go", "go", "11 KB"),
					file("shirei/demos/workbench/tab_text.go", "tab_text.go", "go", "9 KB"),
					file("shirei/demos/workbench/tab_rich.go", "tab_rich.go", "go", "12 KB"),
					file("shirei/demos/workbench/tab_layout.go", "tab_layout.go", "go", "13 KB"),
					file("shirei/demos/workbench/tab_drawing.go", "tab_drawing.go", "go", "15 KB"),
				),
			),
			file("shirei/README.md", "README.md", "md", "6 KB"),
		),
	}
}

func setAllExpanded(nodes []*repoNode, expanded map[any]bool, open bool) {
	for _, n := range nodes {
		if len(n.Children) > 0 {
			expanded[n.Path] = open
			setAllExpanded(n.Children, expanded, open)
		}
	}
}

func (w *workbenchState) renderRichWidgetsTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(10)), func() {
		SplitPaneExt(&w.richSplitH, SplitPaneAttrs{
			DefaultRatio: 0.36,
			MinFirst:     260,
			MinSecond:    380,
		}, func() {
			w.renderRichTreePane()
		}, func() {
			w.renderRichEditorsPane()
		})
	})
}

func (w *workbenchState) renderRichTreePane() {
	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1), Pad(10), Gap(8)), func() {
		Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
			Icon(IcoFolderOpen, FontSize(14), ToneText(ToneAccent))
			Label("TreeView (Virtualized)", FontSize(13), FontWeight(WeightSemibold))
			Filler(1)
			Badge(NoIcon, fmt.Sprintf("%d sel", w.treeSel.Count()), ToneNeutral)
		})

		Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
			wasMulti := w.treeSel.Multi
			CheckBox(&w.treeSel.Multi, "Multi-select")
			if w.treeSel.Multi != wasMulti && !w.treeSel.Multi {
				clear(w.treeSel.Selected)
			}
			CheckBox(&w.menuShowGuides, "Guides")
			Filler(1)
			if CtrlButton(NoIcon, "Expand", true) {
				setAllExpanded(w.treeRoots, w.treeExpanded, true)
				w.statusText = "TreeView: expanded all folders"
			}
			if CtrlButton(NoIcon, "Collapse", true) {
				setAllExpanded(w.treeRoots, w.treeExpanded, false)
				w.treeExpanded["shirei"] = true
				w.statusText = "TreeView: collapsed subfolders"
			}
		})

		Container(Attrs(UseSurface(SurfaceCanvas), Grow(1), Expand, Extrinsic, Clip, Corners(6), BorderWidth(1)), func() {
			activated, ok := TreeViewExt("workbench-repo-tree", TreeAttrs[*repoNode]{
				RowHeight:    26,
				ShowGuides:   w.menuShowGuides,
				Expanded:     &w.treeExpanded,
				Selection:    &w.treeSel,
				ScrollOffset: &w.treeScrollY,
				OnNode: func(_ int, node *repoNode, info TreeNodeInfo) {
					ContextMenu(func() {
						if MenuItem(IcoEye, "Inspect "+node.Name) {
							w.statusText = fmt.Sprintf("Tree node: %s (depth %d, kind=%s)", node.Path, info.Depth, node.Kind)
						}
						if info.HasChildren {
							toggleLbl := "Expand Folder"
							if info.Expanded {
								toggleLbl = "Collapse Folder"
							}
							if MenuItem(IcoFolderOpen, toggleLbl) {
								w.treeExpanded[node.Path] = !info.Expanded
								w.statusText = fmt.Sprintf("Tree ContextMenu: %s %s", toggleLbl, node.Path)
							}
						}
						starred := w.treeStarred[node.Path]
						starLbl := "Star Node"
						if starred {
							starLbl = "Unstar Node"
						}
						if MenuItem(IcoStar, starLbl) {
							w.treeStarred[node.Path] = !starred
							w.statusText = fmt.Sprintf("Tree ContextMenu: %s (%s)", starLbl, node.Path)
						}
						MenuSeparator()
						if MenuItem(IcoCopy, "Report Full Path") {
							w.statusText = "Copied path: " + node.Path
						}
					})
				},
			},
				w.treeRoots,
				func(n *repoNode) []*repoNode { return n.Children },
				func(n *repoNode) any { return n.Path },
				func(n *repoNode) {
					Container(Attrs(Row, Expand, CrossMid, Gap(6)), func() {
						switch n.Kind {
						case "dir":
							ico := IcoFolder
							if w.treeExpanded[n.Path] {
								ico = IcoFolderOpen
							}
							Icon(ico, FontSize(12), ToneText(ToneAccent))
						case "shader":
							Icon(IcoSparkles, FontSize(12), ToneText(ToneWarning))
						case "md":
							Icon(IcoFileText, FontSize(12), ToneText(ToneSuccess))
						default:
							Icon(IcoFileCode, FontSize(12), MutedText)
						}
						Label(n.Name, FontSize(12))
						if w.treeStarred[n.Path] {
							Icon(IcoStar, FontSize(10.5), ToneText(ToneWarning))
						}
						Filler(1)
						if n.SizeText != "" {
							Label(n.SizeText, FontSize(10.5), SubtleText)
						}
					})
				},
			)
			if ok {
				w.statusText = "TreeView activated: " + activated.Path
			} else if w.treeSel.Changed {
				w.statusText = fmt.Sprintf("TreeView selection: %v (%d selected)", w.treeSel.Active, w.treeSel.Count())
			}
		})

		Label("Arrow keys navigate · Right/Left expand/collapse · Right-click any node for ContextMenu", FontSize(10.5), MutedText)
	})
}

func (w *workbenchState) renderRichEditorsPane() {
	minDate := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	maxDate := time.Date(2026, time.August, 31, 0, 0, 0, 0, time.UTC)

	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			// 1. SpinBox card
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoSliders, FontSize(14), ToneText(ToneAccent))
					Label("SpinBox[T] (Int · Float · Prefix/Unit · ReadOnly · Disabled)", FontSize(13), FontWeight(WeightSemibold))
				})
				Container(Attrs(Expand, Grid(2), GridGap(10, 8)), func() {
					if SpinBoxExt(&w.spinPort, SpinBoxAttrs[int]{
						Min:    1024,
						Max:    65535,
						Step:   1,
						Prefix: "Port:",
					}) {
						w.statusText = fmt.Sprintf("SpinBox Port = %d", w.spinPort)
					}

					if SpinBoxExt(&w.spinScale, SpinBoxAttrs[float64]{
						Min:      0.25,
						Max:      4.0,
						Step:     0.25,
						Decimals: 2,
						Prefix:   "Scale:",
						Unit:     "x",
					}) {
						w.statusText = fmt.Sprintf("SpinBox Scale = %.2fx", w.spinScale)
					}

					if SpinBoxExt(&w.spinPercent, SpinBoxAttrs[int]{
						Min:  0,
						Max:  100,
						Step: 5,
						Unit: "%",
					}) {
						w.statusText = fmt.Sprintf("SpinBox Percent = %d%%", w.spinPercent)
					}

					SpinBoxExt(&w.spinReadOnly, SpinBoxAttrs[int]{
						Prefix:   "RO:",
						ReadOnly: true,
					})

					SpinBoxExt(&w.spinDisabled, SpinBoxAttrs[int]{
						Prefix:   "Off:",
						Disabled: true,
					})
				})
				Label("Tip: use Up/Down arrows, mouse wheel over focused field, or hold +/- stepper buttons.", FontSize(11), MutedText)
			})

			// 2. ColorPicker & ColorPickerButton card
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Gap(8)), func() {
					Icon(IcoPalette, FontSize(14), ToneText(ToneAccent))
					Label("ColorPicker & ColorPickerButton (Live HSLA Swatch)", FontSize(13), FontWeight(WeightSemibold))
				})

				Container(Attrs(Row, Wrap, Expand, Gap(16)), func() {
					if ColorPickerExt(&w.pickedColor, ColorPickerAttrs{
						Width:       228,
						PadHeight:   132,
						ShowPresets: true,
					}) {
						w.statusText = fmt.Sprintf("ColorPicker HSLA(%.0f, %.0f%%, %.0f%%, %.2f)",
							w.pickedColor[0], w.pickedColor[1], w.pickedColor[2], w.pickedColor[3])
					}

					Container(Attrs(Grow(1), MinWidth(220), Gap(10)), func() {
						Label("Popup triggers bound to the same Vec4:", FontSize(11.5), MutedText)
						Container(Attrs(Row, Wrap, CrossMid, Gap(10)), func() {
							if ColorPickerButtonExt(&w.pickedColor, ColorPickerButtonAttrs{
								ColorPickerAttrs: ColorPickerAttrs{ShowPresets: true},
							}) {
								w.statusText = "ColorPickerButton updated live swatch color"
							}
							if ColorPickerButtonExt(&w.pickedColor, ColorPickerButtonAttrs{
								ColorPickerAttrs: ColorPickerAttrs{ShowPresets: true},
								SwatchOnly:       true,
							}) {
								w.statusText = "SwatchOnly ColorPickerButton updated color"
							}
						})

						// Live preview swatch card
						Container(Attrs(
							Expand,
							FixHeight(96),
							Pad(12),
							Corners(8),
							BorderWidth(1),
							BackgroundVec(w.pickedColor),
						), func() {
							Label("Live Swatch Preview", FontSize(13), FontWeight(WeightSemibold), TextColor(0, 0, 100, 1))
							Label(fmt.Sprintf("H=%.0f°  S=%.0f%%  L=%.0f%%  A=%.2f",
								w.pickedColor[0], w.pickedColor[1], w.pickedColor[2], w.pickedColor[3]),
								FontSize(11.5), TextColor(0, 0, 100, 0.9))
						})
					})
				})
			})

			// 3. Calendar & DatePicker card
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(10), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
					Icon(IcoCalendar, FontSize(14), ToneText(ToneAccent))
					Label("Calendar & DatePicker (Trigger · Editable · Clearable · Min/Max Bounds)", FontSize(13), FontWeight(WeightSemibold))
					Filler(1)
					CheckBox(&w.calMondayFirst, "Week starts Monday")
				})

				firstDay := time.Sunday
				if w.calMondayFirst {
					firstDay = time.Monday
				}
				calAttrs := CalendarAttrs{
					MinDate:      minDate,
					MaxDate:      maxDate,
					FirstWeekday: firstDay,
				}

				Container(Attrs(Row, Wrap, Expand, Gap(16)), func() {
					if CalendarExt(&w.selectedDate, calAttrs) {
						w.statusText = "Inline Calendar selected: " + w.selectedDate.Format("2006-01-02")
					}

					Container(Attrs(Grow(1), MinWidth(220), Gap(12)), func() {
						Container(Attrs(Expand, Gap(4)), func() {
							Label("DatePicker (button trigger, clearable, 2026-03-01..2026-08-31):", FontSize(11), MutedText)
							if DatePickerExt(&w.selectedDate, DatePickerAttrs{
								CalendarAttrs: calAttrs,
								Clearable:     true,
								MinWidth:      190,
							}) {
								if w.selectedDate.IsZero() {
									w.statusText = "DatePicker cleared"
								} else {
									w.statusText = "DatePicker selected: " + w.selectedDate.Format("2006-01-02")
								}
							}
						})

						Container(Attrs(Expand, Gap(4)), func() {
							Label("DatePicker (Editable input + calendar trigger + clearable):", FontSize(11), MutedText)
							if DatePickerExt(&w.editableDate, DatePickerAttrs{
								CalendarAttrs: calAttrs,
								Editable:      true,
								Clearable:     true,
								MinWidth:      210,
							}) {
								if w.editableDate.IsZero() {
									w.statusText = "Editable DatePicker cleared"
								} else {
									w.statusText = "Editable DatePicker set: " + w.editableDate.Format("2006-01-02")
								}
							}
						})

						selText := "(none)"
						if !w.selectedDate.IsZero() {
							selText = w.selectedDate.Format("Mon, 02 Jan 2006")
						}
						editText := "(none)"
						if !w.editableDate.IsZero() {
							editText = w.editableDate.Format("Mon, 02 Jan 2006")
						}
						Label("Primary date: "+selText, FontSize(11.5), MutedText)
						Label("Editable date: "+editText, FontSize(11.5), MutedText)
					})
				})
			})
		})
	})
}
