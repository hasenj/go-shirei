package main

import (
	"fmt"
	"strings"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func (w *workbenchState) initTextTabData() {
	var logs strings.Builder
	services := []string{"gateway", "scheduler", "renderer", "layout", "fontcache"}
	levels := []string{"INFO", "INFO", "INFO", "WARN", "DEBUG"}
	for i := 1; i <= 260; i++ {
		svc := services[i%len(services)]
		lvl := levels[(i*3)%len(levels)]
		fmt.Fprintf(&logs, "2026-05-14T09:%02d:%02d.%03dZ [%s] %-9s frame=%05d surface_hash=%08x latency=%.2fms detail=\"LargeText selectable row #%d\"\n",
			(i/60)%60, i%60, (i*37)%1000, lvl, svc, 1000+i, uint32(i*2654435761), float32(1+(i%19))*0.35, i)
	}
	w.largeLogBlob = logs.String()

	w.editorDoc.SetText(strings.Join([]string{
		"// Shirei Batch 3B — TextEditor Word Wrap & Built-in Find/Replace",
		"// Try toggling Wrap, pressing Cmd/Ctrl+F or Cmd/Ctrl+H, or dragging the SplitPane sash.",
		"package workbench",
		"",
		"// This intentionally long unbroken prose line demonstrates soft word wrapping at grapheme-cluster boundaries inside TextEditor without splitting combining sequences or mutating the underlying logical line buffer.",
		"const longIdentifierLine = \"shirei_surface_pipeline_scrollport_layout_pass_without_any_spaces_at_all_to_exercise_cluster_boundary_fallback_wrapping_cleanly\"",
		"",
		"type SurfaceReport struct {",
		"\tContainerName string",
		"\tSurfaceCount  int",
		"\tScrollportID  string",
		"}",
		"",
		"func summarizeSurfaces(reports []SurfaceReport) string {",
		"\t// Search for 'Surface' or 'scrollport' to jump across matches with Enter / Shift+Enter.",
		"\tvar total int",
		"\tfor _, r := range reports {",
		"\t\ttotal += r.SurfaceCount",
		"\t}",
		"\treturn fmt.Sprintf(\"rendered %d Surface items across %d scrollport regions\", total, len(reports))",
		"}",
		"",
		"// Notes on demand-driven rendering:",
		"// 1. Steady frames produce identical Surface hashes and skip redraws.",
		"// 2. Soft-wrapped lines preserve exact selection, caret Up/Down navigation, and Find match highlights.",
		"// 3. Toggle ReadOnly above to verify selection, copy, and Find stay active while edits and Replace are blocked.",
		"",
	}, "\n"))
}

func (w *workbenchState) renderTextAndEditorTab() {
	Container(Attrs(Grow(1), Expand, Extrinsic, Clip, Pad(10)), func() {
		SplitPaneExt(&w.textSplitH, SplitPaneAttrs{
			DefaultRatio: 0.46,
			MinFirst:     280,
			MinSecond:    320,
		}, func() {
			w.renderTextLeftPane()
		}, func() {
			w.renderTextEditorRightPane()
		})
	})
}

func (w *workbenchState) renderTextLeftPane() {
	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1)), func() {
		ScrollOnInput()
		ScrollBars()

		Container(Attrs(Expand, Pad(12), Gap(12)), func() {
			Container(Attrs(Row, CrossMid, Gap(8)), func() {
				Icon(IcoType, FontSize(14), ToneText(ToneAccent))
				Label("Text Truncation, SelectableText, RichText & LargeText (Batch 3A)", FontSize(13), FontWeight(WeightSemibold))
			})
			Label("Drag the SplitPane sash right or left to watch MaxLines + TextEllipsis and TextEditor Wrap reflow live.", FontSize(11), MutedText)

			// 1. MaxLines + TextEllipsis
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				Label("1. MaxLines(1) & MaxLines(3) with TextEllipsis()", FontSize(12), FontWeight(WeightSemibold))

				Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad2(6, 8), Corners(5), BorderWidth(1)), func() {
					Label(
						"MaxLines(1): Single-line status summary that truncates cleanly with a trailing ellipsis whenever the pane narrows beyond its measured width.",
						FontSize(12), MaxLines(1), TextEllipsis(),
					)
				})

				Container(Attrs(UseSurface(SurfaceSubtle), Expand, Pad2(6, 8), Corners(5), BorderWidth(1)), func() {
					Label(
						"MaxLines(3): Multi-line card excerpt designed to wrap naturally across up to three visual lines before emitting an ellipsis on the third line. Drag the split divider narrower or wider to verify live reflow, accurate line clamping, and crisp glyph placement without clipped half-lines.",
						FontSize(11.5), MaxLines(3), TextEllipsis(), MutedText,
					)
				})
			})

			// 2. SelectableText
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
				Label("2. SelectableText (drag, double-click word, triple-click paragraph, Cmd/Ctrl+C)", FontSize(12), FontWeight(WeightSemibold))
				SelectableText(
					"SelectableText renders flow-sized read-only text that supports mouse drag selection, double-click word selection, triple-click paragraph selection, and clipboard copy without editing or opening a mobile keyboard.",
					FontSize(12),
				)
			})

			// 3. RichText with LinkSpan & TaggedSpan
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
					Label("3. RichText (LinkSpan + custom TaggedSpan)", FontSize(12), FontWeight(WeightSemibold))
					Filler(1)
					Badge(IcoTag, w.lastClickedTag, ToneAccent)
				})

				richBody := "Reviewed by @hasen for #batch3a and #layout-engine — see full docs at go.hasen.dev/shirei for API notes."
				iMention := strings.Index(richBody, "@hasen")
				iTag1 := strings.Index(richBody, "#batch3a")
				iTag2 := strings.Index(richBody, "#layout-engine")
				iLink := strings.Index(richBody, "go.hasen.dev/shirei")

				accentCol := ToneFor(ToneAccent).Text
				successCol := ToneFor(ToneSuccess).Text
				warnCol := ToneFor(ToneWarning).Text

				state := RichTextExt(richBody, RichTextAttrs{
					Style:       TextStyle(FontSize(12)),
					Selectable:  true,
					ManualLinks: true,
				},
					TaggedSpan(iMention, iMention+len("@hasen"), "@hasen", TextColorVec(accentCol), FontWeight(WeightSemibold)).WithHover(TextUnderline(true)),
					TaggedSpan(iTag1, iTag1+len("#batch3a"), "#batch3a", TextColorVec(successCol), FontWeight(WeightMedium)).WithHover(TextUnderline(true)),
					TaggedSpan(iTag2, iTag2+len("#layout-engine"), "#layout-engine", TextColorVec(warnCol), FontWeight(WeightMedium)).WithHover(TextUnderline(true)),
					LinkSpan(iLink, iLink+len("go.hasen.dev/shirei"), "https://go.hasen.dev/shirei"),
				)
				if state.ClickedTag != nil {
					tagStr := fmt.Sprint(state.ClickedTag)
					w.lastClickedTag = tagStr
					w.statusText = "RichText clicked span tag: " + tagStr
				}
			})

			// 4. Upgraded widgets.Link
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(8), Corners(6), BorderWidth(1)), func() {
				Label("4. Upgraded widgets.Link (keyboard focusable, hover underline, Manual & Disabled)", FontSize(12), FontWeight(WeightSemibold))
				Container(Attrs(Row, Wrap, CrossMid, Gap(14)), func() {
					Link("Shirei Home", "https://go.hasen.dev/shirei", FontSize(12))
					if LinkExt("Manual Callback Link", "https://go.hasen.dev/shirei#manual", LinkAttrs{
						Manual:   true,
						TextSize: 12,
					}) {
						w.statusText = "LinkExt(Manual: true) activated — handled in-app without opening browser"
					}
					LinkExt("Disabled Link", "https://go.hasen.dev/shirei#disabled", LinkAttrs{
						Disabled: true,
						TextSize: 12,
					})
				})
			})

			// 5. Selectable LargeText
			Container(Attrs(UseSurface(SurfaceCanvas), Expand, Pad(10), Gap(6), Corners(6), BorderWidth(1)), func() {
				Container(Attrs(Row, CrossMid, Expand, Gap(8)), func() {
					Label("5. Selectable LargeText (260 virtualized log lines)", FontSize(12), FontWeight(WeightSemibold))
					Filler(1)
					Label("Drag-select across lines & Cmd/Ctrl+C", FontSize(10.5), MutedText)
				})
				Container(Attrs(UseSurface(SurfaceSubtle), Expand, FixHeight(165), Extrinsic, Clip, Corners(6), BorderWidth(1), Pad(4)), func() {
					LargeText(w.largeLogBlob, Fonts(Monospace...), FontSize(11))
				})
			})
		})
	})
}

func (w *workbenchState) renderTextEditorRightPane() {
	Container(Attrs(UseSurface(SurfacePanel), Grow(1), Expand, Extrinsic, Clip, Corners(8), BorderWidth(1), Pad(10), Gap(8)), func() {
		Container(Attrs(Row, Wrap, CrossMid, Expand, Gap(8)), func() {
			Icon(IcoFileCode, FontSize(14), ToneText(ToneAccent))
			Label("TextEditor (Batch 3B)", FontSize(13), FontWeight(WeightSemibold))
			VDivider()
			CheckBox(&w.editorWrap, "Wrap")
			CheckBox(&w.editorReadOnly, "ReadOnly")
			Filler(1)
			if Button(IcoSearch, "Find (⌘F)") {
				TextEditorOpenFind(&w.editorDoc, false)
				w.statusText = "Opened TextEditor Find overlay"
			}
			if Button(IcoSliders, "Replace (⌘H)") {
				TextEditorOpenFind(&w.editorDoc, true)
				w.statusText = "Opened TextEditor Find & Replace overlay"
			}
		})

		Container(Attrs(UseSurface(SurfaceCanvas), Grow(1), Expand, Extrinsic, Clip, Corners(6), BorderWidth(1)), func() {
			TextEditorExt(&w.editorDoc, TextEditorAttrs{
				TextStyle:   TextStyle(Fonts(Monospace...), FontSize(12)),
				LineNumbers: true,
				Wrap:        w.editorWrap,
				ReadOnly:    w.editorReadOnly,
				NoAutoFocus: true,
			})
		})
	})
}
