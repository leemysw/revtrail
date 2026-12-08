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
	tile      ui.Color // the icon's tile
	group     int      // panes of a group stand together in the sidebar
	keywords  string   // what finding settings matches, besides the title
}

var settingsPanes = []settingsPane{
	{"general", "General", glyph.Gear, theme.TileGray, 0, "reopen launch recent folders shell command install uninstall path cli autosave idle 自动保存 空闲"},
	{"appearance", "Appearance", glyph.Palette, theme.TileIndigo, 0, "appearance theme dark light interface custom font size 界面 字体 字号"},
	{"editor", "Editor", glyph.Lines, theme.TileBlue, 0, "font size line numbers relative soft wrap"},
	{"terminal", "Terminal", glyph.ShellPrompt, theme.TileGraphite, 0, "shell font size copy on select panel external ghostty rex seedmux codex hook selection 选区"},
	{"notifications", "Notifications", glyph.Bell, theme.TileOrange, 1, "notify waiting done failed sound dock badge bounce"},
	{"ai", "AI", glyph.ModelChip, theme.TilePurple, 1, "openai api key model git commit ai 模型 密钥 提交"},
	{"intelligence", "Code Intelligence", glyph.CodeIntelligence, theme.TileTeal, 1, "gopls tsrs typescript javascript js python ty clangd cmake language server go to definition hover trusted folders trust"},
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
	termFeaturesDraft   string
	editorFeaturesDraft string
	envDraft            string
	pane                string
	query               string
	back, forward       []string
	fontTarget          fontTarget
	fontButton          ui.Handle
	fontQuery           string
	fontFilter          int
	fontFamilies        []ui.FontFamily
	fontLoading         bool
	fontValuesSet       bool
	termWeight          float64
	termHeight          float64
	fontSize            float64
	termFontSize        float64
	lineNumbers         int
	serverInstall       string
	appearance          int
	languageChoice      int
	languageChoiceSet   bool
	sysFlagsLoaded      bool
	openAtLogin         bool
	autoChecks          bool
	terminalIcons       map[string]*ui.Bitmap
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

// changed tells the main window that a setting changed what it shows.
func (a *App) settingsChanged() {
	a.saveConfig()
	a.post.Post(func() {})
}

func (a *App) editorFont() ui.Font {
	f := ui.Font{
		Family:   a.cfg.FontFamily,
		Size:     float32(a.cfg.EditorFontSize()),
		Weight:   a.cfg.EditorFontWeight,
		Thicken:  a.cfg.EditorThicken,
		Features: strings.Join(a.cfg.EditorFontFeatures, ", "),
	}
	if a.cfg.EditorLineHeight > 0 {
		f.LineHeight = float32(a.cfg.EditorLineHeight)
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
	st.SoftWrap = a.cfg.SoftWrap
	st.LineNumbers = editor.LineNumbers(min(max(a.cfg.LineNumbers, 0), 2))
}

func (a *App) applyEditorPrefsAll() {
	for _, g := range a.groups() {
		for _, st := range g.eds {
			a.applyEditorPrefs(st)
		}
		for _, v := range g.diffs {
			for _, d := range v.diffStates() {
				a.applyDiffPrefs(d)
			}
		}
	}
}

func (a *App) applyDiffPrefs(diff *editor.DiffState) {
	diff.Font = a.editorFont()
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
func (a *App) settingsView(c *ui.Context) {
	a.applyAppearance(c)
	c.SetTheme(a.theme)
	s := &a.settings
	if s.pane == "" {
		s.pane = "general"
	}
	vibrant := c.Vibrancy()
	if vibrant {
		c.Root().Background(ui.Transparent)
	}
	if c.Shortcut(ui.Cmd, ui.KeyW) {
		a.host.CloseSettings()
	}
	bar := c.TitleBar()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		side := ui.Column(c).Width(240).Shrink(0).Padding(max(bar.Height, 40)+4, 10, 12, 10).Gap(1).DragWindow()
		if !vibrant {
			side.Background(theme.Of(c).Sidebar)
		}
		side.Children(func() { a.settingsSidebar(c) })
		content := ui.Column(c).Grow(1).Background(theme.Of(c).Settings).BorderWidth(0, 0, 0, 1).BorderColor(theme.Of(c).Hairline)
		content.Children(func() { a.settingsContent(c, bar) })
	})
}

func (a *App) settingsSidebar(c *ui.Context) {
	s := &a.settings
	ui.SearchField(c, &s.query).Label(locales.MsgSearchSettings()).Placeholder(locales.Search()).FillWidth().Height(28).Radius(14).Margin(0, 0, 10, 0)
	q := strings.ToLower(strings.TrimSpace(s.query))
	// The app's own row, as System Settings shows the account's.
	if q == "" {
		chosen := s.pane == "about"
		sidebarRow(c, chosen, "Revtrail", func() { a.settingsGo("about") }).Padding(6, 6).Gap(8).Children(func() {
			ui.Image(c, appIcon).Size(34, 34).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
				ui.Text(c, "Revtrail").FontSize(widget.FontSize(c, 13)).Bold().SingleLine().TextColor(rowText(chosen, theme.Of(c).Text))
				ui.Text(c, a.versionLabel()).FontSize(widget.FontSize(c, 11)).SingleLine().TextColor(rowText(chosen, theme.Of(c).Muted))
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
				ui.Box(c).Height(10)
			}
			group = p.group
		}
		chosen := s.pane == p.id
		sidebarRow(c.Key(p.id), chosen, p.title, func() { a.settingsGo(p.id) }).Children(func() {
			iconTile(c, p.icon, p.tile, 20)
			ui.Text(c, p.title).FontSize(widget.FontSize(c, 13)).SingleLine().Shrink(1).TextColor(rowText(chosen, theme.Of(c).Text))
		})
	}
	if shown == 0 {
		ui.Column(c).FillWidth().Padding(24, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.MsgNoResults()).Bold().TextColor(theme.Of(c).Muted)
			ui.Text(c, locales.MsgFor()+strings.TrimSpace(s.query)+"”").FontSize(widget.FontSize(c, 11)).TextColor(theme.Of(c).Dim).SingleLine()
		})
	}
	// Up and Down go from pane to pane, as in System Settings, unless
	// something else takes them, as a field being typed in.
	if up, down := c.Shortcut(0, ui.KeyUp), c.Shortcut(0, ui.KeyDown); up || down {
		a.settingsStep(q, up)
	}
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
func sidebarRow(c *ui.Context, chosen bool, label string, fn func()) ui.Element {
	row := ui.Row(c).FillWidth().Padding(5, 8).Gap(9).Radius(8).AlignItems(ui.Center).Label(label).
		Transition(ui.ElementTransition{Colors: true, Duration: 90 * time.Millisecond})
	switch {
	case chosen:
		row.Background(c.Theme().Accent).Shadow(0, 1, 2, 0, theme.Shade(0.12))
	case row.Pressed():
		row.Background(theme.Of(c).Pill.Mix(theme.Of(c).Text, 0.08))
	case row.Hovered():
		row.Background(theme.Of(c).Pill)
	}
	row.OnClick(fn)
	return row
}

// rowText is the color of a sidebar row's text: white on the accent.
func rowText(chosen bool, col ui.Color) ui.Color {
	if !chosen {
		return col
	}
	if col == theme.Dark.Muted || col == theme.Light.Muted {
		return theme.OnAccentMuted
	}
	return theme.OnAccent
}

// iconTile draws an icon white on a rounded tile of color, as System
// Settings' panes have them: lit from above, with a fine rim and shadow.
func iconTile(c *ui.Context, icon *ui.SVG, color ui.Color, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Radius(size*0.26).Center().
		LinearGradient(ui.LinearGradient{From: color.Mix(theme.OnAccent, 0.22), To: color.Mix(theme.Shade(1), 0.06), Angle: 180}).
		InsetShadow(0, 0.5, 0, 0, theme.Glow(0.28)).
		Shadow(0, 0.5, 1.5, 0, theme.Shade(0.22)).
		Children(func() { glyph.Draw(c, icon, size*0.62, theme.OnAccent) })
}

func (a *App) versionLabel() string {
	if a.version == "" {
		return "Settings"
	}
	return "Version " + a.version
}

func (a *App) settingsContent(c *ui.Context, bar ui.TitleBar) {
	s := &a.settings
	title := "Revtrail"
	for _, p := range settingsPanes {
		if p.id == s.pane {
			title = settingsPaneTitle(p.id)
		}
	}
	// The title bar: back and forward on a pill of glass, then the title.
	ui.Row(c).FillWidth().Height(max(bar.Height, settingsBarHeight)).Padding(0, 20, 0, 16).Gap(12).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Row(c).Height(32).Radius(16).Padding(0, 4).Gap(0).AlignItems(ui.Center).Material(glass.Glass{}).Children(func() {
			back := widget.IconButtonWithState(c, glyph.Back, "Back", "Back", false, len(s.back) == 0, 13)
			if back.Clicked() && len(s.back) > 0 {
				s.forward = append(s.forward, s.pane)
				s.pane, s.back = s.back[len(s.back)-1], s.back[:len(s.back)-1]
			}
			ui.Box(c).Size(1, 16).Background(theme.Of(c).Separator)
			fwd := widget.IconButtonWithState(c, glyph.Forward, "Forward", "Forward", false, len(s.forward) == 0, 13)
			if fwd.Clicked() && len(s.forward) > 0 {
				s.back = append(s.back, s.pane)
				s.pane, s.forward = s.forward[len(s.forward)-1], s.forward[:len(s.forward)-1]
			}
		})
		ui.Text(c, title).FontSize(widget.FontSize(c, 17)).Bold().SingleLine()
	})
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(4, 20, 24, 20).Gap(8).Children(func() {
			switch s.pane {
			case "general":
				a.generalPane(c)
			case "appearance":
				a.appearancePane(c)
			case "editor":
				a.editorPane(c)
			case "terminal":
				a.terminalPane(c)
			case "notifications":
				a.notificationsPane(c)
			case "ai":
				a.aiPane(c)
			case "intelligence":
				a.intelligencePane(c)
			case "vcs":
				a.versionControlPane(c)
			case "search":
				a.searchPane(c)
			case "shortcuts":
				a.shortcutsPane(c)
			case "advanced":
				a.advancedPane(c)
			default:
				a.aboutPane(c)
			}
		})
	})
}

// ----- Groups and rows -----

// card is a rounded group of settings; its rows are divided by lines.
func card(c *ui.Context, rows ...func()) {
	ui.Column(c).FillWidth().Radius(12).Background(theme.Of(c).Card).Padding(0, 14).Children(func() {
		for i, row := range rows {
			if i > 0 {
				ui.Box(c).Height(1).FillWidth().Background(theme.Of(c).Separator)
			}
			ui.Row(c.Key(i)).FillWidth().MinHeight(44).Padding(8, 0).Gap(12).AlignItems(ui.Center).Children(row)
		}
	})
}

// heading heads a group, as System Settings' section titles.
func heading(c *ui.Context, s string) {
	ui.Text(c, s).Bold().Padding(14, 4, 2, 4)
}

// labeled is a row's label and its description, which take the room
// before its control.
func labeled(c *ui.Context, label, detail string) {
	ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
		ui.Text(c, label)
		if detail != "" {
			ui.Text(c, detail).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted)
		}
	})
}

// statusCard is a card with a tile, a name, a status, and an action, as
// the server's at the top of the picture this follows.
func statusCard(c *ui.Context, icon *ui.SVG, tile ui.Color, name, status string, action func()) {
	ui.Row(c).FillWidth().Radius(12).Background(theme.Of(c).Card).Padding(12, 14).Gap(12).AlignItems(ui.Center).Children(func() {
		iconTile(c, icon, tile, 38)
		ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, name).Bold()
			ui.Text(c, status).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Muted)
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
