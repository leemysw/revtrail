<div align="center">

<img src="resources/icon.png" width="96" height="96" alt="Revtrail icon" />

# Revtrail

**Read the code. Follow the idea.**

A fast, native desktop source code reader and lightweight IDE written in Go with [MyGo](https://github.com/egoist/mygo) — built around IntelliJ IDEA's keymap, LSP code intelligence, full Git tooling, rich previews, and an AI-ready terminal. Zero Electron.

**English** · [简体中文](./README.zh-CN.md)

[![Latest Release](https://img.shields.io/github/v/release/leemysw/revtrail?style=flat-square&label=release)](https://github.com/leemysw/revtrail/releases/latest)
[![Release Build](https://img.shields.io/github/actions/workflow/status/leemysw/revtrail/release.yml?style=flat-square&label=release%20build)](https://github.com/leemysw/revtrail/actions/workflows/release.yml)
[![License](https://img.shields.io/github/license/leemysw/revtrail?style=flat-square)](./LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-blue?style=flat-square)](https://github.com/leemysw/revtrail/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)

[Download](#install) · [Features](#features) · [Shortcuts](#shortcuts) · [Changelog](./CHANGELOG.md) · [Development](#development)

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/revtrail-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/revtrail-light.png" />
  <img src="docs/screenshots/revtrail-dark.png" alt="Revtrail desktop interface showing project tree, Go editor with LSP diagnostics, and live Markdown preview" width="100%" />
</picture>

</div>

---

## Why Revtrail?

- **Native speed, low memory** — Rendered natively in Go without Electron or Chromium overhead; background and minimized windows on macOS release their drawing memory automatically.
- **IntelliJ IDEA muscle memory** — Behavior, command names, GoLand New UI aesthetics, and macOS shortcuts follow IntelliJ IDEA, without waiting on heavy project indexing.
- **Everything for code reading & review in one window** — Project tree, split tabs, ripgrep search, LSP navigation & refactoring, multi-repo Git log & three-way merge, GitHub-flavored Markdown with math and diagrams, hex viewer, and an integrated terminal wired for AI coding agents.

## Install

Download the latest installer from [GitHub Releases](https://github.com/leemysw/revtrail/releases/latest):

| Platform | Architectures | Package |
| --- | --- | --- |
| **macOS** | Apple Silicon (`arm64`), Intel (`amd64`) | `.dmg` / `.tar.gz` |
| **Windows** | `x64`, `arm64` | Setup `.exe` / `.tar.gz` |
| **Linux** | `x64`, `arm64` | `.deb` / `.tar.gz` |

- Release builds include **automatic delta self-updates**.
- You can install the `revtrail` shell command from inside the app to open folders and files from your terminal.
- **Signing note:** macOS builds are not notarized and Windows installers are unsigned, so Gatekeeper or SmartScreen may show a warning on first launch.

## Features

### Workspace & Navigation
- **One window per folder** — Reopens your previous tabs, split editors, and workspace state where you left off.
- **Project tree** — IntelliJ-style file operations, colored file-type icons, and Finder-friendly copy shortcuts.
- **Instant navigation** — Search Everywhere (`Double Shift`), Go to File, Go to Symbol, File Structure (`Cmd+F12`), Recent Files (with the tool windows, and `Cmd+E` again for edited files only), Recent Locations, Last Edit Location, Bookmarks, Back/Forward history, and Find Action (`Cmd+Shift+A`).
- **Fast search** — In-file find and workspace-wide search powered by `ripgrep`.

### Code Intelligence & Refactoring (LSP)
Revtrail connects to standard Language Server Protocol servers — using tools on your `PATH` or installing managed copies from Settings:

| Language | Language Server |
| --- | --- |
| **Go** | `gopls` (managed install supported) |
| **TypeScript / JavaScript** | `tsrs` (managed install supported) |
| **Python** | `ty` (managed install supported) |
| **C / C++ / Objective-C** | `clangd` |
| **CMake** | `cmake-language-server` |

- **Go environment** — As GoLand's Go settings: choose the GOROOT from the Go SDKs found on the machine (downloads in `~/sdk`, toolchains the go command fetched, Homebrew, goenv, gvm…) or add one by its folder, and set GOPATH and module variables such as `GOPROXY`. gopls, Go build / test, the managed gopls install, and new terminals all use it.
- **Python interpreter** — As PyCharm's Python Interpreter settings, chosen per project: Automatic uses the project's `.venv`, or pick any interpreter found on the machine (virtualenv, conda, pyenv, uv, Poetry, Homebrew, python.org…) or add one by its folder. ty resolves imports in it, new terminals start with it activated (after your shell's startup files, prompt included), its packages are listed, and a project without an environment can create a `.venv`. Installing packages or creating a `.venv` in the terminal is picked up by itself.
- **Navigation & inspection** — Go to Definition (`Cmd+B` / `Cmd`+click; on a declaration it shows the usages, as IntelliJ's Go to Declaration or Usages), Go to Implementation(s), Go to Type Declaration, Find Usages (`Alt+F7`, in the Find tool window with a code preview) and Show Usages (`Alt+Cmd+F7`, a popup at the caret), Call Hierarchy / Callers, Quick Definition (`Cmd+Y`), Parameter Info (`Cmd+P`), hover documentation, and live diagnostics.
- **Refactorings** — Rename, Refactor This, Extract Variable / Method, Inline, Show Context Actions, Optimize Imports, and Reformat Code (where offered by the language server).

### Git & Code Review
- **Multi-repository workspaces** — Handles folders containing multiple Git repositories in one window, tracking the active file's repository automatically.
- **Commit & review** — File- and hunk-level staging, inline diff toggling, Annotate with Git Blame, File History, Compare with Branch, and a dedicated **three-way merge conflict editor**.
- **Full Git workflow** — IntelliJ-style Git Log with branch graph and text/branch filters, branch management, Smart Checkout, interactive rebase, stash, worktrees, remotes, clone, fetch, push, and pull. Their results and errors go to the **Notifications** tool window at the top of the right stripe, as IntelliJ's: a balloon shows each one while the window is hidden, and the bell marks the unseen.
- **AI commit messages** — Optional commit message generation using any OpenAI-compatible API configured in Settings.

### Previews & Markdown Writing
- **GitHub-flavored Markdown** — Comfortable long-form reader typography (adjustable font size and reading width), five-color highlighter marks and notes saved locally without touching your files, a collapsible highlights sidebar with click-to-jump, synced side-by-side scrolling, interactive task checkboxes, clickable workspace code references (`file:line`, `file#Lline`, `file.md#heading`), link context menus, pure-Go **TeX & Typst math** rendering, **Mermaid** (flowchart, sequence, state and class) and **Graphviz DOT** diagrams drawn natively in the preview, File Structure heading outline, status-bar word & CJK count, and source-mode writing helpers (list/quote continuation, `Tab` indent/outdent, delimiter selection wrapping, and smart URL paste).
- **Multi-format previews** — Native PDF reader on macOS (PDFKit) with crisp pagination, zoom/fit-width, soft dark reading mode, in-document search (`Cmd+F`), and five-color highlighter annotations & notes sidebar (plus WebView2 preview on Windows), SVG preview, HTML pages in a web view, image viewer, and a **Hex viewer** for inspecting any binary file.
- **AI selection translation** — Select any word or passage in Markdown preview, PDF preview, or the code editor to stream a contextual translation via the OpenAI-compatible provider configured in Settings › AI, switch target languages (Simplified Chinese / English / Japanese), copy the translation, or save it straight into a highlight note.
- **Instant toggle** — Press **`Cmd+I`** to switch a Markdown, SVG, or HTML file between source text and preview, just like Typora.

### Terminal, Tasks & AI Coding Agents
- **Integrated terminal** — Tabs that split into groups side by side or stacked, as IntelliJ's: `Cmd+D` / `Cmd+Shift+D` or **Split Right** / **Split Down** in a tab's context menu open a terminal beside the current one, and dragging a tab to a group's edge splits it off there, or onto a group's middle or tab bar joins it; find (`Cmd+F`) through the output and scrollback, configurable scroll speed, unfocused pane dimming, and bell/waiting notifications; move it to the right of the editors (**Move To** in its options or stripe button menu, or drag its stripe button to the right stripe) to keep the Git tool window open below. `Cmd`+clicking a file link — a printed path, a `file://` hyperlink, or an editor URL such as Codex's `vscode://file/…` — opens it in Revtrail at its line; a project folder is selected in the project view.
- **AI coding agent integration** — Quick-launch buttons for **Claude Code**, **Codex CLI**, **GitHub Copilot CLI**, and **Antigravity CLI**, plus live editor selection sharing with Claude Code, Codex, and Antigravity CLI (the latter two through a user hook installed from Settings › Terminal).
- **Go tasks** — Built-in `go build` and `go test` task runner with completion/failure notifications.

### Native Look & Localization
- **GoLand New UI aesthetics** — Light and Dark themes respecting system accent color, contrast, and font size.
- **Bilingual UI** — Built-in **English** and **Simplified Chinese (简体中文)** interfaces.

## Shortcuts

Every command is searchable via **Find Action** (`Cmd+Shift+A`), and **Settings** lists the complete keymap.

| Shortcut (macOS) | Action |
| --- | --- |
| `Double Shift` | Search Everywhere |
| `Cmd+Shift+A` | Find Action |
| `Cmd+Shift+O` / `Cmd+P` | Go to File (`Cmd+P` shows Parameter Info inside LSP files) |
| `Cmd+F12` | File Structure (symbols & Markdown headings) |
| `Cmd+E` / `Cmd+Shift+E` | Recent Files / Recent Locations |
| `Cmd+Shift+Backspace` | Last Edit Location |
| `F3` / `Cmd+F3` | Toggle Bookmark / Show Bookmarks |
| `Cmd+Y` | Quick Definition |
| `Alt+Cmd+B` / `Ctrl+Shift+B` | Go to Implementation(s) / Type Declaration |
| `Cmd+I` | Toggle Preview / Source (Markdown, SVG, HTML) |
| `Alt+Cmd+C` / `Cmd+C` | Copy Pathname / Copy Files in Project View |
| `Alt+Shift+Cmd+C` | Copy Path From Content Root (the relative path) |
| `Backspace` / `Delete` | Delete the chosen files in Project View (to the Trash, after asking) |

<details>
<summary><strong>Intentional differences from IntelliJ IDEA</strong></summary>

- **Menu bar items show no shortcuts**, so OS menu shortcuts do not steal keys from the editor or terminal.
- **Git tool window `+`** opens the Git log in an editor tab.
- **Tool window positions**: only the Terminal tool window moves, to the bottom or the right; the Git tool window stays at the bottom, and Notifications on the right.
- **Show My Branches** counts a branch as yours when you authored its latest commit.
- **Merge…** and **Rebase…** prompt for a branch name directly rather than showing IntelliJ's full dialog options.
- **Git menu** omits Shelve, GitHub, and VCS Operations items; its Patch submenu copies a patch to the clipboard instead of saving a file.
- **Extra shortcuts**: `Cmd+I` toggles preview/source mode; in the project tree, `Alt+Cmd+C` copies paths like Finder's *Copy as Pathname* (alongside IntelliJ's `Shift+Cmd+C`), and `Cmd+C` copies the actual files for Finder to paste.
- **`Cmd+P`** triggers Parameter Info in files backed by a language server and Go to File elsewhere.
- **Bookmarks** keep their line numbers rather than shifting with edits above them.
- **LSP refactorings**: Rename asks for the new name in a dialog rather than inline (without preview), and Reformat Code formats the entire file.

</details>

## Development

Requires **Go 1.27.5** or later (`git`, `ripgrep`, and `gopls` are required for full verification).

```sh
go tool mygo dev        # Run with live reload
make app-run            # macOS: build and launch Revtrail.app
go tool mygo build      # Production build into build/
./scripts/verify.sh     # Pre-commit gate: gofmt, go test, mygo vet
REVTRAIL_PPROF=127.0.0.1:6060 <app binary>   # Enable pprof on loopback
```

- See [AGENTS.md](./AGENTS.md) for architecture, dependency rules, and testing guidelines.
- See [CHANGELOG.md](./CHANGELOG.md) for release history (English & Simplified Chinese).
- **Releasing:** condense `Unreleased` in `CHANGELOG.md` into `## [X.Y.Z] - YYYY-MM-DD` with `### English` and `### 简体中文` sections, bump `"version"` in `mygo.json`, verify with `.github/release-notes.sh vX.Y.Z`, and push a `vX.Y.Z` tag — the [release workflow](./.github/workflows/release.yml) builds, signs, and publishes all platform artifacts automatically.

## License

Licensed under the [Apache License 2.0](./LICENSE).
