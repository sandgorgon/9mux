# Configuring 9mux

9mux reads one file, `~/.config/9mux/config`. It lists your
**presets**: the programs, and 9P servers, that you can open in a pane.
That's the only thing it configures. There are no settings for keys,
colours or layout.

- [The file](#the-file)
- [Command presets](#command-presets)
- [Browse presets](#browse-presets)
- [Giving each pane its own socket: `{id}` and `$MUX_PID`](#giving-each-pane-its-own-socket-id-and-mux_pid)
- [Companion browse presets](#companion-browse-presets)
- [Rules and limits](#rules-and-limits)
- [Recipes](#recipes)

## The file

The first time 9mux runs, it creates the file with one line:

```
shell = $SHELL
```

9mux never changes the file after that. Edit it with any text editor,
then restart 9mux to pick up the changes.

Each line is `name = value`. Blank lines and lines starting with `#`
are ignored. A fuller example:

```
# programs
shell = $SHELL
top = htop
edit = vim
logs = tail -f /var/log/syslog

# a 9P server to browse
jobs = browse unix:/tmp/9sh.sock
```

The order matters. Presets are numbered from 1 in the order they
appear, and those numbers are what you press after `d` or `r` to
split. Only the first nine can be picked that way. All of them get a
`+ <name>` button on the control strip.

## Command presets

```
name = program arg1 arg2 ...
```

The value is a command line: the program, then its arguments,
separated by spaces. 9mux starts the program directly, not through a
shell. That means:

- the program must be on your `PATH` (as 9mux saw it at startup) or
  given as a full path;
- shell syntax such as `|`, `>`, `&&`, `~` or `*` isn't interpreted,
  and `sh -c "..."` doesn't work either, because 9mux has no quoting
  (see [Rules and limits](#rules-and-limits)). To run a pipeline, put
  it in a small script and make the script the preset.

`$SHELL` is replaced with the value of your `SHELL` environment
variable, or `/bin/sh` if it isn't set. Other environment variables
aren't expanded.

Programs run in the directory you started 9mux from, with 9mux's own
environment.

## Browse presets

```
name = browse unix:/path/to/socket
name = browse tcp:host:port
```

A browse preset opens a 9P-browsing pane instead of running a
program. It connects to a 9P server that's already running: 9mux
doesn't start one. If nothing is listening there, the pane shows an
error after up to five seconds.

See [BROWSING.md](BROWSING.md) for what the pane shows and how to use
it.

## Giving each pane its own socket: `{id}` and `$MUX_PID`

A fixed socket path like `/tmp/9sh.sock` only works for one server at
a time. Open two 9sh panes with the same path and they fight over it.

To avoid that, a command preset can use two placeholders, which 9mux
fills in each time it opens a pane:

| Placeholder | Becomes |
| --- | --- |
| `{id}` | the pane's own number, unique within this 9mux |
| `$MUX_PID` | the process ID of this 9mux, unique among 9mux instances running at the same time |

```
kyu = 9sh --listen-unix /tmp/9sh-$MUX_PID-{id}.sock
```

Every `kyu` pane now gets its own socket, such as
`/tmp/9sh-41873-2.sock`. 9mux replaces the text itself, without
involving a shell, so this works the same everywhere.

`{id}` is an internal number and isn't always the same as the `[N]`
shown in the title bar.

## Companion browse presets

With per-pane sockets you can't write a plain `browse` preset for
them, because you don't know the path in advance. Instead, add a
*companion* line straight after the command preset, named
`<name>.browse`:

```
kyu = 9sh --listen-unix /tmp/9sh-$MUX_PID-{id}.sock
kyu.browse = unix:/tmp/9sh-$MUX_PID-{id}.sock
```

9mux fills in both lines with the same values when it opens a `kyu`
pane, so the address always matches that pane's socket.

To use it, go to a `kyu` pane's title bar (`Ctrl+\`) and press `b`,
then `d` or `r` for the direction. A browsing pane opens, connected to
that pane's 9sh. `b` only appears in the title bar of panes whose
preset has a companion.

A companion line doesn't add a preset of its own: there's no
`+ kyu.browse` button, and it doesn't take a number.

## Rules and limits

**Mistakes are skipped silently.** A line 9mux can't understand is
ignored, with no error message. If a preset doesn't appear, check for:

- a missing `=`;
- a browse address that doesn't start with `unix:` or `tcp:`;
- a `<name>.browse` line that comes *before* the `name = ...` line it
  belongs to, or whose name doesn't match a command preset.

If no line in the file is valid, 9mux falls back to a single `shell`
preset.

**No quoting.** Arguments are split on spaces, and quotes are kept as
ordinary characters. An argument can't contain a space:
`sh -c "make test"` passes `"make` and `test"` as two separate
arguments. Use a script instead.

**`$SHELL` must stand alone.** It's only replaced when it's a whole
argument. `$SHELL -l` works; `--shell=$SHELL` doesn't.

**Names.** A name can be anything except empty and is shown as typed.
Keep names short: each one takes room on the control strip. If two
presets share a name, both are listed, and a `.browse` line attaches
to the later one.

**Missing programs.** If a preset's program isn't installed, its pane
opens with a red `(exited)` title bar.

## Recipes

**System monitor and editor alongside your shell:**

```
shell = $SHELL
top = htop
edit = vim
```

**A login shell:**

```
shell = $SHELL -l
```

**Follow a log file:**

```
log = tail -F /var/log/syslog
```

**9sh, with a browser for each 9sh pane's jobs:**

```
shell = $SHELL
kyu = 9sh --listen-unix /tmp/9sh-$MUX_PID-{id}.sock
kyu.browse = unix:/tmp/9sh-$MUX_PID-{id}.sock
```

Open `+ kyu`, then in its title bar press `b` and `r`. The browsing
pane opens on 9sh's root: go into `jobs` to see the job table.

**A 9sh you start yourself, outside 9mux:**

```
# in another terminal:
9sh --listen-unix /tmp/9sh.sock
```

```
# ~/.config/9mux/config
shell = $SHELL
jobs = browse unix:/tmp/9sh.sock
```

**A plain 9P server on another machine:**

```
remote = browse tcp:buildhost.local:5640
```

This is for servers that speak plain 9P over TCP. It doesn't work with
a remote `9sh -listen`, which only accepts mutual TLS. To browse a
remote 9sh, go through your local one instead: see the
[FAQ](FAQ.md#can-i-browse-a-9sh-on-another-machine).
