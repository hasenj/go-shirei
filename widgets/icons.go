package widgets

import (
	_ "embed"
	"log"
	"strings"
	"sync"

	. "go.hasen.dev/shirei"
)

// Bundled Lucide icon font (lucide-static v1.87.0):
//
// ISC License
// Copyright (c) 2026 Lucide Icons and Contributors
// Permission to use, copy, modify, and/or distribute this software for any
// purpose with or without fee is hereby granted, provided that the above
// copyright notice and this permission notice appear in all copies.
// THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
// WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
// MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
//
// Portions derived from Feather Icons:
// MIT License — Copyright (c) 2013-present Cole Bemis.

//go:embed lucide.ttf
var lucideBytes []byte

var lucideOnce sync.Once

// UseLucideFont registers the bundled Lucide icon font. It runs automatically
// when this package is imported; repeated calls are no-ops.
func UseLucideFont() {
	lucideOnce.Do(func() {
		if err := UseFontBytes(lucideBytes); err != nil {
			log.Println(err)
		}
	})
}

func init() { UseLucideFont() }

// IconGlyph pairs a font family with its PUA codepoint so glyphs from
// different icon fonts never collide across fallback chains.
type IconGlyph struct {
	Font string
	Rune rune
}

// NoIcon is the zero IconGlyph. Pass it to Button, CtrlButton, MenuItem, or
// Badge when the control has no icon.
var NoIcon IconGlyph

// DefaultIconScale is the optical multiplier applied to FontSize when drawing
// an icon glyph whose font family has no custom scale registered.
const DefaultIconScale = 1.14

var (
	iconScaleMu  sync.RWMutex
	iconScaleMap = map[string]f32{}
)

// RegisterIconFontScale sets the optical raster scale relative to FontSize for
// icons rendered with family (case-insensitive). Supplemental icon packages use
// this when their glyph bounds occupy a smaller or larger fraction of the em box.
func RegisterIconFontScale(family string, scale f32) {
	if family == "" || scale <= 0 {
		return
	}
	iconScaleMu.Lock()
	iconScaleMap[strings.ToLower(family)] = scale
	iconScaleMu.Unlock()
}

func iconScaleForFont(family string) f32 {
	if family == "" {
		return DefaultIconScale
	}
	iconScaleMu.RLock()
	scale := iconScaleMap[strings.ToLower(family)]
	iconScaleMu.RUnlock()
	if scale > 0 {
		return scale
	}
	return DefaultIconScale
}

// Icon renders g optically scaled and vertically centered inside a layout box
// matching the resolved FontSize. Zero glyphs (NoIcon / Rune == 0) draw nothing.
func Icon(g IconGlyph, fns ...TextStyleFn) {
	if g.Rune == 0 {
		return
	}
	if g.Font != "" {
		fns = append(fns, Fonts(g.Font))
	}
	DecorativeIcon(g.Rune, TextStyle(fns...), iconScaleForFont(g.Font))
}

func lucide(r rune) IconGlyph {
	return IconGlyph{Font: "lucide", Rune: r}
}
