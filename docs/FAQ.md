# FAQ and troubleshooting

- [How is 9mux different from tmux?](#how-is-9mux-different-from-tmux)
- [My keys are going to the wrong place](#my-keys-are-going-to-the-wrong-place)
- [Ctrl+\ is taken by my program](#ctrl-is-taken-by-my-program)
- [I can't select text with the mouse](#i-cant-select-text-with-the-mouse)
- [I added a preset and it doesn't show up](#i-added-a-preset-and-it-doesnt-show-up)
- [A pane went red and says (exited)](#a-pane-went-red-and-says-exited)
- [A browsing pane says connect error](#a-browsing-pane-says-connect-error)
- [Can I browse a 9sh on another machine?](#can-i-browse-a-9sh-on-another-machine)
- [Colours look wrong](#colours-look-wrong)
- [Can I change the key bindings?](#can-i-change-the-key-bindings)
- [Which platforms does it run on?](#which-platforms-does-it-run-on)

## How is 9mux different from tmux?

Both split a terminal into panes that run programs. The differences:

| | 9mux | tmux |
| --- | --- | --- |
| Get into command mode | `Ctrl+\`, and stay there until `Esc` | a prefix key (`Ctrl+b`) before each command |
| Which program a new pane runs | picked by number from your presets | your shell, unless you type a command |
| Shows which keys work right now | yes, in the focused title bar | no |
| Browse a 9P server | yes | no |
| Detach and reattach sessions | no; with 9sh, remote sessions live on the host instead | yes |
| Windows (tabs) | no, one screen of panes | yes |
| Copy mode, search in scrollback | no | yes |
| Custom key bindings, status line, scripting | no | yes |

9mux is meant to be simple to learn and to work well with 9sh and
other 9P tools.

**What about detaching?** tmux's detach is mostly used to keep work
running on a remote machine after you disconnect. With 9sh you get
that without the multiplexer's help, because the work runs in the
remote host's 9sh, not in 9mux:

- run `9sh -serve -listen :2049` on the host, and keep it running;
- in a 9sh pane, start a session there with
  `j := @srv { %htop &pty }` and enter it with `attach(j)`;
- press `Enter` then `~.` to leave it running;
- get back in later, from any pane, even after quitting and
  restarting 9mux, with `attach(/n/srv/jobs/3)`.

9sh's guide covers the setup:
[working on another machine](https://github.com/sandgorgon/9sh/blob/master/docs/guide.md#10-work-on-another-machine)
and [9sh in 9mux](https://github.com/sandgorgon/9sh/blob/master/docs/guide.md#11-9sh-in-9mux).
To watch those remote jobs from a browsing pane, see
[below](#can-i-browse-a-9sh-on-another-machine).

What 9mux itself can't do is keep *local* programs running after you
quit it. If you need that, or don't use 9sh, keep using tmux. You can
run 9mux inside tmux if you like.

## My keys are going to the wrong place

Look at the focused title bar:

- **blue with `●`**: your keys go to the program in the pane. Press
  `Ctrl+\` to send them to 9mux instead.
- **purple with `▶` and `CMD`**: your keys are 9mux commands. Press
  `Esc` to go back to the program.

If no title bar is highlighted, focus is on the control strip at the
top. Press `Tab` to move along it into the panes.

## Ctrl+\ is taken by my program

`Ctrl+\` is the only key 9mux keeps for itself while you're typing in
a pane, and it can't be changed yet. Most programs don't use it: in a
terminal it normally sends `SIGQUIT`, which usually isn't wanted
anyway. If a program in a pane does need it, run that program outside
9mux for now.

You can always reach a title bar by clicking it instead.

## I can't select text with the mouse

9mux uses the mouse itself (clicking panes and buttons), so your
terminal needs a modifier key to select text: usually `Shift` while you
drag on Linux, and `Option` in iTerm2 or Terminal.app on macOS. See
your terminal's documentation if neither works.

If the selection picks up a neighbouring pane, zoom the pane first
with `z`. In a 9sh pane you can skip selecting altogether: `Alt+C`
copies what's visible and `Ctrl+C` the whole transcript. The
[guide](GUIDE.md#copy-and-paste) has the details.

## I added a preset and it doesn't show up

- Restart 9mux. It reads the config file only at startup.
- Check the file is `~/.config/9mux/config` (no extension).
- 9mux skips lines it can't read without telling you. Check the line
  has an `=`, and that a browse address starts with `unix:` or `tcp:`.
- A `name.browse = ...` line isn't a preset of its own. It adds the `b`
  key to the `name` preset's panes, and must come after that preset.

The [rules and limits](CONFIGURATION.md#rules-and-limits) list every
case.

## A pane went red and says (exited)

The program in it has ended. Its last output stays visible. Press
`Ctrl+\` and then `x` to close the pane.

If it happens as soon as the pane opens, the program probably isn't
installed or isn't on your `PATH`, or its arguments are wrong. Try the
same command in a normal shell. Remember that 9mux doesn't run presets
through a shell, so pipes, quotes and `~` don't work in them (see
[CONFIGURATION.md](CONFIGURATION.md#command-presets)).

## A browsing pane says connect error

Nothing answered at the address in its preset. Check that the server
is running and that the path or host and port match exactly. For 9sh,
that means it was started with `--listen-unix` and the same socket
path. Then close the pane and open a new one: browsing panes don't
retry. [BROWSING.md](BROWSING.md#opening-one) has setups that keep the
path in step for you.

## Can I browse a 9sh on another machine?

Yes, through the 9sh on your own machine. A remote 9sh only accepts
connections over mutual TLS, which a browsing pane doesn't speak, so
`browse tcp:` pointed at a remote `9sh -listen` fails with
`connect error: EOF`. Instead:

1. In your local 9sh, bind the remote host as usual:
   `bind dial("srv:2049"), /n/srv`.
2. Start that local 9sh with a socket, for example in a 9mux pane with
   a companion browse preset (see
   [CONFIGURATION.md](CONFIGURATION.md#companion-browse-presets)).
3. In the browsing pane, open `n/`, then `srv/`, then `jobs/`. You get
   the remote host's job table, and `k` kills jobs there.

A bind made at the prompt only lasts for that 9sh session. To have it
every time, put the `bind` line in 9sh's startup file,
`~/.config/9/ns/common.ky`.

## Colours look wrong

- **Pane contents look wrong.** 9mux doesn't change the colours of
  programs in panes, or of your terminal. Check the program's own
  colour settings, or how it looks outside 9mux.
- **WSL and Windows Terminal.** Versions before 0.2.9 lost colour
  changes there, leaving stale highlights. Upgrade.
- **Colours missing entirely.** 9mux uses 24-bit colour. Use a
  terminal that supports it; most current ones do.

## Can I change the key bindings?

Not yet. The keys are fixed, and the config file only lists presets.

## Which platforms does it run on?

Linux and macOS, on amd64 and arm64. Prebuilt binaries for all four are
on the [releases page](https://github.com/sandgorgon/9mux/releases).
On Windows, run it under WSL.
