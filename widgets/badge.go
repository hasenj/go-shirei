package widgets

import . "go.hasen.dev/shirei"

// Badge renders a compact semantic status pill (soft tinted fill, hairline border,
// optional leading icon, and readable semantic label) resolved from CurrentColorScheme.Tones.
func Badge(icon IconGlyph, label string, role ToneRole) {
	BadgeStyled(icon, label, ToneFor(role))
}

// BadgeStyled renders a compact status pill with literal ToneColors.
func BadgeStyled(icon IconGlyph, label string, tone ToneColors) {
	padScale := activeWidgetLook().PadScale
	fontSize := comfort(11)
	padV := comfort(2.5 * padScale)
	padH := comfort(8 * padScale)
	gap := comfort(4 * padScale)
	attrs := Attrs(
		Row, CrossMid,
		Pad2(padV, padH),
		Gap(gap),
		Corners(999),
		BackgroundVec(tone.SoftBg),
	)
	if tone.SoftBorder[3] > 0 {
		attrs = AttrsWith(attrs, BorderWidth(1), BorderColorVec(tone.SoftBorder))
	}
	Container(attrs, func() {
		if icon.Rune != 0 {
			Icon(icon, FontSize(fontSize), TextColorVec(tone.Text))
		}
		if label != "" {
			Label(label, FontSize(fontSize), FontWeight(WeightMedium), TextColorVec(tone.Text))
		}
	})
}
