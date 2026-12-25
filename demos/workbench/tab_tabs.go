package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

type stripTabKind uint8

const (
	stripTabInfo stripTabKind = iota
	stripTabSlice
	stripTabNote
)

type stripTab struct {
	id        int
	kind      stripTabKind
	icon      IconGlyph
	title     string
	summary   string
	closable  bool
	disabled  bool
	sliceKind string
	note      string
	sel       TableSelection
	scrollY   float32
	scrollX   float32
}

func (w *workbenchState) initTabStripsData() {
	w.hTabs = []stripTab{
		{
			id: 1, kind: stripTabInfo, icon: IcoLayers, title: "Overview",
			summary: "Horizontal TabStrip supports Shift+Wheel scrolling, Left/Right/Home/End roving focus, active-tab ScrollIntoView, icons, disabled items, and TabCloseButton.",
		},
		{
			id: 2, kind: stripTabSlice, icon: IcoServer, title: "Production", closable: true, sliceKind: "prod",
			sel: TableSelection{Multi: true},
		},
		{
			id: 3, kind: stripTabNote, icon: IcoFileText, title: "Runbook Notes", closable: true,
			note: "Incident triage checklist:\n1. Verify p95 latency spikes in Production tab.\n2. Right-click degraded nodes to inspect or pin.\n3. Use TabStrip '+' or 'Last' to test ScrollIntoView.\n4. Drop any file onto the window to verify FrameInput.DroppedFiles.",
		},
		{
			id: 4, kind: stripTabInfo, icon: IcoActivity, title: "Metrics", closable: true,
			summary: "Real-time latency percentiles, throughput histograms, and saturation alerts for active edge clusters.",
		},
		{
			id: 5, kind: stripTabInfo, icon: IcoRocket, title: "Deployments", closable: true,
			summary: "Rolling canary release status across us-east-1, us-west-2, eu-west-1, and ap-northeast-1 shards.",
		},
		{
			id: 6, kind: stripTabInfo, icon: IcoBell, title: "Alerts", closable: true,
			summary: "Active alert routing rules and escalation policies for on-call responders.",
		},
		{
			id: 7, kind: stripTabInfo, icon: IcoShield, title: "Audit Log", closable: true,
			summary: "Immutable operator activity feed with actor, resource scope, and request correlation IDs.",
		},
		{
			id: 8, kind: stripTabInfo, icon: IcoLock, title: "Archive (Locked)", disabled: true,
			summary: "Disabled tab — skipped by keyboard navigation and non-interactive.",
		},
		{
			id: 9, kind: stripTabInfo, icon: IcoDatabase, title: "Quotas", closable: true,
			summary: "Per-region compute, storage, and concurrent connection quotas.",
		},
	}
	w.activeHTabID = 1
	w.nextHTabID = 10

	w.vTabs = []stripTab{
		{
			id: 1, icon: IcoSettings, title: "General",
			summary: "Vertical TabStrip lays out full-width rows with a 2px left-edge active indicator, right-side divider, vertical scrollbar, and Up/Down/Home/End keyboard focus.",
		},
		{
			id: 2, icon: IcoCpu, title: "Cluster Runtime & Autoscaling Policies", closable: true,
			summary: "Long vertical tab labels truncate cleanly with MaxLines(1) + TextEllipsis() so trailing controls like TabCloseButton always align flush to the right edge.",
		},
		{
			id: 3, icon: IcoKey, title: "API Keys", closable: true,
			summary: "Scoped personal and service access tokens with rotation schedules.",
		},
		{
			id: 4, icon: IcoGlobe, title: "Network & Ingress", closable: true,
			summary: "TLS termination, custom domains, and edge rate-limit thresholds.",
		},
		{
			id: 5, icon: IcoLock, title: "Legacy v1 (Disabled)", disabled: true,
			summary: "Disabled vertical tab — muted label, default cursor, skipped by Up/Down navigation.",
		},
		{
			id: 6, icon: IcoDatabase, title: "Storage Volumes", closable: true,
			summary: "Replicated block storage snapshots and automatic retention policies.",
		},
		{
			id: 7, icon: IcoBell, title: "Webhooks", closable: true,
			summary: "Signed outbound event delivery endpoints with retry backoff logs.",
		},
		{
			id: 8, icon: IcoTerminal, title: "Diagnostics", closable: true,
			summary: "Live trace sampling, heap profiling hooks, and runtime build metadata.",
		},
	}
	w.activeVTabID = 1
	w.nextVTabID = 9
}

func findStripTab(tabs []stripTab, activeID *int) *stripTab {
	for i := range tabs {
		if tabs[i].id == *activeID && !tabs[i].disabled {
			return &tabs[i]
		}
	}
	for i := range tabs {
		if !tabs[i].disabled {
			*activeID = tabs[i].id
			return &tabs[i]
		}
	}
	return nil
}

func (w *workbenchState) renderTabStripsTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(12), Gap(12)), func() {
		// 1. Horizontal TabStrip showcase
		Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
			Container(Attrs(Row, Expand, CrossMid, Pad2(8, 12), Gap(8)), func() {
				Icon(IcoPanelTop, FontSize(14), ToneText(ToneAccent))
				Label("Horizontal TabStrip", FontSize(13), FontWeight(WeightSemibold))
				Badge(NoIcon, fmt.Sprintf("%d tabs", len(w.hTabs)), ToneNeutral)
				Filler(1)
				Label("Shift+Wheel scrolls · Left/Right/Home/End · '+' adds & reveals · 'Last' scrolls tail into view", FontSize(11), MutedText)
			})
			HDivider()

			closeID := 0
			TabStrip(func() {
				for i := range w.hTabs {
					tab := &w.hTabs[i]
					selected := tab.id == w.activeHTabID
					var extra func()
					if !tab.disabled {
						extra = func() {
							Tooltip(fmt.Sprintf("Tab: %s (Shift+Wheel scrolls strip)", tab.title))
							if tab.closable {
								if TabCloseButton() {
									closeID = tab.id
								}
							}
						}
					}
					if TabItemExt(tab.id, tab.title, selected, TabItemAttrs{
						Icon:     tab.icon,
						Disabled: tab.disabled,
					}, extra) {
						w.activeHTabID = tab.id
						w.statusText = fmt.Sprintf("Switched horizontal tab to %q", tab.title)
					}
				}
			}, func() {
				Container(Attrs(Row, CrossMid, Gap(6)), func() {
					if CtrlButton(IcoPlus, "", true) {
						id := w.nextHTabID
						w.nextHTabID++
						title := fmt.Sprintf("Scratch %d", id-9)
						w.hTabs = append(w.hTabs, stripTab{
							id:       id,
							kind:     stripTabNote,
							icon:     IcoFileText,
							title:    title,
							closable: true,
							note:     fmt.Sprintf("Created %s at %s.", title, time.Now().Format("15:04:05")),
						})
						w.activeHTabID = id
						w.statusText = fmt.Sprintf("Added and scrolled to new horizontal tab %q", title)
					}
					TooltipFor(GetLastId(), "Add a new tab at the end and scroll it into view")

					if CtrlButton(IcoCompass, "Last", true) {
						for i := len(w.hTabs) - 1; i >= 0; i-- {
							if !w.hTabs[i].disabled {
								w.activeHTabID = w.hTabs[i].id
								w.statusText = fmt.Sprintf("Jumped to last tab %q (ScrollIntoView)", w.hTabs[i].title)
								break
							}
						}
					}
					TooltipFor(GetLastId(), "Select the rightmost enabled tab to verify horizontal ScrollIntoView")
				})
			})

			if closeID != 0 {
				for i := range w.hTabs {
					if w.hTabs[i].id == closeID {
						closedTitle := w.hTabs[i].title
						w.hTabs = slices.Delete(w.hTabs, i, i+1)
						if w.activeHTabID == closeID {
							w.activeHTabID = 0
							if i < len(w.hTabs) && !w.hTabs[i].disabled {
								w.activeHTabID = w.hTabs[i].id
							} else if i > 0 && !w.hTabs[i-1].disabled {
								w.activeHTabID = w.hTabs[i-1].id
							}
						}
						w.statusText = fmt.Sprintf("Closed horizontal tab %q", closedTitle)
						break
					}
				}
			}

			// Active horizontal tab body
			Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
				tab := findStripTab(w.hTabs, &w.activeHTabID)
				if tab == nil {
					Container(Attrs(Grow(1), Expand, Center), func() {
						Label("No open horizontal tabs — click '+' to add one.", FontSize(12), MutedText)
					})
					return
				}
				switch tab.kind {
				case stripTabSlice:
					w.renderTableTab(w.sliceRows(tab.sliceKind), &tab.sel, &tab.scrollY, &tab.scrollX, false, fmt.Sprintf("slice-%d", tab.id))
				case stripTabNote:
					w.renderNoteTab(tab)
				default:
					Container(Attrs(Grow(1), Expand, Pad(14), Gap(8)), func() {
						Container(Attrs(Row, CrossMid, Gap(8)), func() {
							Icon(tab.icon, FontSize(16), ToneText(ToneAccent))
							Label(tab.title, FontSize(14), FontWeight(WeightSemibold))
							if tab.closable {
								Badge(NoIcon, "Closable", ToneNeutral)
							} else {
								Badge(NoIcon, "Pinned", ToneAccent)
							}
						})
						Label(tab.summary, FontSize(12), MutedText)
					})
				}
			})
		})

		// 2. Vertical TabStrip showcase
		Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
			Container(Attrs(Row, Expand, CrossMid, Pad2(8, 12), Gap(8)), func() {
				Icon(IcoPanelLeft, FontSize(14), ToneText(ToneAccent))
				Label("Vertical TabStrip", FontSize(13), FontWeight(WeightSemibold))
				Badge(NoIcon, fmt.Sprintf("%d tabs", len(w.vTabs)), ToneNeutral)
				Filler(1)
				Label("TabStripExt(Vertical: true) · Icons, ellipsis, close buttons, disabled skip & Up/Down/Home/End nav", FontSize(11), MutedText)
			})
			HDivider()

			Container(Attrs(Row, Grow(1), Expand, Extrinsic, Clip), func() {
				closeVID := 0
				TabStripExt(TabStripAttrs{Vertical: true, Width: 215}, func() {
					for i := range w.vTabs {
						tab := &w.vTabs[i]
						selected := tab.id == w.activeVTabID
						var extra func()
						if tab.closable && !tab.disabled {
							extra = func() {
								if TabCloseButton() {
									closeVID = tab.id
								}
							}
						}
						if TabItemExt(tab.id, tab.title, selected, TabItemAttrs{
							Icon:     tab.icon,
							Disabled: tab.disabled,
						}, extra) {
							w.activeVTabID = tab.id
							w.statusText = fmt.Sprintf("Switched vertical tab to %q", tab.title)
						}
					}
				}, func() {
					Container(Attrs(Row, Expand, CrossMid, Gap(6)), func() {
						if CtrlButton(IcoPlus, "Add Tab", true) {
							id := w.nextVTabID
							w.nextVTabID++
							title := fmt.Sprintf("Custom Panel %d", id-8)
							w.vTabs = append(w.vTabs, stripTab{
								id:       id,
								icon:     IcoSparkles,
								title:    title,
								closable: true,
								summary:  fmt.Sprintf("Dynamically appended vertical tab %q — automatically scrolled into view on selection.", title),
							})
							w.activeVTabID = id
							w.statusText = fmt.Sprintf("Added vertical tab %q", title)
						}
						Filler(1)
						if CtrlButton(IcoCompass, "Last", true) {
							for i := len(w.vTabs) - 1; i >= 0; i-- {
								if !w.vTabs[i].disabled {
									w.activeVTabID = w.vTabs[i].id
									w.statusText = fmt.Sprintf("Jumped to last vertical tab %q", w.vTabs[i].title)
									break
								}
							}
						}
					})
				})

				if closeVID != 0 {
					for i := range w.vTabs {
						if w.vTabs[i].id == closeVID {
							closedTitle := w.vTabs[i].title
							w.vTabs = slices.Delete(w.vTabs, i, i+1)
							if w.activeVTabID == closeVID {
								w.activeVTabID = 0
								if i < len(w.vTabs) && !w.vTabs[i].disabled {
									w.activeVTabID = w.vTabs[i].id
								} else if i > 0 && !w.vTabs[i-1].disabled {
									w.activeVTabID = w.vTabs[i-1].id
								}
							}
							w.statusText = fmt.Sprintf("Closed vertical tab %q", closedTitle)
							break
						}
					}
				}

				// Active vertical tab detail pane
				Container(Attrs(Grow(1), Expand, Extrinsic, Clip), func() {
					detailAttrs := Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(16), Gap(10))
					if cw := GetResolvedWidth(); cw > 0 {
						detailAttrs = AttrsWith(detailAttrs, MaxWidth(cw))
					}
					Container(detailAttrs, func() {
						vtab := findStripTab(w.vTabs, &w.activeVTabID)
						if vtab == nil {
							Label("No open vertical tabs — click 'Add Tab' to create one.", FontSize(12), MutedText)
							return
						}
						Container(Attrs(Row, CrossMid, Gap(8)), func() {
							Icon(vtab.icon, FontSize(18), ToneText(ToneAccent))
							Label(vtab.title, FontSize(15), FontWeight(WeightSemibold))
							if vtab.closable {
								Badge(NoIcon, "Closable", ToneNeutral)
							} else {
								Badge(NoIcon, "Pinned", ToneAccent)
							}
						})
						Label(vtab.summary, FontSize(12.5), MutedText)
						HDivider()
						Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(12), Gap(6), Corners(6), BorderWidth(1)), func() {
							Label("Keyboard & Layout Checklist", FontSize(12), FontWeight(WeightSemibold))
							Label("• Focus any vertical tab and press Up / Down / Home / End — disabled 'Legacy v1' is skipped automatically.", FontSize(11.5), MutedText)
							Label("• Active tab paints a 2px left-edge accent bar; trailing controls stay pinned at the bottom.", FontSize(11.5), MutedText)
							Label("• Long titles clip cleanly with ellipsis without pushing TabCloseButton out of bounds.", FontSize(11.5), MutedText)
						})
					})
				})
			})
		})
	})
}

func (w *workbenchState) renderNoteTab(tab *stripTab) {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(12), Gap(8)), func() {
		Container(Attrs(Row, CrossMid, Expand, Gap(8)), func() {
			Icon(IcoFileText, FontSize(14), ToneText(ToneAccent))
			Label(tab.title, FontSize(13), FontWeight(WeightSemibold))
			Filler(1)
			words := len(strings.Fields(tab.note))
			Badge(NoIcon, fmt.Sprintf("%d words", words), ToneNeutral)
			if Button(IcoPlus, "Append Timestamp") {
				if tab.note != "" && !strings.HasSuffix(tab.note, "\n") {
					tab.note += "\n"
				}
				tab.note += fmt.Sprintf("[%s] Checked interactively.", time.Now().Format("15:04:05"))
				w.statusText = "Appended timestamp to " + tab.title
			}
			NextButtonType(ButtonSubtle)
			if Button(IcoTrash, "Clear") {
				tab.note = ""
				w.statusText = "Cleared note in " + tab.title
			}
		})
		areaAttrs := DefaultMultilineTextInputAttrs()
		areaAttrs.NoAutoFocus = true
		areaAttrs.Rows = 5
		TextInputExt(&tab.note, areaAttrs)
	})
}
