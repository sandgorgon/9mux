# 9mux

[![CI](https://github.com/sandgorgon/9mux/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/sandgorgon/9mux/actions/workflows/ci.yml?query=branch%3Amaster)
[![Release](https://img.shields.io/github/v/release/sandgorgon/9mux)](https://github.com/sandgorgon/9mux/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/sandgorgon/9mux.svg)](https://pkg.go.dev/github.com/sandgorgon/9mux)

9mux is a terminal multiplexer. It splits one terminal window into a
grid of panes, and each pane runs its own program: a shell, `htop`,
`vim`, [9sh](https://github.com/sandgorgon/9sh), anything you can run
from a command line.

```
 + shell  + top  + jobs  help   quit
● [1] shell  Ctrl+\ commands       │  [2] top
$ make test                        │  PID USER  %CPU COMMAND
ok   ./mux   0.41s                 │  812 me    12.0 go
$ █                                │  ...
  [3] jobs
4    subprocess running              go test ./...
3    subprocess done (exit:0)        make
```

Two things set it apart from `tmux` or `screen`:

- **Presets.** You name the programs you use once in a small config
  file (`top = htop`), and every split offers them by number.
- **A 9P-browsing pane.** Besides programs, a pane can browse a
  [9P](https://en.wikipedia.org/wiki/9P_(protocol)) file server: a
  live directory listing, a job table you can kill jobs from, or a
  command-history table. It was built for 9sh, but works with any 9P
  server.

9mux is young. It has no detachable sessions: when you quit 9mux, the
programs in its panes end too. (With 9sh, work on remote hosts lives on
the host and survives that; see the
[FAQ](docs/FAQ.md#how-is-9mux-different-from-tmux).) There are no
configurable key bindings, no status line and no copy mode. See the
[FAQ](docs/FAQ.md) for how it compares to tmux.

## Install

**Prebuilt binary.** Each [release](https://github.com/sandgorgon/9mux/releases/latest)
has archives for Linux and macOS, on amd64 and arm64. Download the one
for your system, unpack it, and put `9mux` somewhere on your `PATH`:

```
tar xzf 9mux_v*_linux_amd64.tar.gz
install 9mux_v*_linux_amd64/9mux ~/.local/bin/
```

**With Go** (1.26 or newer):

```
go install github.com/sandgorgon/9mux/cmd/9mux@latest
```

Check it worked with `9mux --version`.

## Five-minute tour

Start it with no arguments:

```
9mux
```

You get one pane running your shell. The first time it runs, 9mux
creates `~/.config/9mux/config` with a single `shell` preset, so
there's nothing to set up.

**1. Two kinds of focus.** Type into the pane as you would in any
terminal. Its title bar is blue and starts with `●`: your keys go to
the shell. Now press **`Ctrl+\`**. The title bar turns purple, shows
`▶` and a `CMD` tag, and lists the keys it accepts. In this *CMD
mode*, letters are 9mux commands instead of typing. Press **`Esc`**
to go back to the shell.

**2. Split.** Press `Ctrl+\`, then **`r`** (split right). The title
bar shows your presets by number (`split: 1=shell`). Press **`1`**. A
second shell opens beside the first. `d` splits downward instead. You
stay in CMD mode on the first pane, so you can keep splitting.

**3. Move around.** Still in CMD mode, press **`n`** (next pane). You
land in the new shell, ready to type. From any shell, `Ctrl+\` then
`n` or `p` (previous) moves you on. Each title bar shows the pane's
number, `[1]`, `[2]`, …, and pressing that digit in CMD mode jumps
straight there.

**4. Zoom and resize.** In CMD mode, **`z`** makes a pane fill the
screen and `z` again puts it back. **`+`** and **`-`** make
it taller and shorter, **`>`** and **`<`** wider and narrower.

**5. Close and quit.** In CMD mode, **`x`** closes a pane. Closing the
last one quits 9mux. You can also click `quit` in the top row.

**6. Help.** Click **`help`** in the top row, or press `a` in CMD mode
to reach that row and `Tab` along to `help`, then `Enter`. Every key is
listed there. `Esc` closes it.

Then add your own programs, say `htop`, to the config file:

```
shell = $SHELL
top = htop
```

Restart 9mux. A `+ top` button appears in the top row, and `top` is
`2` when you split.

## Documentation

- **[User guide](docs/GUIDE.md):** the screen layout, focus and CMD
  mode, the full key reference, mouse support, and what happens when
  a program exits.
- **[Configuration](docs/CONFIGURATION.md):** the config file format,
  per-pane addresses, companion browse presets, and recipes.
- **[The 9P-browsing pane](docs/BROWSING.md):** connecting to a 9P
  server, job tables, history tables, and their limits.
- **[FAQ and troubleshooting](docs/FAQ.md):** comparison with tmux,
  key conflicts, terminal quirks.
- **[Changelog](CHANGELOG.md)**
- **[Contributing](CONTRIBUTING.md):** building, testing, where the
  code lives, and which doc to update for which change.
- **[Design notes](docs/DESIGN.md):** for contributors. Why 9mux works
  the way it does, approaches that were rejected, and where the code
  came from.

## Building from source

```
git clone https://github.com/sandgorgon/9mux
cd 9mux
go build -o 9mux ./cmd/9mux
go test ./...
```

9mux depends only on two sibling libraries,
[tui](https://github.com/sandgorgon/tui) (the terminal UI toolkit) and
[9p](https://github.com/sandgorgon/9p) (the 9P protocol). It doesn't
depend on 9sh.

<!-- 9-family:start (the same text is in every 9-family README; edit all of them together) -->
## The 9 family

This repository is one of a set of programs and libraries that bring
Plan 9's ideas (everything is a file, a per-process namespace built
with `bind`, and the 9P protocol between programs and machines) to an
ordinary Linux or macOS terminal. Each one is useful alone.

| Repository | What it is |
|---|---|
| [9sh](https://github.com/sandgorgon/9sh) | A login shell with a per-process namespace and the kyu scripting language. The others meet in its namespace. **Start here.** |
| [9mux](https://github.com/sandgorgon/9mux) | A terminal multiplexer whose panes can also browse a 9P server: files, 9sh's jobs, its history. |
| [9ed](https://github.com/sandgorgon/9ed) | A text editor that shows a file as cards (functions, sections) and reads and writes through 9sh's namespace. |
| [9vcs](https://github.com/sandgorgon/9vcs) | Version control for a small team, built on 9P, with no hosting platform. |
| [9ramfs](https://github.com/sandgorgon/9ramfs) | An in-memory 9P file server: scratch space to bind into 9sh or share with another machine. |
| [9p](https://github.com/sandgorgon/9p) | The Go library for the 9P protocol that all of them use (client, server, namespaces), plus the small `9pc` and `9ps` tools. |
| [9auth](https://github.com/sandgorgon/9auth) | The Go library for the identity and peer trust they share for mutual TLS between machines. |
| [tui](https://github.com/sandgorgon/tui) | The Go terminal-UI library that 9sh, 9mux and 9ed are drawn with. |

**Getting started:** install 9sh first and read its
[guide](https://github.com/sandgorgon/9sh/blob/master/docs/guide.md),
then add the others as you need them.

**Versions that work together.** They talk to each other over 9P, and
not every mix of old and new releases works (9vcs v0.2, for example,
needs 9sh v0.24.0 or later to find a repository through 9sh's
namespace). This set is tested together: 9ramfs's end-to-end tests
run 9sh, 9ed, `9pc` and 9vcs's storage against 9ramfs at exactly these
versions. 9mux, which runs without the others, is tested on its own.

| 9sh | 9ed | 9mux | 9vcs | 9ramfs | 9p (`9pc`, `9ps`) | 9auth | tui |
|---|---|---|---|---|---|---|---|
| v0.26.1 | v0.19.0 | v0.6.4 | v0.2.2 | v0.1.2 | v0.12.3 | v0.2.1 | v0.20.0 |
<!-- 9-family:end -->

## License

See [LICENSE](LICENSE).
