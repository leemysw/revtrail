// INPUT: 语言服务器、托管工具、Git 仓库列表、搜索与快捷键配置。
// OUTPUT: 设置窗口的代码智能（含 JavaScript 开关）、搜索、版本控制、快捷键、高级与关于面板。
// POS: 从 settings.go 按面板拆出的工具与系统信息页。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/appdir"
	"revtrail/internal/config"
	"revtrail/internal/glyph"
	"revtrail/internal/langserver"
	"revtrail/internal/languages"
	"revtrail/internal/search"
	"revtrail/internal/theme"
	"revtrail/internal/tools"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func (a *App) intelligencePane() {
	heading(locales.LanguageServers())
	ui.Text(locales.IntelligenceDescription()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.Padding(0, 4, 4, 4))
	ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(theme.Of().Card), s.Padding(0, 14)).Children(func() { a.live(a.languageServerRows) })
	card(a.switchRow(locales.MsgJavaScriptIntelligence(), locales.MsgJavaScriptIntelligenceDetail(), locales.MsgUseTsrsForJavaScript(), &a.cfg.JavaScript, a.settingsChanged))
	heading(locales.TrustedFolders())
	ui.Text(locales.TrustedDescription()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.Padding(0, 4, 4, 4))
	ui.Column().Style(s.Width(s.Fill)).Children(func() { a.live(a.trustedFolderRows) })
}

// languageServerRows are the language servers of Code Intelligence.
func (a *App) languageServerRows() {
	goPath, goErr := findGopls(a.root)
	tsPath, tsErr := languages.FindTypeScript(a.root)
	pyPath, pyErr := findTy(a.root)
	clangPath, clangErr := languages.FindClangd(a.root)
	cmakePath, cmakeErr := languages.FindCMakeServer(a.root)
	{
		a.toolRow(toolRow{
			id: "gopls", language: "Go", server: "gopls",
			path: goPath, findErr: goErr, state: a.langs[langGo].state, serverErr: a.langs[langGo].err, retry: func() { a.retryServer(langGo) },
			managed: tools.GoplsExists(), install: a.installManagedGopls, remove: a.removeManagedGopls,
			installLabel: locales.MsgInstallGopls(), removeLabel: locales.MsgRemoveManagedGopls(), hint: tools.GoplsInstallCommand(),
		})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Of().Separator))
		a.toolRow(toolRow{
			id: "typescript", language: "TypeScript & JavaScript", server: "tsrs",
			path: tsPath, findErr: tsErr, state: a.langs[langTS].state, serverErr: a.langs[langTS].err, retry: func() { a.retryServer(langTS) },
			managed: languages.ManagedTypeScriptExists(), install: a.installManagedTypeScript, remove: a.removeManagedTypeScript,
			installLabel: locales.MsgInstallTypeScriptJavaScript(), removeLabel: locales.MsgRemoveManagedTypeScriptServer(),
			hint: "npm install -g tsrs@0.20.1-ts7.1.0-beta",
		})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Of().Separator))
		a.toolRow(toolRow{
			id: "ty", language: "Python", server: "ty",
			path: pyPath, findErr: pyErr, state: a.langs[langPython].state, serverErr: a.langs[langPython].err, retry: func() { a.retryServer(langPython) },
			managed: tools.TyExists(), install: a.installManagedTy, remove: a.removeManagedTy,
			installLabel: locales.MsgInstallTy(), removeLabel: locales.MsgRemoveManagedTy(), hint: tools.TyInstallCommand(),
		})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Of().Separator))
		a.toolRow(toolRow{id: "clangd", language: "C / C++ / Objective-C", server: "clangd", path: clangPath, findErr: clangErr, state: a.langs[langClang].state, serverErr: a.langs[langClang].err, retry: func() { a.retryServer(langClang) }, hint: "https://clangd.llvm.org/installation"})
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Of().Separator))
		a.toolRow(toolRow{id: "cmake", language: "CMake", server: "cmake-language-server", path: cmakePath, findErr: cmakeErr, state: a.langs[langCMake].state, serverErr: a.langs[langCMake].err, retry: func() { a.retryServer(langCMake) }, hint: "pip install cmake-language-server"})
	}
}

// trustedFolderRows are the folders trusted, of Code Intelligence.
func (a *App) trustedFolderRows() {
	if len(a.cfg.Trusted) == 0 {
		card(func() {
			labeled(locales.NoTrustedFolders(), locales.TrustedHint())
		})
		return
	}
	var rows []func()
	for _, p := range a.cfg.Trusted {
		rows = append(rows, func() {
			glyph.DrawFolder(18)
			labeled(filepath.Base(p), tildePath(p))
			ui.Button(locales.Remove()).Label(locales.MsgRemoveTrustedFolder() + p).OnClick(a.do(func() {
				a.cfg.Trusted = slices.DeleteFunc(a.cfg.Trusted, func(t string) bool { return t == p })
				a.settingsChanged()
			}))
		})
	}
	card(rows...)
}

// toolRow is a tool in Settings: a language server, or ripgrep, with Revtrail's
// own installation of it.
type toolRow struct {
	id, language, server string // "gopls", "Go", "gopls"
	path                 string
	findErr              error
	state                langserver.State
	serverErr            error
	retry                func()
	managed              bool   // Revtrail's copy is there, even if it cannot run
	install              func() // installs Revtrail's copy
	remove               func() // removes Revtrail's copy
	installLabel         string // what its Install button says, and is found by
	removeLabel          string // what its Remove button is found by
	hint                 string // how to install it without Revtrail
}

func (a *App) toolRow(r toolRow) {
	status, color := locales.Available(), theme.Of().Muted
	switch {
	case r.state == langserver.Failed:
		status, color = locales.Unavailable(), theme.Of().Err
	case r.state == langserver.Starting:
		status = locales.Starting()
	case r.state == langserver.Ready:
		status = locales.Running()
	case r.findErr != nil:
		status = locales.NotInstalled()
	}
	detail := r.server
	if r.path != "" {
		detail += " · " + tildePath(r.path)
	}
	if r.state == langserver.Failed && r.serverErr != nil {
		detail = r.server + " · " + widget.ShortErr(r.serverErr)
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
				ui.Text(r.language).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Shrink(1))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					dot := theme.Of().Muted
					if r.state == langserver.Ready {
						dot = s.Palette.Accent
					} else if r.state == langserver.Failed {
						dot = theme.Of().Err
					}
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dot), s.NoShrink(true))
					ui.Text(status).Style(s.FontSize(widget.FontSize(12)), s.TextColor(color), s.SingleLine(true), s.NoShrink(true))
					ui.Text("· "+detail).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Shrink(1)).Tooltip(detail)
				})
			})
			a.toolButtons(r)
		})
		a.toolNote(r)
	})
}

func (a *App) toolButtons(r toolRow) {
	if a.serverJob && a.serverJobName == r.id {
		ui.Text(locales.Working()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
		return
	}
	retry := func() {
		if r.state == langserver.Failed {
			ui.Button(locales.Retry()).Key("retry").Label(locales.MsgRetry() + r.server).OnClick(a.do(r.retry))
		}
	}
	switch {
	case r.managed:
		retry()
		ui.Button(locales.Remove()).Key("remove").Label(r.removeLabel).OnClick(a.do(r.remove))
	case r.findErr != nil:
		if r.install != nil {
			ui.Button(locales.Install()).Key("install").Label(r.installLabel).OnClick(a.do(r.install))
		}
		if r.hint != "" {
			label := locales.OtherWays()
			if a.settings.serverInstall == r.id {
				label = locales.Done()
			}
			ui.Button(label).Key("ways").Label(locales.MsgOtherWaysToInstall() + r.server).OnClick(a.do(func() {
				if a.settings.serverInstall == r.id {
					a.settings.serverInstall = ""
				} else {
					a.settings.serverInstall = r.id
				}
			}))
		}
	default:
		retry()
	}
}

func (a *App) toolNote(r toolRow) {
	c := ui.Current()
	if a.serverJobName == r.id && a.serverJobErr != "" {
		ui.Text(a.serverJobErr).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Err))
	}
	if a.settings.serverInstall != r.id || r.findErr == nil || r.managed || r.hint == "" {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(2, 0, 2, 0)).Children(func() {
		ui.Text(locales.InstallHint()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(r.hint).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Text), s.Grow(1), s.Shrink(1))
			services := services{c}
			ui.Button(locales.Copy()).Key("copy").Label(locales.MsgCopy() + r.server + locales.MsgInstallCommand()).OnClick(a.do(func() { services.WriteClipboard(r.hint) }))
		})
	})
}

func (a *App) searchPane() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() { a.live(a.ripgrepRows) })
	heading(locales.MsgWhatIsSearched())
	card(
		func() {
			labeled(locales.MsgIgnoredFolders(), strings.Join(ignoredList(), ", ")+locales.MsgAndWhatGitignoreLeavesOut())
		},
		func() {
			labeled(locales.MsgOpenQuickly(), fmt.Sprintf(locales.MsgListsUpToDFilesByName(), maxQuickFiles))
		},
	)
}

// ripgrepRows are ripgrep's status and buttons, of Search.
func (a *App) ripgrepRows() {
	rg, err := findRipgrep(a.root)
	status := "Finds text in the workspace · " + tildePath(rg)
	if err != nil {
		status = "Not installed: Open Quickly lists files without it"
	}
	r := toolRow{
		id: "ripgrep", language: "ripgrep", server: "ripgrep",
		path: rg, findErr: err, state: langserver.Off,
		managed: tools.RipgrepExists(), install: a.installManagedRipgrep, remove: a.removeManagedRipgrep,
		installLabel: locales.MsgInstallRipgrep(), removeLabel: locales.MsgRemoveManagedRipgrep(),
		hint: search.InstallHint(),
	}
	statusCard(glyph.Search, theme.TileOrange, "ripgrep", status, func() { a.toolButtons(r) })
	a.toolNote(r)
}

var gitUpdateModes = []string{"merge", "rebase", "ff-only"}
var gitIncomingModes = []string{"fetch", "ls-remote", "none"}
var gitFetchTagsModes = []string{"default", "all", "none"}

// versionControlPane is IntelliJ's Version Control -> Git settings: Update
// Project method, incoming-commit check strategy (Fetch / ls-remote / Off),
// Fetch tags mode, branch sync across roots, navigator Git colors, and
// workspace directory mappings.
func (a *App) versionControlPane() {
	heading(locales.GitSettingsUpdateFetch())
	card(
		a.choiceRow(locales.GitUpdateMethod(), locales.GitUpdateMethodDetail(), locales.GitUpdateMethod(),
			gitUpdateModes, a.gitUpdateMode, func(v string) { a.cfg.GitUpdateMode = v; a.settingsChanged() },
			locales.GitMerge(), locales.GitRebase(), locales.GitUpdateFFOnly()),
		a.choiceRow(locales.GitIncomingMode(), locales.GitIncomingModeDetail(), locales.GitIncomingMode(),
			gitIncomingModes, a.cfg.IncomingCheckMode, func(chosen string) {
				a.cfg.GitIncomingMode = chosen
				a.cfg.GitAutoFetch = chosen != "none"
				if chosen == "none" {
					a.git.unfetchedIncoming = false
				} else {
					a.git.lastFetch = time.Time{}
				}
				a.settingsChanged()
				if chosen != "none" {
					a.post.Post(func() { a.maybeFetchGit(time.Now()) })
				}
			}, locales.GitIncomingFetch(), locales.GitIncomingLsRemote(), locales.GitIncomingNone()),
		a.choiceRow(locales.GitFetchTags(), locales.GitFetchTagsDetail(), locales.GitFetchTags(),
			gitFetchTagsModes, a.cfg.FetchTagsMode, func(v string) { a.cfg.GitFetchTags = v; a.settingsChanged() },
			locales.GitFetchTagsDefault(), locales.GitFetchTagsAll(), locales.GitFetchTagsNone()),
	)
	heading(locales.GitSettingsBranchesUI())
	card(
		a.invertedSwitchRow(locales.GitAllRoots(), locales.GitAllRootsDetail(), &a.cfg.GitPerRootBranches, a.settingsChanged),
		a.switchRow(locales.MsgGitStatusInTheNavigator(), locales.GitFileNameColors(), locales.MsgGitStatus(), &a.cfg.GitStatus, a.settingsChanged),
	)
	heading(locales.GitDirectoryMappings())
	ui.Column().Style(s.Width(s.Fill)).Children(func() { a.live(a.gitMappingRows) })
}

// gitMappingRows are the repositories of the project, each to turn off,
// of Version Control.
func (a *App) gitMappingRows() {
	if a.root == "" || len(a.git.detected) == 0 {
		card(func() { labeled(locales.GitNoRoots(), "") })
		return
	}
	var rows []func()
	for i, root := range a.git.detected {
		rows = append(rows, func() {
			ui.Box().Style(s.Width(12), s.Height(12), s.Radius(3), s.Background(repoColor(i)))
			label := locales.GitProjectRoot()
			if rel, err := filepath.Rel(a.realRoot, root); err == nil && rel != "." {
				label = rel
			}
			detail := tildePath(root)
			if snap, ok := a.git.repositories[root]; ok {
				if snap.shallow {
					detail += " · " + locales.GitShallowBadge()
				}
				if snap.configLoaded && len(snap.remotes) == 0 {
					detail += " · " + locales.GitNoRemoteBadge()
				}
			}
			labeled(label, detail)
			ui.Switch(bindFunc(a, func() bool { return !slices.Contains(a.git.excluded, root) }, func(on bool) {
				if on {
					a.git.excluded = slices.DeleteFunc(a.git.excluded, func(r string) bool { return r == root })
				} else {
					a.git.excluded = append(a.git.excluded, root)
				}
				a.post.Post(a.refreshGit)
			}), "").Label(label)
		})
	}
	rows = append(rows, func() {
		labeled(locales.GitRescan(), locales.GitRescanDetail())
		ui.Button(locales.GitRescan()).Disabled(a.git.loading).OnClick(a.do(func() {
			a.git.scanned = time.Time{}
			a.post.Post(a.refreshGit)
		}))
	})
	card(rows...)
}

func (a *App) shortcutsPane() {
	rows := []struct{ what, mods, key string }{}
	for _, cmd := range commands() {
		rows = append(rows, struct{ what, mods, key string }{commandLabel(cmd.name), cmd.mods, cmd.key})
	}
	var fns []func()
	for _, r := range rows {
		fns = append(fns, func() {
			labeled(r.what, "")
			if r.key != "" {
				ui.Text(widget.KeyLabel(r.mods, r.key)).Style(s.TextColor(theme.Of().Muted), s.Padding(2, 8), s.Radius(6), s.Background(theme.Of().Pill))
			}
		})
	}
	card(fns...)
}

func (a *App) advancedPane() {
	dataDir, _ := appdir.ConfigPath()
	card(
		func() {
			labeled(locales.MsgConfigFile(), locales.MsgOpenRevtrailSConfigurationFile())
			ui.Button(locales.MsgOpen()).OnClick(a.do(func() {
				if p := a.cfg.Path(); p != "" {
					mygo.Shell.ShowItemInFolder(p)
				}
			}))
			ui.Text(a.cfg.Path()).Style(s.TextColor(theme.Of().Muted), s.FontSize(widget.FontSize(12)))
		},
		func() {
			labeled(locales.MsgDataFolder(), locales.MsgOpenRevtrailSApplicationDataFolder())
			ui.Text(dataDir).Style(s.TextColor(theme.Of().Muted), s.FontSize(widget.FontSize(12)))
		},
		func() {
			labeled(locales.MsgResetSettings(), locales.MsgResetAllSettingsToTheirDefaults())
			ui.Button(locales.MsgReset()).OnClick(a.do(func() {
				def := config.Load("")
				def.SetPath(a.cfg.Path())
				*a.cfg = *def
				a.settingsChanged()
			}))
		},
	)
}

func (a *App) aboutPane() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Image(appIcon).Style(s.Width(96), s.Height(96))
		ui.Text("Revtrail").Style(s.FontSize(widget.FontSize(20)), s.FontWeight(s.Bold))
		ui.Text(a.versionLabel()).Style(s.TextColor(theme.Of().Muted))
		ui.Text(locales.MsgFastFocusedReadingOfSourceCodeDrawnNatively()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
	})
	a.when(func() bool { return a.root != "" }, func() {
		card(func() { labeled(locales.MsgFolderOpen(), a.text(func() string { return tildePath(a.root) })) })
	})
}
