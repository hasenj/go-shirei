package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func isValidSlug(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
			return false
		}
	}
	return true
}

func (w *workbenchState) renderControlsAndSplitTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(10)), func() {
		SplitPaneExt(&w.ctrlSplitH, SplitPaneAttrs{
			DefaultRatio: 0.54,
			MinFirst:     320,
			MinSecond:    300,
		}, func() {
			w.renderControlsLeftPane()
		}, func() {
			SplitPaneExt(&w.ctrlSplitV, SplitPaneAttrs{
				Vertical:     true,
				DefaultRatio: 0.58,
				MinFirst:     180,
				MinSecond:    150,
			}, func() {
				w.renderControlsRightTopPane()
			}, func() {
				w.renderControlsRightBottomPane()
			})
		})
	})
}

func (w *workbenchState) renderControlsLeftPane() {
	dis := w.ctrlDisableAll

	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			// Header + Disable All toggle
			Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
				Icon(IcoSliders, FontSize(14), ToneText(ToneAccent))
				Label("Controls & Input State Parity (Batch 2A)", FontSize(13), FontWeight(WeightSemibold))
				Filler(1)
				Label("Disable All", FontSize(11.5), FontWeight(WeightMedium))
				wasDis := w.ctrlDisableAll
				ToggleSwitch(&w.ctrlDisableAll)
				if w.ctrlDisableAll != wasDis {
					w.statusText = fmt.Sprintf("Controls Disable All = %v", w.ctrlDisableAll)
				}
			})

			HDivider()

			// CheckBox, OptionGroup, ToggleSwitch, SegmentedControl, Slider
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(10), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(14)), func() {
					CheckBoxExt(&w.ctrlTelemetry, "Enable Telemetry", CheckBoxAttrs{Disabled: dis})
					CheckBoxExt(&w.ctrlAutoSave, "Auto-save Drafts", CheckBoxAttrs{Disabled: dis})

					Container(Attrs(Row, CrossMid, Gap(6)), func() {
						ToggleSwitchExt(&w.ctrlToggleOn, ToggleSwitchAttrs{Disabled: dis})
						stateLbl := "Off"
						if w.ctrlToggleOn {
							stateLbl = "On"
						}
						Label("Live Sync: "+stateLbl, FontSize(12))
					})
				})

				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(14)), func() {
					Label("Plan (Arrow keys):", FontSize(11.5), MutedText)
					OptionGroup(&w.ctrlPlan, func() {
						Container(Attrs(Row, CrossMid, Gap(12)), func() {
							OptionButtonExt(&w.ctrlPlan, "Starter", "starter", OptionButtonAttrs{Disabled: dis})
							OptionButtonExt(&w.ctrlPlan, "Pro", "pro", OptionButtonAttrs{Disabled: dis})
							OptionButtonExt(&w.ctrlPlan, "Enterprise", "enterprise", OptionButtonAttrs{Disabled: dis})
						})
					})
				})

				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(12)), func() {
					Label("Profile:", FontSize(11.5), MutedText)
					segAttrs := DefaultSegmentedControlAttrs()
					segAttrs.Disabled = dis
					if SegmentedControlExt(&w.ctrlSegment, segAttrs, func() {
						SegmentedCell("Eco", "eco")
						SegmentedCell("Balanced", "balanced")
						SegmentedCellExt("Turbo (Locked)", "turbo", SegmentedCellAttrs{Disabled: true})
					}) {
						w.statusText = "SegmentedControl selected: " + w.ctrlSegment
					}
				})

				Container(Attrs(Row, CrossMid, Expand, Gap(10)), func() {
					Label("Throughput:", FontSize(11.5), MutedText)
					Slider(&w.ctrlSlider, SliderAttrs{
						Min:      0,
						Max:      100,
						Step:     1,
						Width:    190,
						Disabled: dis,
					})
					Label(fmt.Sprintf("%.0f%%", w.ctrlSlider), FontSize(11.5), FontWeight(WeightMedium))
				})
			})

			// TextInput upgrades: Prefix, Suffix, Clearable, MaxLength, Invalid/Error, ReadOnly, TextArea
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(10), Corners(6), BorderWidth(1)), func() {
				Label("TextInput (Prefix / Suffix · Clearable · MaxLength · Invalid/Error · ReadOnly) & TextArea", FontSize(12), FontWeight(WeightSemibold))

				Container(Attrs(Expand, Gap(4)), func() {
					Label("Prefix + Clearable + MaxLength(32) + live rune counter Suffix:", FontSize(11), MutedText)
					searchAttrs := DefaultTextInputAttrs()
					searchAttrs.NoAutoFocus = true
					searchAttrs.Disabled = dis
					searchAttrs.Clearable = true
					searchAttrs.MaxLength = 32
					searchAttrs.Placeholder = "Search workspace..."
					searchAttrs.Prefix = func() {
						Icon(IcoSearch, FontSize(12), MutedText)
					}
					searchAttrs.Suffix = func() {
						Label(fmt.Sprintf("%d/32", utf8.RuneCountInString(w.ctrlSearchText)), FontSize(10.5), MutedText)
					}
					TextInputExt(&w.ctrlSearchText, searchAttrs)
				})

				Container(Attrs(Expand, Gap(4)), func() {
					Label("Live validation (Invalid + Error caption — type lowercase slug like 'my-app' to clear):", FontSize(11), MutedText)
					slugValid := isValidSlug(w.ctrlSlugText)
					slugAttrs := DefaultTextInputAttrs()
					slugAttrs.NoAutoFocus = true
					slugAttrs.Disabled = dis
					slugAttrs.Clearable = true
					slugAttrs.Placeholder = "lowercase-slug-only"
					slugAttrs.Prefix = func() {
						Icon(IcoTag, FontSize(12), MutedText)
					}
					if !slugValid {
						slugAttrs.Invalid = true
						slugAttrs.Error = "Only lowercase letters, digits, and hyphens (a-z, 0-9, -) are allowed."
					}
					TextInputExt(&w.ctrlSlugText, slugAttrs)
				})

				Container(Attrs(Expand, Gap(4)), func() {
					Label("ReadOnly (selectable & copyable, editing blocked):", FontSize(11), MutedText)
					roAttrs := DefaultTextInputAttrs()
					roAttrs.NoAutoFocus = true
					roAttrs.ReadOnly = true
					roAttrs.Disabled = dis
					roAttrs.Prefix = func() {
						Icon(IcoLock, FontSize(12), MutedText)
					}
					TextInputExt(&w.ctrlReadOnlyText, roAttrs)
				})

				Container(Attrs(Expand, Gap(4)), func() {
					Label("Scrollable TextArea (wrapped multiline):", FontSize(11), MutedText)
					areaAttrs := DefaultMultilineTextInputAttrs()
					areaAttrs.NoAutoFocus = true
					areaAttrs.Disabled = dis
					areaAttrs.Wrap = true
					areaAttrs.Rows = 4
					TextInputExt(&w.ctrlNotesText, areaAttrs)
				})
			})
		})
	})
}

func (w *workbenchState) renderControlsRightTopPane() {
	dis := w.ctrlDisableAll

	channelOpts := []SelectOption[string]{
		{Value: "stable", Label: "Stable Release"},
		{Value: "beta", Label: "Beta Channel"},
		{Value: "canary", Label: "Canary Nightly"},
		{Value: "lts", Label: "Long-Term Support"},
	}
	regionOpts := []SelectOption[string]{
		{Value: "us-east-1", Label: "US East (Virginia)", Icon: IcoGlobe},
		{Value: "us-west-2", Label: "US West (Oregon)", Icon: IcoServer},
		{Value: "eu-west-1", Label: "EU West (Dublin)", Icon: IcoGlobe},
		{Value: "eu-central-1", Label: "EU Central (Frankfurt)", Icon: IcoDatabase},
		{Value: "ap-northeast-1", Label: "Asia Pacific (Tokyo)", Icon: IcoCpu},
		{Value: "gov-east-1", Label: "GovCloud (Restricted)", Icon: IcoLock, Disabled: true},
	}

	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			Container(Attrs(Row, CrossMid, Gap(8)), func() {
				Icon(IcoCompass, FontSize(14), ToneText(ToneAccent))
				Label("Select[T] & Modal Dialogs (Batch 2B)", FontSize(13), FontWeight(WeightSemibold))
				Filler(1)
				Label("Drag sash · Double-click to reset", FontSize(10.5), MutedText)
			})

			HDivider()

			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(10), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(12)), func() {
					Container(Attrs(Gap(4)), func() {
						Label("Plain Select[string]:", FontSize(11), MutedText)
						if SelectExt(&w.ctrlChannel, channelOpts, SelectAttrs{
							MinWidth: 170,
							Disabled: dis,
						}) {
							w.statusText = "Plain Select changed channel → " + w.ctrlChannel
						}
					})

					Container(Attrs(Gap(4)), func() {
						Label("Filterable Select[string] (icons + disabled item):", FontSize(11), MutedText)
						if SelectExt(&w.ctrlRegion, regionOpts, SelectAttrs{
							Filterable: true,
							FilterHint: "Type to filter regions...",
							MinWidth:   220,
							Disabled:   dis,
						}) {
							w.statusText = "Filterable Select changed region → " + w.ctrlRegion
						}
					})
				})
				Label(fmt.Sprintf("Selected: channel=%s · region=%s", w.ctrlChannel, w.ctrlRegion), FontSize(11), SubtleText)
			})

			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				Label("ConfirmDialog & AlertDialog (ToneRole chrome + FocusTrap restore)", FontSize(12), FontWeight(WeightSemibold))
				Container(Attrs(Row, Wrap, CrossMid, Gap(8)), func() {
					if Button(IcoCheck, "Neutral Confirm") {
						w.openConfirm(
							ToneNeutral,
							"Apply Workspace Changes?",
							"Saves current split ratios and control defaults for this session.",
							"Apply",
						)
					}
					if Button(IcoTriangleAlert, "Warning Confirm") {
						w.openConfirm(
							ToneWarning,
							"Restart Staging Workers?",
							"Active staging requests will drain for 10 seconds before workers restart.",
							"Restart",
						)
					}
					if Button(IcoTrash, "Danger Confirm") {
						w.openConfirm(
							ToneDanger,
							"Delete Archived Snapshots?",
							"ToneDanger focuses Cancel by default so an accidental Enter cannot trigger destructive actions.",
							"Delete Forever",
						)
					}
					if Button(IcoBell, "Alert Dialog") {
						w.openAlert(
							ToneSuccess,
							"Deployment Verified",
							"All health checks passed across "+strings.ToUpper(w.ctrlRegion)+". Focus returns to the Alert Dialog button on close.",
						)
					}
				})
			})
		})
	})
}

func (w *workbenchState) renderControlsRightBottomPane() {
	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			Container(Attrs(Row, CrossMid, Expand, Gap(8)), func() {
				Icon(IcoActivity, FontSize(14), ToneText(ToneAccent))
				Label("ProgressBar & Graphical Spinner", FontSize(13), FontWeight(WeightSemibold))
				Filler(1)
				CheckBox(&w.ctrlProgIndeterminate, "Indeterminate")
				CheckBox(&w.ctrlAnimateBusy, "Animate")
			})

			HDivider()

			// ProgressBar showcase
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				indet := w.ctrlProgIndeterminate && w.ctrlAnimateBusy
				barLabel := fmt.Sprintf("%.0f%%", w.ctrlProgValue*100)
				if w.ctrlProgIndeterminate {
					if w.ctrlAnimateBusy {
						barLabel = "Syncing..."
					} else {
						barLabel = "Paused"
					}
				}
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(12)), func() {
					ProgressBarExt(w.ctrlProgValue, ProgressBarAttrs{
						Width:         220,
						Height:        9,
						Indeterminate: indet,
						Label:         barLabel,
					})
					if !w.ctrlProgIndeterminate {
						Slider(&w.ctrlProgValue, SliderAttrs{Min: 0, Max: 1, Step: 0.02, Width: 140})
					}
				})
			})

			// Spinner sizes & tones
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				Label("Graphical 8-Dot Spinners (sizes & semantic tones)", FontSize(12), FontWeight(WeightSemibold))
				if w.ctrlAnimateBusy {
					Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(16)), func() {
						SpinnerExt(SpinnerAttrs{Size: 14, Label: "14px"})
						SpinnerExt(SpinnerAttrs{Size: 20, Label: "20px"})
						SpinnerExt(SpinnerAttrs{Size: 28, Label: "28px"})
						VDivider()
						SpinnerWithTone(ToneAccent)
						SpinnerWithTone(ToneSuccess)
						SpinnerWithTone(ToneWarning)
						SpinnerWithTone(ToneDanger)
					})
				} else {
					Container(Attrs(Row, CrossMid, Gap(8)), func() {
						Badge(IcoPause, "Animations Paused", ToneNeutral)
						Label("Spinners and indeterminate bar suspended — idle frame emits zero timed wakeups.", FontSize(11), MutedText)
					})
				}
			})
		})
	})
}
