//go:build linux

package waylandbackend

import (
	"os"
	"strconv"

	"go.hasen.dev/shirei"
	"go.hasen.dev/shirei/internal/wayland/cursorshape"
	wos "go.hasen.dev/shirei/internal/wayland/os"
	"go.hasen.dev/shirei/internal/wayland/wl"
	"go.hasen.dev/shirei/internal/wayland/wlcursor"
	zxdg "go.hasen.dev/shirei/internal/wayland/xdg"
)

// Wayland leaves the cursor undefined (invisible) over our surface until the
// client sets one on wl_pointer.enter. Three tiers, best first:
//
//  1. wp_cursor_shape: the compositor draws the themed cursor itself
//     (needs newer mutter; see waylandcursorshape_linux.go).
//  2. Themed xcursor: load the user's cursor theme with the vendored
//     wlcursor/xcursor loader (arm64-safe since vendoring — the upstream
//     crash was its swizzle assembly, which is gone) and hand the
//     compositor a buffer, scaled for HiDPI via set_buffer_scale.
//  3. Drawn fallback bitmaps below, when no theme can be found at all.
//
// SHIREI_WL_NO_CURSOR_SHAPE=1 skips tier 1, to exercise the themed path on
// compositors that do support cursor-shape (e.g. for VM testing on Fedora).

type cursorCacheKey struct {
	cs    int
	shape shirei.CursorShape
}

type fallbackCursor struct {
	buf  *wl.Buffer
	data []byte
	w, h int32 // logical art size
	hotX int32
	hotY int32
}

var (
	cursorSurface      *wl.Surface
	fallbackCursors    = map[cursorCacheKey]*fallbackCursor{}
	appliedCursor      shirei.CursorShape
	appliedCursorScale int
	appliedCursorValid bool
)

type cursorArtSpec struct {
	hotX, hotY int32
	rows       []string
}

// '#' = light outline, '.' = dark fill, ' ' = transparent.
var fallbackCursorArt = [shirei.CursorCount]cursorArtSpec{
	shirei.CursorDefault: {
		hotX: 0, hotY: 0,
		rows: []string{
			"#         ",
			"##        ",
			"#.#       ",
			"#..#      ",
			"#...#     ",
			"#....#    ",
			"#.....#   ",
			"#......#  ",
			"#.......# ",
			"#........#",
			"#.....####",
			"#..#..#   ",
			"#.# #..#  ",
			"##  #..#  ",
			"#    #..# ",
			"     #..# ",
			"      ##  ",
		},
	},
	shirei.CursorPointer: {
		hotX: 4, hotY: 0,
		rows: []string{
			"   ###       ",
			"   #.#       ",
			"   #.#       ",
			"   #.#       ",
			"   #.#####   ",
			"   #.#.#.### ",
			" ###.#.#.#.# ",
			" #.#.......# ",
			" #.#.......# ",
			"  #........# ",
			"  #.......#  ",
			"   #......#  ",
			"   #.....#   ",
			"    #####    ",
		},
	},
	shirei.CursorText: {
		hotX: 3, hotY: 8,
		rows: []string{
			"#######",
			"#..#..#",
			"###.###",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"  #.#  ",
			"###.###",
			"#..#..#",
			"#######",
		},
	},
	shirei.CursorCrosshair: {
		hotX: 7, hotY: 7,
		rows: []string{
			"      ###      ",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"#######.#######",
			"#.............#",
			"#######.#######",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"      #.#      ",
			"      ###      ",
		},
	},
	shirei.CursorMove: {
		hotX: 7, hotY: 7,
		rows: []string{
			"       #       ",
			"      #.#      ",
			"     #...#     ",
			"    ###.###    ",
			"      #.#      ",
			"  #   #.#   #  ",
			" #.## #.# ##.# ",
			"#.............#",
			" #.## #.# ##.# ",
			"  #   #.#   #  ",
			"      #.#      ",
			"    ###.###    ",
			"     #...#     ",
			"      #.#      ",
			"       #       ",
		},
	},
	shirei.CursorGrab: {
		hotX: 6, hotY: 6,
		rows: []string{
			"   ## ## ##  ",
			"   #.#.#.#.# ",
			"   #.#.#.#.# ",
			" ##........# ",
			" #.#.......# ",
			" #.#.......# ",
			"  #.......#  ",
			"  #.......#  ",
			"   #.....#   ",
			"    #####    ",
		},
	},
	shirei.CursorGrabbing: {
		hotX: 6, hotY: 5,
		rows: []string{
			"  #########  ",
			" #.#.#.#.#.# ",
			" #.........# ",
			" #.........# ",
			"  #.......#  ",
			"  #.......#  ",
			"   #.....#   ",
			"    #####    ",
		},
	},
	shirei.CursorNotAllowed: {
		hotX: 7, hotY: 7,
		rows: []string{
			"    #######    ",
			"  ###.....###  ",
			" ##..#####..## ",
			" #..##   ##..# ",
			"#.###     ###.#",
			"#.#.#      #..#",
			"#.#..#     #..#",
			"#.#...#    #..#",
			"#.#    #   #..#",
			"#.#     #  #..#",
			"#.##     ###..#",
			" #..##   ##..# ",
			" ##..#####..## ",
			"  ###.....###  ",
			"    #######    ",
		},
	},
	shirei.CursorEWResize: {
		hotX: 7, hotY: 4,
		rows: []string{
			"    #     #    ",
			"   ##     ##   ",
			"  #.#     #.#  ",
			" #..#######..# ",
			"#.............#",
			" #..#######..# ",
			"  #.#     #.#  ",
			"   ##     ##   ",
			"    #     #    ",
		},
	},
	shirei.CursorNSResize: {
		hotX: 4, hotY: 7,
		rows: []string{
			"    #    ",
			"   #.#   ",
			"  #...#  ",
			" #.....# ",
			"###...###",
			"   #.#   ",
			"   #.#   ",
			"   #.#   ",
			"   #.#   ",
			"   #.#   ",
			"###...###",
			" #.....# ",
			"  #...#  ",
			"   #.#   ",
			"    #    ",
		},
	},
	shirei.CursorNESWResize: {
		hotX: 6, hotY: 6,
		rows: []string{
			"       ######",
			"        #...#",
			"         #..#",
			"        #.#.#",
			"       #.# ##",
			"      #.#   #",
			"     #.#     ",
			"#   #.#      ",
			"## #.#       ",
			"#.#.#        ",
			"#..#         ",
			"#...#        ",
			"######       ",
		},
	},
	shirei.CursorNWSEResize: {
		hotX: 6, hotY: 6,
		rows: []string{
			"######       ",
			"#...#        ",
			"#..#         ",
			"#.#.#        ",
			"## #.#       ",
			"#   #.#      ",
			"     #.#     ",
			"      #.#   #",
			"       #.# ##",
			"        #.#.#",
			"         #..#",
			"        #...#",
			"       ######",
		},
	},
}

var waylandCursorShape = [shirei.CursorCount]uint32{
	shirei.CursorDefault:    cursorshape.ShapeDefault,
	shirei.CursorPointer:    cursorshape.ShapePointer,
	shirei.CursorText:       cursorshape.ShapeText,
	shirei.CursorCrosshair:  cursorshape.ShapeCrosshair,
	shirei.CursorMove:       cursorshape.ShapeMove,
	shirei.CursorGrab:       cursorshape.ShapeGrab,
	shirei.CursorGrabbing:   cursorshape.ShapeGrabbing,
	shirei.CursorNotAllowed: cursorshape.ShapeNotAllowed,
	shirei.CursorEWResize:   cursorshape.ShapeEWResize,
	shirei.CursorNSResize:   cursorshape.ShapeNSResize,
	shirei.CursorNESWResize: cursorshape.ShapeNESWResize,
	shirei.CursorNWSEResize: cursorshape.ShapeNWSEResize,
	shirei.CursorWait:       cursorshape.ShapeWait,
	shirei.CursorProgress:   cursorshape.ShapeProgress,
}

var xcursorAliases = [shirei.CursorCount][]string{
	shirei.CursorDefault:    {wlcursor.LeftPtr, "default"},
	shirei.CursorPointer:    {"pointer", "hand2", "hand1"},
	shirei.CursorText:       {"text", "xterm", "ibeam"},
	shirei.CursorCrosshair:  {"crosshair", "cross", "tcross"},
	shirei.CursorMove:       {"move", "fleur", "all-scroll"},
	shirei.CursorGrab:       {"grab", "openhand", "hand1"},
	shirei.CursorGrabbing:   {"grabbing", "closedhand", "dnd-move", "hand1"},
	shirei.CursorNotAllowed: {"not-allowed", "no-drop", "crossed_circle"},
	shirei.CursorEWResize:   {"ew-resize", "col-resize", "sb_h_double_arrow", "size_hor"},
	shirei.CursorNSResize:   {"ns-resize", "row-resize", "sb_v_double_arrow", "size_ver"},
	shirei.CursorNESWResize: {"nesw-resize", "fd_double_arrow", "size_bdiag", "top_right_corner"},
	shirei.CursorNWSEResize: {"nwse-resize", "bd_double_arrow", "size_fdiag", "top_left_corner"},
	shirei.CursorWait:       {"wait", "watch"},
	shirei.CursorProgress:   {"progress", "left_ptr_watch", "wait", "watch"},
}

func effectiveCursor(w *windowState) shirei.CursorShape {
	if w == nil {
		return shirei.CursorDefault
	}
	if (w.csdEnabled || w.undecorated) && !w.pointerPrimaryDown && w.xdgToplevel != nil {
		p := w.ui.Host.Input.MousePoint
		if edge := resizeEdgeAt(p[0], p[1], float32(w.logicalW), float32(w.logicalH)); edge != zxdg.ToplevelResizeEdgeNone {
			return cursorForResizeEdge(edge)
		}
	}
	return w.frameCursor
}

func syncWindowCursor(w *windowState) {
	if pointer == nil || w == nil {
		return
	}
	want := effectiveCursor(w)
	cs := int(w.windowScale)
	if cs < 1 {
		cs = 1
	}
	if appliedCursorValid && want == appliedCursor && cs == appliedCursorScale {
		return
	}
	applyCursor(pointerEnterSerial, want)
	appliedCursor = want
	appliedCursorScale = cs
	appliedCursorValid = true
}

func ensureCursorSurface() bool {
	if cursorSurface != nil {
		return true
	}
	surf, err := compositor.CreateSurface()
	if err != nil {
		return false
	}
	cursorSurface = surf
	return true
}

// buildFallbackCursor creates and caches a procedural cursor buffer for (cs, shape).
func buildFallbackCursor(cs int, shape shirei.CursorShape) *fallbackCursor {
	if cs < 1 {
		cs = 1
	}
	if shape >= shirei.CursorCount || len(fallbackCursorArt[shape].rows) == 0 {
		shape = shirei.CursorDefault
	}
	key := cursorCacheKey{cs: cs, shape: shape}
	if fc, ok := fallbackCursors[key]; ok {
		return fc
	}

	spec := fallbackCursorArt[shape]
	artH := len(spec.rows)
	artW := 0
	for _, row := range spec.rows {
		if len(row) > artW {
			artW = len(row)
		}
	}
	w, hgt := artW*cs, artH*cs
	stride := w * 4
	size := stride * hgt

	fd, err := wos.CreateAnonymousFile(int64(size))
	if err != nil {
		perfLog("[wl] cursor file: %v", err)
		return nil
	}
	defer fd.Close()

	data, err := wos.Mmap(int(fd.Fd()), 0, size, wos.ProtRead|wos.ProtWrite, wos.MapShared)
	if err != nil {
		return nil
	}
	// ARGB8888 premultiplied (byte order B,G,R,A). Each art cell is a cs×cs block.
	put := func(px, py int, b, g, r, a byte) {
		o := py*stride + px*4
		data[o], data[o+1], data[o+2], data[o+3] = b, g, r, a
	}
	for ay, row := range spec.rows {
		for ax := 0; ax < len(row); ax++ {
			var b, g, r, a byte
			switch row[ax] {
			case '#':
				b, g, r, a = 235, 235, 235, 255 // light outline
			case '.':
				b, g, r, a = 20, 20, 20, 255 // dark fill
			default:
				continue
			}
			for dy := 0; dy < cs; dy++ {
				for dx := 0; dx < cs; dx++ {
					put(ax*cs+dx, ay*cs+dy, b, g, r, a)
				}
			}
		}
	}

	pool, err := shm.CreatePool(fd.Fd(), int32(size))
	if err != nil {
		wos.Munmap(data)
		return nil
	}
	buf, err := pool.CreateBuffer(0, int32(w), int32(hgt), int32(stride), wl.ShmFormatArgb8888)
	pool.Destroy()
	if err != nil {
		wos.Munmap(data)
		return nil
	}

	fc := &fallbackCursor{
		buf:  buf,
		data: data,
		w:    int32(artW),
		h:    int32(artH),
		hotX: spec.hotX,
		hotY: spec.hotY,
	}
	fallbackCursors[key] = fc
	return fc
}

func attachFallbackCursor(serial uint32, fc *fallbackCursor, cs int) {
	if fc == nil || !ensureCursorSurface() {
		return
	}
	if compositorVer >= 3 {
		cursorSurface.SetBufferScale(int32(cs))
	}
	cursorSurface.Attach(fc.buf, 0, 0)
	cursorSurface.Damage(0, 0, fc.w, fc.h)
	cursorSurface.Commit()
	pointer.SetCursor(serial, cursorSurface, fc.hotX, fc.hotY)
}

var cursorShapeDisabled = os.Getenv("SHIREI_WL_NO_CURSOR_SHAPE") != ""

// themed-cursor cache, per integer scale and shape. The Theme is retained
// because the image buffers live in its shm pool (and os.File would close the
// fd when collected); tried marks scales/shapes that failed so we don't retry.
var (
	themedTheme      = map[int]*wlcursor.Theme{}
	themedThemeTried = map[int]bool{}
	themedImage      = map[cursorCacheKey]*wlcursor.ImageBuffer{}
	themedImageTried = map[cursorCacheKey]bool{}
)

func loadThemedCursorTheme(cs int) *wlcursor.Theme {
	if themedThemeTried[cs] {
		return themedTheme[cs]
	}
	themedThemeTried[cs] = true

	name := os.Getenv("XCURSOR_THEME")
	if name == "" {
		name = "default"
	}
	base := 24
	if v, err := strconv.Atoi(os.Getenv("XCURSOR_SIZE")); err == nil && v > 0 {
		base = v
	}
	size := uint32(base * cs)

	theme, err := wlcursor.LoadThemeFromName(name, size, shm)
	if err != nil {
		wlDebug("themed cursor: theme pool failed: %v", err)
		return nil
	}
	themedTheme[cs] = theme
	return theme
}

// themedCursorImage loads (once per scale+shape) the user's themed cursor via
// the vendored xcursor loader, trying ordered freedesktop/xcursor aliases and
// falling back to left_ptr if the theme lacks a specific shape.
func themedCursorImage(cs int, shape shirei.CursorShape) *wlcursor.ImageBuffer {
	if shape >= shirei.CursorCount {
		shape = shirei.CursorDefault
	}
	key := cursorCacheKey{cs: cs, shape: shape}
	if themedImageTried[key] {
		return themedImage[key]
	}
	themedImageTried[key] = true

	theme := loadThemedCursorTheme(cs)
	if theme == nil {
		return nil
	}
	lookup := func(names []string) *wlcursor.ImageBuffer {
		for _, n := range names {
			if cur, err := theme.GetCursor(n); err == nil && cur != nil {
				if img := cur.GetCursorImage(0); img != nil {
					return img
				}
			}
		}
		return nil
	}
	img := lookup(xcursorAliases[shape])
	if img == nil && shape != shirei.CursorDefault {
		img = lookup(xcursorAliases[shirei.CursorDefault])
	}
	if img != nil {
		themedImage[key] = img
		wlDebug("themed cursor: shape=%d scale=%d -> %dx%d hotspot=(%d,%d)",
			shape, cs, img.GetWidth(), img.GetHeight(), img.GetHotspotX(), img.GetHotspotY())
	}
	return img
}

// attachThemedCursor points the cursor surface at the themed buffer and
// installs it for this enter serial. Buffer pixels are physical; the
// hotspot and damage are surface-local (logical), hence the /cs.
func attachThemedCursor(serial uint32, img *wlcursor.ImageBuffer, cs int) bool {
	if !ensureCursorSurface() {
		return false
	}
	if compositorVer >= 3 {
		cursorSurface.SetBufferScale(int32(cs))
	}
	cursorSurface.Attach(img.GetBuffer(), 0, 0)
	cursorSurface.Damage(0, 0, int32(img.GetWidth()/cs)+1, int32(img.GetHeight()/cs)+1)
	cursorSurface.Commit()
	pointer.SetCursor(serial, cursorSurface,
		int32(img.GetHotspotX()/cs), int32(img.GetHotspotY()/cs))
	return true
}

// applyCursor sets the cursor for this enter serial: compositor-drawn shape,
// else themed xcursor, else the drawn fallback bitmap (built lazily per scale+shape).
func applyCursor(serial uint32, shape shirei.CursorShape) {
	if pointer == nil {
		return
	}
	if shape >= shirei.CursorCount {
		shape = shirei.CursorDefault
	}
	if !cursorShapeDisabled {
		ensureCursorShapeDevice()
		if cursorShapeDev != nil {
			s := waylandCursorShape[shape]
			if s == 0 {
				s = cursorshape.ShapeDefault
			}
			cursorShapeDev.SetShape(serial, s)
			return
		}
	}
	cs := int(currentWindow.windowScale)
	if cs < 1 {
		cs = 1
	}
	if img := themedCursorImage(cs, shape); img != nil && attachThemedCursor(serial, img, cs) {
		return
	}
	if fc := buildFallbackCursor(cs, shape); fc != nil {
		attachFallbackCursor(serial, fc, cs)
	}
}
