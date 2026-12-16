// INPUT: config 设置项与编辑器 / 差异偏好。
// OUTPUT: 设置窗口框架、侧栏导航、通用设置卡片与偏好同步（具体面板拆至 settings_general.go / settings_tools.go）。
// POS: 设置窗口的主入口；改设置项时同步 config.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// The settings window, after macOS 27's System Settings: the panes in a
// sidebar over the window's material, with a field that finds settings,
// and each pane's settings in rounded groups under a title with back and
// forward on glass.

// settingsPane is a pane of the settings window.
type settingsPane struct {
	id, title string
	icon      *ui.SVG
	tile      style.Color // the icon's tile
	group     int         // panes of a group stand together in the sidebar
	keywords  string      // what finding settings matches, besides the title
}

var settingsPanes = []settingsPane{
	{"general", "General", glyph.Gear, theme.TileGray, 0, "reopen launch recent folders shell command install uninstall path cli autosave idle 自动保存 空闲"},
	{"appearance", "Appearance", glyph.Palette, theme.TileIndigo, 0, "appearance theme color scheme dark light intellij youmind atelier juniper interface custom font size 外观 主题 配色 护眼 界面 字体 字号"},
	{"editor", "Editor", glyph.Lines, theme.TileBlue, 0, "font size line numbers relative soft wrap"},
	{"terminal", "Terminal", glyph.ShellPrompt, theme.TileGraphite, 0, "shell font size copy on select panel external ghostty rex seedmux codex agy antigravity hook selection 选区"},
	{"notifications", "Notifications", glyph.Bell, theme.TileOrange, 1, "notify waiting done failed sound dock badge bounce"},
	{"ai", "AI", glyph.ModelChip, theme.TilePurple, 1, "openai api key model git commit ai 模型 密钥 提交"},
	{"go", "Go", glyph.FileSVG("lang-go", true), theme.TileGo, 1, "go golang goroot gopath sdk toolchain version modules goproxy goprivate goflags environment 环境 版本 代理"},
	{"python", "Python Interpreter", glyph.FileSVG("lang-python", true), theme.TilePython, 1, "python interpreter venv virtualenv conda pyenv uv poetry packages pip environment 解释器 虚拟环境 包"},
	{"intelligence", "Code Intelligence", glyph.CodeIntelligence, theme.TileTeal, 1, "gopls tsrs typescript javascript python ty clangd cmake language server go to definition hover trusted folders trust"},
	{"vcs", "Version Control", glyph.Git, theme.TileGit, 1, "git vcs directory mappings roots repositories update project merge rebase fast-forward branch operations all roots fetch tags ls-remote incoming status shallow 版本控制 仓库 目录映射 更新 分支 拉取 标签 后台 状态"},
	{"search", "Search", glyph.Search, theme.TileOrange, 1, "ripgrep rg find open quickly files"},
	{"advanced", "Advanced", glyph.Wrench, theme.TileGray, 2, "config reset data folder"},
	{"shortcuts", "Shortcuts", glyph.Command, theme.TileDarkGray, 2, "keys keyboard"},
}

// settingsState is the settings window's own state.
type settingsState struct {
	ai                  *aiSettings
	shellCommandMessage string
	codexHookMessage    string
	agyHookMessage      string
	pane                string
	query               *ui.Signal[string] // what finding settings looks for
	back, forward       []string
	fontTarget          fontTarget
	fontFilter0         int // the font popover's filter as it opens: 0 monospaced, 1 all
	fontFamilies        []ui.FontFamily
	fontLoading         bool
	serverInstall       string
	sysFlagsLoaded      bool
	openAtLogin         bool
	autoChecks          bool
	terminalIcons       map[string]*ui.Bitmap
	golang              goSettings
	python              pythonSettings
}

func (a *App) settingsGo(pane string) {
	s := &a.settings
	if pane == s.pane {
		return
	}
	s.back = append(s.back, s.pane)
	s.forward = nil
	s.pane = pane
}

// settingsChanged saves the settings; the windows follow them.
func (a *App) settingsChanged() {
	a.saveConfig()
	a.touch()
}

func (a *App) editorFont() editor.Font {
	f := editor.Font{
		Family:   a.cfg.FontFamily,
		Size:     float32(a.cfg.EditorFontSize()),
		Weight:   a.cfg.EditorFontWeight,
		Features: strings.Join(a.cfg.EditorFontFeatures, ", "),
	}
	if a.cfg.EditorNoLigatures {
		if f.Features == "" {
			f.Features = "-liga, -calt"
		} else {
			f.Features = "-liga, -calt, " + f.Features
		}
	}
	return f
}

// applyEditorPrefs gives an editor the settings of the Editor pane.
func (a *App) applyEditorPrefs(st *editor.State) {
	st.Font = a.editorFont()
	st.LineHeight = float32(a.cfg.EditorLineHeight)
	// IntelliJ's right margin: a guide at the column, where soft wraps
	// break too when the editor is wider.
	margin := a.cfg.EditorRightMargin()
	st.SoftWrap, st.WrapColumn = a.cfg.SoftWrap, margin
	st.WrapGuides = nil
	if !a.cfg.NoRightMargin {
		st.WrapGuides = []int{margin}
	}
	st.LineNumbers = editor.LineNumbers(min(max(a.cfg.LineNumbers, 0), 2))
}

func (a *App) applyEditorPrefsAll() {
	for _, g := range a.groups() {
		for _, st := range g.eds {
			a.applyEditorPrefs(st)
			st.Refresh()
		}
		for _, v := range g.diffs {
			for _, d := range v.diffStates() {
				a.applyDiffPrefs(d)
				d.Refresh()
			}
		}
	}
}

func (a *App) applyDiffPrefs(diff *editor.DiffState) {
	diff.Font = a.editorFont()
	diff.LineHeight = float32(a.cfg.EditorLineHeight)
	diff.Wrap = a.cfg.SoftWrap
	diff.NoLineNumbers = a.cfg.LineNumbers == int(editor.LineNumbersOff)
	diff.Layout = editor.DiffSplit
	if a.cfg.DiffUnified {
		diff.Layout = editor.DiffUnified
	}
	if a.cfg.DiffLayout == "unified" {
		diff.Layout = editor.DiffUnified
	}
	if a.cfg.DiffLayout == "split" {
		diff.Layout = editor.DiffSplit
	}
}

// settingsView is the settings window's view.
func (a *App) settingsView() {
	c := ui.Current()
	a.appearance()
	st := &a.settings
	if st.pane == "" {
		st.pane = "general"
	}
	st.query = ui.NewSignal("")
	vibrant := c.Vibrancy()
	c.Root().Style(style.When(vibrant.Get, style.Background(style.Transparent)))
	// Escape closes it, as it does IntelliJ's Settings dialog.
	ui.Shortcut(ui.Cmd, ui.KeyW, a.host.CloseSettings)
	ui.Shortcut(0, ui.KeyEscape, a.host.CloseSettings)
	// Up and Down go from pane to pane, as in System Settings, unless
	// something else takes them, as a field being typed in.
	for _, up := range []bool{true, false} {
		key := ui.KeyDown
		if up {
			key = ui.KeyUp
		}
		ui.Shortcut(0, key, func() {
			defer a.touch()
			a.settingsStep(strings.ToLower(strings.TrimSpace(st.query.Peek())), up)
		})
	}
	bar := c.TitleBar()
	on(a, a.colorThemeKey, func(string) {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Width(240), style.NoShrink(true), style.Padding(func() style.Edges {
				return style.Edges{Top: max(bar.Get().Height, 40) + 4, Right: 10, Bottom: 12, Left: 10}
			}), style.Gap(1), style.When(func() bool { return !vibrant.Get() }, style.Background(theme.Of().Sidebar))).DragWindow().
				Children(a.settingsSidebar)
			ui.Column().Style(style.Grow(1), style.Background(theme.Of().Settings), style.BorderColor(theme.Of().Hairline), style.BorderWidth(0, 0, 0, 1)).
				Children(func() { a.settingsContent(bar) })
		})
	})
}

func (a *App) settingsSidebar() {
	st := &a.settings
	ui.SearchField(st.query).Placeholder(locales.Search()).Label(locales.MsgSearchSettings()).Style(style.Width(style.Fill), style.Height(28), style.Radius(14), style.Margin(0, 0, 10, 0))
	ui.DynamicOn(func() string { return strings.ToLower(strings.TrimSpace(st.query.Get())) }, func(q string) {
		// The app's own row, as System Settings shows the account's.
		if q == "" {
			chosen := a.flag(func() bool { return st.pane == "about" })
			sidebarRow(chosen, "Revtrail", a.do(func() { a.settingsGo("about") })).Style(style.Padding(6, 6), style.Gap(8)).Children(func() {
				ui.Image(appIcon).Style(style.Width(34), style.Height(34), style.NoShrink(true))
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(1)).Children(func() {
					ui.Text("Revtrail").Style(style.FontSize(widget.FontSize(13)), style.FontWeight(style.Bold), style.SingleLine(true), style.TextColor(rowText(chosen, theme.Of().Text)))
					ui.Text(a.versionLabel()).Style(style.FontSize(widget.FontSize(11)), style.SingleLine(true), style.TextColor(rowText(chosen, theme.Of().Muted)))
				})
			})
		}
		group := -1
		shown := 0
		for _, p := range settingsPanes {
			p.title = settingsPaneTitle(p.id)
			if q != "" && !strings.Contains(strings.ToLower(p.title+" "+p.keywords), q) {
				continue
			}
			shown++
			if p.group != group {
				if group >= 0 || q == "" {
					ui.Box().Style(style.Height(10))
				}
				group = p.group
			}
			chosen := a.flag(func() bool { return st.pane == p.id })
			sidebarRow(chosen, p.title, a.do(func() { a.settingsGo(p.id) })).Key(p.id).Children(func() {
				iconTile(p.icon, p.tile, 20)
				ui.Text(p.title).Style(style.FontSize(widget.FontSize(13)), style.SingleLine(true), style.Shrink(1), style.TextColor(rowText(chosen, theme.Of().Text)))
			})
		}
		if shown == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Padding(24, 8), style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Text(locales.MsgNoResults()).Style(style.FontWeight(style.Bold), style.TextColor(theme.Of().Muted))
				ui.Text(locales.MsgFor()+q+"”").Style(style.FontSize(widget.FontSize(11)), style.TextColor(theme.Of().Dim), style.SingleLine(true))
			})
		}
	})
}

// settingsStep goes to the pane above or below the one shown, among those
// the search leaves.
func (a *App) settingsStep(q string, up bool) {
	ids := []string{}
	if q == "" {
		ids = append(ids, "about")
	}
	for _, p := range settingsPanes {
		p.title = settingsPaneTitle(p.id)
		if q == "" || strings.Contains(strings.ToLower(p.title+" "+p.keywords), q) {
			ids = append(ids, p.id)
		}
	}
	i := slices.Index(ids, a.settings.pane)
	switch {
	case len(ids) == 0:
		return
	case i < 0:
		i = 0
	case up:
		i = max(i-1, 0)
	default:
		i = min(i+1, len(ids)-1)
	}
	a.settingsGo(ids[i])
}

// sidebarRow is a row of the settings sidebar, as System Settings': the
// pane shown in the accent color, its text white; one under the pointer
// faintly, and darker while pressed.
func sidebarRow(chosen func() bool, label string, fn func()) ui.Element {
	row := ui.Row().Style(style.Width(style.Fill), style.Padding(5, 8), style.Gap(9), style.Radius(8), style.Align(style.Center), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
		style.Dynamic(func() style.Attr {
			if chosen() {
				return style.Of(style.Background(style.Palette.Accent), style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: theme.Shade(0.12)}))
			}
			return style.Of(style.Hover(style.Background(theme.Of().Pill)), style.Pressed(style.Background(theme.Both(func(p *theme.Palette) style.Color { return p.Pill.Mix(p.Text, 0.08) }))))
		})).Label(label)
	row.OnClick(fn)
	return row
}

// rowText is the color of a sidebar row's text: white on the accent.
func rowText(chosen func() bool, col style.Color) func() style.Color {
	return func() style.Color {
		if !chosen() {
			return col
		}
		if col == theme.Of().Muted {
			return theme.OnAccentMuted
		}
		return theme.OnAccent
	}
}

// iconTile draws an icon white on a rounded tile of color, as System
// Settings' panes have them: lit from above, with a fine rim and shadow.
func iconTile(icon *ui.SVG, color style.Color, size float32) {
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size*0.26), style.Align(style.Center), style.Justify(style.Center), ui.GradientFill(ui.LinearGradient{From: color.Mix(theme.OnAccent, 0.22), To: color.Mix(theme.Shade(1), 0.06), Angle: 180}), style.Shadow(style.BoxShadow{X: 0, Y: 0.5, Blur: 0, Spread: 0, Color: theme.Glow(0.28), Inset: true}, style.BoxShadow{X: 0, Y: 0.5, Blur: 1.5, Spread: 0, Color: theme.Shade(0.22)})).
		Children(func() { glyph.Draw(icon, size*0.62, theme.OnAccent) })
}

func (a *App) versionLabel() string {
	if a.version == "" {
		return "Settings"
	}
	return "Version " + a.version
}

func (a *App) settingsContent(bar ui.Reader[ui.TitleBar]) {
	st := &a.settings
	title := a.text(func() string {
		for _, p := range settingsPanes {
			if p.id == st.pane {
				return settingsPaneTitle(p.id)
			}
		}
		return "Revtrail"
	})
	// The title bar: back and forward on a pill of glass, then the title.
	ui.Row().Style(style.Width(style.Fill), style.Height(func() float32 { return max(bar.Get().Height, settingsBarHeight) }), style.Padding(0, 20, 0, 16), style.Gap(12), style.Align(style.Center)).DragWindow().Children(func() {
		ui.Row().Style(style.Height(32), style.Radius(16), style.Padding(0, 4), style.Gap(0), style.Align(style.Center)).Material(glass.Glass{}).Children(func() {
			widget.IconButtonWithState(glyph.Back, "Back", "Back", false, a.flag(func() bool { return len(st.back) == 0 }), 13).OnClick(a.do(func() {
				if len(st.back) > 0 {
					st.forward = append(st.forward, st.pane)
					st.pane, st.back = st.back[len(st.back)-1], st.back[:len(st.back)-1]
				}
			}))
			ui.Box().Style(style.Width(1), style.Height(16), style.Background(theme.Of().Separator))
			widget.IconButtonWithState(glyph.Forward, "Forward", "Forward", false, a.flag(func() bool { return len(st.forward) == 0 }), 13).OnClick(a.do(func() {
				if len(st.forward) > 0 {
					st.back = append(st.back, st.pane)
					st.pane, st.forward = st.forward[len(st.forward)-1], st.forward[:len(st.forward)-1]
				}
			}))
		})
		ui.Text(title).Style(style.FontSize(widget.FontSize(17)), style.FontWeight(style.Bold), style.SingleLine(true))
	})
	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(4, 20, 24, 20), style.Gap(8)).Children(func() {
			on(a, func() string { return st.pane }, func(pane string) {
				switch pane {
				case "general":
					a.generalPane()
				case "appearance":
					a.appearancePane()
				case "editor":
					a.editorPane()
				case "terminal":
					a.terminalPane()
				case "notifications":
					a.notificationsPane()
				case "ai":
					a.aiPane()
				case "go":
					a.goPane()
				case "python":
					a.pythonPane()
				case "intelligence":
					a.intelligencePane()
				case "vcs":
					a.versionControlPane()
				case "search":
					a.searchPane()
				case "shortcuts":
					a.shortcutsPane()
				case "advanced":
					a.advancedPane()
				default:
					a.aboutPane()
				}
			})
		})
	})
}

// ----- Groups and rows -----

// card is a rounded group of settings; its rows are divided by lines.
func card(rows ...func()) {
	ui.Column().Style(style.Width(style.Fill), style.Radius(12), style.Background(theme.Of().Card), style.Padding(0, 14)).Children(func() {
		for i, row := range rows {
			if i > 0 {
				ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(theme.Of().Separator))
			}
			ui.Row().Style(style.Align(style.Stretch)).Key(i).Style(style.Width(style.Fill), style.MinHeight(44), style.Padding(8, 0), style.Gap(12), style.Align(style.Center)).Children(row)
		}
	})
}

// heading heads a group, as System Settings' section titles.
func heading(s string) {
	ui.Text(s).Style(style.FontWeight(style.Bold), style.Padding(14, 4, 2, 4))
}

// labeled is a row's label and its description, which take the room
// before its control.
func labeled[L, V style.StringValue](label L, detail V) {
	ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(2)).Children(func() {
		ui.Text(label)
		if d, ok := any(detail).(string); !ok || d != "" {
			ui.Text(detail).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted))
		}
	})
}

// statusCard is a card with a tile, a name, a status, and an action, as
// the server's at the top of the picture this follows.
func statusCard[V style.StringValue](icon *ui.SVG, tile style.Color, name string, status V, action func()) {
	ui.Row().Style(style.Width(style.Fill), style.Radius(12), style.Background(theme.Of().Card), style.Padding(12, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
		iconTile(icon, tile, 38)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(2)).Children(func() {
			ui.Text(name).Style(style.FontWeight(style.Bold))
			ui.Text(status).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted))
		})
		if action != nil {
			action()
		}
	})
}

func ignoredList() []string { return workspace.IgnoredNames() }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func parseCSV(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func settingsPaneTitle(id string) string {
	switch id {
	case "general":
		return locales.General()
	case "appearance":
		return locales.Appearance()
	case "editor":
		return locales.Editor()
	case "terminal":
		return locales.Terminal()
	case "notifications":
		return locales.Notifications()
	case "ai":
		return "AI"
	case "go":
		return "Go"
	case "python":
		return locales.PythonInterpreter()
	case "intelligence":
		return locales.CodeIntelligence()
	case "vcs":
		return locales.VersionControl()
	case "advanced":
		return locales.Advanced()
	case "search":
		return locales.Search()
	case "shortcuts":
		return locales.Shortcuts()
	case "about":
		return locales.About()
	}
	return id
}
