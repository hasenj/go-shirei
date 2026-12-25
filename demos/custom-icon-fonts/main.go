// custom-icon-fonts demos IconGlyph across Shirei's bundled Lucide set (Ico*)
// and supplemental icon packages (shirei/icons/remix, shirei/icons/microns,
// and shirei/icons/typicons). Each IconGlyph binds its font family with its
// codepoint, so PUA codepoints from multiple icon fonts coexist cleanly.
package main

import (
	"flag"
	"fmt"
	"os"

	"go.hasen.dev/shirei/app"
	"go.hasen.dev/shirei/icons/microns"
	"go.hasen.dev/shirei/icons/remix"
	"go.hasen.dev/shirei/icons/typicons"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

type namedIcon struct {
	Name string
	Sym  IconGlyph
}

var remixSample = []namedIcon{
	{"RiHomeLine", remix.RiHomeLine},
	{"RiHomeFill", remix.RiHomeFill},
	{"RiSearchLine", remix.RiSearchLine},
	{"RiSearchFill", remix.RiSearchFill},
	{"RiSettings3Line", remix.RiSettings3Line},
	{"RiSettings3Fill", remix.RiSettings3Fill},
	{"RiNotificationLine", remix.RiNotificationLine},
	{"RiNotificationFill", remix.RiNotificationFill},
	{"RiFolderLine", remix.RiFolderLine},
	{"RiFileLine", remix.RiFileLine},
	{"RiTerminalBoxLine", remix.RiTerminalBoxLine},
	{"RiGitBranchLine", remix.RiGitBranchLine},
}

var supplementalSample = []namedIcon{
	{"SymHome", microns.SymHome},
	{"SymSearch", microns.SymSearch},
	{"SymRefresh", microns.SymRefresh},
	{"SymCopy", microns.SymCopy},
	{"SymFolder", microns.SymFolder},
	{"SymCode", microns.SymCode},
	{"TypHome", typicons.TypHome},
	{"TypHeart", typicons.TypHeart},
	{"TypStar", typicons.TypStar},
	{"TypCamera", typicons.TypCamera},
	{"TypLightbulb", typicons.TypLightbulb},
	{"TypSpanner", typicons.TypSpanner},
}

func main() {
	png := flag.String("png", "", "write one settled frame to PATH and exit")
	flag.Parse()
	if *png != "" {
		if err := RenderToPNG(*png, 920, 680, root); err != nil {
			fmt.Println("render to png failed:", err)
			os.Exit(1)
		}
		return
	}

	app.SetupWindow("Icon Font Sets (Lucide, Remix, Microns, Typicons)", 920, 680)
	app.Run(root)
}

func root() {
	ModAttrs(Viewport, UseSurface(SurfaceCanvas), Pad(24), Gap(16))
	ScrollOnInput()

	Label("Multiple icon fonts via IconGlyph", FontWeight(WeightBold), FontSize(18))
	Label("Each IconGlyph names its font family, so built-in Lucide (Ico*) and supplemental sets coexist without PUA collisions.",
		FontSize(12), MutedText)

	section("Default widgets icon set — Lucide (Ico*)")
	Container(Attrs(Row, Wrap, CrossMid, Gap(10)), func() {
		CtrlButton(IcoSearch, "Search", true)
		CtrlButton(IcoRefreshCw, "Refresh", true)
		CtrlButton(IcoCopy, "Copy", true)
		CtrlButton(IcoHouse, "Home", true)
		Button(IcoSquarePen, "Edit")
		MenuButtonExt("Actions", ButtonAttrs{Icon: IcoLayers, TrailingIcon: MenuIcon}, DefaultButtonLook(), func() {
			MenuItem(IcoRefreshCw, "Refresh")
			MenuItem(IcoCopy, "Copy")
			MenuItem(IcoSearch, "Search")
		})
	})

	section("Same widgets with shirei/icons/remix (Ri*)")
	Container(Attrs(Row, Wrap, CrossMid, Gap(10)), func() {
		CtrlButton(remix.RiSearchLine, "Search", true)
		CtrlButton(remix.RiRefreshLine, "Refresh", true)
		CtrlButton(remix.RiFileCopyLine, "Copy", true)
		CtrlButton(remix.RiHomeLine, "Home", true)
		Button(remix.RiEditLine, "Edit")
	})

	section("Remix Icon samples (shirei/icons/remix)")
	iconGrid(remixSample, 16)

	section("Supplemental Microns & Typicons samples (shirei/icons/microns, shirei/icons/typicons)")
	iconGrid(supplementalSample, 16)
}

func section(title string) {
	Label(title, FontWeight(WeightSemibold), FontSize(13))
}

func iconGrid(icons []namedIcon, size float32) {
	Container(Attrs(Row, Wrap, Gap(8)), func() {
		for i := range icons {
			ic := &icons[i]
			ContainerWithKey(ic.Name, Attrs(Row, CrossMid, Gap(8), Pad2(6, 10),
				UseSurface(SurfacePanel), Corners(6), BorderWidth(1)), func() {
				Icon(ic.Sym, FontSize(size))
				Label(fmt.Sprintf("%s  U+%04X  (%s)", ic.Name, ic.Sym.Rune, ic.Sym.Font),
					FontSize(11), MutedText)
			})
		}
	})
}
