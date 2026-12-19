# ICMMon

A terminal monitor for **ICM workspaces**. Run it at the top of a workspace and you get a folder tree on the left and a live view of the selected file on the right. Markdown is rendered for reading, the view refreshes as files change on disk, and you can sort by the most recent write to see what an agent just touched.

![ICMMon following a live write](docs/screenshot.png)

The layout follows the design mockup in [docs/mockup.jpg](docs/mockup.jpg).

## What ICM is, and what ICMMon shows about it

ICM (Interpretable Context Methodology, Van Clief and McDermott, [arXiv:2603.16021](https://arxiv.org/abs/2603.16021)) uses folder structure as agent architecture: numbered folders carry the order of work, a `CONTEXT.md` in each folder says what that step reads, does, writes and how it is checked, and plain Markdown files carry state. ICMMon reads the conventions published in the [icm-architect](https://github.com/RinDig/icm-architect) skill (`SKILL.md` and `references/core.md`) and marks them in the tree:

| You see | Meaning |
| --- | --- |
| **AGENTS.md** in bold cyan | The workspace entry file. ICMMon opens on it. |
| `CLAUDE.md → AGENTS.md` | A one-line pointer file for another agent. |
| `CONTEXT.md` in cyan, `◆` on its folder | The folder's contract. Selecting the folder shows its `CONTEXT.md`. |
| `◇` on a `NN_name` folder | A stage folder with no `CONTEXT.md`. |
| `✓` / `✗` on a folder, `check.md` in green or red | The first line of a `check.md` in that folder or its `output/` says `pass` or `fail: <why>`. |
| `_shared/`, `_tools/` and other `_` folders in grey | Workspace folders (factory, scripts, templates, archive), sorted to the top. |
| `[!] name` in orange | Written in the last minute (change with `--hot`). |
| `[2m]` after a folder | The newest write anywhere inside it. |

The title bar shows `ICM N stages · checks x✓ y✗` when the folder is an ICM workspace. ICMMon works on any folder: in one that isn't ICM, it is a plain tree and file viewer.

## Install

The repository is private, so Go needs to know not to look it up in the public module proxy.

**With Go 1.24 or later:**

```bash
export GOPRIVATE=github.com/rh1gmus/*
go install github.com/rh1gmus/project-ICMMon/cmd/icmmon@latest
```

On Windows PowerShell, use `$env:GOPRIVATE = "github.com/rh1gmus/*"` for the first line. Git must be able to reach the repository (an SSH key or `gh auth login`).

**From a clone:**

```bash
git clone https://github.com/rh1gmus/project-ICMMon.git
cd project-ICMMon
go build -o icmmon ./cmd/icmmon
```

**Without Go:** every CI run uploads a built binary for Linux, macOS and Windows. Open the latest run under the repository's Actions tab and download `icmmon-<OS>-<arch>` from its artifacts.

## Run

```bash
cd path/to/your/workspace
icmmon
```

or `icmmon path/to/workspace`. To try it on the sample workspace in this repository:

```bash
icmmon examples/sample-workspace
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
| `.` | Show or hide dot files |
| `R` | Rescan now |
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
| `--style` | `auto` | Markdown style: `auto`, `dark`, `light`, `notty`, `dracula`, `tokyo-night`, `pink`, `ascii` |
| `--poll` | off | Poll for changes at this interval instead of using file events |
| `--hot` | `1m` | How long a written file stays marked `[!]` |
| `--version` | | Print the version |

### Live updates

ICMMon uses the operating system's file change events, so a write shows up within a fraction of a second. The title bar says `● LIVE`. Two cases need `--poll`:

- A folder on a network share.
- Under WSL, a Windows folder reached through `/mnt/c/...`: Linux file events don't fire there. Run `icmmon --poll 2s`.

If file events can't be set up at all, ICMMon falls back to polling every 2 seconds by itself and the title bar shows `● POLL 2s`.

When the file in view grows and you are at its end, the view stays at the end, like `tail -f`. Otherwise your scroll position is kept.

## Why Go and Bubble Tea

- **One binary, no runtime.** `go build` gives a single file for Windows, macOS and Linux, so it drops onto any machine you manage.
- **Bubble Tea** ([charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)) is the most used Go TUI framework, with **Glamour** for Markdown (tables, task lists, syntax-highlighted code) and **Lip Gloss** for styling, all from the same maintainers.
- **fsnotify** gives cross-platform file events, with a polling fallback written here.

Python and Textual were the other choice. They would need a Python install on each machine, and Textual's Markdown widget is less suited to a read-only live pane than Glamour's renderer.

## Project layout

```
cmd/icmmon/          command-line entry point and flags
internal/icm/        ICM naming rules: stages, contracts, checks, entry and pointer files
internal/tree/       scanning, sorting (name, recent, size, type), filtering
internal/preview/    loading files and rendering Markdown
internal/watch/      file events with a polling fallback
internal/ui/         the Bubble Tea interface; colours live in theme.go
examples/            a small sample ICM workspace
docs/                the design mockup and a screenshot
```

All colours and text styles are in [internal/ui/theme.go](internal/ui/theme.go), so the look can be changed in one place.

## Development

```bash
go test ./...          # all tests
go test -race ./...    # with the race detector
go vet ./...
gofmt -l .             # should print nothing
```

CI runs formatting, vet and the tests on Linux, macOS and Windows for every push and pull request, then builds a binary for each.

## Assumptions

- ICM conventions come from the public icm-architect skill and its `references/core.md` as of December 2026. A folder is treated as an ICM workspace when it has `AGENTS.md` at the top, or a `CONTEXT.md` next to at least one numbered stage folder.
- A stage folder is two or more digits, an underscore and a name (`01_research`). One-digit prefixes are not marked as stages.
- `check.md` verdicts are read from the first non-blank line: `pass` or `fail: <why>`. Anything else shows as `?`.
- Files larger than 2 MiB show only their first 2 MiB. Binary files are not shown.
- A scan stops after 50,000 entries so a run in the wrong folder stays responsive.
