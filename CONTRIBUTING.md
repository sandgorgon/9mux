# Contributing to 9mux

Thanks for helping. This is what you need to know before sending a
change.

## Getting started

```
git clone https://github.com/sandgorgon/9mux
cd 9mux
go build -o 9mux ./cmd/9mux
./9mux
go test ./...
```

You need Go 1.26 or later. 9mux is developed on Linux; macOS builds,
and reports from real Mac hardware are welcome.

## Branches and releases

- `master` is the only long-lived branch. Branch from it and open a
  pull request against it; CI must pass.
- A release dates the CHANGELOG's `[Unreleased]` section ("cut
  vX.Y.Z") in a pull request, then an annotated tag `vX.Y.Z` on
  `master` builds the binaries and publishes the release.

## Before you send a pull request

```
gofmt -l .                # prints nothing
go vet ./...
go test -race ./...
```

CI runs the same.

## Where things live

| Directory | What |
|---|---|
| `cmd/9mux` | Startup and flags. |
| `mux/` | Panes, the CMD mode, presets, and the 9P-browsing pane. |
| `config/` | The config file. |
| `docs/` | The user guide, configuration, browsing, FAQ and design notes. |

9mux depends only on [tui](https://github.com/sandgorgon/tui) and
[9p](https://github.com/sandgorgon/9p), not on 9sh; keep it that way.
Something 9mux needs from a terminal belongs in tui.

## Documentation

Every user-visible change belongs in the docs as well as the code:

- A key or a mode: the key reference in [docs/GUIDE.md](docs/GUIDE.md).
- A config setting: [docs/CONFIGURATION.md](docs/CONFIGURATION.md).
- The browsing pane: [docs/BROWSING.md](docs/BROWSING.md).
- A common question or surprise: [docs/FAQ.md](docs/FAQ.md).
- A design decision, including what was rejected and why:
  [docs/DESIGN.md](docs/DESIGN.md).
- The [CHANGELOG](CHANGELOG.md), under `[Unreleased]`: what changed
  for the user, and why.
- The "The 9 family" section of the README is the same in every
  9-family repository, between `9-family:start` and `9-family:end`
  markers. Change it in all of them at once.

## Reporting a problem

Open an issue with `9mux -version`, your terminal (and its version),
what you did, what you expected and what happened. For a key going to
the wrong place, say which pane had focus and whether CMD mode was on.
