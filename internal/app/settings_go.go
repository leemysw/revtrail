// INPUT: config 的 GoRoot / GoPath / GoSDKs / GoEnv，goenv 发现的本机 Go SDK 与 PATH 上 go 的 GOROOT / GOPATH。
// OUTPUT: 设置里的 Go 面板（GOROOT 选择与添加本地 SDK、GOPATH、Go Modules 环境变量），goEnv 给 gopls、go 任务与托管 gopls 安装的 Go 环境；改动后重启 gopls。
// POS: GoLand 的 Go › GOROOT / GOPATH / Go Modules 设置在 Revtrail 里的对应。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/goenv"
	"revtrail/internal/shellpath"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// goSettings is what the Go pane found: the SDKs on this machine and the
// go command's own GOROOT and GOPATH.
type goSettings struct {
	sdks            []goenv.SDK
	system          goenv.SDK // the GOROOT of the go command on PATH
	systemPath      string
	loading, loaded bool
	err             string
	restart         int // counts the changes, so that only the last restarts gopls
}

// goEnv is the Go environment of the settings.
func (a *App) goEnv() goenv.Settings {
	return goenv.Settings{GOROOT: a.cfg.GoRoot, GOPATH: a.cfg.GoPath, Env: slices.Clone(a.cfg.GoEnv)}
}

// loadGoSDKs looks for the Go SDKs in the background.
func (a *App) loadGoSDKs() {
	gs := &a.settings.golang
	if gs.loading {
		return
	}
	gs.loading = true
	extra := slices.Clone(a.cfg.GoSDKs)
	if a.cfg.GoRoot != "" {
		extra = append(extra, a.cfg.GoRoot)
	}
	post := a.post
	go func() {
		_ = shellpath.Wait(context.Background())
		root, gopath := goenv.System(context.Background())
		var system goenv.SDK
		if root != "" {
			system, _ = goenv.Inspect(root)
			extra = append(extra, root)
		}
		if gopath == "" {
			if home, err := os.UserHomeDir(); err == nil {
				gopath = filepath.Join(home, "go")
			}
		}
		home, _ := os.UserHomeDir()
		sdks := goenv.Discover(home, strings.Split(gopath, string(os.PathListSeparator))[0], extra...)
		post.Post(func() {
			gs.sdks, gs.system, gs.systemPath = sdks, system, gopath
			gs.loading, gs.loaded = false, true
		})
	}()
}

// goEnvChanged saves the settings and restarts gopls in the new
// environment, once typing stops.
func (a *App) goEnvChanged() {
	a.settingsChanged()
	gs := &a.settings.golang
	gs.restart++
	n, gen := gs.restart, a.gen
	post := a.post
	time.AfterFunc(600*time.Millisecond, func() {
		post.Post(func() {
			if gs.restart == n && a.gen == gen && a.root != "" {
				a.resetGoServer()
				a.openServerDocuments(a.langs[langGo].server)
			}
		})
	})
}

// addGoSDK asks for a folder and adds it as a Go SDK, chosen.
func (a *App) addGoSDK() {
	pick := a.host.PickFolder
	start := a.cfg.GoRoot
	go func() {
		p, err := pick(start)
		a.post.Post(func() {
			gs := &a.settings.golang
			switch {
			case err != nil:
				gs.err = locales.MsgCouldNotShowTheFolderDialog() + err.Error()
			case p != "":
				sdk, err := goenv.Inspect(p)
				if err != nil {
					gs.err = locales.GoSDKInvalid(p)
					return
				}
				gs.err = ""
				if !slices.Contains(a.cfg.GoSDKs, sdk.Root) {
					a.cfg.GoSDKs = append(slices.Clone(a.cfg.GoSDKs), sdk.Root)
				}
				if !slices.ContainsFunc(gs.sdks, func(s goenv.SDK) bool { return s.Root == sdk.Root }) {
					gs.sdks = append(slices.Clone(gs.sdks), sdk)
				}
				a.cfg.GoRoot = sdk.Root
				a.goEnvChanged()
			}
		})
	}()
}

// sdkLabel draws an SDK as GoLand's GOROOT field does: the Go icon, its
// version, then its folder dimmed.
func sdkLabel(version, root string) {
	glyph.File("x.go", 16).Style(style.NoShrink(true))
	ui.Text(version).Style(style.SingleLine(true), style.NoShrink(true))
	ui.Text(root).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1), style.Opacity(0.6))
}

func (a *App) goPane() {
	gs := &a.settings.golang
	if !gs.loaded {
		a.loadGoSDKs()
	}
	heading("GOROOT")
	card(func() {
		a.goRootPicker()
		widget.IconButton(glyph.Plus, locales.GoAddSDK(), locales.GoAddSDK(), false).OnClick(a.addGoSDK)
	})
	a.when(func() bool { return gs.err != "" }, func() {
		ui.Text(a.text(func() string { return gs.err })).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Err), style.Padding(0, 4))
	})
	footnote(locales.GoRootHint())
	heading("GOPATH")
	card(func() {
		ui.TextInput(bind(a, &a.cfg.GoPath, a.goEnvChanged)).
			Placeholder(a.text(func() string { return gs.systemPath })).Label("GOPATH").Style(style.Grow(1), style.MinWidth(0))
		ui.Button(locales.GoChoose()).OnClick(a.do(func() {
			pick, start := a.host.PickFolder, a.cfg.GoPath
			go func() {
				p, err := pick(start)
				a.post.Post(func() {
					if err == nil && p != "" {
						a.cfg.GoPath = p
						a.goEnvChanged()
					}
				})
			}()
		}))
	})
	footnote(locales.GoPathHint())
	heading("Go Modules")
	card(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			a.live(func() {
				for i, kv := range a.cfg.GoEnv {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Text(kv).Style(style.FontSize(widget.FontSize(12)), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
						ui.Button(locales.Remove()).Label(locales.MsgRemove() + kv).OnClick(a.do(func() {
							a.cfg.GoEnv = slices.Delete(slices.Clone(a.cfg.GoEnv), i, i+1)
							a.goEnvChanged()
						}))
					})
				}
			})
			draft := ui.NewSignal("")
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.TextInput(draft).Placeholder("GOPROXY=https://goproxy.cn,direct").Label(locales.MsgEnvironmentVariable()).Style(style.Grow(1), style.MinWidth(0))
				ui.Button(locales.MsgAdd()).OnClick(a.do(func() {
					if kv := strings.TrimSpace(draft.Peek()); strings.Contains(kv, "=") {
						a.cfg.GoEnv = append(slices.Clone(a.cfg.GoEnv), kv)
						draft.Set("")
						a.goEnvChanged()
					}
				}))
			})
		})
	})
	footnote(locales.GoEnvHint())
}

// goRootPicker is the GOROOT field: the go command's own SDK, then those
// found and added, newest first.
func (a *App) goRootPicker() {
	gs := &a.settings.golang
	sel := ui.SelectBase(bindFunc(a, func() string { return a.cfg.GoRoot }, func(v string) {
		a.cfg.GoRoot = v
		a.goEnvChanged()
	}))
	sel.Trigger.Label("GOROOT").Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Padding(6, 10), style.Radius(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			a.live(func() {
				version, root := a.goRootLabel(a.cfg.GoRoot)
				sdkLabel(version, root)
			})
		})
		glyph.Draw(glyph.Chevron, 10, theme.Of().Muted).Style(style.Rotate(90))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(4), style.Radius(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Color: theme.Shade(0.15)}))
		item := func(value string) {
			sel.Item(value).Label(value).Style(style.Gap(8), style.Padding(6, 10), style.Radius(6), style.Align(style.Center),
				style.Focused(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))).
				Children(func() {
					version, root := a.goRootLabel(value)
					sdkLabel(version, root)
				})
		}
		item("")
		for _, sdk := range gs.sdks {
			if sdk.Root != gs.system.Root {
				item(sdk.Root)
			}
		}
	})
}

// goRootLabel names a GOROOT choice: "" is the go command's own.
func (a *App) goRootLabel(root string) (version, folder string) {
	gs := &a.settings.golang
	if root == "" {
		switch {
		case gs.system.Root != "":
			return locales.GoSystemSDK(gs.system.Version), gs.system.Root
		case gs.loading || !gs.loaded:
			return locales.GoSystemSDK("…"), ""
		}
		return locales.GoNoSDK(), ""
	}
	for _, sdk := range gs.sdks {
		if sdk.Root == root {
			return "Go " + sdk.Version, sdk.Root
		}
	}
	if sdk, err := goenv.Inspect(root); err == nil {
		return "Go " + sdk.Version, sdk.Root
	}
	return locales.GoMissingSDK(), root
}

// footnote is the dimmed explanation under a card.
func footnote(text string) {
	ui.Text(text).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted), style.Padding(0, 4))
}
