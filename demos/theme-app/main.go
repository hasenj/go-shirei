// Theme app demo: a realistic three-pane desktop application built exclusively
// with stock shirei/widgets and CurrentColorScheme tokens (zero hardcoded colors,
// zero custom control renderers).
//
//	go run .                                           # interactive GUI
//	go run . --png out.png                             # default Slate light
//	go run . --dark --png dark.png                     # Slate dark
//	go run . --preset terracotta --look pill --png p.png
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"go.hasen.dev/shirei/app"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

type serviceItem struct {
	ID      string
	Name    string
	Region  string
	Latency int
	Healthy int
	Tone    ToneRole
	Status  string
}

var services = []*serviceItem{
	{ID: "svc-1", Name: "auth-gateway", Region: "ap-northeast-1", Latency: 18, Healthy: 6, Tone: ToneSuccess, Status: "Healthy"},
	{ID: "svc-2", Name: "search-indexer", Region: "ap-northeast-1", Latency: 42, Healthy: 4, Tone: ToneSuccess, Status: "Healthy"},
	{ID: "svc-3", Name: "billing-worker", Region: "us-west-2", Latency: 94, Healthy: 2, Tone: ToneWarning, Status: "Degraded"},
	{ID: "svc-4", Name: "media-transcode", Region: "eu-central-1", Latency: 136, Healthy: 3, Tone: ToneSuccess, Status: "Healthy"},
	{ID: "svc-5", Name: "webhook-relay", Region: "us-east-1", Latency: 215, Healthy: 1, Tone: ToneDanger, Status: "Backlog"},
	{ID: "svc-6", Name: "edge-router", Region: "ap-northeast-1", Latency: 9, Healthy: 8, Tone: ToneSuccess, Status: "Healthy"},
	{ID: "svc-7", Name: "audit-archive", Region: "eu-central-1", Latency: 61, Healthy: 2, Tone: ToneNeutral, Status: "Standby"},
}

var (
	preset      = "slate"
	look        = "crisp"
	dark        = false
	navSection  = "services"
	activeTab   = "overview"
	envMode     = "prod"
	searchQuery = ""

	selectedSvc   = services[0]
	inspectorName = "auth-gateway"
	autoScale     = true
	strictTLS     = true
	drainMode     = false
	rolloutPolicy = "canary"
	trafficShare  = float32(0.75)
)

func syncTheme() {
	switch preset {
	case "warm":
		SetLightColorScheme(WarmColorScheme())
		SetDarkColorScheme(WarmDarkColorScheme())
	case "nordic":
		SetLightColorScheme(NordicColorScheme())
		SetDarkColorScheme(NordicDarkColorScheme())
	case "terracotta":
		SetLightColorScheme(TerracottaColorScheme())
		SetDarkColorScheme(TerracottaDarkColorScheme())
	case "violet":
		SetLightColorScheme(VioletColorScheme())
		SetDarkColorScheme(VioletDarkColorScheme())
	default:
		SetLightColorScheme(LightColorScheme())
		SetDarkColorScheme(DarkColorScheme())
	}
	SetDarkMode(dark)

	switch look {
	case "pill":
		SetWidgetLook(PillWidgetLook())
	case "tactile":
		SetWidgetLook(TactileWidgetLook())
	case "compact":
		SetWidgetLook(CompactWidgetLook())
	default:
		SetWidgetLook(DefaultWidgetLook())
	}
}

func sidebarNavRow(key, label string, icon IconGlyph, count string) {
	active := navSection == key
	rowAttrs := Attrs(Row, Expand, CrossMid, Pad2(7, 10), Gap(9), Corners(7))
	if active {
		rowAttrs = AttrsWith(rowAttrs, UseTone(ToneAccent), BorderWidth(1))
	}
	ContainerWithKey(key, rowAttrs, func() {
		st := ProcessButtonEvents(false)
		if st.Clicked {
			navSection = key
		}
		if !active && st.Hovered {
			ModAttrs(UseSurface(SurfaceSubtle))
		}
		if active {
			Icon(icon, FontSize(12))
			Label(label, FontSize(12), FontWeight(WeightSemibold))
		} else {
			Icon(icon, FontSize(12), MutedText)
			Label(label, FontSize(12), FontWeight(WeightMedium))
		}
		Filler(1)
		if count != "" {
			Label(count, FontSize(11), SubtleText)
		}
	})
}

func metricCard(title, value, delta string, deltaTone ToneRole) {
	Container(Attrs(Grow(1), UseSurface(SurfacePanel), Pad(14), Gap(6), Corners(10), BorderWidth(1)), func() {
		Label(title, FontSize(11), FontWeight(WeightMedium), MutedText)
		Container(Attrs(Row, CrossMid, Gap(8)), func() {
			Label(value, FontSize(20), FontWeight(WeightBold))
			Filler(1)
			Badge(NoIcon, delta, deltaTone)
		})
	})
}

func RootView() {
	syncTheme()

	Container(Attrs(Viewport, UseSurface(SurfaceCanvas)), func() {
		// Top application bar
		Container(Attrs(Row, Expand, CrossMid, FixHeight(48), Pad2(0, 14), Gap(10), UseSurface(SurfaceToolbar)), func() {
			Label("Shirei Studio", FontSize(14), FontWeight(WeightBold))
			Badge(NoIcon, "v0.11", ToneAccent)

			VDivider()

			seg := DefaultSegmentedControlAttrs()
			seg.MinCellWidth = 54
			seg.CellPadH = 8
			SegmentedControlExt(&envMode, seg, func() {
				SegmentedCell("Prod", "prod")
				SegmentedCell("Stage", "stage")
				SegmentedCell("Local", "local")
			})

			Filler(1)

			MenuButtonExt("Palette: "+strings.Title(preset), ButtonAttrs{Type: ButtonSubtle, TrailingIcon: MenuIcon}, DefaultCtrlButtonLook(), func() {
				for _, p := range []string{"slate", "warm", "nordic", "terracotta", "violet"} {
					if MenuItem(NoIcon, strings.Title(p)) {
						preset = p
					}
				}
			})

			MenuButtonExt("Look: "+strings.Title(look), ButtonAttrs{Type: ButtonSubtle, TrailingIcon: MenuIcon}, DefaultCtrlButtonLook(), func() {
				for _, l := range []string{"crisp", "pill", "tactile", "compact"} {
					if MenuItem(NoIcon, strings.Title(l)) {
						look = l
					}
				}
			})

			modeIcon := IcoMoon
			if dark {
				modeIcon = IcoSun
			}
			NextButtonType(ButtonGhost)
			if Button(modeIcon, "") {
				dark = !dark
			}

			NextButtonType(ButtonPrimary)
			if Button(IcoRocket, "Deploy") {
				ToastExt(ToastAttrs{
					Icon:     IcoCircleCheck,
					Title:    "Deployment queued",
					Body:     fmt.Sprintf("Rolling out %s to %s (%.0f%% traffic).", inspectorName, envMode, trafficShare*100),
					Duration: 6 * time.Second,
				})
			}
		})
		HDivider()

		// Main 3-pane workspace
		Container(Attrs(Row, Viewport), func() {
			// Left navigation sidebar
			Container(Attrs(FixWidth(212), Expand, UseSurface(SurfaceSidebar), Pad(12), Gap(4)), func() {
				Label("WORKSPACE", FontSize(10), FontWeight(WeightBold), SubtleText)
				Spacer(2)
				sidebarNavRow("services", "Services", IcoLayoutGrid, "7")
				sidebarNavRow("releases", "Releases", IcoGitBranch, "24")
				sidebarNavRow("metrics", "Telemetry", IcoActivity, "")
				sidebarNavRow("logs", "Audit Log", IcoFileText, "128")

				Spacer(10)
				HDivider()
				Spacer(6)

				Label("APPEARANCE", FontSize(10), FontWeight(WeightBold), SubtleText)
				Spacer(2)
				Container(Attrs(Row, Expand, CrossMid), func() {
					Label("Dark theme", FontSize(12))
					Filler(1)
					ToggleSwitch(&dark)
				})

				Filler(1)
				Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad(10), Gap(4), Corners(8), BorderWidth(1)), func() {
					Container(Attrs(Row, CrossMid, Gap(6)), func() {
						Label("Cluster capacity", FontSize(11), FontWeight(WeightSemibold))
						Filler(1)
						Label("68%", FontSize(11), MutedText)
					})
					ProgressBarExt(0.68, ProgressBarAttrs{Width: 166, Height: 6})
				})
			})

			VDivider()

			// Center content pane
			Container(Attrs(Viewport), func() {
				TabStrip(func() {
					if TabItem("overview", "Overview", activeTab == "overview", nil) {
						activeTab = "overview"
					}
					if TabItem("topology", "Topology", activeTab == "topology", nil) {
						activeTab = "topology"
					}
					if TabItem("events", "Recent Events", activeTab == "events", nil) {
						activeTab = "events"
					}
				}, func() {
					Label("Updated just now", FontSize(11), SubtleText)
				})

				Container(Attrs(Viewport, Pad(18), Gap(14)), func() {
					// Warning callout strip
					Container(Attrs(UseTone(ToneWarning), Row, Expand, CrossMid, Pad2(9, 12), Gap(10), Corners(8), BorderWidth(1)), func() {
						Icon(IcoTriangleAlert, FontSize(13))
						Label("webhook-relay queue latency is elevated in us-east-1 (215 ms).", FontSize(12), FontWeight(WeightMedium))
						Filler(1)
						NextButtonType(ButtonSubtle)
						CtrlButton(IcoRefreshCw, "Rebalance", true)
					})

					// Metric cards
					Container(Attrs(Row, Expand, Gap(12)), func() {
						metricCard("Requests / sec", "18,420", "+6.4%", ToneSuccess)
						metricCard("P95 Latency", "24 ms", "Nominal", ToneAccent)
						metricCard("Active Alerts", "1 open", "Review", ToneWarning)
					})

					// Filter toolbar
					Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
						sAttrs := DefaultTextInputAttrs()
						sAttrs.Placeholder = "Filter services by name or region…"
						sAttrs.NoAutoFocus = true
						TextInputExt(&searchQuery, sAttrs)

						NextButtonType(ButtonSubtle)
						Button(IcoRefreshCw, "Refresh")
						NextButtonType(ButtonGhost)
						Button(IcoDownload, "Export")
					})

					// Filtered rows
					filtered := make([]*serviceItem, 0, len(services))
					q := strings.ToLower(strings.TrimSpace(searchQuery))
					for _, s := range services {
						if q == "" || strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.Region), q) {
							filtered = append(filtered, s)
						}
					}

					// Sortable table inside a crisp Panel card
					Container(Attrs(Viewport, UseSurface(SurfacePanel), Corners(10), BorderWidth(1), Clip), func() {
						cols := []TableColumn[*serviceItem]{
							{
								Label: "Service",
								Cell: func(r *serviceItem) {
									Label(r.Name, FontWeight(WeightMedium))
								},
								Less: func(a, b *serviceItem) bool { return a.Name < b.Name },
							},
							{
								Label: "Region", Width: 130,
								Cell: func(r *serviceItem) {
									Label(r.Region, FontSize(11), MutedText)
								},
								Less: func(a, b *serviceItem) bool { return a.Region < b.Region },
							},
							{
								Label: "Status", Width: 104,
								Cell: func(r *serviceItem) {
									Badge(NoIcon, r.Status, r.Tone)
								},
							},
							{
								Label: "P95", Width: 76, DefaultDesc: true,
								Cell: func(r *serviceItem) {
									Label(fmt.Sprintf("%d ms", r.Latency), FontSize(11), MutedText)
								},
								Less: func(a, b *serviceItem) bool { return a.Latency < b.Latency },
							},
						}
						TableExt("services-table", TableAttrs[*serviceItem]{
							RowHeight:         34,
							DefaultSortColumn: 3,
							OnRow: func(_ int, r *serviceItem) {
								t := CurrentColorScheme.Table
								if r == selectedSvc {
									ModAttrs(BackgroundVec(t.Selected.Background), AmendTextStyle(TextColorVec(t.Selected.Text)))
								} else if IsHovered() {
									ModAttrs(BackgroundVec(t.Hovered))
								}
								if PressAction() {
									selectedSvc = r
									inspectorName = r.Name
								}
							},
						}, cols, filtered, func(r *serviceItem) any { return r.ID })
					})
				})
			})

			VDivider()

			// Right inspector pane
			Container(Attrs(FixWidth(288), Expand, UseSurface(SurfacePanel), Pad(16), Gap(12)), func() {
				Container(Attrs(Row, Expand, CrossMid), func() {
					Label("Service Inspector", FontSize(13), FontWeight(WeightBold))
					Filler(1)
					if selectedSvc != nil {
						Badge(NoIcon, selectedSvc.Status, selectedSvc.Tone)
					}
				})
				Label("Configure routing, TLS, and rollout safety for the selected service.", FontSize(11), MutedText)

				HDivider()

				Container(Attrs(Expand, Gap(5)), func() {
					Label("Service name", FontSize(11), FontWeight(WeightMedium), MutedText)
					in := DefaultTextInputAttrs()
					in.NoAutoFocus = true
					TextInputExt(&inspectorName, in)
				})

				Container(Attrs(Expand, Gap(6)), func() {
					Label("Rollout strategy", FontSize(11), FontWeight(WeightMedium), MutedText)
					OptionGroup(&rolloutPolicy, func() {
						ModAttrs(Gap(4))
						OptionButton("Canary 10% → 100%", "canary")
						OptionButton("Blue / Green cutover", "bluegreen")
						OptionButton("Rolling batch", "rolling")
					})
				})

				Container(Attrs(Expand, Gap(6)), func() {
					Container(Attrs(Row, Expand, CrossMid), func() {
						Label("Canary traffic weight", FontSize(11), FontWeight(WeightMedium), MutedText)
						Filler(1)
						Label(fmt.Sprintf("%.0f%%", trafficShare*100), FontSize(11), FontWeight(WeightSemibold), ToneText(ToneAccent))
					})
					Slider(&trafficShare, SliderAttrs{Min: 0, Max: 1, Step: 0.05, Width: 256})
				})

				HDivider()

				CheckBox(&autoScale, "Autoscale replicas on CPU > 70%")
				CheckBox(&strictTLS, "Enforce mutual TLS inside mesh")
				Container(Attrs(Row, Expand, CrossMid), func() {
					Label("Drain incoming traffic", FontSize(12))
					Filler(1)
					ToggleSwitch(&drainMode)
				})

				Filler(1)
				HDivider()

				Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
					NextButtonType(ButtonDestructive)
					Button(NoIcon, "Restart")
					Filler(1)
					Button(NoIcon, "Revert")
					NextButtonType(ButtonPrimary)
					Button(NoIcon, "Apply")
				})
			})
		})
	})
}

func main() {
	pngPath := flag.String("png", "", "render one settled frame to PATH and exit")
	flag.StringVar(&preset, "preset", "slate", "palette preset: slate, warm, nordic, terracotta, violet")
	flag.StringVar(&look, "look", "crisp", "geometry look: crisp, pill, tactile, compact")
	flag.BoolVar(&dark, "dark", false, "start in dark mode")
	flag.Parse()

	preset = strings.ToLower(preset)
	look = strings.ToLower(look)

	if *pngPath != "" {
		if err := RenderToPNG(*pngPath, 1180, 740, RootView); err != nil {
			fmt.Fprintln(os.Stderr, "render failed:", err)
			os.Exit(1)
		}
		return
	}

	app.SetupWindow("Shirei Studio — Theme Showcase", 1180, 740)
	app.SetupDrive()
	app.Run(RootView)
}
