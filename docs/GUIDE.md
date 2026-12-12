# 9mux user guide

This guide covers everything you do with 9mux once it's running. To
install it and take a five-minute tour first, see the
[README](../README.md). For the config file, see
[CONFIGURATION.md](CONFIGURATION.md).

- [The screen](#the-screen)
- [Focus and CMD mode](#focus-and-cmd-mode)
- [Working with panes](#working-with-panes)
- [Key reference](#key-reference)
- [Mouse](#mouse)
- [Copy and paste](#copy-and-paste)
- [When a program exits](#when-a-program-exits)
- [Quitting](#quitting)
- [Colours](#colours)

## The screen

```
 + shell  + top  help   quit                     ← control strip
▶ [1] shell  CMD (x/d/r/z/l/+/-/</>) go:n/p/1-9/a  Esc back   ← title bar
$ ls                                             ← pane content
...
  [2] top                                        ← another pane
  PID USER  %CPU COMMAND
```

**The control strip** is the top row. It has one `+ <name>` button per
preset in your config, then `help` and `quit`.

**Panes** fill the rest of the screen. Each pane is a title bar with
its content underneath. Panes side by side are separated by a thin
grey line. Panes stacked on top of each other are separated by their
title bars.

**A title bar** shows, from left to right:

- a focus marker: `●`, `▶` or nothing (see below);
- the pane's number in brackets, `[1]` to `[9]`, which you use to jump
  to it;
- in a stack of panes, `▾`, or `▸` when the pane is minimized (see
  [Minimizing](#working-with-panes));
- the preset's name, then the pane's label if you've given it one (see
  [Labelling](#working-with-panes)), or else the title the program has
  set, if any. Many shells set it to `user@host: directory` and keep it
  current as you `cd`, and editors set it to the file you're editing,
  so you can tell similar panes apart even when they're minimized. Long
  titles are shortened in the middle;
- tags: `CMD` in CMD mode, `[zoomed]` while zoomed, `(exited)` once
  its program has ended;
- hints for the keys you can press right now.

**Your terminal's window title** follows the focused pane: `9mux:`
then that pane's name as its title bar shows it, for example
`9mux: shell: me@box: ~/src` or `9mux: kyu: 9sh: %make "test"`. While
the control strip has focus it's just `9mux`. When 9mux exits, the
terminal's previous title comes back (on terminals that keep a title
stack, which most xterm-compatible ones do).

## Focus and CMD mode

Exactly one thing on screen has your keyboard at a time. In a pane,
that's either its **content** or its **title bar**, and they handle
keys very differently:

| | Content has focus | Title bar has focus (CMD mode) |
| --- | --- | --- |
| Your keys go to | the program in the pane | 9mux, as commands |
| Marker | `●` | `▶` and a `CMD` tag |
| Title bar colour | blue | purple |
| Hint shown | how to get to CMD mode | the command keys, and `Esc back` |

Panes without focus have no marker and no hints. The markers and the
`CMD` tag mean you never have to rely on telling colours apart.

**To get into CMD mode:**

- from a program pane: press `Ctrl+\`;
- from a 9P-browsing pane: press `Shift+Tab`;
- or click the pane's title bar.

**To get out of CMD mode** and back into the same pane's content:
press `Esc`, `Ctrl+\` or `Tab`, or click the content.

`Ctrl+\` is 9mux's only reserved key while you're typing in a pane.
Everything else, `Tab` included, reaches your program, so shell
completion works as normal. Programs that use `Ctrl+\` themselves
won't receive it inside 9mux. See the [FAQ](FAQ.md#ctrl-is-taken-by-my-program).

## Working with panes

All of these start in CMD mode on a pane's title bar.

**Splitting.** `d` splits the pane downward and `r` splits it to the
right. The title bar then lists your presets by number, for example
`split: 1=shell 2=top (else cancel)`. Press a digit to choose one, or
any other key to cancel. The new pane opens next to the old one, and
you stay in CMD mode on the old one. Press `n` to move into the new
pane.

The `+ <name>` buttons on the control strip also add a pane. They
always split the last pane on screen, alternating between right and
down, so repeated clicks build a grid.

**Moving between panes.** `n` goes to the next pane and `p` to the
previous one, wrapping around at the ends. The arrow keys do the same
(`Right`/`Down` for next, `Left`/`Up` for previous). A digit `1`-`9`
goes to the pane with that number. All of these land you in the
target pane's content, ready to type. `a` goes to the control strip
instead.

**Resizing.** `+` (or `=`, so you don't need Shift) makes the pane
taller and `-` makes it shorter. `>` makes it wider and `<` narrower.
The space comes from, or goes to, the panes next to it in that
direction, so a key does nothing when there are none: two stacked
panes that fill the screen can't get wider.

When the pane is part of a larger group, the whole group resizes. For
example, with one pane on the left and a stack of two on the right, `>`
on either stacked pane widens the whole right-hand column.

Shrinking stops at a minimum size. To get a pane out of the way
completely, minimize or close it.

**Minimizing.** In a stack of panes (split with `d`), press `Enter` on
a title bar, or click its `▾` arrow, to collapse that pane down to just
its title bar. The arrow turns to `▸`. Do it again to restore it.
Jumping to a minimized pane, or moving into its content with `Tab`,
also restores it.

A few rules keep the screen from going blank. Panes side by side can't
be minimized, and neither can a pane on its own. A stack always keeps
at least one pane open, so the last open pane in a stack won't
minimize. If you close the open pane and only minimized ones are left,
the last of them opens again. Only panes that can be minimized show
the arrow, and `Enter` in their title bar hints.

**Zooming.** `z` makes the pane fill the whole screen, hiding the
others and the control strip. `z` again puts everything back. While
zoomed, jumping to another pane moves the zoom to that pane, and `a`
un-zooms and goes to the control strip.

**Closing.** `x` closes the pane and ends its program. Focus moves to
the title bar of the pane that takes its place. Closing the last pane
quits 9mux.

**Labelling.** `l` gives the pane a name of your own, shown after the
preset's name, for example `shell: build`. It replaces the title the
program sets. Type the label, then press `Enter` to save it or `Esc` to
cancel. While you're typing, letters are text, not commands, and
pasting works. Labels can be up to 32 characters. To remove a label,
press `l`, delete the text and press `Enter`. Moving focus away from
the title bar while typing (with `Tab` or a click) cancels the edit.
Labels last until you close the pane or quit 9mux.

**Browsing a pane's own 9P server.** If a pane's preset has a
companion browse address (see
[CONFIGURATION.md](CONFIGURATION.md#companion-browse-presets)), its
title bar also offers `b`. Press `b`, then `d` or `r` for the
direction, to open a 9P-browsing pane connected to that pane's own
server. The [browsing guide](BROWSING.md) explains the rest.

**Scrolling back.** In a program pane, the mouse wheel and
`PgUp`/`PgDown` scroll back through earlier output, with a
`[scrollback N/M]` indicator while you're scrolled up. This works
while the program is at a normal prompt. Full-screen programs such as
`vim` or `htop`, and programs that use the mouse themselves, receive
those keys and wheel events instead.

## Key reference

The same list is in 9mux itself: click `help` on the control strip.

### Control strip

Reach it with `a` from any title bar. `Tab` and `Shift+Tab` move
between buttons; `Enter` or `Space` presses one.

| Button | Action |
| --- | --- |
| `+ <name>` | Add a pane running that preset |
| `help` | Show the key reference. `Esc`, `?`, `q` or a click outside closes it; `PgUp`/`PgDown` and the wheel scroll it |
| `quit` | Quit 9mux |

### Title bar (CMD mode)

| Key | Action |
| --- | --- |
| `x` | Close this pane |
| `d` | Split down, then a digit picks the preset (any other key cancels) |
| `r` | Split right, then a digit picks the preset |
| `b` | Only on presets with a companion browse address: then `d` or `r` opens a browsing pane on this pane's 9P server |
| `z` | Zoom or un-zoom |
| `l` | Label this pane: type, then `Enter` to save or `Esc` to cancel |
| `+` or `=` | Make this pane taller |
| `-` | Make this pane shorter, down to a minimum size |
| `>` | Make this pane (or the column it's in) wider |
| `<` | Make this pane (or the column it's in) narrower, down to a minimum size |
| `Enter`, or click the `▾`/`▸` arrow | Minimize or restore (stacked panes only) |
| `n`, `Right`, `Down` | Next pane |
| `p`, `Left`, `Up` | Previous pane |
| `1`-`9` | Pane with that number |
| `a` | Control strip |
| `Esc`, `Ctrl+\`, `Tab` | Back into this pane's content |

### Inside a program pane

| Key | Action |
| --- | --- |
| `Ctrl+\` | Go to this pane's title bar (CMD mode) |
| wheel, `PgUp`/`PgDown` | Scroll back through output (when the program isn't full-screen) |
| everything else | Sent to the program |

### Inside a 9P-browsing pane

| Key | Action |
| --- | --- |
| `Up`/`Down` or click | Move the cursor |
| `Enter` | Open a directory, or preview a file |
| `Backspace` | Go up a directory |
| `r` | Reload the listing |
| `k` | In a job table: kill the selected job |
| `Esc` or `Backspace` | Close a file preview |
| `PgUp`/`PgDown` or wheel | Scroll a file preview |
| `Shift+Tab` | Go to this pane's title bar (CMD mode) |

## Mouse

9mux turns on mouse support in your terminal:

- click a title bar to put it in CMD mode;
- click the `▾`/`▸` arrow in a stacked pane's title bar to minimize or
  restore it;
- click a pane's content to type into it;
- click a control strip button to press it;
- click an entry in a browsing pane to select it;
- scroll with the wheel in a pane, a file preview or the help screen.

Programs that use the mouse themselves, such as `vim` with
`set mouse=a`, receive clicks inside their pane as usual.

Because 9mux takes the mouse, your terminal's own click-and-drag text
selection needs a modifier key. See [Copy and paste](#copy-and-paste).

## Copy and paste

9mux has no copy mode of its own. Copying is done either by the
program in the pane or by your terminal.

**Programs that copy for you.** Programs with their own copy command
work as they would outside 9mux. 9sh's `Ctrl+C` (when nothing is
running) copies its whole transcript, and `Alt+C` copies what's
visible. Editors and other tools that copy through the terminal (the
OSC 52 escape code, used by `vim` and `tmux` clipboard setups and over
ssh) work too. 9mux passes the copy on to your terminal, which puts it
on your clipboard. Your terminal has to support OSC 52; most current
ones do, though some ask you to turn it on.

Programs in a pane can only *write* to your clipboard this way. 9mux
never lets them read it.

**Selecting with the mouse.** For everything else, use your terminal's
own selection:

- Hold a modifier key while you drag, because 9mux uses the mouse
  itself. In most terminals on Linux that's `Shift`, and in iTerm2 and
  Terminal.app on macOS it's `Option`.
- Your terminal selects whole lines across the screen. With panes side
  by side, you'd also pick up the neighbouring pane and the `│`
  divider. Zoom the pane first (`z` in CMD mode), select, then press
  `z` again.
- Your terminal's own scrollback doesn't contain 9mux's panes, because
  9mux runs on the terminal's alternate screen. To copy earlier output,
  scroll the pane back first (mouse wheel or `PgUp`), then select.

**Pasting** works as normal: paste with your terminal's usual key or
menu, and the text goes to the program in the focused pane.

## When a program exits

When the program in a pane ends, for example you type `exit` in a
shell, the pane stays on screen. Its title bar turns red and shows
`(exited)`, and the last output stays visible so you can read it. The
pane doesn't restart its program. Close it with `x` in CMD mode, or
open a new one.

If a preset names a program that isn't installed, its pane shows
`(exited)` straight away.

## Quitting

Any of these quits 9mux and ends every program running in it:

- click `quit` on the control strip, or press `a` from a title bar,
  `Tab` to `quit` and press `Enter`;
- close the last pane with `x`.

9mux has no detach: you can't leave programs running and come back
to them later. The exception is work 9sh runs on a remote host, which
keeps running there; see the
[FAQ](FAQ.md#how-is-9mux-different-from-tmux).

## Colours

The control strip and title bars use fixed colours with bold white
text, the same on light and dark terminals. Everything else uses your
terminal's own text and background colours, and programs in panes draw
their own.

The border of the help box and the `[scrollback N/M]` tag are slightly
lighter or darker depending on whether your terminal has a light or
dark background. 9mux guesses that from the `COLORFGBG` environment
variable, which many terminals set, and assumes dark if it isn't
set.
