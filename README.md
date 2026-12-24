<div align="center">

# ICMMon

**Watch your AI agent work, one file at a time.**

A live terminal monitor for [ICM](#what-icm-is) workspaces: a folder tree on the left, the file the agent is writing on the right, rendered Markdown, diffs as they land, and a summary of where each stage stands.

**Inspired by and built for [Interpretable Context Methodology (ICM)](https://github.com/RinDig/Interpretable-Context-Methodology) by Van Clief and McDermott, and its [icm-architect](https://github.com/RinDig/icm-architect) skill.**

[![CI](https://github.com/rh1gmus/project-ICMMon/actions/workflows/ci.yml/badge.svg)](https://github.com/rh1gmus/project-ICMMon/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go 1.24+](https://img.shields.io/badge/go-1.24%2B-00ADD8?logo=go&logoColor=white)
![Linux | macOS | Windows](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-informational)

![ICMMon following an agent through a three-stage workspace: follow, diff, edit list and stage summary](docs/demo.gif)

</div>

When an agent works through a folder-based pipeline, the real story is in the files: which stage it is on, what it just wrote, what it changed, and whether the stage's check passed. ICMMon puts all of that on one screen and keeps it current, so you can sit back and watch instead of running `ls -lt` and `git diff` over and over.

## Highlights

- **Follow mode** (`f`): the view jumps to whichever file was written last.
- **Live diffs** (`d`): see exactly what changed in a file since you started watching, as it changes.
- **Edit list** (`e`): every file written this session, newest first, with `+12 −3` line counts, `(new)`, `(deleted)` and `×4` for repeat writes. Step through it with `[` and `]`.
- **Fading highlight**: freshly written files glow and fade back to normal over a minute, so activity shows even when you're not following.
- **ICM aware**: stage folders, `CONTEXT.md` contracts and `check.md` pass/fail verdicts are marked right in the tree, and `o` shows a stage summary with the **next stage** to work on.
- **Rendered Markdown**: headings, tables, task lists and highlighted code, or raw source with `r`.
- **Eight colour themes**: from a quiet default to neon, Matrix green and a high-contrast cream. Press `T` to cycle.
- **One binary, no runtime**: Linux, macOS and Windows, including WSL.
- **Or no install at all**: [`web/icmmon.html`](#in-the-browser) is the same monitor as one HTML file for Edge or Chrome.

It works on any folder. In one that isn't an ICM workspace, it is a fast live tree and file viewer.

## Quick start

```bash
go install github.com/rh1gmus/project-ICMMon/cmd/icmmon@latest
cd path/to/your/workspace
icmmon --follow
```

Then start your agent in another terminal and watch. Press `d` to see diffs, `e` for the edit list, `o` for the stage summary and `F1` for help.

Want to try it first? Clone the repository and run it on the bundled sample:

```bash
git clone https://github.com/rh1gmus/project-ICMMon.git
cd project-ICMMon
go run -buildvcs=false ./cmd/icmmon examples/sample-workspace
```

## What ICM is

ICM (Interpretable Context Methodology, Van Clief and McDermott, [arXiv:2603.16021](https://arxiv.org/abs/2603.16021), [repository](https://github.com/RinDig/Interpretable-Context-Methodology)) uses folder structure as agent architecture. Numbered folders carry the order of work, a `CONTEXT.md` in each folder says what that step reads, does, writes and how it is checked, and plain Markdown files carry state. The ICM authors call those plain files the observability layer. ICMMon is a window onto that layer.

ICMMon reads the conventions published in the [icm-architect](https://github.com/RinDig/icm-architect) skill (`SKILL.md` and `references/core.md`) and marks them in the tree:

| You see | Meaning |
| --- | --- |
| **AGENTS.md** in bold | The workspace entry file. ICMMon opens on it. |
| `CLAUDE.md → AGENTS.md` | A one-line pointer file for another agent. |
| `CONTEXT.md`, `◆` on its folder | The folder's contract. Selecting the folder shows its `CONTEXT.md`. |
| `◇` on a `NN_name` folder | A stage folder with no `CONTEXT.md` yet. |
| `✓` / `✗` on a folder, `check.md` in green or red | The first line of a `check.md` in that folder or its `output/` says `pass` or `fail: <why>`. |
| `_shared/`, `_tools/` and other `_` folders, dimmed | Workspace folders (factory, scripts, templates, archive), sorted to the top. |
| `[!] name` highlighted | Written in the last minute (change with `--hot`). The highlight fades over that minute, and folders with recent writes fade the same way. |
| `[2m]` after a folder | The newest write anywhere inside it. |

The title bar shows `ICM N stages · checks x✓ y✗` when the folder is an ICM workspace.

## Watching an agent work

When ICMMon starts, it takes a snapshot of the workspace's files. That is the start of the **session**, and everything below counts from then. Press `c` at any time to start a new session from the current state.

| Key | What you get |
| --- | --- |
| `f` **Follow** | Jumps to whichever file was written last. |
| `d` **Diff** | The right pane shows what changed in the file since the session started: `+` lines in green, `-` lines in red, three lines of context. New and deleted files are labelled. Diff stays on as you move or follow, so with `f` and `d` both on you watch each change as it lands. |
| `e` **Edit list** | Replaces the tree with every file written this session, newest first. Deleted files stay in the list so you can still see what they held. |
| `[` `]` **Step** | Walks the edit list, older and newer. Stepping pauses follow; `f` turns it back on. |
| `o` **Stages** | One line per ICM stage: contract present, `check.md` verdict, last write and files changed this session, then the **next stage** (the first whose check doesn't pass) and why. |

The snapshot keeps the text of files up to 2 MiB each and 64 MiB in all; larger files are still listed when written, without a diff. For a very large folder, start with `--no-session` and press `c` when you want a session. Several writes between two screen refreshes count as one.

![A still of ICMMon in diff mode, showing a new file written by an agent](docs/screenshot.png)

## Install

**With Go 1.24 or later:**

```bash
go install github.com/rh1gmus/project-ICMMon/cmd/icmmon@latest
```

This puts `icmmon` in `$(go env GOPATH)/bin` (usually `~/go/bin`). Make sure that folder is on your `PATH`.

**From a clone:**

```bash
git clone https://github.com/rh1gmus/project-ICMMon.git
cd project-ICMMon
go build -buildvcs=false -o icmmon ./cmd/icmmon
```

> [!NOTE]
> `-buildvcs=false` stops Go from asking git about the clone while it builds. Without it, building as a different user than the one who owns the clone (for example, as root in your home folder's clone) fails with `error obtaining VCS status: exit status 128`, because git refuses folders owned by someone else. If you'd rather keep the git details in the binary, mark the folder as trusted: `git config --global --add safe.directory "$(pwd)"`.

**Without Go:** every CI run builds a binary for Linux, macOS and Windows. Open the latest successful run under [Actions](https://github.com/rh1gmus/project-ICMMon/actions/workflows/ci.yml) and download `icmmon-<OS>-<arch>` from its artifacts (GitHub asks you to sign in to download artifacts). Artifacts are kept for 30 days.

## Run

```bash
icmmon                        # the current folder
icmmon path/to/workspace      # another folder
icmmon --follow --theme neon  # start following, in neon
```

### Keys

| Key | Does |
| --- | --- |
| `↑` `↓` (`k` `j`) | Move |
| `←` `→` (`h` `l`) | Collapse or expand a folder; `←` on a file goes to its folder |
| `Enter` | Open or close a folder; on a file, move to the view to scroll it |
| `Tab` | Switch between the tree and the view |
| `PgUp` `PgDn`, `g` `G` | Page, top, bottom (in whichever pane has focus) |
| `s` | Sort menu: Name, Most recent, Size, Type (`n` `r` `z` `t` pick directly) |
| `t` | Switch between the tree and a flat list of every file, newest first |
| `r` | Rendered Markdown or raw source |
| `/` | Filter by name; `Enter` keeps the filter, `Esc` clears it |
| `f` | Follow: always show the most recently written file |
| `d` | Diff: what changed in this file since the session started |
| `e` | Edit list: every file written this session, newest first |
| `[` `]` | Step to the older or newer file in the edit list (pauses follow) |
| `c` | Start a new session: the diff and edit list count from now |
| `o` | ICM stage summary and the next stage to work on |
| `.` | Show or hide dot files |
| `R` | Rescan now |
| `T` | Next colour theme |
| `F1` or `?` | Help |
| `q` | Quit |

### Flags

| Flag | Default | Does |
| --- | --- | --- |
| `--sort` | `name` | Start in `name`, `recent`, `size` or `type` order |
| `--flat` | off | Start in the flat newest-first list |
| `--follow` | off | Start in follow mode |
| `--raw` | off | Show Markdown source instead of rendering it |
| `--hidden` | off | Show dot files and folders |
| `--ignore` | `.git,node_modules,__pycache__,.venv,venv,.DS_Store,Thumbs.db,.idea,.vscode` | Names to skip |
| `--theme` | `default` | Colour theme (see below). `--theme list` describes them. `ICMMON_THEME` sets the default |
| `--no-bg` | off | Keep your terminal's own background instead of the theme's |
| `--style` | `auto` | Markdown style: `auto` (follow the theme), `dark`, `light`, `notty`, `dracula`, `tokyo-night`, `pink`, `ascii` |
| `--poll` | off | Poll for changes at this interval instead of using file events |
| `--hot` | `1m` | How long a written file stays marked `[!]`; its highlight fades over this time |
| `--no-session` | off | Skip the start-up snapshot; press `c` to start a session later |
| `--version` | | Print the version |

## Themes

Eight themes are built in. Each one colours everything: the tree, the fading highlight, diff lines, ICM markers, the title bar and the rendered Markdown, code blocks included. Every theme except `default` paints its own background, so it looks the same in any terminal.

```bash
icmmon --theme neon            # pick one at start
export ICMMON_THEME=matrix     # make it your default (PowerShell: $env:ICMMON_THEME = "matrix")
icmmon --theme list            # names and a line about each
```

Press `T` while it runs to step through them; the key bar shows which one is on. `T` doesn't save anything, so use `--theme` or `ICMMON_THEME` to keep one. `--no-bg` keeps a transparent terminal transparent while still using the theme's colours. Themes need true colour or 256 colours, which Windows Terminal, iTerm2 and most Linux terminals have.

| | |
| --- | --- |
| **default**: the original look, on your terminal's background<br>![default](docs/themes/default.png) | **neon**: hot pink and cyan on deep indigo<br>![neon](docs/themes/neon.png) |
| **matrix**: green phosphor on black; new writes glow white<br>![matrix](docs/themes/matrix.png) | **techno**: electric blue with an acid yellow selection<br>![techno](docs/themes/techno.png) |
| **acid**: toxic lime and teal<br>![acid](docs/themes/acid.png) | **ultraviolet**: violet and orchid<br>![ultraviolet](docs/themes/ultraviolet.png) |
| **redline**: warning-light red and amber<br>![redline](docs/themes/redline.png) | **cream**: high-contrast near-black ink on soft cream<br>![cream](docs/themes/cream.png) |

Every theme is tested for readable contrast; `cream` is held to at least 12:1 for body text.

## In the browser

[`web/icmmon.html`](web/icmmon.html) is ICMMon as a single HTML file: no install, no server, no build step. Download it, double-click it, and pick a folder in Edge or Chrome.

<p align="center"><img src="docs/web.png" alt="ICMMon in the browser following the sample workspace" width="860"></p>

It has the same tree, ICM markers, follow mode, fading highlight, rendered Markdown, diffs, edit list, stage summary, themes and keys as the terminal version. It also does a few things a page does well:

- **Remembers the folder.** Next time, **Open *name* again** brings it back after one permission click.
- **Drop a folder** on the page to open it.
- **Click a relative link** in a Markdown file to open that file in the tree.
- **Keeps your theme**, read interval and highlight time in the browser (`?` opens help and settings).
- **Explore with sample data** opens a built-in copy of the sample workspace with a scripted "agent" that writes a file every five seconds, so you can see follow, diffs and the edit list without an agent of your own.

How it works and where it stops:

- **Edge or Chrome on a computer.** It uses the File System Access API, which Firefox, Safari and phone browsers don't have; the page says so.
- **Read-only and offline.** It asks the browser for read access only, never writes, and its Content Security Policy (`default-src 'none'`) blocks every network request.
- **Polling, not file events.** Browsers don't report file changes, so the page reads the folder again every 2 seconds (1 to 30 in settings). It waits at least four times as long as the last read took, and stops while its tab is hidden. In a test, 3,000 files took about a quarter of a second to read in Chromium.
- **Synced folders.** In OneDrive or SharePoint folders, set the folder to *Always keep on this device*, or each read downloads online-only files. Browser and Office temp files (`*.crswap`, `~$*`) are skipped.
- **Folders the browser won't share.** Chrome and Edge refuse a drive root, your user folder and system folders. Pick the workspace folder itself.
- **Team benches.** A folder that holds `customers/<customer>/<project>/stages/NN_name` (or sits one level above one) is recognised: the stage summary shows one group per project, and a `check.md` that starts with `open:` (for example `open: waiting on reviewer`) shows as `◌ open`.

## Live updates, WSL and network folders

ICMMon uses the operating system's file change events, so a write shows up within a fraction of a second and the title bar says `● LIVE`. Two cases need `--poll`:

- A folder on a network share.
- Under WSL, a Windows folder reached through `/mnt/c/...`, where Linux file events don't fire. Run `icmmon --poll 2s`.

If file events can't be set up at all, ICMMon falls back to polling every 2 seconds by itself and the title bar shows `● POLL 2s`.

When the file in view grows and you are at its end, the view stays at the end, like `tail -f`. Otherwise your scroll position is kept.

## How it compares

Watching an agent's edits in a terminal is a good idea that other tools had too, and some do parts of it better. If ICMMon isn't the right fit, these are worth a look:

- **[konoma](https://github.com/LESIM-Co-Ltd/konoma)** follows the agent's edits with diffs and has richer Markdown (Mermaid, LaTeX) and built-in git tools. It shows the tree or the preview full screen, not side by side, and runs on macOS and Linux.
- **[claude-mon](https://github.com/zach-source/claude-mon)** receives Claude Code edits from a hook and shows word-level diffs.
- **[fstop](https://github.com/F1LT3R/fstop)** is a live tree where recent changes glow and fade, with git status marks.
- **[glow](https://github.com/charmbracelet/glow)** is a polished Markdown reader. ICMMon renders with Glamour, the same library.
- **[yazi](https://github.com/sxyazi/yazi)** is a fast general file manager with previews and a large plugin ecosystem.

What ICMMon adds is reading the workspace as ICM stages (contracts, checks, the next stage) and putting the tree and a live rendered file side by side, with follow, diffs and the edit list in one binary that also runs on Windows.

## Built with

- **Go** for a single binary with no runtime, built for Windows, macOS and Linux.
- **[Bubble Tea](https://github.com/charmbracelet/bubbletea)**, **[Glamour](https://github.com/charmbracelet/glamour)** and **[Lip Gloss](https://github.com/charmbracelet/lipgloss)** from Charm for the interface, Markdown and styling.
- **[fsnotify](https://github.com/fsnotify/fsnotify)** for file events, with a polling fallback written here.
- A Myers line diff written here, so there is nothing else to install.

## Project layout

```
cmd/icmmon/          command-line entry point and flags
internal/icm/        ICM naming rules: stages, contracts, checks, entry and pointer files
internal/tree/       scanning, sorting (name, recent, size, type), filtering
internal/session/    the start-of-session snapshot and the list of files written since
internal/diff/       line-by-line diff (Myers) grouped into hunks
internal/preview/    loading files and rendering Markdown
internal/watch/      file events with a polling fallback
internal/ui/         the Bubble Tea interface; colours live in theme.go and themes.go
examples/            a small sample ICM workspace
tools/themeshots/    draws the theme pictures in docs/themes
tools/demoreel/      draws the demo animation in docs/demo.gif
docs/                the demo, screenshots, the theme pictures and the original design mockup
web/icmmon.html      the browser version, one self-contained file
web/test/e2e.mjs     drives the browser version in Chrome or Edge with Playwright
```

## Contributing

Issues and pull requests are welcome. Bug reports help most with your OS, terminal, the command you ran and, if you can, a small folder that shows the problem.

```bash
go test ./...          # all tests
go test -race ./...    # with the race detector
go vet ./...
gofmt -l .             # should print nothing
go build -buildvcs=false -o icmmon ./cmd/icmmon
```

The browser version has its own test, which drives the page in Chrome (or Edge) against the sample workspace:

```bash
npm i --no-save --prefix web playwright-core
CHROME=/path/to/chrome node web/test/e2e.mjs [screenshot-folder]
BROWSER_CHANNEL=msedge node web/test/e2e.mjs        # with an installed Edge
```

CI runs formatting, vet and the tests on Linux, macOS and Windows for every push and pull request, then builds a binary for each, and runs the browser test in Chrome on Linux.

- **Add a theme:** add an entry to [internal/ui/themes.go](internal/ui/themes.go). The tests check that its colours parse and keep enough contrast. Redraw the pictures with `tools/themeshots/make.sh` (needs Python 3 with Pillow and the DejaVu Sans Mono fonts).
- **Redraw the demo:** `tools/demoreel/make.sh [theme]` plays a scripted session on the sample workspace and writes `docs/demo.gif` (also needs ffmpeg).

## Assumptions and limits

- ICM conventions come from the public icm-architect skill and its `references/core.md` as of December 2026. A folder is treated as an ICM workspace when it has `AGENTS.md` at the top, or a `CONTEXT.md` next to at least one numbered stage folder.
- A stage folder is two or more digits, an underscore and a name (`01_research`). One-digit prefixes are not marked as stages.
- `check.md` verdicts are read from the first non-blank line: `pass` or `fail: <why>`. Anything else shows as `?`.
- Files larger than 2 MiB show only their first 2 MiB. Binary files are not shown.
- A scan stops after 50,000 entries so a run in the wrong folder stays responsive.

## Credits

- ICMMon was inspired by [Interpretable Context Methodology](https://github.com/RinDig/Interpretable-Context-Methodology), the work of Van Clief and McDermott ([arXiv:2603.16021](https://arxiv.org/abs/2603.16021)). The folder conventions ICMMon reads come from their [icm-architect](https://github.com/RinDig/icm-architect) skill. ICMMon is an independent project and is not affiliated with them.
- Built on the open-source libraries from [Charm](https://charm.sh) and [fsnotify](https://github.com/fsnotify/fsnotify).
- ICMMon itself was built with Claude Code.

## License

[MIT](LICENSE)
