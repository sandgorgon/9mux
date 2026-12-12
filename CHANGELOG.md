# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project intends to follow [Semantic Versioning](https://semver.org/)
once a first tagged release is cut.

## [Unreleased]

### Breaking

- `+` and `-` now only change a pane's height. To change the width of
  side-by-side panes, use the new `>` and `<` instead. For a pane in a
  side-by-side row, `+` and `-` now resize the whole row.

### Added

- `>` and `<` in CMD mode make a pane wider and narrower. In a stack,
  they resize the whole column the stack sits in, which no key could do
  from a stacked pane before.

## [0.6.4] - 2026-12-11

### Changed

- Upgraded tui to v0.20.0. Its new way for an app to own every color is
  opt-in, and 9mux doesn't use it: panes show their programs in your
  terminal's own colors, as before.

## [0.6.3] - 2026-12-11

### Changed

- `9mux -version` reports the module version for a `go install` build
  instead of `dev`.
- Upgraded 9p to v0.12.3 and tui to v0.19.1, documentation releases:
  nothing changes in how 9mux behaves.
- Added CONTRIBUTING.md, and the README describes the rest of the 9
  family.

## [0.6.2] - 2026-12-11

### Changed

- Upgraded 9p from v0.9.1 to v0.12.2. The browse pane speaks plain
  9P2000, which those releases leave unchanged, so nothing changes in
  how 9mux behaves.

## [0.6.1] - 2026-12-05

### Changed

- Upgraded tui to v0.19.0, which adds an undoable app-made edit to
  `TextArea`. 9mux doesn't use it, so nothing changes in how 9mux
  behaves.

## [0.6.0] - 2026-12-05

### Added

- 9mux sets your terminal's window title to follow the focused pane:
  `9mux: ` then the pane's name as its title bar shows it, for example
  `9mux: kyu: 9sh: %make "test"`, or just `9mux` while the control strip
  has focus. The previous title comes back when 9mux exits. See the
  [guide](docs/GUIDE.md#the-screen).

### Changed

- Upgrades tui to v0.18.0, whose `WindowTitler` writes the title after
  each redraw, so it never shows a stale title or flickers on a focus
  change.

## [0.5.1] - 2026-12-04

### Changed

- Upgrades tui to v0.17.0, which lets an app set the terminal's window
  title. 9mux doesn't set one, so nothing changes in 9mux itself; this
  keeps it on the same tui as 9sh and 9ed. With 9sh v0.22.0, a 9sh
  pane's title bar now follows 9sh's own title: `9sh` while idle,
  `9sh: <command>` while something runs.

## [0.5.0] - 2026-12-04

### Added

- Pane labels. `l` on a title bar lets you name the pane, for example
  `build`, shown as `shell: build`. A label replaces the title the
  program sets. `Enter` saves, `Esc` cancels, and saving an empty label
  removes it. While you type, letters are text rather than commands.
  Labels last until the pane closes.

## [0.4.0] - 2026-12-04

### Added

- A pane's title bar shows the window title its program sets, after the
  preset's name: for example `shell: me@box: ~/src`, kept current as you
  `cd`, or an editor's file name. Similar panes can now be told apart,
  even when minimized. Long titles are shortened in the middle.

### Changed

- Rewrote the documentation for people learning 9mux. The README now
  covers installing (prebuilt binaries or `go install`) and a
  five-minute tour. New pages: a user guide (`docs/GUIDE.md`), a page
  for the 9P-browsing pane (`docs/BROWSING.md`) and an FAQ
  (`docs/FAQ.md`). `docs/CONFIGURATION.md` now lists the config
  format's limits and has recipes. `docs/NUANCES.md` is gone: its
  user-facing parts moved to `docs/BROWSING.md` and its internals to
  `docs/DESIGN.md`.
- The built-in help screen now lists the `help` button, `=` as another
  way to grow a pane, `Shift+Tab` for leaving a browsing pane,
  scrollback, and what an `(exited)` pane means.
- Release archives now include `docs/` and `CHANGELOG.md`, so the
  README's links work in a downloaded copy.
- The docs now explain how 9mux and 9sh cover what tmux's detach is
  used for: work on a remote host runs in that host's 9sh and survives
  quitting 9mux. They also explain how to browse a remote host's jobs
  through your local 9sh, and that `browse tcp:` can't connect to a
  remote `9sh -listen` directly, since that only accepts mutual TLS.

### Removed

- The `theme` button on the control strip. Since 0.3.0 the control
  strip and title bars use fixed colours, so switching between light
  and dark only changed the help box's border and the scrollback tag,
  which made the button look like it did nothing. 9mux still picks
  those two from your terminal's background at startup.

### Fixed

- Copying from a program inside a pane now reaches your clipboard. 9sh's
  `Ctrl+C`/`Alt+C`, and anything else that copies through the terminal
  (OSC 52: `vim` and `tmux` clipboard setups, ssh), did nothing inside
  9mux, because the copy never got past 9mux's terminal emulator. 9mux
  now passes it on to your terminal. Programs can only write the
  clipboard this way, never read it. This comes from upgrading tui to
  v0.16.0.
- Clicking a stacked pane's title bar no longer minimizes it. A click
  on the title bar now only focuses it (CMD mode). To minimize or
  restore, click the `▾`/`▸` arrow or press `Enter`. `Space` no longer
  minimizes a pane.
- Minimizing a pane on its own, or the last open pane in a stack, used
  to leave the freed space blank. It's now refused, and closing the
  open pane of a stack whose other panes are all minimized opens the
  last of them again.
- `Tab` from a minimized pane's title bar used to put focus into its
  hidden content, so typing went to a program you couldn't see. Focus
  reaching a minimized pane's content now restores it.
- Title-bar hints now include `Enter` on panes that can be minimized,
  and only those panes show the `▾` arrow.
- The README said `?` opens the help screen. It doesn't: help opens from
  the `help` button on the control strip.

## [0.3.2] - 2026-12-03

### Changed

- Upgrades tui to v0.15.0, which adds tab stops to its text area. 9mux
  doesn't use that widget, so nothing changes in 9mux itself; this keeps
  it on the same tui as 9ed and 9sh.

## [0.3.1] - 2026-12-03

### Fixed

- A pane that grows (zoom, closing a neighbour, `+`, a larger window) now
  scrolls its output down to its new bottom row. Before, a shell kept
  scrolling inside the pane's old height, leaving blank rows below. This
  comes from upgrading tui to v0.14.2, whose terminal resets its scroll
  region to the full screen on a resize.

## [0.3.0] - 2026-12-03

### Changed

- Panes no longer have a frame: each pane is its title bar over its
  content, which gains 2 columns and a row. Side-by-side panes are kept
  apart by a thin grey divider; stacked panes by their title bars. The
  title bar still shows focus (blue with the content focused, purple in
  CMD mode, with the `●`/`▶` marker), and a zoomed pane shows only its
  title bar over its content.
- The control strip and title bars draw bold white text, which was the
  terminal's default text colour before and hard to read on many
  terminals. Their backgrounds are deeper shades of the same colours so
  white text stays readable, and they no longer change with the
  light/dark theme toggle.

## [0.2.9] - 2026-12-01

### Fixed

- Colors now work under WSL in Windows Terminal. Before, the terminal
  dropped every color change 9mux sent, so focus highlights stayed in
  panes focus had left, and resizing the window repainted only part of
  the screen. This comes from upgrading tui to v0.14.1, which writes
  colors in the form ConPTY understands (`48;2;r;g;b` instead of
  `48:2:r:g:b`).

## [0.2.8] - 2026-12-01

### Fixed

- Closing every pane inside a split (for example both halves after
  pressing `d` or `r`) no longer leaves a blank area behind. The
  remaining panes now grow to fill the space.

## [0.2.7] - 2026-12-01

### Fixed

- Closing a pane with `x` now shows the focus right away. Focus lands on
  the title bar of the pane that took its place (or the previous pane's,
  if the last one closed), with its `▶` marker and `CMD` tag. Before, no
  pane looked focused until the next key, and closing the last pane left
  focus in the previous pane's content instead of on a title bar.

## [0.2.6] - 2026-11-29

### Fixed

- Keys sent as multi-byte escape sequences (arrows, Home/End, function
  keys) no longer risk arriving as `Esc` plus stray characters when the
  terminal splits a sequence across two reads, which is common behind
  Windows ConPTY (WSL under Windows Terminal). On a title bar that could
  turn an arrow key into "go back" and type `[A` into the shell. Terminal
  capability probing at startup, which this also affected, now works too.
  Both come from upgrading tui to v0.14.0, which reads input from a
  reopened `/dev/tty` that supports read deadlines.

## [0.2.5] - 2026-11-15

### Changed

- It's now clear whether a pane's content or its title bar has focus.
  With the title bar focused (CMD mode), the title shows a `▶` marker, a
  `CMD` tag, the command keys and `Esc back`. With the content focused, it
  shows a `●` marker and only the way into CMD mode (`Ctrl+\ commands`,
  or `Shift+Tab commands` in a browsing pane), and the pane's frame is
  lit in the focus colour. The command keys are no longer listed while
  your typing goes to the program, and unfocused panes show no hints.

## [0.2.4] - 2026-10-09

### Changed

- A zoomed pane now hides the control strip, leaving just its own
  (shortened) title bar over the terminal. Every title-bar key still
  works; `a` un-zooms and jumps to the control strip.

## [0.2.3] - 2026-09-22

### Changed

- A focused pane's title bar now shows a `●` marker (right before its
  `[N]` label) alongside the existing focus colour, not instead of it —
  a colour-independent cue for readers who can't rely on colour alone
  to tell a focused pane's title apart from an unfocused one.

## [0.2.2] - 2026-09-20

### Changed

- Focus in 9mux's own chrome is now shown with a solid background color
  instead of reverse video (SGR 7): a focused control-strip button
  swaps to the theme's Accent (teal), and a title bar that has focus
  itself uses Secondary (purple), beside the grey (idle) and blue (focus
  is in the pane) it already used. ConPTY, the pty layer under WSL2 and
  Windows Terminal, computes reverse video in real time instead of
  tracking it as an attribute, so a partial redraw that only toggles it,
  which is what Tab does, can leave stale swapped colors on screen.
  VTE-based terminals aren't affected. Secondary rather than Accent for
  the title bar because teal sits too close to the focus blue to tell
  "typing in the shell" from "on the title bar". An exited pane keeps
  its error color. A test now guards that the chrome never uses reverse
  video in any focus state.

## [0.2.1] - 2026-09-20

### Changed

- A pane's title bar is drawn in reverse video while it has keyboard
  focus itself. It previously looked the same as when focus was in the
  pane's content, but the two route keys differently: on the title bar
  letters are commands (`x` closes the pane, `d`/`r` split, `n`/`p`/`1`-`9`
  navigate), in the content they go to the hosted process.
- Pane navigation now moves focus synchronously (via tui's new
  `FocusRequester`, tui v0.11.0) instead of through a `tui.SetFocusCmd`.
  Keys that arrive in the same burst as `Ctrl+\` or a navigation key —
  pasted text, type-ahead, a key macro — used to be routed before the
  focus change landed, so they reached the title bar the user was
  leaving, where letters are commands (`x` closes the pane, `d`/`r`
  split). Found driving 9mux through a real pty: with no gap between
  keys, 11 of 12 `Ctrl+\ n <text>` rounds were garbled and a stray
  pane was split off; with the fix, 0 of 12.
- Bump `sandgorgon/tui` from v0.10.0 to v0.11.0: adds the optional
  `FocusRequester` interface the synchronous focus moves above use.

## [0.2.0] - 2026-09-20

### Changed

- Moving focus between panes is now `Ctrl+\` then a navigation key,
  and lands directly in the target pane's content. `Ctrl+\` (a
  Terminal pane's release key) moves focus to that pane's own title
  bar instead of the next pane's; there, `n`/`p` (or the arrow keys)
  step to the next/previous pane, `1`-`9` pick pane N, `a` picks the
  control strip, and `Esc`/`Ctrl+\`/`Tab` go back into the pane. A
  minimized target pane is restored, and a zoom follows focus.
- Bump `sandgorgon/tui` from v0.9.0 to v0.10.0: a `RawKeyClaimer`'s
  release key is now reported to `Update` as `tui.ReleaseMsg`, which
  the navigation above is built on. (v0.9.0 added `OnSelectionChange`
  to `TextInput`/`TextArea`; no API change 9mux uses, no behavior
  change here.)
- Title bars are labelled `[N]` instead of `[F<N>]`.

### Removed

- **Breaking:** `F1`-`F9` no longer jump focus to pane N. Terminal
  emulators keep function keys for themselves (xfce4-terminal never
  forwards `F1`), and because a keypress reaches both 9mux and the
  focused pane, programs like `htop`, `mc` and `vim` that use F-keys
  both acted on the key and had focus jump away. Use `Ctrl+\` then `1`-`9`.

## [0.1.7] - 2026-09-11

### Changed

- Bump `sandgorgon/tui` from v0.8.0 to v0.8.1: gives `Theme.Info` its
  own distinct indigo/blue-violet instead of duplicating `Accent`'s
  RGB value. No API change; 9mux does not reference `Theme.Info`, so
  no behavior change here either.
- Restructured README around actual usage instead of design rationale:
  added a quick-start, a full keybindings table (previously only
  discoverable by running 9mux and pressing `?`), and a concrete
  walkthrough for setting up a 9P-browsing pane (fixed-socket and
  companion-preset cases). Moved preset/config syntax to
  `docs/CONFIGURATION.md`, job/session-table detection rules and
  known caveats to `docs/NUANCES.md`, and design notes/lineage/
  rejected-alternatives to `docs/DESIGN.md`. No behavior change.

## [0.1.6] - 2026-09-10

### Changed

- Bump `sandgorgon/tui` from v0.6.2 to v0.7.0: adds `style.Theme.Chrome`
  and `Theme.ChromeText()` (a contrast-guaranteed style for text
  painted on a `BorderStyle()`-tinted chrome panel) and retunes
  `Border`'s RGB slightly in both the dark and light default themes.
  No API breakage for 9mux — `barStyle` already sidesteps the
  Muted-on-Border contrast problem `ChromeText` exists to fix by
  leaving title-bar text at the terminal's own default foreground
  rather than an explicit theme color, so there's nothing here to
  adopt. Confirmed no other file in the module changed.
- Bump `sandgorgon/tui` from v0.7.0 to v0.8.0: `widget.Terminal` gains
  scrollback viewing — a filed-upstream fix for
  [sandgorgon/tui#38](https://github.com/sandgorgon/tui/issues/38),
  which pointed out that `vt.Screen`'s scrollback (up to 10,000
  primary-screen lines) was collected but had no consumer. Every pane
  can now scroll its history via mouse wheel or PageUp/PageDown
  (skipped on the alt screen, so vim/htop/less keep managing their own
  scrolling), with a "[scrollback N/M]" indicator while scrolled back
  and a snap back to live on new output or the next forwarded
  keystroke — no 9mux-side wiring needed for the behavior itself.
  Passed `m.theme` into the pane `Terminal`'s new `Theme` option
  (mux/model.go) so that indicator renders in 9mux's own chrome colors
  via `Theme.ChromeText()` instead of the zero-value fallback.

## [0.1.5] - 2026-09-10

### Added

- Browse companions: a command preset can declare a paired 9P address
  via a `<name>.browse = unix:<path>`/`tcp:<host:port>` line right
  after it, using the same `{id}`/`$MUX_PID` spawn-time tokens as its
  own argv. Both resolve together against that pane's own id, so the
  companion address always matches the socket that pane's process
  actually bound — e.g. `kyu = 9sh --listen-unix
  /tmp/9sh-$MUX_PID-{id}.sock` paired with `kyu.browse =
  unix:/tmp/9sh-$MUX_PID-{id}.sock`. That pane's title bar gets a new
  `b` action (shown in its hint only when a companion is set), which
  starts the same two-step flow as `d`/`r`: `b` then `d`/`r` for
  direction (anything else cancels) splits off a browsing pane pointed
  at it — no hand-synced second `browse` preset, no copying pid/id by
  hand.

## [0.1.4] - 2026-09-10

### Added

- Two spawn-time tokens in a preset's argv: `{id}` (the new pane's own
  id) and `$MUX_PID` (this 9mux process's pid), resolved by plain
  string substitution once a pane is actually created — not at
  config-load time like `$SHELL`. Lets a preset such as `kyu = 9sh
  --listen-unix /tmp/9sh-$MUX_PID-{id}.sock` give every pane its own
  9P namespace, unique both within one 9mux instance and across
  multiple concurrently running ones, with no wrapper script needed.

## [0.1.3] - 2026-09-09

### Changed

- Bump `sandgorgon/9p` from v0.7.1 to v0.9.1, and drop the stale
  `// indirect` marker on it in `go.mod` (`mux/browse.go` has always
  imported it directly). No API breakage — both intervening releases
  are additive/opt-in (`client.File.Rename`/`Remove`; optional
  9P2000.u symlink support via `client.WithUnixExtensions()`, which
  9mux doesn't call, so wire behavior toward any server is unchanged).
  Worth taking regardless: v0.8.0 fixed a real path-confinement gap in
  `examples/dirfs` (a symlink at an intermediate path component could
  escape the exported root at syscall time) — 9sh's own `/local`/
  `/env`/`/config`/`/session` namespace binds that 9mux's browsing
  pane points at go through that exact backend. Matches 9sh's own
  bump to v0.9.1 in v0.4.25.
- `sandgorgon/tui` checked against upstream — already at the latest
  tag (`v0.6.2`, matching go.mod); no bump needed.

## [0.1.2] - 2026-09-09

### Changed

- Bump `sandgorgon/tui` to v0.6.2: retunes the Default theme's
  Muted/Border/Success/Warning/Error colors for WCAG contrast,
  colorblind separability, and distinct ANSI-16 fallback slots.

## [0.1.1] - 2026-09-08

### Added

- Session-history table: a directory of 9sh's day-sharded
  `YYYY-MM-DD.nrl` history-log files (as bound at `/session`) renders
  as an aggregated, newest-first table instead of a raw file listing —
  the same structural detection the job table already used, extended
  to a third shape.

## [0.1.0] - 2026-09-07

### Added

- Generic split-tree multiplexer: split/resize/minimize/zoom/close,
  F1-F9 focus-jump, a configurable control strip, real pty hosting via
  `widget.Terminal`, extracted and generalized from 9sh's own `pane`
  package (see README's "Lineage").
- Config-driven command presets (`~/.config/9mux/config`, `name =
  argv...`), with `$SHELL` expansion and a zero-config default.
- The 9P-browsing pane: a native (non-pty) pane kind that points a
  `github.com/sandgorgon/9p` client connection at a 9P root (typically
  a running 9sh's `-listen-unix` socket), rendering a plain directory
  listing or, when a directory's shape matches 9sh's job-control
  protocol, a job table.
- Browsing presets (`name = browse unix:<path>` / `name = browse
  tcp:<host:port>`) alongside command presets.
- Job table: `k` writes a kill command to the selected job's `ctl`
  file, and every non-terminal job gets a wait-driven auto-refresh (no
  polling) that re-lists the table the instant that job finishes.
