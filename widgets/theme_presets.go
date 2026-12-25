package widgets

import . "go.hasen.dev/shirei"

// NordicColorScheme returns an arctic frost light scheme with fjord cyan-teal primary actions.
func NordicColorScheme() ColorScheme {
	return LightSchemeFromSeed(SchemeSeed{
		NeutralHue: 208,
		NeutralSat: 20,
		Accent:     Vec4{193, 78, 35, 1},
		Focus:      Vec4{192, 84, 42, 1},
		Success:    Vec4{152, 62, 35, 1},
		Warning:    Vec4{36, 86, 45, 1},
		Danger:     Vec4{356, 70, 49, 1},
	})
}

// NordicDarkColorScheme returns a deep polar-slate dark scheme with fjord cyan-teal actions.
func NordicDarkColorScheme() ColorScheme {
	return DarkSchemeFromSeed(SchemeSeed{
		NeutralHue: 212,
		NeutralSat: 20,
		Accent:     Vec4{193, 80, 35, 1},
		Focus:      Vec4{190, 84, 62, 1},
		Success:    Vec4{150, 58, 39, 1},
		Warning:    Vec4{38, 84, 54, 1},
		Danger:     Vec4{356, 68, 50, 1},
	})
}

// TerracottaColorScheme returns a warm sand-paper light scheme with burnt terracotta clay actions.
func TerracottaColorScheme() ColorScheme {
	return LightSchemeFromSeed(SchemeSeed{
		NeutralHue: 32,
		NeutralSat: 28,
		PaperWarm:  true,
		Accent:     Vec4{15, 70, 45, 1},
		Focus:      Vec4{15, 78, 50, 1},
		Success:    Vec4{148, 54, 34, 1},
		Warning:    Vec4{38, 86, 44, 1},
		Danger:     Vec4{356, 72, 47, 1},
	})
}

// TerracottaDarkColorScheme returns a warm ember-charcoal dark scheme with terracotta clay actions.
func TerracottaDarkColorScheme() ColorScheme {
	return DarkSchemeFromSeed(SchemeSeed{
		NeutralHue: 26,
		NeutralSat: 9,
		Accent:     Vec4{15, 72, 45, 1},
		Focus:      Vec4{18, 82, 65, 1},
		Success:    Vec4{148, 54, 40, 1},
		Warning:    Vec4{38, 84, 54, 1},
		Danger:     Vec4{356, 70, 50, 1},
	})
}

// VioletColorScheme returns a crisp monochrome-zinc light scheme with electric iris-violet actions.
func VioletColorScheme() ColorScheme {
	return LightSchemeFromSeed(SchemeSeed{
		NeutralHue: 240,
		NeutralSat: 8,
		Accent:     Vec4{258, 76, 54, 1},
		Focus:      Vec4{258, 84, 58, 1},
		Success:    Vec4{150, 64, 35, 1},
		Warning:    Vec4{36, 90, 46, 1},
		Danger:     Vec4{354, 74, 49, 1},
	})
}

// VioletDarkColorScheme returns a deep carbon-zinc dark scheme with luminous iris-violet actions.
func VioletDarkColorScheme() ColorScheme {
	return DarkSchemeFromSeed(SchemeSeed{
		NeutralHue: 240,
		NeutralSat: 11,
		Accent:     Vec4{258, 78, 58, 1},
		Focus:      Vec4{256, 86, 70, 1},
		Success:    Vec4{150, 60, 40, 1},
		Warning:    Vec4{36, 86, 52, 1},
		Danger:     Vec4{354, 70, 50, 1},
	})
}
