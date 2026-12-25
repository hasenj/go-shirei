// Package remix provides the Remix Icon font and Ri* IconGlyph constants.
// Importing this package registers the bundled font automatically.
//
// Icons by Remix Icon (https://remixicon.com); see LICENSE in this directory.
package remix

import (
	_ "embed"
	"log"
	"sync"

	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/widgets"
)

//go:embed remixicon.ttf
var remixBytes []byte

var remixOnce sync.Once

// UseRemixFont registers the bundled Remix Icon font. It runs automatically
// when this package is imported; repeated calls are no-ops.
func UseRemixFont() {
	remixOnce.Do(func() {
		if err := shirei.UseFontBytes(remixBytes); err != nil {
			log.Println(err)
		}
		widgets.RegisterIconFontScale("remixicon", 1.20)
	})
}

func init() { UseRemixFont() }

func ri(r rune) widgets.IconGlyph {
	return widgets.IconGlyph{Font: "remixicon", Rune: r}
}
