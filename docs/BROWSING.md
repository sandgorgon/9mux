# The 9P-browsing pane

Most 9mux panes run a program. A browsing pane is different: it
connects to a [9P](https://en.wikipedia.org/wiki/9P_(protocol)) file
server and lets you look around inside it. It was made for
[9sh](https://github.com/sandgorgon/9sh), which serves its jobs and
command history over 9P, but it works with any 9P server.

- [Opening one](#opening-one)
- [Getting around](#getting-around)
- [What you'll see](#what-youll-see)
  - [Remote hosts](#remote-hosts)
- [When things update](#when-things-update)
- [Limits](#limits)

## Opening one

There are two ways, both set up in your config file (see
[CONFIGURATION.md](CONFIGURATION.md)).

**A server that's already running.** Add a browse preset with its
address:

```
jobs = browse unix:/tmp/9sh.sock
```

For example, start 9sh in another terminal with
`9sh --listen-unix /tmp/9sh.sock`, then in 9mux click `+ jobs` (or
split and pick its number). `browse tcp:host:port` works the same way
for a server that speaks plain 9P over the network. A remote
`9sh -listen` doesn't: it only accepts mutual TLS. See
[Remote hosts](#remote-hosts) below.

**A server running in a 9mux pane.** If 9sh runs inside 9mux, give it
a per-pane socket and a companion address:

```
kyu = 9sh --listen-unix /tmp/9sh-$MUX_PID-{id}.sock
kyu.browse = unix:/tmp/9sh-$MUX_PID-{id}.sock
```

Open a `kyu` pane, go to its title bar with `Ctrl+\`, press `b`, then
`d` or `r`. A browsing pane opens beside it, connected to that 9sh.
This is the easiest setup: you never have to know the socket's path.

A browsing pane shows `(connecting...)` while it connects. If nothing
is listening at the address, it shows `connect error: ...` instead,
after at most five seconds. Fix the cause, close the pane with `x`,
and open a new one: a browsing pane doesn't retry on its own.

## Getting around

| Key | Action |
| --- | --- |
| `Up`/`Down` or click | Move the cursor |
| `Enter` | Open a directory, or preview a file |
| `Backspace` | Go up a directory |
| `r` | Reload what you're looking at |
| `k` | In a job table: kill the selected job |
| `Esc` or `Backspace` | Close a file preview |
| `PgUp`/`PgDown` or wheel | Scroll a file preview |
| `Shift+Tab` | Go to the pane's title bar (CMD mode) |

Note that a browsing pane uses `Shift+Tab`, not `Ctrl+\`, to get to its
title bar.

## What you'll see

The pane picks one of three views for each directory, based on what's
in it.

### A plain listing

The default. Directories end in `/`. Files show their size in bytes,
then their name. Inside a subdirectory, the first row is `..`, which
goes up a level like `Backspace`.

```
..
jobs/
session/
        42 env
```

`Enter` on a file opens a read-only preview of its contents (up to the
first 1 MiB).

### A job table

A directory that is laid out like 9sh's `/jobs` is shown as a table,
one job per row: its number, its kind, its state, and its command.

```
4    subprocess running              go test ./...
3    subprocess done (exit:0)        make
2    subprocess killed (sig:killed)  sleep 600
```

Select a job and press `k` to kill it. The title bar shows
`kill: sent`, or the error if it failed. This is the only thing a
browsing pane can change: everything else is read-only.

The pane recognises a job table by its layout (a `clone` file plus one
numbered directory per job, each with a `status` file), not by its
name. Any 9P server that serves jobs in the same layout gets the same
table.

### A history table

A directory of 9sh's daily history files (files named like
`2026-12-03.nrl`, and nothing else) is shown as one combined history,
newest first: when each command finished, the host it ran on, how it
ended, and the command.

```
2026-12-03 14:02:11  buildhost  exit:0     go test ./...
2026-12-03 13:58:40  buildhost  sig:interrupt make watch
```

It shows the most recent 200 commands.

### Remote hosts

If your local 9sh has a remote host bound, say at `/n/srv`, a browsing
pane on the local 9sh's socket can reach it too: open `n/`, `srv/`,
then `jobs/` to get that host's job table, and `k` kills jobs on the
host. The FAQ has
[the setup](FAQ.md#can-i-browse-a-9sh-on-another-machine).

## When things update

A browsing pane mostly doesn't update by itself. It reads from the
server when you open a directory, go up, or press `r`, and shows what
it got. Press `r` to see changes.

There's one exception. In a job table, 9mux watches every job that is
still running, and reloads the table the moment one of them finishes.
You don't need to keep pressing `r` to find out whether a job is done.

The history table doesn't do this. Press `r` to see commands added
since you opened it.

## Limits

- **No live output.** You can't follow a job's output as it runs. A
  file preview shows the file as it was when you opened it.
- **Read-only, except kill.** You can't write to files, or stop,
  resume or edit jobs.
- **No drill-down from tables.** `Enter` does nothing in a job table
  or a history table.
- **Long-lived watches.** If you leave a job table while jobs in it are
  still running, 9mux keeps watching those jobs until they finish or
  you close the pane. That costs very little, but if you visit many
  job directories with many long-running jobs in one pane, closing the
  pane and opening a fresh one releases them all.
- **No reconnect.** If the server goes away, the pane shows errors.
  Open a new pane once the server is back.

How the views are detected, and why the pane doesn't poll, is in
[DESIGN.md](DESIGN.md#the-9p-browsing-panes-design-record).
