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

func (a *App) intelligencePane(c *ui.Context) {
	heading(c, locales.LanguageServers())
	ui.Text(c, locales.IntelligenceDescription()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted).Padding(0, 4, 4, 4)
	goPath, goErr := findGopls(a.root)
	tsPath, tsErr := languages.FindTypeScript(a.root)
	pyPath, pyErr := findTy(a.root)
	clangPath, clangErr := languages.FindClangd(a.root)
	cmakePath, cmakeErr := languages.FindCMakeServer(a.root)
	ui.Column(c).FillWidth().Radius(12).Background(theme.Of(c).Card).Padding(0, 14).Children(func() {
		a.toolRow(c.Key("go"), toolRow{
			id: "gopls", language: "Go", server: "gopls",
			path: goPath, findErr: goErr, state: a.langs[langGo].state, serverErr: a.langs[langGo].err, retry: func() { a.retryServer(langGo) },
			managed: tools.GoplsExists(), install: a.installManagedGopls, remove: a.removeManagedGopls,
			installLabel: locales.MsgInstallGopls(), removeLabel: locales.MsgRemoveManagedGopls(), hint: tools.GoplsInstallCommand(),
		})
		ui.Box(c).Height(1).FillWidth().Background(theme.Of(c).Separator)
		a.toolRow(c.Key("typescript"), toolRow{
			id: "typescript", language: "TypeScript & JavaScript", server: "tsrs",
			path: tsPath, findErr: tsErr, state: a.langs[langTS].state, serverErr: a.langs[langTS].err, retry: func() { a.retryServer(langTS) },
			managed: languages.ManagedTypeScriptExists(), install: a.installManagedTypeScript, remove: a.removeManagedTypeScript,
			installLabel: locales.MsgInstallTypeScriptJavaScript(), removeLabel: locales.MsgRemoveManagedTypeScriptServer(),
			hint: "npm install -g tsrs@0.20.1-ts7.1.0-beta",
		})
		ui.Box(c).Height(1).FillWidth().Background(theme.Of(c).Separator)
		a.toolRow(c.Key("python"), toolRow{
			id: "ty", language: "Python", server: "ty",
			path: pyPath, findErr: pyErr, state: a.langs[langPython].state, serverErr: a.langs[langPython].err, retry: func() { a.retryServer(langPython) },
			managed: tools.TyExists(), install: a.installManagedTy, remove: a.removeManagedTy,
			installLabel: locales.MsgInstallTy(), removeLabel: locales.MsgRemoveManagedTy(), hint: tools.TyInstallCommand(),
		})
		ui.Box(c).Height(1).FillWidth().Background(theme.Of(c).Separator)
		a.toolRow(c.Key("clangd"), toolRow{id: "clangd", language: "C / C++ / Objective-C", server: "clangd", path: clangPath, findErr: clangErr, state: a.langs[langClang].state, serverErr: a.langs[langClang].err, retry: func() { a.retryServer(langClang) }, hint: "https://clangd.llvm.org/installation"})
		ui.Box(c).Height(1).FillWidth().Background(theme.Of(c).Separator)
		a.toolRow(c.Key("cmake"), toolRow{id: "cmake", language: "CMake", server: "cmake-language-server", path: cmakePath, findErr: cmakeErr, state: a.langs[langCMake].state, serverErr: a.langs[langCMake].err, retry: func() { a.retryServer(langCMake) }, hint: "pip install cmake-language-server"})
	})
	card(c, func() {
		labeled(c, locales.MsgJavaScriptIntelligence(), locales.MsgJavaScriptIntelligenceDetail())
		if ui.Switch(c, &a.cfg.JavaScript).Label(locales.MsgUseTsrsForJavaScript()).Changed() {
			a.settingsChanged()
		}
	})
	heading(c, locales.TrustedFolders())
	ui.Text(c, locales.TrustedDescription()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted).Padding(0, 4, 4, 4)
	if len(a.cfg.Trusted) == 0 {
		card(c, func() {
			labeled(c, locales.NoTrustedFolders(), locales.TrustedHint())
		})
		return
	}
	var rows []func()
	for _, p := range a.cfg.Trusted {
		rows = append(rows, func() {
			glyph.DrawFolder(c, 18)
			labeled(c, filepath.Base(p), tildePath(p))
			if ui.Button(c, locales.Remove()).Label(locales.MsgRemoveTrustedFolder() + p).Clicked() {
				a.cfg.Trusted = slices.DeleteFunc(a.cfg.Trusted, func(t string) bool { return t == p })
				a.settingsChanged()
			}
		})
	}
	card(c, rows...)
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
	managed              bool              // Revtrail's copy is there, even if it cannot run
	install              func(ui.Services) // installs Revtrail's copy
	remove               func(ui.Services) // removes Revtrail's copy
	installLabel         string            // what its Install button says, and is found by
	removeLabel          string            // what its Remove button is found by
	hint                 string            // how to install it without Revtrail
}

func (a *App) toolRow(c *ui.Context, r toolRow) {
	status, color := locales.Available(), theme.Of(c).Muted
	switch {
	case r.state == langserver.Failed:
		status, color = locales.Unavailable(), theme.Of(c).Err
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
	ui.Column(c).FillWidth().Padding(12, 0).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
				ui.Text(c, r.language).Bold().SingleLine().Shrink(1)
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					dot := theme.Of(c).Muted
					if r.state == langserver.Ready {
						dot = c.Theme().Accent
					} else if r.state == langserver.Failed {
						dot = theme.Of(c).Err
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(dot).Shrink(0)
					ui.Text(c, status).FontSize(widget.FontSize(c, 12)).TextColor(color).SingleLine().Shrink(0)
					ui.Text(c, "· "+detail).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted).SingleLine().Shrink(1).Tooltip(detail)
				})
			})
			a.toolButtons(c, r)
		})
		a.toolNote(c, r)
	})
}

func (a *App) toolButtons(c *ui.Context, r toolRow) {
	if a.serverJob && a.serverJobName == r.id {
		ui.Text(c, locales.Working()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted)
		return
	}
	services := c.Services()
	retry := func() {
		if r.state == langserver.Failed && ui.Button(c.Key("retry"), locales.Retry()).Label(locales.MsgRetry()+r.server).Clicked() {
			r.retry()
		}
	}
	switch {
	case r.managed:
		retry()
		ui.Button(c.Key("remove"), locales.Remove()).Label(r.removeLabel).OnClick(func() { r.remove(services) })
	case r.findErr != nil:
		if r.install != nil {
			ui.Button(c.Key("install"), locales.Install()).Label(r.installLabel).OnClick(func() { r.install(services) })
		}
		if r.hint != "" {
			label := locales.OtherWays()
			if a.settings.serverInstall == r.id {
				label = locales.Done()
			}
			if ui.Button(c.Key("ways"), label).Label(locales.MsgOtherWaysToInstall() + r.server).Clicked() {
				if a.settings.serverInstall == r.id {
					a.settings.serverInstall = ""
				} else {
					a.settings.serverInstall = r.id
				}
			}
		}
	default:
		retry()
	}
}

func (a *App) toolNote(c *ui.Context, r toolRow) {
	if a.serverJobName == r.id && a.serverJobErr != "" {
		ui.Text(c, a.serverJobErr).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Err)
	}
	if a.settings.serverInstall != r.id || r.findErr == nil || r.managed || r.hint == "" {
		return
	}
	ui.Column(c).FillWidth().Gap(6).Padding(2, 0, 2, 0).Children(func() {
		ui.Text(c, locales.InstallHint()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, r.hint).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Text).Grow(1).Shrink(1)
			services := c.Services()
			ui.Button(c.Key("copy"), locales.Copy()).Label(locales.MsgCopy() + r.server + locales.MsgInstallCommand()).OnClick(func() { services.WriteClipboard(r.hint) })
		})
	})
}

func (a *App) searchPane(c *ui.Context) {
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
	statusCard(c, glyph.Search, theme.TileOrange, "ripgrep", status, func() { a.toolButtons(c, r) })
	a.toolNote(c, r)
	heading(c, locales.MsgWhatIsSearched())
	card(c,
		func() {
			labeled(c, locales.MsgIgnoredFolders(), strings.Join(ignoredList(), ", ")+locales.MsgAndWhatGitignoreLeavesOut())
		},
		func() {
			labeled(c, locales.MsgOpenQuickly(), fmt.Sprintf(locales.MsgListsUpToDFilesByName(), maxQuickFiles))
		},
	)
}

var gitUpdateModes = []string{"merge", "rebase", "ff-only"}
var gitIncomingModes = []string{"fetch", "ls-remote", "none"}
var gitFetchTagsModes = []string{"default", "all", "none"}

// versionControlPane is IntelliJ's Version Control -> Git settings: Update
// Project method, incoming-commit check strategy (Fetch / ls-remote / Off),
// Fetch tags mode, branch sync across roots, navigator Git colors, and
// workspace directory mappings.
func (a *App) versionControlPane(c *ui.Context) {
	heading(c, locales.GitSettingsUpdateFetch())
	card(c,
		func() {
			labeled(c, locales.GitUpdateMethod(), locales.GitUpdateMethodDetail())
			mode := slices.Index(gitUpdateModes, a.gitUpdateMode())
			if ui.Segmented(c, &mode, locales.GitMerge(), locales.GitRebase(), locales.GitUpdateFFOnly()).Label(locales.GitUpdateMethod()).Changed() {
				a.cfg.GitUpdateMode = gitUpdateModes[mode]
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.GitIncomingMode(), locales.GitIncomingModeDetail())
			mode := slices.Index(gitIncomingModes, a.cfg.IncomingCheckMode())
			if ui.Segmented(c, &mode, locales.GitIncomingFetch(), locales.GitIncomingLsRemote(), locales.GitIncomingNone()).Label(locales.GitIncomingMode()).Changed() {
				chosen := gitIncomingModes[mode]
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
			}
		},
		func() {
			labeled(c, locales.GitFetchTags(), locales.GitFetchTagsDetail())
			mode := slices.Index(gitFetchTagsModes, a.cfg.FetchTagsMode())
			if ui.Segmented(c, &mode, locales.GitFetchTagsDefault(), locales.GitFetchTagsAll(), locales.GitFetchTagsNone()).Label(locales.GitFetchTags()).Changed() {
				a.cfg.GitFetchTags = gitFetchTagsModes[mode]
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.GitSettingsBranchesUI())
	card(c,
		func() {
			labeled(c, locales.GitAllRoots(), locales.GitAllRootsDetail())
			all := !a.cfg.GitPerRootBranches
			if ui.Switch(c, &all).Label(locales.GitAllRoots()).Changed() {
				a.cfg.GitPerRootBranches = !all
				a.settingsChanged()
			}
		},
		func() {
			labeled(c, locales.MsgGitStatusInTheNavigator(), locales.GitFileNameColors())
			if ui.Switch(c, &a.cfg.GitStatus).Label(locales.MsgGitStatus()).Changed() {
				a.settingsChanged()
			}
		},
	)
	heading(c, locales.GitDirectoryMappings())
	if a.root == "" || len(a.git.detected) == 0 {
		card(c, func() { labeled(c, locales.GitNoRoots(), "") })
		return
	}
	var rows []func()
	for i, root := range a.git.detected {
		rows = append(rows, func() {
			ui.Box(c).Size(12, 12).Radius(3).Background(repoColor(i))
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
			labeled(c, label, detail)
			on := !slices.Contains(a.git.excluded, root)
			if ui.Switch(c, &on).Label(label).Changed() {
				if on {
					a.git.excluded = slices.DeleteFunc(a.git.excluded, func(r string) bool { return r == root })
				} else {
					a.git.excluded = append(a.git.excluded, root)
				}
				a.post.Post(a.refreshGit)
			}
		})
	}
	rows = append(rows, func() {
		labeled(c, locales.GitRescan(), locales.GitRescanDetail())
		ui.Button(c, locales.GitRescan()).Disabled(a.git.loading).OnClick(func() {
			a.git.scanned = time.Time{}
			a.post.Post(a.refreshGit)
		})
	})
	card(c, rows...)
}

func (a *App) shortcutsPane(c *ui.Context) {
	rows := []struct{ what, mods, key string }{}
	for _, cmd := range commands() {
		rows = append(rows, struct{ what, mods, key string }{commandLabel(cmd.name), cmd.mods, cmd.key})
	}
	var fns []func()
	for _, r := range rows {
		fns = append(fns, func() {
			labeled(c, r.what, "")
			if r.key != "" {
				ui.Text(c, widget.KeyLabel(r.mods, r.key)).TextColor(theme.Of(c).Muted).Padding(2, 8).Radius(6).Background(theme.Of(c).Pill)
			}
		})
	}
	card(c, fns...)
}

func (a *App) advancedPane(c *ui.Context) {
	dataDir, _ := appdir.ConfigPath()
	card(c,
		func() {
			labeled(c, locales.MsgConfigFile(), locales.MsgOpenRevtrailSConfigurationFile())
			if ui.Button(c, locales.MsgOpen()).Clicked() {
				if p := a.cfg.Path(); p != "" {
					mygo.Shell.ShowItemInFolder(p)
				}
			}
			ui.Text(c, a.cfg.Path()).TextColor(theme.Of(c).Muted).FontSize(widget.FontSize(c, 12))
		},
		func() {
			labeled(c, locales.MsgDataFolder(), locales.MsgOpenRevtrailSApplicationDataFolder())
			ui.Text(c, dataDir).TextColor(theme.Of(c).Muted).FontSize(widget.FontSize(c, 12))
		},
		func() {
			labeled(c, locales.MsgResetSettings(), locales.MsgResetAllSettingsToTheirDefaults())
			if ui.Button(c, locales.MsgReset()).Clicked() {
				def := config.Load("")
				def.SetPath(a.cfg.Path())
				*a.cfg = *def
				a.settingsChanged()
			}
		},
	)
}

func (a *App) aboutPane(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(24, 0).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Image(c, appIcon).Size(96, 96)
		ui.Text(c, "Revtrail").FontSize(widget.FontSize(c, 20)).Bold()
		ui.Text(c, a.versionLabel()).TextColor(theme.Of(c).Muted)
		ui.Text(c, locales.MsgFastFocusedReadingOfSourceCodeDrawnNatively()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted)
	})
	if a.root != "" {
		card(c, func() { labeled(c, locales.MsgFolderOpen(), tildePath(a.root)) })
	}
}
