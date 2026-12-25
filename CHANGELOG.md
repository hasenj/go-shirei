# Changelog

## v0.11.0 - 2026-12-26

### Framework features

* **Icons and default theme refresh:** Bundled Lucide icon set with optical icon sizing, redesigned light and dark color schemes and presets with semantic surfaces and tones, and configurable widget geometry looks.
* **2D and horizontal scrolling:** Scrollbars now support both axes with automatic corner-gap handling, Shift+Wheel horizontal scrolling, horizontal scrolling and active-tab reveal in tab strips, and scrolling any element into view across nested viewports.
* **Mouse cursor shapes:** Native pointer, text, resize, grab, wait, and crosshair cursors across macOS, Windows, Wayland, X11, and Web, with automatic drag locking and sensible defaults on stock widgets.
* **Table upgrades:** Synchronized horizontal scrolling between headers and virtualized rows, draggable resizable columns with double-click auto-fit, built-in single and multi-row selection, and keyboard row navigation.
* **Tooltips, context menus, and submenus:** Hover tooltips with delay and automatic edge flipping, right-click context menus, checkable and radio menu items with shortcut hints, and cascading submenus.
* **Controls, keyboard navigation, and dialogs:** Stronger hover and pressed visual feedback across all stock widgets; consistent disabled states across form controls; read-only mode, max-length limits, validation errors, clear buttons, and prefix/suffix slots on text inputs; scrollbars on multiline text areas; arrow-key navigation in radio groups, tab strips, and virtual lists; automatic focus restoration when modals close; plus dropdown selects, resizable split panes, alert/confirm dialogs, indeterminate progress bars, and graphical spinners.
* **Text and editor upgrades:** Single- and multi-line ellipsis truncation, selectable read-only text and large text views, clickable inline links and tagged spans inside paragraphs, configurable line height and line gap, customizable underline thickness/offset/color, mid-word wrapping, Japanese/CJK kinsoku line-breaking rules, nearest-weight font face matching (with iOS Hiragino Sans support), optional word wrap in the document editor, and built-in Find & Replace with undoable replace-all.
* **Rich desktop widgets:** Virtualized tree views, numeric spin boxes, interactive color pickers (inline and popover), calendar date pickers, sidebar navigation lists with section headings and trailing badges, and vertical tab strips with icons and disabled states, with expanded screen-reader roles.
* **Layout and drawing primitives:** Responsive cross-axis maximum-size clamping, per-axis extrinsic width and height sizing, single-pass wrapping reflow inside flexible rows, edge- and corner-anchored floating elements, aspect-ratio constraints, opt-in flex shrinking, space-between/around/evenly alignment, separate row/column wrap gaps, 2D grids with column spans, in-flow offsets, sticky headers, per-side and dashed/dotted borders, angled and radial gradients, colored and inset shadows, image fit modes, 9-slice scaling, animated GIFs, and an antialiased, bounding-box-clipped vector drawing canvas with shared raster caching across software and GPU renderers.
* **Scroll and touch responsiveness:** Hardware-timestamped touch velocity, touch claiming, and 1:1 drag cancellation on buttons; trackpad scroll phases; off-screen glyph prewarming; and longer parsed-font retention for smoother scrolling.

### Behavior changes

* Non-fixed maximum width and height limits now clamp downward to fit narrower parent containers instead of overriding the parent's wrap limit (fixed dimensions in scroll views are unaffected; explicitly opt out of parent clamping when wide overflowing content is intended).
* Cross-axis expansion now stops at a container's maximum width or height instead of stretching past it.

### Platform parity

* External file drag-and-drop into windows now works on Windows, Wayland, X11, and Web in addition to macOS.
* Clearing hover state when the cursor leaves a window, right- and middle-click support on macOS and Web, Android live dark-mode tracking, Windows window-position/hover hooks, Windows IME caret positioning, Linux dead-key composition, X11 live DPI updates, and Web touch scrolling and flinging.
* **macOS and iOS polish:** macOS audio output recovers cleanly across system sleep and DarkWake; iOS gains 120Hz ProMotion frame pacing, safe-area backdrop and status-bar contrast syncing, and display-link pausing while backgrounded; and `shirei_mobilerun` preserves `go.work` workspaces and discovers `shirei.capabilities` inside subpackage directories.

### Upgrading from v0.10.0

* **Icon sets:** `Sym*` (Microns), `Typ*` (Typicons), `UseMicronFont`, `UseTypiconsFont`, and `Typicon` moved out of `go.hasen.dev/shirei/widgets` into `go.hasen.dev/shirei/icons/microns` and `go.hasen.dev/shirei/icons/typicons` (with Remix icons `Ri*` in `go.hasen.dev/shirei/icons/remix`). `IconGlyph`, `NoIcon`, and `Icon` stay in `go.hasen.dev/shirei/widgets` alongside the bundled Lucide `Ico*` constants, and `widgets.MenuIcon` now defaults to `IcoChevronDown`.
* **Tables:** `widgets.TableExt` and `widgets.TableStyled` now return `(activated T, ok bool)` rather than void; ignore or handle the return values if you wrap or pass them as function values.
* **Styled structs and tabs:** `ModalStyle` gained a `Border Vec4` field (`{ Background, Text, Border, Scrim Vec4 }`), and `TabStyle` gained `Pressed SurfaceColors` and `DisabledText Vec4` fields. Switch any unkeyed struct literals to keyed fields (zero values remain transparent/default). `TabItemStyled` keeps its signature; use `TabItemStyledExt` when passing `TabItemAttrs` (icons or disabled state).
* **Surface colors:** `widgets.DefaultBackground` remains as an explicit light-surface color preset (updated to match the refreshed light palette); prefer `UseSurface` / `CurrentColorScheme` for theme-aware surfaces.
* **Layout changes:** See *Behavior changes* above for downward `MaxSize` clamping and `Expand` clamping against `MaxSize`.

### Demos

* Added a unified Workbench demo (`demos/workbench`) with sidebar navigation showcasing widgets, horizontal and vertical tab strips, scrolling, tables, cursors, popups, text editing, layout, and drawing in light and dark modes.

## v0.10.0 - 2026-11-24

### Framework features

* Cross-platform video playback (`shirei/media`) and public external-texture compositing (`ExternalFrame` / `UseExternalImage`) across macOS, Linux, Windows, iOS, and Android, combining native decoders (AVFoundation, Media Foundation, MediaPlayer, GStreamer 1.0 / FFmpeg, optional `-tags libav`) with a BSD-permissive WebM/MKV/MP4 codec fallback (AV1, VP8/VP9, Opus, Vorbis).
* Added `Post(fn)` and `FlushPosted()` UI-thread dispatch queue for queuing cross-goroutine UI updates safely from any goroutine (including inside `RunFrameFn`) with automatic frame scheduling and backend wake.
* Image registry APIs (`UseImage`, `UseExternalImage`, `ReleaseImage`, `LookupImage`, `WithImage`, `SupportsExternalKind`) are directly thread-safe via an internal lock and immutable `ImageData` entries, removing the need for `WithFrameLock` around image and video frame updates.
* Added the `videos` mobile capability token (iOS `NSPhotoLibraryUsageDescription`, Android `READ_MEDIA_VIDEO` and `READ_EXTERNAL_STORAGE` for API ≤ 32) and synced Android's app internal data directory into Go `HOME`/`TMPDIR` environment variables.
* Upgraded `widgets.FileBrowser` with clickable path breadcrumbs, quick-jump places, direct path entry, Name/Date/Size sorting, Hidden and All-files toggles, Refresh button, size and modification-time columns, symlinked directory navigation, mobile-adapted sizing, and `FileBrowserModal` / `FileBrowserModalStyled` modal wrappers.
* `drive` targets individual auxiliary windows and reports window screen positions.

### Example program updates

* New Video Player example (`examples/video_player`) with a file-open dialog, edge-to-edge translucent HUD, keyboard controls, Android media permission prompt, and app icon.
* New Go Board example (`examples/go_board`) with tabbed games and window-fitted board layout.
* Markdown Viewer adds reload and navigation history.
* Added personal-tool showcase demos (`sunbelt`, `steep_hud`, `photo_trim`, `water_plants`) and an external-texture producer demo.

## v0.9.1 - 2026-11-16

* Fixed apps freezing when closing an application using a document editor with an unsaved draft.

### Example program updates

* The overlay demo drags its panel through the native window-drag path and applies the opacity slider to the whole card.

## v0.9.0 - 2026-11-12

### Framework features

* Native auxiliary windows, floating panels, transparent overlays, and background apps.
* Document editing with line numbers, undo/redo, and file loading and saving.
* Furigana readings above Japanese text in labels and editable fields.

### Example program updates

* Haystack supports tabbed editing and restores drafts between sessions.
* Dir Weight supports rescanning folders and reviewing queued deletions.
* Process Monitor adds a Hot Processes dashboard with live charts, smoother CPU readings, steadier row ordering, and high-CPU alerts.

## v0.8.0 - 2026-09-24

Shirei has coordinated light and dark color schemes for application surfaces and
stock controls. Default controls, focus cues, and the example applications use
the same scheme system. Apps start in the built-in light scheme; selecting a
different scheme or following OS appearance is optional.

* Four complete presets cover cool and warm light and dark palettes. Apps select
  a scheme directly or set preferred light/dark schemes and choose a mode.
  Following the OS appearance is an application choice through `ext/darkmode`.
* `UseSurface` applies semantic canvas, panel, and toolbar colors with inherited
  text color. Stock widgets resolve their paint from `CurrentColorScheme`; the
  `Styled` variants accept complete, explicit paint without reading that scheme.
* Buttons gain default, primary, and destructive roles, with one-shot
  `NextButton*` properties. Shared flat tabs and a controls showcase demonstrate
  the new styles. Segmented controls have clearer selected-state contrast.
* Keyboard navigation has a visible focus indicator that stays separate from
  keyboard focus. Stock controls use the scheme's `FocusRing` color.
* `SHIREI_LAYOUT_WARN=1` reports collapsed extrinsic containers during layout.
  Git History, Haystack, Dir Weight, Process Monitor, and Hacker News Reader
  have updated layouts and light/dark presentation. The layout-shell tutorial
  and example screenshots use the built-in schemes.
* On iOS, `ext/darkmode` follows appearance changes while an app is running.
* The appearance and custom-widget accessibility tutorials cover optional
  customization and screen-reader metadata.

### Upgrading from v0.7.0

* Update `go.hasen.dev/shirei` and any Shirei extensions to matching `v0.8.0`
  module versions. Separately versioned examples and demos also use v0.8.0.
* If your code uses the removed `widgets.ButtonAccent` or `widgets.FocusRing`
  globals, move those customizations to the active color scheme. If it sets
  `ButtonLook.TopBoost` or `ButtonLook.ElevationDrop`, use explicit button
  state paint. `DefaultAccent` and `DefaultBackground` remain explicit color
  presets but do not set stock widget colors.
* If a custom control paints its focus outline using `HasFocus()`, use
  `HasVisibleFocus()` for that outline. After programmatic keyboard navigation
  requests focus, call `ShowFocusIndicator()`.

See [the v0.8.0 migration notes](docs/migration-v0.8.0.md) for code examples.
Accessibility remains at the basic-control scope described in
[accessibility](docs/accessibility.md); accessible text editing and selection,
advanced list/table navigation, and X11 accessibility are outside this release.

## v0.7.0 - 2026-09-18

Basic desktop screen-reader support and glyph-rendering improvements.

* Native accessibility bridges for macOS (Cocoa/VoiceOver), Linux Wayland
  (AT-SPI/Orca), and 64-bit Windows (UI Automation and MSAA).
* Static text and basic controls expose spoken labels, roles, state, bounds,
  keyboard focus and actions. Buttons, toggles and sliders share the normal
  widget interaction path; custom controls can supply accessibility metadata.
* Password values stay out of accessibility snapshots. Hidden subtrees and
  background controls behind active focus traps stay out of the native tree.
* Native form checks and independent AT-SPI, UIA and MSAA clients support
  integration testing. Speech checks cover VoiceOver, Orca and NVDA under Proton;
  native Windows screen-reader acceptance is pending.
* Glyph rendering reuses converted colors and skips fully clipped glyphs before
  atlas lookup. Inactive debug overlays avoid formatting work.
* Drive commands support starting and stopping CPU profiles.

This is initial support for basic controls. Accessible text editing/selection,
advanced list/table navigation and X11 accessibility are outside its scope.
See [accessibility](docs/accessibility.md) for setup, APIs and platform limits.

## v0.6.12 - 2026-09-18

The feature set matches v0.7.0 above. Use v0.7.0 for this release.

## v0.6.11 - 2026-09-16

Bug fixes and performance improvements

* Fix `shirei_mobilerun` failing to deploy to a connected iPhone
* Fix web backend not building with `GOOS=js GOARCH=wasm`
* Web: clamp the floating shell to the viewport; fill the host slot on mobile
* Axis-specific size queries (`GetResolvedWidth` / `GetResolvedHeight` / `GetContentWidth` / `GetContentHeight`)
* Skip paint on intermediate layout settle passes; share glyph geometry across frames

## v0.6.10 - 2026-09-11

Nested modules require `go.hasen.dev/shirei v0.6.10`.
`examples/process_monitor` requires `procinfo v0.2.0`.

## v0.6.9 - 2026-09-10

Nested modules (`ext/window`, `ext/darkmode`, `ext/camera`, examples,
and demos that have their own `go.mod`) require `go.hasen.dev/shirei
v0.6.9`.

## v0.6.8 - 2026-09-10

* GPU rendering by default on all platform backends, except X11.
* Substantial performance improvement pass on the layout engine.
* Most stock widgets are keyboard-controllable, with a visible focus ring.
* Windowed tests can drive a running app over a local command port.
  See [drive-tutorial](docs/drive-tutorial.md).

### Upgrading

* `RenderData` is geometry and animation channels only — it no longer
embeds `AttrSet`. Scroll is `GetScrollOffset` / `GetScrollOffsetOf`;
current visuals are `GetAttrs()`. `GetRenderData().Background` and
`.ScrollOffset` do not compile.

* `AddExitCleanup` runs on window close and `app.Quit`.

* Field `Render` on `TableColumn` renamed to `Cell`.

* `SegmentedControl` takes a builder body. Was
  `SegmentedControl(&v, Cell("A", a), Cell("B", b))`; now
  `SegmentedControl(&v, func() { SegmentedCell("A", a); SegmentedCell("B", b) })`.
  `widgets.Cell` is gone.

* `OptionButton` no longer takes the target pointer; wrap the set in
  `OptionGroup`. Was `OptionButton(&v, "A", a)`; now
  `OptionGroup(&v, func() { OptionButton("A", a) })`.

## v0.6.7 — 2026-08-17

Point release: cross-platform OS dark mode (`ext/darkmode`) and window control (`ext/window`)
extensions, colored emoji support, menu/popup hover paint fix, text soft-wrap budget,
package-local `Resources/` resolution for monorepos, cheaper glyph fallback font probing,
and two small widgets (`Toast`, `ProgressBar`) extracted from apps.

### Bug fixes

- **Menu / popup hover:** item highlight fills no longer steal the float Z of the popup
  panel and paint over labels.
- **Text soft wrap:** `Text` / `Label` wrap to the container **content-box** max width
  (`MaxSize` minus horizontal padding), matching max-size cascade and `TextInput`.
- **Tab with no focusables:** Tab focus cycling with no focusable controls no longer panics
  (PR #21 by @DannyBen)
- **`ResourcePath` / monorepo dev:** `go run ./pkg` from a monorepo that also has a shared
  top-level `Resources/` no longer resolves to that shared tree. Package-local lookup
  prefers `<cwd>/<main-package>/Resources` (and a unique child package `Resources/`) before
  walking parents. Docs: [resources](docs/resources.md).
- **Glyph fallback memory:** `FallbackFontFor` probes candidate faces via the font `cmap`
  only and full-parses a face when it covers the rune (PR #22 by @bbodi).

### Fonts

- **Color emoji:** `Text` / `Label` draw color-bitmap emoji as precolored glyph stamps, not
  text-tinted outlines. The emoji fallback bucket prefers those families.

- **Memory usage:** File-backed parsed font data dropped at the end of each frame so the
  shape and glyph caches keep drawing without keeping font tables for all parsed fonts
  resident in memory.

### Widgets

- **`Toast`:** stackable corner notifications (`Toast`, `ToastMessage`,
  `ToastWithAccent`, `ToastExt`), auto-dismiss, optional custom content,
  `DismissToast`.
- **`ProgressBar` / `ProgressBarExt`:** determinate horizontal progress
  (pair with existing `Busy*` for indeterminate work).

### Container Attributes

- **`NoClickThrough`:** opt a subtree back into hit-testing under a `ClickThrough` ancestor.

### OS integrations

- **`ext/window`:** Removed `app.CenterWindow` and `app.PositionWindow` from `shirei/app`,
  placed them in a new extension: `shirei/ext/window`, with a new function: `SetMinSize`.
- **`ext/darkmode`:** cross-platform OS dark mode detection (`OSDarkMode`) with reactive push event updates across desktop, mobile, and web.

### Examples and demos

- **`markdown_viewer`:** dynamic light/dark palette switching matching OS appearance via `ext/darkmode`.
- **`demos/darkmode-probe`:** demo demonstrating live OS theme reactivity.
- **`demos/window-ctrl`:** demo demonstrating window placement and minimum size controls via `ext/window`.

## v0.6.6 — 2026-08-06

**Release packaging for all supported platforms** via `shirei_bundle`, including
desktop **`Resources/`** bundling with `app.ResourcePath`, plus library polish
(IconGlyph, default clipping, text editing, fonts) and a web preview backend.

v0.6.0 could install iOS/Android apps in **dev mode** with `mobilerun`, but had
no release-bundle path. This release adds that path: signed IPAs, release APKs,
and desktop archives for macOS, Linux, and Windows.

Use **`@v0.6.6`** (or `@latest`). Do not use `v0.6.5` — see below.

### Release packaging

- **`shirei_bundle`:** GUI and CLI to produce release artifacts for a
  `package main` — signed **IPA**, release **APK** (`debuggable=false`, your
  keystore), macOS **.app / zip / pkg** (Developer ID notarize and/or App Store),
  Linux **tar.gz**, Windows **zip** (GUI subsystem, no console). Writes packages
  on disk; store upload and Android App Bundles (AAB) stay outside the tool.
  Docs: [`cmd/shirei_bundle/README.md`](cmd/shirei_bundle/README.md),
  [android](docs/android.md), [ios](docs/ios.md).
- **`Resources/`:** assets next to `package main` ship into the desktop package
  resource root; apps load them with `app.ResourcePath` / `app.ResourcesDir` in
  both `go run` and release builds. Docs: [resources](docs/resources.md).
- **`shirei_mobilerun`:** former top-level `mobilerun`, now under `cmd/` — still
  the fast **dev** install path (debug signing, simulator/device iteration).

### Upgrading

- **Tools path:** `go install go.hasen.dev/shirei/cmd/shirei_bundle@v0.6.6` and
  `…/cmd/shirei_mobilerun@v0.6.6` (also `shirei_tester`, `shirei_web`).
- **`IconGlyph`:** `Button` / `CtrlButton` / `MenuItem` take `IconGlyph` (font
  family + codepoint), not a bare `rune`, so custom icon fonts cannot silently
  rematch Microns/Typicons PUA runes. Use `NoIcon` for no icon; `Sym*` / `Typ*`
  keep working. Custom fonts: `UseFontBytes` then
  `IconGlyph{Font: "family", Rune: …}` (issue #11; see `demos/custom-icon-fonts`).
- **`ButtonExt`:** replaces `AccentButton` as the skinnable button entry
  (`Button` / `CtrlButton` remain thin wrappers).
- **Clip defaults on:** `Attrs()` sets `Clip = true`. Opt out with **`NoClip`**.
  Prefer `Popup` for overlays. Borders paint fully **inside** the container rect
  (stroke grows inward) so they stay visible under default clipping.

### Bug fixes

- **Menu:** filterable dropdowns no longer highlight the first item on open.
  Keyboard selection starts empty; **Down** selects the first row, **Up** from
  there clears selection. Enter still activates only a keyboard-selected row.
- **TextArea / text editing:** hard-break caret bounds, empty-line geometry,
  Ctrl+Home/End (where applicable); **`KeyInsert`** mapped on backends;
  Windows-style clipboard aliases (Shift+Insert paste, Ctrl+Insert copy,
  Shift+Delete cut) on non-mac platforms (issues #6, #9, #10).

### Fonts

- **Critical-path sync load + background system scan:** a small per-GOOS path
  list loads before first paint; remaining system fonts walk on a goroutine.
  Shape-cache keys include a font-lookup epoch so fallbacks refresh when the
  scan adds faces.

### Host / render

- **`Host.PixelOrder`:** soft-render writes a presentable channel layout
  (default BGRA; web and Android use RGBA). Image cache stores ordered bytes;
  `ToRGBA` inverts for snapshots.
- **`CenterWindow` / `PositionWindow`:** best-effort initial placement on
  macOS, Windows, and X11; no-op on Wayland and mobile (issue #4).
- **Win32:** skip render+present when content hash and client size match the
  previous frame.

### Widgets

- **`ImageWipe`:** wipe-to-compare two images; optional **`MaxSize`** (demos
  under `demos/image-diff-*`).
- **`EditorSetSelection`:** programmatic selection on text editors (PR #14).
- **`VirtualListAttrs.AvgSampleTop` / `AvgSampleBottom`:** how many head/tail
  rows feed the average-height total (default top 50). Docs:
  `docs/virtual-list.md` §5.

### Web (preview)

- **`jsbackend`:** browser/wasm host for landing-page demos.
- **Web audio** via AudioWorklet + SharedArrayBuffer ring.
- **`shirei_web`:** build static wasm pages; gallery mode.
- **`Host.PrimaryMod`:** Cmd on Mac browsers for shortcuts.

### Other tools

- **`shirei_tester`:** snapshot runner with ImageWipe compare (replaces
  snapreview).

### Dependencies

- **`go.hasen.dev/textsearch` v0.2.0** — package scanner used by `shirei_bundle`.
- **`golang.org/x/image` v0.43.0** (PR #13).

### Examples / site

- `git_history` and `dir_weight` polish; landing-site demo gallery redesign
  (not required for module consumers).

## v0.6.5 — 2026-08-06

**Do not use.** Tag was published without declaring `go.hasen.dev/textsearch` in
`go.mod`, so `go install` / `go run` of `cmd/shirei_bundle@v0.6.5` fails. Use
**v0.6.7** (or **v0.6.6** for the packaging release) instead.

## v0.6.0 — 2026-07-22

* iOS/Android backend, with builtin tool `mobilerun` to install apps to iOS/Android in dev mode.
* Escape hatch provides platform context to allow platform extension development.
* Touch events available raw as well as synthesizing mouse/wheel events (with a flag set: `MouseFromTouch`).
* Size constraints cascade along the cross-axis: max width cascades on columns, max height on rows.
* Text styles are now container attributes and they cascade to direct children.
* Allow measuring a view function without actually rendering it.
* Restructure default widget input processing mechanism to allow reuse in userland custom widgets.
* Step-by-step tutorial for creating chat-app like layout witha custom "compose" field.
* New example programs: git_history and hacker-news-reader

Details below:

### Upgrading from 0.5.x

- **`DecorationFn` / `DecorationHeight` are gone.** Window chrome (Wayland
  client-side titlebar, mobile keyboard accessory bars) is owned by the
  backend. Apps that never set those hooks need no change.
- **TextInput fills leftover row space by default.** Compose bars of the form
  `[TextInput][Send]` no longer need a manual min-width. Pin a compact field
  with `TextInputExt` and `FixedWidth: true` (or an explicit `MinWidth` /
  `MaxWidth` as needed).
- **Cross-axis max size and text style cascade** from parent containers when
  unset on the child. Opt out of the size cascade with `UnsetMaxCross` in
  `Attrs(...)` or `ModAttrs` (same pattern as `YesAnimate`). Prefer
  `AmendTextStyle` / `SetTextStyle` for text.
- **VirtualList `ItemHeight` may be `nil`:** each row is measured with
  `Measure` (no height cache). Pass a cheap `ItemHeight` when you already
  know row heights.

### Host

- `Host.PreferredOrientation` (`OrientationAny` / `Portrait` / `Landscape`):
  sticky app → backend policy. Mobile backends lock the OS interface
  orientation so window size, safe area, and the soft keyboard follow it.
- `Host.HardwareKeyboard`: backend → app flag for a physical keyboard
  (not soft IME). May change at runtime when a keyboard is attached or
  detached; desktop defaults true.
- `Host.ComfortScale`: multiplies default control chrome for touch density
  (button/input text and padding, segmented height/min width, slider handle,
  checkbox / radio / toggle size). Design units are authored at scale `1`;
  widgets do `size * ComfortScale` (no zero-sentinel). Desktop and headless
  default to `1`; iOS and Android set `1.25` at `Run`. Apps may override.

### iOS backend

- New `iosbackend`: UIKit host with the core software renderer. Touch fills
  multi-contact `InputState.Touches` and, in parallel, synthesizes primary
  finger → mouse + scroll/fling so pointer-based UIs keep working.
- Soft keyboard via `UITextInput` (IME composition verified with Japanese),
  system clipboard, and a keyboard accessory bar (arrows / select all / copy /
  paste / done). Content area shrinks for the keyboard and orientation changes.
- Honors `Host.PreferredOrientation` via the root VC's
  `supportedInterfaceOrientations` (and iOS 16+ geometry update).
- Defers system edge gestures (`preferredScreenEdgesDeferringSystemGestures`
  → all edges) so short taps on top/bottom chrome reach the app as live
  contacts instead of a delayed begin+end on lift.
- `app.StartAudio` via AudioQueue.

### Android backend

- New `androidbackend`: NativeActivity (vendored `native_app_glue`) with the
  core software renderer drawing straight into the locked `ANativeWindow`
  buffer. Touch uses the same multi-contact table + primary-finger synthesizer
  as iOS.
- Soft keyboard with basic IME composition (composing text renders inline),
  backed by one small Java activity subclass compiled into the APK; system
  clipboard; keyboard accessory bar above the keyboard.
- Honors `Host.PreferredOrientation` via `Activity.setRequestedOrientation`.
- `app.StartAudio` backed by AAudio (loaded at runtime; devices below the
  supported API level run silent with an error instead of failing to load).
- `WindowSize` follows the window content rect: status/nav bars and the soft
  keyboard shrink the app area instead of being drawn under.
- Networking works out of the box: generated manifests declare `INTERNET`.
- Docs: [Running on Android](docs/android.md), [Running on iOS](docs/ios.md).

### Mobile runner (`mobilerun`)

- New **`mobilerun`**: GUI and CLI to build a `package main` and launch it on
  **iOS or Android** from one tool — platform picker, package scan, per-app
  id / name / icon (defaults to `<package>/icon.png`), global app id prefix.
- iOS: Simulator or USB device, team picker, embedded `ios-run.sh` + UIKit
  host — no monorepo layout required.
- Android: NDK cross-compile, aapt2 / zipalign / apksigner, adb install and
  launch, launcher icons via aapt2 mipmap, `--screencap` / `-logcat`. No
  Gradle, no Android Studio. Hosts: **macOS, Linux, and Windows**.
- **Dev-mode only** for this release: debug signing, debuggable packages,
  ad-hoc ids — not a production or store packaging path.

### Backend chrome is backend business

- `DecorationFn` / `DecorationHeight` removed from core: chrome (the Wayland
  CSD titlebar, mobile accessory bars) is now plain frame wrapping inside the
  backend that owns it; core always sizes the root to `WindowSize`.
- Dropdown menus cap their height to the window and scroll inside instead of
  extending off-screen.

### VirtualList

- **`OutFirstVisible` / `OutLastVisible`** on `VirtualListAttrs`: optional
  `*int` outs for the inclusive index range of rows the list actually built
  this frame (empty list → `-1`). Same timing as `OutScrollOffset`.
- **`VirtualListView_ScrollToIndex(listKey, index)`**: pin that item to the
  top of the viewport (clamped when the tail is short); uses the list’s own
  height walk.

### Customizable widgets (process vs paint)

Default controls split interaction from chrome so apps can skin without
reimplementing hit-testing:

- **`ProcessButtonEvents`** / continuous **`ButtonLook`** — default buttons are
  thin wrappers; demos: `custom-buttons`, `custom-checkboxes`.
- **`ProcessToggleEvents`** — demos: `custom-toggles`.
- **`ProcessSegmentEvents`** — radio and segmented controls; demos:
  `custom-radios`, `custom-segmented`.
- **`ProcessTextInput`** — interaction + plain draw path; demo:
  `custom-textinputs`.
- **`ProcessSlider`** — demo: `custom-sliders`.
- CheckBox / OptionButton / ToggleSwitch share the process helpers.
- **Scrollbars:** `ScrollBarExt` chrome attrs, `GetScrollingState`, per-container
  scroll activity, app-wide **`DefaultScrollBar`** / `SetDefaultScrollBar` /
  `DefaultScrollBarStyle`. **Package default is a modern overlay**
  (transparent track, thin rounded neutral-gray thumb, darker on hover/drag).
  The former white-track + grip look lives in the `custom-scrollbars` demo as
  “Classic.”
- TextInput fills leftover row space by default (compose bars need less glue).
- TextInput **`Placeholder`** (attrs and `TextInputConfig`, plus
  `PlaceholderColor` on the config): dimmed hint text drawn while the buffer
  is empty; draw-only, never masked on password fields.
- Docs: [Custom widgets tutorial](docs/custom-widgets-tutorial.md) (process vs
  paint, chat compose, dark shell + optional bar tint).

### Tutorials and demos

- [Layout shell tutorial](docs/layout-tutorial.md) — progressive multi-panel
  chat chrome with per-step demos and screenshots (`demos/layout-shell/stepNN`).
- [Virtual lists and Measure](docs/virtual-list.md).
- Custom-widget gallery demos under `demos/custom-*`.

### UI runtime packaging (`*UI` / Host / Measure)

- Package frame/runtime state onto a per-window `*UI` with nested `Host` for
  backend I/O (input, window size, IME anchors, …). Process-shared
  caches live on `Resources` / `SharedResources()`.
- New **`Measure(maxSize, fn) Vec2`**: layout-only on a fresh `*UI`, then restore
  the active UI. Nested-safe inside `RunFrameFn`. No process resource sweeps.
- **VirtualList optional height:** `ItemHeight` may be `nil`; the list measures
  each row with `Measure` on `ItemView` under the content width. **No height
  cache** — callers that need a custom/cheap height still pass `ItemHeight`.
- Demo: `demos/measure-list`. Example: `examples/hacker-news-reader` uses
  auto-height for feed, post header, and comments.

### Animation flags

- Per-channel **`AnimFlags`** with explicit `animationsSet` so child attrs can
  OR channels without wiping parent cascade unintentionally.
- `Attrs Animate()` ORs flags; scroll thumbs snap when appropriate.

### Size constraint cascade

- The maximum content size on the cross axis cascades from parent to direct
  children for any child that does not set the max size for that axis.
    * column → (max width - horizontal padding)
    * row → (max height - vertical padding)
  Opt out with `UnsetMaxCross` in `Attrs(...)` or `ModAttrs` (flag survives
  open-time cascade).
- Text layout wraps to the current container's max width instead of taking an
  explicit "Max Width" parameter. For offline measuring, use `ShapeTextMax`.

### Text style cascade

- TextStyle is now an attribute on Containers, and also cascades when unset by
  child container.
- At build time, use `AmendTextStyle` to inherit with modification, or
  `SetTextStyle` to set custom style without inheriting anything.

### Resource cleanup

- Unused image handles are reclaimed after a short period without use, so
  long-running UIs that load many images (e.g. scrolling lists) no longer keep
  every past image in memory for the lifetime of the process.
- Unreferenced immediate-mode file content (and related directory listings) is
  cleaned up on the same schedule, bounding cache growth for path-based reads.

## v0.5.2 — 2026-07-13

### Text input and IME

- **Wayland IME** via `zwp_text_input_v3` (inline preedit + commits).
- **X11 IME via IBus** (Linux): Japanese composition on GNOME Classic / Xorg
  through IBus D-Bus (same path as GTK). Inline preedit is correct.
- **Known issue:** the system candidate/suggestions window may sit off the
  caret on X11 — GNOME Text Editor shows the same offset; not treated as a
  shirei layout bug.
- Expanded default font fallbacks for CJK and Arabic on Linux (e.g. Noto Sans
  CJK JP, Noto Arabic faces; DejaVu with lowest priority as last resort).
- **Bug Fix:** Composition underline no longer bridges into a following RTL run
  (e.g. Japanese preedit before Arabic).

## v0.5.1 — 2026-07-13

A small feature release on top of v0.5.0: inline text styling, a streaming log
view, virtual-list scroll-to-end, and two fixes that mattered once apps started
updating from background goroutines.

### Style spans

- Text can carry **inline style spans** over rune ranges: color, size, weight,
  family, underline, strikethrough, and a per-glyph **background highlight**.
- Build spans with `Span(from, to, base, mods...)` and attach them via
  `WithSpans` / `TextAttrSet.Spans`. Overlapping spans compose as deltas against
  the paragraph base (so bold and a highlight can stack on the same range).
- New text attribute helpers: `TextBackground`, `TextUnderline`, `TextStrike`.
- Demo: `demos/style-spans`. Used in **haystack** to highlight exact match
  substrings in result lines.

### Log view and text ring

- New widgets: **`TextRing`** (fixed-capacity, append-only byte + line store for
  log-like streams) and **`LogView`** (virtualized display of a ring).
- LogView stays **pinned to the bottom** while content arrives; scrolling up
  unpins, and scrolling back to the bottom re-pins. Lines wrap; drag-select
  across lines and copy with Cmd/Ctrl+C.
- Background appends: mutate under `WithFrameLock`, then `RequestNextFrame`
  (same pattern as other async UI).

### Virtual list: scroll to end

- `VirtualListView_ScrollToEnd` scrolls a virtual list so the true tail is
  visible, including while total height is still being learned from partial
  measurement — the foundation LogView's pin behavior uses.
- Related wheel-to-bottom / pin edge cases tightened with tests and a
  `demos/vlist-pin` playground.

### Bug fixes

- **Linux and Windows: background `RequestNextFrame` now wakes a settled
  window.** On Wayland (and the same class of bug on X11/Win32), once a frame
  settled the loop only redrew on input, so apps like process_monitor stopped
  updating until the mouse moved. Idle loops now honor `FrameRequested()` the
  way the macOS display link already did.
- **System fonts initialize on package import.** `InitFontSubsystem` runs from
  `init()`, so font enumeration and headless/render paths work even when a
  backend never called it explicitly. Backends no longer need to call it at
  `Run` time.

### Misc

- Early **behavioral tests** for a few sticky UI paths (text input, virtual-list
  scrolling, streaming log pin). Not unit tests and not full end-to-end app
  runs: they exercise how widget state evolves over successive frames in
  response to user input.
- README rewrite (motivation, features, getting started).
- Example READMEs refreshed; haystack gains match highlighting.

## v0.5.0 — 2026-07-10

This release replaces Shirei's rendering foundation. The previous release
(v0.0.3-alpha) leaned on Gio as a stopgap backend, and the cross-platform
story was rough. Shirei now renders entirely in Go and ships its own platform
backends: the same UI looks identical on every platform, and an idle window
costs almost nothing.

### Rendering and platforms

- Own platform backends for macOS, Windows, and Linux (X11 and Wayland). Gio
  is no longer a dependency.
- Cross-compiling from macOS to Linux and Windows now produces working
  binaries — the cross-platform story is real, not aspirational.
- The entire UI is rendered in software, in Go. The platform layer only opens
  the window, routes input events, and hands Shirei a buffer to draw into. As a
  result the UI is pixel-for-pixel identical across platforms.

### Performance and resource use

- Near-zero CPU when idle: when nothing changes, Shirei does no work. (The old
  Gio backend consumed noticeable CPU even at rest.)
- The renderer blits directly into the OS-managed buffer, avoiding an extra
  copy on the way to the screen.
- The rendering pipeline was reworked at the architectural level to avoid
  repeating work it has already done from one frame to the next.

### Text input and IME

- Text editing is now mature: all cursor movements and the keyboard shortcuts
  you'd expect are supported. Because the editor depends on no OS text
  facility, its behavior is identical on every platform by default.
- IME (composition input) support landed for macOS and Windows. IME requires
  backend cooperation and is not yet implemented for the X11 and Wayland
  backends.
- Multi-line editing, with no separate widget: the same text field is single-
  or multi-line by configuration. A single-line field caps to one line with
  wrapping off; a multi-line field wraps with no line cap; intermediate line
  caps also work, with wrapping on or off.

### Container identity and messaging

- The system that matches containers from frame to frame — so they retain their
  state, including the React-like local state you can hook onto them — was
  reworked. Identity now derives from a parallel position tree, scoped by
  container type, so temporarily inserting a different kind of container between
  siblings no longer steals their identity.
- Fixed a subtle bug where an identity could change on its own when the value
  behind a user-supplied id was copied, changing the underlying bytes.
- User-supplied identifiers are now **keys**, not ids: a key no longer has to be
  globally unique. It simply lets a container move within its parent and be
  addressed from your code.
- New messaging channel between your code and widgets, addressed by a
  `{widget, key, command}` tuple carrying arbitrary data. Widgets consume
  messages sent to them the same way. This is what lets you, for example, save
  and restore a virtual list's scroll position — used by the find-in-files
  example to remember each search tab's scroll offset.

### Correct first-frame sizing

- Resolved a long-standing immediate-mode quirk: on a container's first frame
  its size isn't known yet, so a child that sizes itself relative to its parent
  received wrong information. The frame cycle now detects this and re-runs the
  UI builder — without presenting the result — so that on the second run sizes
  have resolved and children size themselves correctly, with no visible flash.
- Related "scroll to" glitches on the virtual list view (flashing, jumping) are
  resolved, building on the multi-pass logic above plus several subtler fixes.

### Widgets and theming

- The built-in widgets were restyled: lighter and more colorful, away from the
  previous gray, bulky look.
- Many built-in widgets now accept an accent color to retheme them.
- Several important widgets were promoted out of the examples and into the
  widgets package.

### Example programs

- A set of example desktop programs that demonstrate building genuinely useful
  tools with Shirei, along with effective techniques. They compile quickly,
  produce small binaries, and cross-compile to every supported platform.
  Highlights:
  - a recursive disk-usage tool that computes sizes across an entire tree
    quickly;
  - a find-in-files search that returns matches quickly without depending on
    ripgrep;
  - see_pprof, which renders a flame graph using Shirei's own drawing
    primitives and stays smooth while doing it.

### Audio

- A basic audio-output interface, driven mainly by the piano example.

### API changes (upgrading from v0.0.3)

The public surface was cleaned up, documented with godoc comments, and made
more self-explanatory. The most visible renames:

- `Layout` / `LayoutId` → `Container` / `ContainerWithKey`; `Element` /
  `ElementId` → `Element` / `ElementWithKey`.
- The attribute struct `Attrs` → `AttrSet` (and its terse fields were given
  full names, e.g. `Sz` → `FontSize`, `Clr` → `TextColor`, `BG` → `Background`);
  `TextAttrs` → `TextAttrSet`.
- The attribute builders moved into the core package as `Attrs()`,
  `AttrsWith()`, `TextAttrs()`, `TextAttrsWith()`.
- Container identifiers are now keys (see *Container identity and messaging*),
  and the opaque frame-to-frame handle is `ContainerId`.
- Popups are drained automatically by the frame loop; applications no longer
  call a popups host.

### Still in progress

- IME for the X11 and Wayland backends.

## v0.0.3-alpha20260215 — 2026-02-15

- Added a Z-index for controlling container draw order.
- Added a disk-usage example utility.

## v0.0.2-alpha20251104 — 2025-11-04

- Added shadows, scrollbars, a virtual list view, and a large-text view.

## v0.0.1-alpha20250930 — 2025-09-30

The first public release — the foundation of the framework.

- Immediate-mode layout engine: flexbox-style containers with main- and
  cross-axis alignment, growth and expansion, wrapping, scrolling, and clipping,
  rendered through a Gio backend.
- HSLA color model (CSS-style ranges) paired with an animation system — animated
  sizes, positions, and cascading properties — chosen so animating between
  colors behaves sensibly.
- Text: shaping, bidirectional (RTL) text, line breaking, and wrapping, with lazy
  font loading, system fonts, and font-collection support.
- Text input: a text field with cursor movement, selection, and cut/copy/paste,
  plus password and directory-picker variants, tab focus cycling, and autofocus.
- Widgets: buttons, checkboxes, toggle switches, context and action menus, popup
  panels, and reusable drag-and-drop.
- Styling: borders, gradients, transparency, and a concise attribute-builder API.
