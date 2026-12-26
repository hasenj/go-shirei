# Shirei

[![Go Reference](https://pkg.go.dev/badge/go.hasen.dev/shirei.svg)](https://pkg.go.dev/go.hasen.dev/shirei)
[![Release](https://img.shields.io/github/v/release/hasenj/go-shirei?color=28459e)](https://github.com/hasenj/go-shirei/releases)
[![Test](https://github.com/hasenj/go-shirei/actions/workflows/test.yml/badge.svg)](https://github.com/hasenj/go-shirei/actions/workflows/test.yml)
[![codecov](https://codecov.io/gh/hasenj/go-shirei/graph/badge.svg)](https://app.codecov.io/gh/hasenj/go-shirei)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: zlib](https://img.shields.io/badge/license-zlib-green.svg)](COPYING)
![Platforms](https://img.shields.io/badge/platforms-macOS%20%C2%B7%20Windows%20%C2%B7%20Linux%20%C2%B7%20iOS%20%C2%B7%20Android%20%C2%B7%20Web-555)

**Shirei** (`go.hasen.dev/shirei`) is a cross-platform immediate-mode GUI
framework written in pure Go with **independent native GPU backends** — Metal
(macOS/iOS), D3D11 (Windows), GLES (Wayland/Android), and WebGL2 (Web), with
automatic software renderer fallback.

It produces **~10 MB native binaries**, supports **zero-CGo desktop
cross-compilation**, and ships with built-in **headless PNG snapshot rendering
and loopback-UDP UI automation** so both humans and AI coding agents can build
and verify native UIs quickly.

* Build the UI in pure Go, instead of HTML and JavaScript
* Describe the UI as a function of state, instead of creating and maintaining widget objects
* Arrange a uniform container tree with rows, columns, wrapping, grids, and content-based sizing
* Custom components retain internal state that callers do not have to manage

Suitable for desktop, mobile, and web applications — from personal utilities and
translucent desktop overlays to rich data browsers, media tools, and editors. If
you reach for TUI frameworks to avoid Electron, give Shirei a try.

※ "Shirei" comes from the Japanese pronunciation of "Simple Layout":
シンプル・レイアウト → シレイ

## Real Apps Built with Shirei

Several full applications live in [`examples/`](examples/) (desktop screenshots
compare light mode on the left with dark mode on the right):

<table>
  <tr>
    <td width="50%" valign="top">
      <a href="examples/git_history"><strong>Git History</strong></a> — commit log and stacked unified diffs with fast search<br>
      <a href="examples/git_history"><img src="examples/git_history/git_history.webp" alt="Git History commit list and unified diff split diagonally between light and dark modes"></a>
    </td>
    <td width="50%" valign="top">
      <a href="examples/haystack"><strong>Haystack</strong></a> — fast find-in-files with tabbed editing and saving<br>
      <a href="examples/haystack"><img src="examples/haystack/haystack.webp" alt="Haystack search results split diagonally between light and dark modes"></a>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <a href="examples/process_monitor"><strong>Process Monitor</strong></a> — cross-platform CPU/RAM monitor with history charts<br>
      <a href="examples/process_monitor"><img src="examples/process_monitor/process_monitor.webp" alt="Process Monitor table and history charts split diagonally between light and dark modes"></a>
    </td>
    <td width="50%" valign="top">
      <a href="examples/piano"><strong>Piano</strong></a> — playable multi-touch synth keyboard for desktop and mobile<br>
      <a href="examples/piano"><img src="examples/piano/piano.webp" alt="Piano keyboard and voice controls"></a>
    </td>
  </tr>
</table>

Run any example with `go run .` from its directory, or explore stock widgets,
layout, tables, popups, text editing, and vector drawing together in
[`demos/workbench`](demos/workbench).

### Immediate-Mode Go Syntax

Mutable Go data plugs straight into widgets, and interactions return booleans
directly — no retained widget tree or callback registration:

<img src="snippet-form.png" height="200" alt="Profile form with name and email fields and a Save button">

```go
func ProfileForm(profile *Profile) {
    Container(Attrs(Expand, Pad(18), Gap(8)), func() {
        Label("Profile", FontSize(22),
            FontWeight(WeightBold))

        Label("Name")
        TextInput(&profile.Name)

        Label("Email")
        TextInput(&profile.Email)

        Container(Attrs(Row, CrossMid, Gap(10)), func() {
            if Button(IcoCheck, "Save") {
                profile.Saved = true
            }
            if profile.Saved {
                Label("All changes saved",
                    FontSize(12),
                    TextColor(145, 55, 34, 1))
            }
        })
    })
}
```

## Building with AI Coding Agents

Shirei is built for fast, closed-loop iteration with AI coding agents (Claude
Code, Codex, Gemini/Antigravity, Cursor, and others) using first-party docs:

* **Agent Manual:** [judi.systems/shirei/agents.md](https://judi.systems/shirei/agents.md) — architecture overview, minimal app, mental model, and 21 focused topic guides (machine index at [judi.systems/shirei/llms.txt](https://judi.systems/shirei/llms.txt))
* **First-Party Agent Skill:** [`skills/shirei/SKILL.md`](skills/shirei/SKILL.md) (also mirrored at [judi.systems/shirei/SKILL.md](https://judi.systems/shirei/SKILL.md))
* **Personal Software Showcase:** [judi.systems/shirei/personal-software/](https://judi.systems/shirei/personal-software/) — one-prompt native desktop, overlay, and mobile utilities built from the manual

Starter prompt:

```text
I would like to build a GUI tool in Go using the Shirei framework.
Read the manual at https://judi.systems/shirei/agents.md before writing code.

<describe what you want to build>
```

**Closed-loop agent verification without stealing focus:**

* **Headless visual snapshots (`RenderToPNG`):** Render any settled frame in
  light and dark modes to a deterministic 2× retina PNG via the software
  renderer — no native window, no GPU, and no focus stealing. Pair with
  `SHIREI_LAYOUT_WARN=1` to flag collapsed containers automatically.
* **Live-window UDP automation (`drive`):** Attach `NextAccessName` /
  `AssignAccess` to controls and call `app.SetupDrive()`. Tests in
  `go.hasen.dev/shirei/drive` launch the app quietly in the background and
  query, click, type, and verify real windows over loopback UDP
  ([docs/drive-tutorial.md](docs/drive-tutorial.md), [docs/drive.md](docs/drive.md)).
* **One-command mobile device loop (`shirei_mobilerun`):** Coding agents can
  build and deploy straight to a connected iPhone or Android device/simulator
  from the terminal without opening Xcode or Android Studio GUIs (host Xcode /
  Android SDK toolchains still required; see
  [`cmd/shirei_mobilerun/README.md`](cmd/shirei_mobilerun/README.md)).

## How Shirei Compares

| Framework | Language / Stack | Typical Binary | Project Disk Footprint | Desktop CGo | UI Paradigm | Built-in Headless / Agent Verification | Notable Tradeoffs |
|---|---|---|---|---|---|---|---|
| **Shirei** | Pure Go + native GPU backends (Metal, D3D11, GLES; WebGL2 secondary) | ~10 MB | Small (Go module cache) | **No** (iOS uses CGo) | Immediate-mode Go + content-based layout | **Yes** (`RenderToPNG` + `RunFrameFn` + UDP `drive`) | Not for wrapping existing web apps; Web/WASM is secondary (not first-class); no built-in embedded web view; mobile requires Xcode / Android SDK; smaller ecosystem |
| **Fyne** | Go + OpenGL/GLES | ~20–30 MB | Small | Yes (OpenGL/GLFW CGo) | Retained-mode widget tree | Software test driver (`test.NewApp`) | CGo complicates desktop cross-compilation; retained widget objects |
| **Gio** | Pure Go + native GPU | ~10–15 MB | Small | Mostly no (Linux X11/Wayland headers) | Immediate-mode (`op`/`layout`) | Headless `gpu`/test ops | Lower-level API; callers retain per-widget state structs (`widget.Clickable`, etc.) |
| **GPUI (Rust)** | Rust + native GPU (Zed) | ~10–25 MB | Heavy (multi-GB `target/`) | Rust toolchain | Hybrid immediate styling + retained `Entity`/`View` | Rust headless test context | Slow Rust cold builds & large `target/` bloat; desktop-first (mobile early/experimental) |
| **Wails** | Go + OS WebView + HTML/JS | ~10–15 MB | Medium (`node_modules`) | Platform-dependent | Web frontend + Go bindings | Browser/Playwright tooling | Depends on system WebView differences; dual Go + JS/TS stack |
| **Tauri** | Rust + OS WebView + HTML/JS | ~5–15 MB | Heavy (multi-GB `target/` + `node_modules`) | Rust toolchain | Web frontend + Rust IPC | WebDriver / Playwright | Slow Rust cold builds & large disk footprint per app; dual Rust + JS/TS stack |
| **Electron** | JS/TS + bundled Chromium + Node | ~100–200 MB | Heavy (`node_modules` + Chromium) | N/A | Web frontend | Playwright / Puppeteer | Large bundles and high RAM usage for small utilities |

## Supported Platforms

* **Windows** (D3D11 GPU compositor, software fallback)
* **macOS** (Metal GPU compositor, software fallback)
* **Linux** (Wayland primary with GLES GPU compositor; X11 secondary with software renderer)
* **iOS** (Metal GPU compositor; requires Xcode + CGo)
* **Android** (GLES GPU compositor; requires Android SDK)
* **Web / WASM** *(secondary — WebGL2 GPU compositor, software fallback; best for interactive demos rather than first-class web apps due to ~10 MB WASM download size, slow initial loading, and no video playback)*

Shirei's primary focus is **native desktop (macOS, Windows, Linux) and mobile (iOS, Android)**.
Cross-compilation works for desktop platforms without CGo, including macOS.
See [`CHANGELOG.md`](CHANGELOG.md) for release notes and upgrade details.

## Motivation

Immediate-mode APIs give the most flexibility for the least code: instead of
creating widget objects, keeping them synchronized with application state, and
wiring callbacks, each frame function describes what the UI should look like
right now from plain Go data.

Shirei combines two ideas:

* Build UI with ordinary Go control flow (`if`, `for`, functions) and read input directly from return values
* Size containers from their contents and distribute space along rows, columns, wraps, and grids

## Capabilities

* **Small, fast native binaries:** ~10 MB typical binary size with low runtime overhead.
* **Content-based [layout](docs/layout-tutorial.md):** flex growing and shrinking,
  wrapping, 2D grids, sticky headers, aspect-ratio constraints, 2D scrolling,
  and an antialiased vector canvas (`DrawCanvas`) shared across software and GPU renderers.
* **Batteries-included widgets:** form controls, tooltips, context menus and submenus,
  dropdown selects, split panes, dialogs, spinners, selectable/rich text,
  virtual lists, resizable/selectable tables, tree views, spin boxes, color and
  date pickers, native mouse cursors, and cross-OS file drag-and-drop. Explore
  them in [`demos/workbench`](demos/workbench).
* **[Document editing](docs/text-editor.md):** `TextDocument` and `TextEditor` provide
  virtualized multiline editing, optional word wrap, built-in Find & Replace,
  selection, undo/redo, line numbers, and IME composition. `editorfile` supplies
  loading, conflict checks, and saving.
* **Native auxiliary windows & desktop overlays:** independent native windows on
  macOS, Windows, Wayland, and X11 ([`demos/popup-windows`](demos/popup-windows),
  [`ext/window`](ext/window)), plus transparent draggable
  [desktop overlays](demos/overlay) and background mode on macOS, Windows, and
  Wayland (with layer-shell v4).
* **International text & typography:** system font discovery, complex text
  shaping and bidirectional layout, East Asian IME, and
  [furigana](docs/furigana.md) ruby annotations preserved through selection,
  copying, and undo.
* **Thread-safe background work:** `Post(fn)` queues UI-thread updates in FIFO
  order from any goroutine and wakes the window; image registry APIs
  (`UseImage`, `UseExternalImage`, `ReleaseImage`, `LookupImage`) are directly
  thread-safe.
* **Independent GPU compositors:** Metal (macOS/iOS), D3D11 (Windows), GLES
  (Wayland/Android), and WebGL2 (Web), with `SHIREI_GPU=0` or init failure
  falling back cleanly to the software renderer (X11 uses software).
* **[Video playback](docs/video.md) & external textures:** `go.hasen.dev/shirei/media`
  and `UseExternalImage` across macOS, iOS, Windows, Linux, and Android,
  composited in the same pass as translucent UI controls (see
  [`examples/video_player`](examples/video_player)).
* **Snapshot & UDP drive testing:** deterministic headless `RenderToPNG` /
  `RenderToImage` snapshots and loopback-UDP interaction automation via
  `NextAccessName` / `AssignAccess` ([docs/drive-tutorial.md](docs/drive-tutorial.md),
  [docs/drive.md](docs/drive.md)).
* **First-party release packaging & signing (`shirei_bundle`):** GUI + CLI tool
  producing Developer ID–signed and `notarytool`-notarizable macOS universal
  `.app`/`.zip` and Mac App Store `.pkg`, signed iOS `.ipa`, keystore-signed
  Android release `.apk`, Linux `.tar.gz` (`.desktop` + icon), and Windows GUI
  `.exe` `.zip` archives ([`cmd/shirei_bundle/README.md`](cmd/shirei_bundle/README.md);
  Google Play AAB and Windows Authenticode signing are outside `shirei_bundle`).

## Limitations

* **Not for wrapping existing web apps:** If you already have an
  HTML/CSS/React/JS web app and want to package it as a desktop or mobile app
  without creating a new codebase, use Wails, Tauri, or Electron instead.
* **Web is not a first-class target:** Although Shirei has a Web (WASM)
  backend, it is secondary (large ~10 MB WASM downloads, slow initial load, no
  video playback). If "cross-platform" requires Web as a first-class production
  target, Shirei is not the right fit — Shirei's strength is native desktop and
  mobile.
* Embedded web views / HTML rendering are not built in.
* Mobile builds require platform toolchains: Xcode for iOS (which uses CGo) and
  the Android SDK for Android.
* Wayland overlays and explicit window positioning require layer-shell v4;
  ordinary windows follow compositor placement, sizing, and focus policies, and
  cross-monitor overlay dragging changes outputs after release (see
  [Wayland window controls](docs/wayland-windows.md)).
* X11 supports auxiliary windows but lacks background main-window restoration
  and always-on-top overlay behavior.
* Screen-reader support on macOS, Linux Wayland, and 64-bit Windows covers
  static text, buttons, toggles, sliders, links, comboboxes, spinbuttons,
  tables/rows (including selection state), trees/treeitems, and grids;
  accessible text-range editing and X11, mobile, and web bridges are not yet
  implemented — see [accessibility](docs/accessibility.md) for scope and testing.
* Video playback (`shirei/media`) and external GPU textures (`UseExternalImage`)
  are not yet supported on Web (WASM); see [docs/video.md](docs/video.md) for
  the platform codec support matrix.

## Getting Started

Copy this into `main.go` in a new folder:

```go
package main

import (
	"fmt"

	app "go.hasen.dev/shirei/app"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

func main() {
	app.SetupWindow("My App", 300, 100)
	app.Run(RootView)
}

var count int

func RootView() {
	Container(Attrs(Viewport, Background(220, 10, 97, 1)), func() {
		Container(Attrs(Row, CrossMid, Pad(20), Gap(10)), func() {
			Label(fmt.Sprintf("Counter: %d", count))
			if Button(IcoPlus, "Increment") {
				count++
			}
		})
	})
}
```

Then run:

```sh
go mod init main
go mod tidy
go run .
```

You should see a window like this:

![Counter window with an Increment button](snippet-increment.png)

## Tools

Install the companion CLIs (puts binaries on `$(go env GOPATH)/bin` — keep that
on your `PATH`):

```sh
go install go.hasen.dev/shirei/cmd/shirei_mobilerun@latest
go install go.hasen.dev/shirei/cmd/shirei_bundle@latest
```

| Command | Role |
|---------|------|
| **`shirei_mobilerun`** | One-command terminal dev builds & installs straight to a connected iPhone / Android device or simulator (no Xcode / Android Studio GUI needed; host toolchains required) |
| **`shirei_bundle`** | GUI + CLI release packaging: signed/notarizable macOS universal `.app`/`.zip` & App Store `.pkg`, signed iOS `.ipa`, keystore-signed Android release `.apk`, Linux `.tar.gz` (`.desktop` + icon), Windows GUI `.exe` `.zip` |

* Dev mobile setup: [docs/android.md](docs/android.md), [docs/ios.md](docs/ios.md)
* Bundle details: [cmd/shirei_bundle/README.md](cmd/shirei_bundle/README.md)
* Mobilerun details: [cmd/shirei_mobilerun/README.md](cmd/shirei_mobilerun/README.md)
* App resources (`Resources/` + `app.ResourcePath`): [docs/resources.md](docs/resources.md)

## Learn

* [Tutorial](docs/tutorial.md)
* [Layout shell (step-by-step)](docs/layout-tutorial.md)
* [Appearance: color schemes, dark mode, and widget styles](docs/appearance-tutorial.md)
* [Document editing and file workflows](docs/text-editor.md)
* [Furigana display and editing](docs/furigana.md)
* [Auxiliary windows](demos/popup-windows) and [desktop overlays](demos/overlay)
* [Wayland window controls and desktop policy](docs/wayland-windows.md)
* [Drive tests (UDP automation)](docs/drive-tutorial.md) and [drive command reference](docs/drive.md)
* [Accessibility for custom widgets](docs/accessibility-tutorial.md)
* [Audio](docs/audio-tutorial.md)
* [Video playback](docs/video.md)
* [App resources](docs/resources.md)
* [Virtual lists and Measure](docs/virtual-list.md)
* [Container identity](docs/identity.md)
* [Drag and drop](docs/drag-drop.md)
* [Running on Android](docs/android.md) (`shirei_mobilerun`)
* [Running on iOS](docs/ios.md) (`shirei_mobilerun`)
* [Mobile extensions / escape hatches](docs/mobile-extensions.md)
* [Release packaging (`shirei_bundle`)](cmd/shirei_bundle/README.md)
* [First-party Agent Skill](skills/shirei/SKILL.md)
