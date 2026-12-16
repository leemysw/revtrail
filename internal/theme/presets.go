// INPUT: 四套内置明/暗主题配色（IntelliJ 柔化版、YouMind、Rex Charcoal Atelier / Newsprint Fog、Rex Juniper Smoke / Coastal Linen）。
// OUTPUT: Preset 定义、Presets 列表、PresetID 归一化与 SetPreset 切换函数。
// POS: 多套护眼主题预设与各自编辑器语法高亮/控件色阶的集中定义；theme.go 由此初始化默认与当前调色板。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package theme

import (
	"reflect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

// Preset IDs persisted in config.json. Empty string means PresetIntelliJ.
const (
	PresetIntelliJ = "intellij"
	PresetYouMind  = "youmind"
	PresetAtelier  = "atelier"
	PresetJuniper  = "juniper"
)

// uiChrome holds the appearance-specific surface/border/selection colors used
// by theme.New to configure mygo's ui.Theme.
type uiChrome struct {
	border         s.Color
	selection      s.Color
	surface        s.Color
	surfaceHover   s.Color
	surfacePressed s.Color
}

// editorScheme holds the editor canvas and syntax token colors for one
// appearance of a preset.
type editorScheme struct {
	text              s.Color
	cursor            s.Color
	lineNumber        s.Color
	activeLineNumber  s.Color
	activeLine        s.Color
	selection         s.Color
	indentGuide       s.Color
	activeIndentGuide s.Color
	wrapGuide         s.Color
	whitespace        s.Color
	commentItalic     bool
	tokens            map[editor.TokenKind]string
}

// Preset is one named Light + Dark color scheme covering chrome, Markdown/PDF
// reading surfaces, highlighters, and editor syntax colors.
type Preset struct {
	ID          string
	Name        string
	Light       Palette
	Dark        Palette
	lightChrome uiChrome
	darkChrome  uiChrome
	lightEditor editorScheme
	darkEditor  editorScheme
	adaptive    Palette
	built       bool
}

var (
	presets      []Preset
	activePreset *Preset
)

func init() {
	presets = buildPresets()
	SetPreset(PresetIntelliJ)
}

// Presets returns all built-in color themes in display order.
func Presets() []Preset {
	out := make([]Preset, len(presets))
	copy(out, presets)
	return out
}

// PresetID normalizes a saved theme identifier to a known preset ID.
func PresetID(id string) string {
	for i := range presets {
		if presets[i].ID == id {
			return presets[i].ID
		}
	}
	return PresetIntelliJ
}

// SetPreset switches the active theme preset and updates Dark, Light, and Of.
func SetPreset(id string) string {
	id = PresetID(id)
	for i := range presets {
		if presets[i].ID == id {
			p := &presets[i]
			if !p.built {
				p.adaptive = makeAdaptive(p.Light, p.Dark)
				p.built = true
			}
			activePreset = p
			Dark = p.Dark
			Light = p.Light
			adaptive = &p.adaptive
			return id
		}
	}
	return PresetIntelliJ
}

func makeAdaptive(light, dark Palette) Palette {
	var p Palette
	lv, dv, pv := reflect.ValueOf(light), reflect.ValueOf(dark), reflect.ValueOf(&p).Elem()
	for i := range pv.NumField() {
		pv.Field(i).Set(reflect.ValueOf(s.LightDark(lv.Field(i).Interface().(s.Color), dv.Field(i).Interface().(s.Color))))
	}
	return p
}

// sharedDarkBase and sharedLightBase hold semantic colors that stay harmonized
// across all presets so LightDark pairs remain compact and well within mygo's
// 224 adaptive color pair budget.
func sharedDarkBase() Palette {
	return Palette{
		TabHover:           s.RGBA(0, 0, 0, 0),
		Err:                s.Hex("#D96B6B"),
		WarnBg:             s.Hex("#382F22"),
		InfoBg:             s.Hex("#243046"),
		Folder:             s.Hex("#6BA4D9"),
		Link:               s.RGBA(0x6c, 0x98, 0xca, 0.24),
		Match:              s.RGBA(0xd4, 0xa8, 0x42, 0.28),
		DropZone:           s.RGBA(0xff, 0xff, 0xff, 0.08),
		DropArea:           s.Hex("#366ACF40"),
		DropSlot:           s.Hex("#35538F88"),
		DropSlotEdge:       s.Hex("#6E9AD6"),
		WelcomeHover:       s.RGBA(0xff, 0xff, 0xff, 0.06),
		GitUntracked:       s.Hex("#D98C86"),
		GitAdded:           s.Hex("#78B57E"),
		GitModified:        s.Hex("#76A8DE"),
		GitDeleted:         s.Hex("#6F737A"),
		GitConflict:        s.Hex("#D66E6A"),
		GitIgnored:         s.Hex("#C7966B"),
		RefHead:            s.Hex("#DEC173"),
		RefLocal:           s.Hex("#6CA872"),
		RefRemote:          s.Hex("#AA8AD6"),
		RefTag:             s.Hex("#868A91"),
		Warn:               s.Hex("#DFB864"),
		Ok:                 s.Hex("#6BAE70"),
		DiagramNode:        s.Hex("#222427"),
		DiagramNodeEdge:    s.Hex("#7B9FC4"),
		DiagramLine:        s.Hex("#B8BCC4"),
		DiagramCluster:     s.Hex("#33363B"),
		DiagramClusterEdge: s.Hex("#FFFFFF33"),
		DiagramLabel:       s.Hex("#474A50"),
		DiagramNote:        s.Hex("#ECE2A8"),
		DiagramNoteEdge:    s.Hex("#A89E54"),
		DiagramNoteText:    s.Hex("#2E2D26"),
		// Clean, luminous highlighter fills + matching underline/dot accents.
		HighlightYellow:    s.RGBA(0xff, 0xc1, 0x26, 0.32),
		HighlightGreen:     s.RGBA(0x3e, 0xd4, 0x74, 0.28),
		HighlightBlue:      s.RGBA(0x4d, 0xa3, 0xff, 0.30),
		HighlightPink:      s.RGBA(0xf5, 0x69, 0xa2, 0.30),
		HighlightPurple:    s.RGBA(0xb3, 0x78, 0xfa, 0.30),
		HighlightYellowDot: s.Hex("#F2B930"),
		HighlightGreenDot:  s.Hex("#4AD47E"),
		HighlightBlueDot:   s.Hex("#5EA9FA"),
		HighlightPinkDot:   s.Hex("#F075A8"),
		HighlightPurpleDot: s.Hex("#BA85FA"),
		PDFSelection:       s.RGBA(0x64, 0x8f, 0xc4, 0.26),
		PDFSearchMatch:     s.RGBA(0xd4, 0xa2, 0x3e, 0.30),
		PDFSearchCurrent:   s.RGBA(0xd9, 0x82, 0x3b, 0.50),
	}
}

func sharedLightBase() Palette {
	return Palette{
		TabHover:           s.RGBA(0, 0, 0, 0),
		Err:                s.Hex("#C9414F"),
		WarnBg:             s.Hex("#FBF3DC"),
		InfoBg:             s.Hex("#E7F0FA"),
		Folder:             s.Hex("#4384C4"),
		Link:               s.RGBA(0x2e, 0x68, 0xad, 0.14),
		Match:              s.RGBA(0xe6, 0xbe, 0x3c, 0.38),
		DropZone:           s.RGBA(0, 0, 0, 0.06),
		DropArea:           s.Hex("#A0BDF840"),
		DropSlot:           s.Hex("#D4E2FF"),
		DropSlotEdge:       s.Hex("#6B95DC"),
		WelcomeHover:       s.RGBA(0, 0, 0, 0.05),
		GitUntracked:       s.Hex("#A93C4D"),
		GitAdded:           s.Hex("#207834"),
		GitModified:        s.Hex("#2355A8"),
		GitDeleted:         s.Hex("#6C707E"),
		GitConflict:        s.Hex("#C9303E"),
		GitIgnored:         s.Hex("#875624"),
		RefHead:            s.Hex("#D49518"),
		RefLocal:           s.Hex("#37894E"),
		RefRemote:          s.Hex("#7B54C4"),
		RefTag:             s.Hex("#6C707E"),
		Warn:               s.Hex("#B37612"),
		Ok:                 s.Hex("#288242"),
		DiagramNode:        s.Hex("#ECEEF8"),
		DiagramNodeEdge:    s.Hex("#8274B8"),
		DiagramLine:        s.Hex("#383B42"),
		DiagramCluster:     s.Hex("#F9F7DF"),
		DiagramClusterEdge: s.Hex("#ABA450"),
		DiagramLabel:       s.Hex("#E6E7EB"),
		DiagramNote:        s.Hex("#FAF1BA"),
		DiagramNoteEdge:    s.Hex("#ABA450"),
		DiagramNoteText:    s.Hex("#333330"),
		// Bright, clean editorial highlight fills + crisp underline/dot accents
		// (yellow produces luminous golden #FFE38F with #C28100 underline on light paper).
		HighlightYellow:    s.RGBA(0xff, 0xca, 0x28, 0.52),
		HighlightGreen:     s.RGBA(0x4c, 0xe0, 0x7a, 0.42),
		HighlightBlue:      s.RGBA(0x52, 0xad, 0xff, 0.38),
		HighlightPink:      s.RGBA(0xff, 0x78, 0xb2, 0.40),
		HighlightPurple:    s.RGBA(0xb4, 0x7e, 0xff, 0.38),
		HighlightYellowDot: s.Hex("#C28100"),
		HighlightGreenDot:  s.Hex("#1E9648"),
		HighlightBlueDot:   s.Hex("#1E74D4"),
		HighlightPinkDot:   s.Hex("#D13878"),
		HighlightPurpleDot: s.Hex("#8244D6"),
		PDFSelection:       s.RGBA(0x3a, 0x76, 0xc4, 0.22),
		PDFSearchMatch:     s.RGBA(0xe6, 0xa8, 0x2e, 0.32),
		PDFSearchCurrent:   s.RGBA(0xdc, 0x78, 0x28, 0.48),
	}
}

func buildPresets() []Preset {
	return []Preset{
		intellijPreset(),
		youMindPreset(),
		atelierPreset(),
		juniperPreset(),
	}
}

// intellijPreset keeps GoLand New UI's identity while softening harsh contrast,
// halation-prone white headings, pitch-black project tab strips, and electric links.
func intellijPreset() Preset {
	dFrame := s.Hex("#282A2E")
	d := sharedDarkBase()
	d.Editor = s.Hex("#1E1F22")
	d.CodeBlock = s.Hex("#282A2F")
	d.TitleBar = dFrame
	d.Sidebar = dFrame
	d.Toolbar = dFrame
	d.TabBar = dFrame
	d.ProjectTabBar = s.Hex("#222428")
	d.ProjectTabHover = s.Hex("#2A2D32")
	d.ProjectTabSeparator = s.Hex("#34373D")
	d.TabIndicator = s.Hex("#4D82D6")
	d.TabIndicatorInactive = s.Hex("#565A62")
	d.Separator = s.Hex("#36393F")
	d.Hairline = s.Hex("#23252A")
	d.Text = s.Hex("#D4D7DD")
	d.Muted = s.Hex("#9498A2")
	d.Dim = s.Hex("#6B707A")
	d.Pill = s.RGBA(0xff, 0xff, 0xff, 0.08)
	d.Popover = dFrame
	d.PopoverEdge = s.Hex("#41444B")
	d.WelcomeLeft = s.Hex("#282A2E")
	d.WelcomeRight = s.Hex("#1E1F22")
	d.WelcomeTile = s.Hex("#36393F")
	d.Settings = dFrame
	d.Card = s.RGBA(0xff, 0xff, 0xff, 0.045)
	d.SelectedRow = s.RGBA(0xff, 0xff, 0xff, 0.09)
	d.ListSelection = s.Hex("#2E4163")
	d.ListSelectionInactive = s.Hex("#3D4047")
	d.ReaderHeading = s.Hex("#DDE0E6")
	d.ReaderStrong = s.Hex("#D4D8DF")
	d.ReaderText = s.Hex("#C4C8D0")
	d.ReaderQuoteBar = s.Hex("#4C515E")
	d.ReaderQuoteText = s.Hex("#989EA9")
	d.ReaderLink = s.Hex("#7AA6DA")
	d.ReaderCanvas = s.Hex("#191A1D")
	d.ReaderPageBorder = s.Hex("#31343B")

	lFrame := s.Hex("#F2F4F7")
	l := sharedLightBase()
	l.Editor = s.Hex("#FAFBFD")
	l.CodeBlock = s.Hex("#EEF0F3")
	l.TitleBar = lFrame
	l.Sidebar = lFrame
	l.Toolbar = lFrame
	l.TabBar = lFrame
	l.ProjectTabBar = s.Hex("#E6E8ED")
	l.ProjectTabHover = s.Hex("#DCE0E7")
	l.ProjectTabSeparator = s.Hex("#CFD3DC")
	l.TabIndicator = s.Hex("#3B73CC")
	l.TabIndicatorInactive = s.Hex("#A5AAB8")
	l.Separator = s.Hex("#E5E7EC")
	l.Hairline = s.Hex("#E5E7EC")
	l.Text = s.Hex("#22252B")
	l.Muted = s.Hex("#656A78")
	l.Dim = s.Hex("#848996")
	l.Pill = s.RGBA(0, 0, 0, 0.05)
	l.Popover = s.Hex("#FCFDFE")
	l.PopoverEdge = s.Hex("#C6CAD4")
	l.WelcomeLeft = lFrame
	l.WelcomeRight = s.Hex("#FAFBFD")
	l.WelcomeTile = s.Hex("#E4E7EE")
	l.Settings = lFrame
	l.Card = s.RGBA(0, 0, 0, 0.035)
	l.SelectedRow = s.RGBA(0, 0, 0, 0.065)
	l.ListSelection = s.Hex("#D8E4F8")
	l.ListSelectionInactive = s.Hex("#DFE2E8")
	l.ReaderHeading = s.Hex("#1D2026")
	l.ReaderStrong = s.Hex("#242830")
	l.ReaderText = s.Hex("#2F333C")
	l.ReaderQuoteBar = s.Hex("#C2C7D0")
	l.ReaderQuoteText = s.Hex("#5D6370")
	l.ReaderLink = s.Hex("#2E68AD")
	l.ReaderCanvas = s.Hex("#ECEEF2")
	l.ReaderPageBorder = s.Hex("#D6DAE2")

	return Preset{
		ID:    PresetIntelliJ,
		Name:  "IntelliJ",
		Light: l,
		Dark:  d,
		darkChrome: uiChrome{
			border:         s.Hex("#4A4D54"),
			selection:      s.RGBA(0x4e, 0x74, 0xa6, 0.36),
			surface:        dFrame,
			surfaceHover:   s.Hex("#36393F"),
			surfacePressed: s.Hex("#40434A"),
		},
		lightChrome: uiChrome{
			border:         s.Hex("#C9CCD6"),
			selection:      s.Hex("#BFD8F7"),
			surface:        s.Hex("#FCFDFE"),
			surfaceHover:   s.Hex("#EFF1F5"),
			surfacePressed: s.Hex("#E4E7ED"),
		},
		darkEditor: editorScheme{
			text:              s.Hex("#BCBEC4"),
			cursor:            s.Hex("#CED0D6"),
			lineNumber:        s.Hex("#4B5059"),
			activeLineNumber:  s.Hex("#9EA1AA"),
			activeLine:        s.Hex("#25272C"),
			selection:         s.Hex("#2A4166"),
			indentGuide:       s.Hex("#303338"),
			activeIndentGuide: s.Hex("#5F626A"),
			wrapGuide:         s.Hex("#36393F"),
			whitespace:        s.Hex("#6B707A"),
			commentItalic:     false,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#CC9274", editor.TokenEscape: "#CC9274",
				editor.TokenType: "#C9854C", editor.TokenConstant: "#C9854C",
				editor.TokenFunction: "#6AA4DC", editor.TokenMeta: "#B09D79",
				editor.TokenNumber: "#49A8B3", editor.TokenProperty: "#BD82B5",
				editor.TokenString: "#72AB7A", editor.TokenRegexp: "#72AB7A", editor.TokenCode: "#72AB7A",
				editor.TokenComment: "#767A82", editor.TokenOperator: "#B8BAC0", editor.TokenPunctuation: "#B8BAC0",
				editor.TokenTag: "#CEB47C", editor.TokenAttribute: "#B8BAC0",
				editor.TokenHeading: "#BD82B5", editor.TokenLink: "#7AA6DA",
				editor.TokenInserted: "#78B57E", editor.TokenDeleted: "#D97B78", editor.TokenInvalid: "#DE6672",
			},
		},
		lightEditor: editorScheme{
			text:              s.Hex("#22252B"),
			cursor:            s.Hex("#1D2026"),
			lineNumber:        s.Hex("#A8AEBC"),
			activeLineNumber:  s.Hex("#6D7280"),
			activeLine:        s.Hex("#F1F4FA"),
			selection:         s.Hex("#BFD8F7"),
			indentGuide:       s.Hex("#E6E8EE"),
			activeIndentGuide: s.Hex("#ABB0BF"),
			wrapGuide:         s.Hex("#E6E8EE"),
			whitespace:        s.Hex("#B0B5C2"),
			commentItalic:     true,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#1D459E", editor.TokenEscape: "#1D459E",
				editor.TokenType: "#1D459E", editor.TokenConstant: "#1D459E",
				editor.TokenFunction: "#166278", editor.TokenMeta: "#22252B",
				editor.TokenNumber: "#2557C9", editor.TokenProperty: "#7C2A87",
				editor.TokenString: "#207834", editor.TokenRegexp: "#207834", editor.TokenCode: "#207834",
				editor.TokenComment: "#828691", editor.TokenOperator: "#22252B", editor.TokenPunctuation: "#22252B",
				editor.TokenTag: "#1D459E", editor.TokenAttribute: "#2557C9",
				editor.TokenHeading: "#1D459E", editor.TokenLink: "#2E68AD",
				editor.TokenInserted: "#207834", editor.TokenDeleted: "#BA303A", editor.TokenInvalid: "#D12636",
			},
		},
	}
}

// youMindPreset adapts YouMind's neutral graphite elevation steps (#141414 ->
// #1A1A1A -> #212121 -> #242424) and crisp #F7F7F7 / #FFFFFF light surfaces
// with soft borders and restrained accents.
func youMindPreset() Preset {
	dFrame := s.Hex("#141414")
	d := sharedDarkBase()
	d.Editor = s.Hex("#1A1A1A")
	d.CodeBlock = s.Hex("#242424")
	d.TitleBar = dFrame
	d.Sidebar = dFrame
	d.Toolbar = dFrame
	d.TabBar = dFrame
	d.ProjectTabBar = s.Hex("#121212")
	d.ProjectTabHover = s.Hex("#1E1E1E")
	d.ProjectTabSeparator = s.Hex("#282828")
	d.TabIndicator = s.Hex("#799CD4")
	d.TabIndicatorInactive = s.Hex("#525252")
	d.Separator = s.Hex("#282828")
	d.Hairline = s.Hex("#222222")
	d.Text = s.Hex("#D8D8D8")
	d.Muted = s.Hex("#949494")
	d.Dim = s.Hex("#6B6B6B")
	d.Pill = s.RGBA(0xff, 0xff, 0xff, 0.06)
	d.Popover = s.Hex("#212121")
	d.PopoverEdge = s.Hex("#343434")
	d.WelcomeLeft = dFrame
	d.WelcomeRight = s.Hex("#1A1A1A")
	d.WelcomeTile = s.Hex("#262626")
	d.Settings = dFrame
	d.Card = s.RGBA(0xff, 0xff, 0xff, 0.04)
	d.SelectedRow = s.RGBA(0xff, 0xff, 0xff, 0.08)
	d.ListSelection = s.Hex("#253952")
	d.ListSelectionInactive = s.Hex("#2E2E2E")
	d.ReaderHeading = s.Hex("#E0E0E0")
	d.ReaderStrong = s.Hex("#D9D9D9")
	d.ReaderText = s.Hex("#C8C8C8")
	d.ReaderQuoteBar = s.Hex("#424242")
	d.ReaderQuoteText = s.Hex("#969696")
	d.ReaderLink = s.Hex("#799CD4")
	d.ReaderCanvas = s.Hex("#141414")
	d.ReaderPageBorder = s.Hex("#2A2A2A")

	lFrame := s.Hex("#F7F7F7")
	l := sharedLightBase()
	l.Editor = s.Hex("#FFFFFF")
	l.CodeBlock = s.Hex("#F5F5F5")
	l.TitleBar = lFrame
	l.Sidebar = lFrame
	l.Toolbar = lFrame
	l.TabBar = lFrame
	l.ProjectTabBar = s.Hex("#EFEFEF")
	l.ProjectTabHover = s.Hex("#E6E6E6")
	l.ProjectTabSeparator = s.Hex("#DCDCDC")
	l.TabIndicator = s.Hex("#2F6BA8")
	l.TabIndicatorInactive = s.Hex("#B8B8BC")
	l.Separator = s.Hex("#EAEAEA")
	l.Hairline = s.Hex("#EBEBEB")
	l.Text = s.Hex("#1F1F1F")
	l.Muted = s.Hex("#666666")
	l.Dim = s.Hex("#8F8F8F")
	l.Pill = s.RGBA(0x02, 0x04, 0x1a, 0.05)
	l.Popover = s.Hex("#FFFFFF")
	l.PopoverEdge = s.Hex("#E0E0E2")
	l.WelcomeLeft = lFrame
	l.WelcomeRight = s.Hex("#FFFFFF")
	l.WelcomeTile = s.Hex("#EAEAEA")
	l.Settings = lFrame
	l.Card = s.RGBA(0x02, 0x04, 0x1a, 0.03)
	l.SelectedRow = s.RGBA(0x02, 0x04, 0x1a, 0.07)
	l.ListSelection = s.Hex("#DCEAF9")
	l.ListSelectionInactive = s.Hex("#E8E8EA")
	l.ReaderHeading = s.Hex("#1A1A1A")
	l.ReaderStrong = s.Hex("#222222")
	l.ReaderText = s.Hex("#2D2D2D")
	l.ReaderQuoteBar = s.Hex("#D2D2D4")
	l.ReaderQuoteText = s.Hex("#666666")
	l.ReaderLink = s.Hex("#0F60BD")
	l.ReaderCanvas = s.Hex("#F2F2F2")
	l.ReaderPageBorder = s.Hex("#E2E2E2")

	return Preset{
		ID:    PresetYouMind,
		Name:  "YouMind",
		Light: l,
		Dark:  d,
		darkChrome: uiChrome{
			border:         s.Hex("#343434"),
			selection:      s.RGBA(0x26, 0x4f, 0x78, 0.55),
			surface:        s.Hex("#212121"),
			surfaceHover:   s.Hex("#2A2A2A"),
			surfacePressed: s.Hex("#333333"),
		},
		lightChrome: uiChrome{
			border:         s.Hex("#DCDCE0"),
			selection:      s.Hex("#C2DFFF"),
			surface:        s.Hex("#FFFFFF"),
			surfaceHover:   s.Hex("#F2F2F4"),
			surfacePressed: s.Hex("#E8E8EC"),
		},
		darkEditor: editorScheme{
			text:              s.Hex("#CCCCCC"),
			cursor:            s.Hex("#DCDCDC"),
			lineNumber:        s.Hex("#525252"),
			activeLineNumber:  s.Hex("#9E9E9E"),
			activeLine:        s.Hex("#212121"),
			selection:         s.Hex("#264F78"),
			indentGuide:       s.Hex("#2A2A2A"),
			activeIndentGuide: s.Hex("#525252"),
			wrapGuide:         s.Hex("#282828"),
			whitespace:        s.Hex("#666666"),
			commentItalic:     false,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#D4977C", editor.TokenEscape: "#D4977C",
				editor.TokenType: "#D8B074", editor.TokenConstant: "#D8B074",
				editor.TokenFunction: "#799CD4", editor.TokenMeta: "#B5A382",
				editor.TokenNumber: "#6BB5B8", editor.TokenProperty: "#C39CC9",
				editor.TokenString: "#89B886", editor.TokenRegexp: "#89B886", editor.TokenCode: "#89B886",
				editor.TokenComment: "#6E7073", editor.TokenOperator: "#B4B4B4", editor.TokenPunctuation: "#B4B4B4",
				editor.TokenTag: "#D4B980", editor.TokenAttribute: "#B4B4B4",
				editor.TokenHeading: "#C39CC9", editor.TokenLink: "#799CD4",
				editor.TokenInserted: "#78B57E", editor.TokenDeleted: "#D97B78", editor.TokenInvalid: "#DE6672",
			},
		},
		lightEditor: editorScheme{
			text:              s.Hex("#1F1F1F"),
			cursor:            s.Hex("#1A1A1A"),
			lineNumber:        s.Hex("#B2B2B6"),
			activeLineNumber:  s.Hex("#666666"),
			activeLine:        s.Hex("#F7F9FC"),
			selection:         s.Hex("#C2DFFF"),
			indentGuide:       s.Hex("#ECECEE"),
			activeIndentGuide: s.Hex("#B8B8BC"),
			wrapGuide:         s.Hex("#EAEAEA"),
			whitespace:        s.Hex("#B8B8BC"),
			commentItalic:     true,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#2457A6", editor.TokenEscape: "#2457A6",
				editor.TokenType: "#2457A6", editor.TokenConstant: "#2457A6",
				editor.TokenFunction: "#1D6B7A", editor.TokenMeta: "#1F1F1F",
				editor.TokenNumber: "#2C60B8", editor.TokenProperty: "#7F3B8F",
				editor.TokenString: "#1E7A38", editor.TokenRegexp: "#1E7A38", editor.TokenCode: "#1E7A38",
				editor.TokenComment: "#8A8A8E", editor.TokenOperator: "#1F1F1F", editor.TokenPunctuation: "#1F1F1F",
				editor.TokenTag: "#2457A6", editor.TokenAttribute: "#2C60B8",
				editor.TokenHeading: "#2457A6", editor.TokenLink: "#0F60BD",
				editor.TokenInserted: "#1E7A38", editor.TokenDeleted: "#BA303A", editor.TokenInvalid: "#D12636",
			},
		},
	}
}

// atelierPreset pairs Rex's Charcoal Atelier (warm low-blue-light studio dark)
// with Newsprint Fog (matte editorial paper light).
func atelierPreset() Preset {
	dFrame := s.Hex("#1F1E1C")
	d := sharedDarkBase()
	d.Editor = s.Hex("#191817")
	d.CodeBlock = s.Hex("#242220")
	d.TitleBar = dFrame
	d.Sidebar = dFrame
	d.Toolbar = dFrame
	d.TabBar = dFrame
	d.ProjectTabBar = s.Hex("#151413")
	d.ProjectTabHover = s.Hex("#23211F")
	d.ProjectTabSeparator = s.Hex("#2E2C29")
	d.TabIndicator = s.Hex("#CFAE7A")
	d.TabIndicatorInactive = s.Hex("#5B5750")
	d.Separator = s.Hex("#302E2B")
	d.Hairline = s.Hex("#252320")
	d.Text = s.Hex("#D6D2CC")
	d.Muted = s.Hex("#98938B")
	d.Dim = s.Hex("#6E6A63")
	d.Pill = s.RGBA(0xf2, 0xec, 0xe2, 0.07)
	d.Popover = s.Hex("#242321")
	d.PopoverEdge = s.Hex("#3A3835")
	d.WelcomeLeft = dFrame
	d.WelcomeRight = s.Hex("#191817")
	d.WelcomeTile = s.Hex("#2E2C29")
	d.Settings = dFrame
	d.Card = s.RGBA(0xf2, 0xec, 0xe2, 0.045)
	d.SelectedRow = s.RGBA(0xf2, 0xec, 0xe2, 0.09)
	d.ListSelection = s.Hex("#3A3835")
	d.ListSelectionInactive = s.Hex("#2D2B28")
	d.ReaderHeading = s.Hex("#E0DCD5")
	d.ReaderStrong = s.Hex("#D8D3CC")
	d.ReaderText = s.Hex("#C8C3BC")
	d.ReaderQuoteBar = s.Hex("#524E48")
	d.ReaderQuoteText = s.Hex("#9B958C")
	d.ReaderLink = s.Hex("#8AA0B4")
	d.ReaderCanvas = s.Hex("#141312")
	d.ReaderPageBorder = s.Hex("#2D2B28")

	lFrame := s.Hex("#EAE9E4")
	l := sharedLightBase()
	l.Editor = s.Hex("#F4F3EF")
	l.CodeBlock = s.Hex("#E9E8E2")
	l.TitleBar = lFrame
	l.Sidebar = lFrame
	l.Toolbar = lFrame
	l.TabBar = lFrame
	l.ProjectTabBar = s.Hex("#E1DFD9")
	l.ProjectTabHover = s.Hex("#D8D6CF")
	l.ProjectTabSeparator = s.Hex("#CCCAC2")
	l.TabIndicator = s.Hex("#4F6D94")
	l.TabIndicatorInactive = s.Hex("#B0AEA6")
	l.Separator = s.Hex("#DDDCD5")
	l.Hairline = s.Hex("#E2E0D9")
	l.Text = s.Hex("#333331")
	l.Muted = s.Hex("#6A6963")
	l.Dim = s.Hex("#8C8A83")
	l.Pill = s.RGBA(0x33, 0x33, 0x31, 0.06)
	l.Popover = s.Hex("#F7F6F2")
	l.PopoverEdge = s.Hex("#CFCDC5")
	l.WelcomeLeft = lFrame
	l.WelcomeRight = s.Hex("#F4F3EF")
	l.WelcomeTile = s.Hex("#DFDDD6")
	l.Settings = lFrame
	l.Card = s.RGBA(0x33, 0x33, 0x31, 0.04)
	l.SelectedRow = s.RGBA(0x33, 0x33, 0x31, 0.08)
	l.ListSelection = s.Hex("#DDDCD3")
	l.ListSelectionInactive = s.Hex("#E4E3DB")
	l.ReaderHeading = s.Hex("#262624")
	l.ReaderStrong = s.Hex("#2E2E2C")
	l.ReaderText = s.Hex("#383835")
	l.ReaderQuoteBar = s.Hex("#BEBDB5")
	l.ReaderQuoteText = s.Hex("#6A6963")
	l.ReaderLink = s.Hex("#4F6D94")
	l.ReaderCanvas = s.Hex("#E8E7E1")
	l.ReaderPageBorder = s.Hex("#D4D3CB")

	return Preset{
		ID:    PresetAtelier,
		Name:  "Charcoal Atelier",
		Light: l,
		Dark:  d,
		darkChrome: uiChrome{
			border:         s.Hex("#3D3B37"),
			selection:      s.RGBA(0x8a, 0xa0, 0xb4, 0.28),
			surface:        s.Hex("#242321"),
			surfaceHover:   s.Hex("#2E2C29"),
			surfacePressed: s.Hex("#383632"),
		},
		lightChrome: uiChrome{
			border:         s.Hex("#CFCDC5"),
			selection:      s.Hex("#D8D7CE"),
			surface:        s.Hex("#F7F6F2"),
			surfaceHover:   s.Hex("#ECEBE5"),
			surfacePressed: s.Hex("#E2E0D9"),
		},
		darkEditor: editorScheme{
			text:              s.Hex("#D0CCC5"),
			cursor:            s.Hex("#D96A4D"),
			lineNumber:        s.Hex("#54504A"),
			activeLineNumber:  s.Hex("#A39E96"),
			activeLine:        s.Hex("#21201E"),
			selection:         s.Hex("#3A3835"),
			indentGuide:       s.Hex("#2B2926"),
			activeIndentGuide: s.Hex("#58544E"),
			wrapGuide:         s.Hex("#302E2B"),
			whitespace:        s.Hex("#6E6A63"),
			commentItalic:     false,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#D96A4D", editor.TokenEscape: "#D96A4D",
				editor.TokenType: "#CFAE7A", editor.TokenConstant: "#CFAE7A",
				editor.TokenFunction: "#8AA0B4", editor.TokenMeta: "#B8A586",
				editor.TokenNumber: "#8FAFA8", editor.TokenProperty: "#B193A8",
				editor.TokenString: "#9AAB84", editor.TokenRegexp: "#9AAB84", editor.TokenCode: "#9AAB84",
				editor.TokenComment: "#78736C", editor.TokenOperator: "#B8B3AA", editor.TokenPunctuation: "#B8B3AA",
				editor.TokenTag: "#CFAE7A", editor.TokenAttribute: "#B8B3AA",
				editor.TokenHeading: "#B193A8", editor.TokenLink: "#8AA0B4",
				editor.TokenInserted: "#9AAB84", editor.TokenDeleted: "#D96A4D", editor.TokenInvalid: "#DF7563",
			},
		},
		lightEditor: editorScheme{
			text:              s.Hex("#333331"),
			cursor:            s.Hex("#B3402E"),
			lineNumber:        s.Hex("#A5A49D"),
			activeLineNumber:  s.Hex("#66655F"),
			activeLine:        s.Hex("#ECEBE6"),
			selection:         s.Hex("#DDDDD6"),
			indentGuide:       s.Hex("#E3E2DB"),
			activeIndentGuide: s.Hex("#B3B1A9"),
			wrapGuide:         s.Hex("#DDDCD5"),
			whitespace:        s.Hex("#AEACA4"),
			commentItalic:     true,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#B3402E", editor.TokenEscape: "#B3402E",
				editor.TokenType: "#987921", editor.TokenConstant: "#987921",
				editor.TokenFunction: "#4F6D94", editor.TokenMeta: "#333331",
				editor.TokenNumber: "#4D7F7C", editor.TokenProperty: "#85607F",
				editor.TokenString: "#5D7F52", editor.TokenRegexp: "#5D7F52", editor.TokenCode: "#5D7F52",
				editor.TokenComment: "#85847D", editor.TokenOperator: "#333331", editor.TokenPunctuation: "#333331",
				editor.TokenTag: "#B3402E", editor.TokenAttribute: "#4F6D94",
				editor.TokenHeading: "#85607F", editor.TokenLink: "#4F6D94",
				editor.TokenInserted: "#5D7F52", editor.TokenDeleted: "#B3402E", editor.TokenInvalid: "#C43B2B",
			},
		},
	}
}

// juniperPreset pairs Rex's Juniper Smoke (soothing muted sage charcoal dark)
// with Coastal Linen (warm linen paper light).
func juniperPreset() Preset {
	dFrame := s.Hex("#1D221E")
	d := sharedDarkBase()
	d.Editor = s.Hex("#171B18")
	d.CodeBlock = s.Hex("#212722")
	d.TitleBar = dFrame
	d.Sidebar = dFrame
	d.Toolbar = dFrame
	d.TabBar = dFrame
	d.ProjectTabBar = s.Hex("#141815")
	d.ProjectTabHover = s.Hex("#202621")
	d.ProjectTabSeparator = s.Hex("#2C342E")
	d.TabIndicator = s.Hex("#99BD9B")
	d.TabIndicatorInactive = s.Hex("#505C52")
	d.Separator = s.Hex("#2D362F")
	d.Hairline = s.Hex("#222924")
	d.Text = s.Hex("#CCD5CD")
	d.Muted = s.Hex("#8E9B90")
	d.Dim = s.Hex("#657268")
	d.Pill = s.RGBA(0xdc, 0xeb, 0xde, 0.07)
	d.Popover = s.Hex("#222823")
	d.PopoverEdge = s.Hex("#364038")
	d.WelcomeLeft = dFrame
	d.WelcomeRight = s.Hex("#171B18")
	d.WelcomeTile = s.Hex("#2B332D")
	d.Settings = dFrame
	d.Card = s.RGBA(0xdc, 0xeb, 0xde, 0.045)
	d.SelectedRow = s.RGBA(0xdc, 0xeb, 0xde, 0.09)
	d.ListSelection = s.Hex("#303A32")
	d.ListSelectionInactive = s.Hex("#28302A")
	d.ReaderHeading = s.Hex("#D8E0D9")
	d.ReaderStrong = s.Hex("#CED8CF")
	d.ReaderText = s.Hex("#BFC9C0")
	d.ReaderQuoteBar = s.Hex("#47544A")
	d.ReaderQuoteText = s.Hex("#8E9B90")
	d.ReaderLink = s.Hex("#8EA8C0")
	d.ReaderCanvas = s.Hex("#131714")
	d.ReaderPageBorder = s.Hex("#2A332C")

	lFrame := s.Hex("#F1ECE1")
	l := sharedLightBase()
	l.Editor = s.Hex("#FAF6EE")
	l.CodeBlock = s.Hex("#F0EAE0")
	l.TitleBar = lFrame
	l.Sidebar = lFrame
	l.Toolbar = lFrame
	l.TabBar = lFrame
	l.ProjectTabBar = s.Hex("#E7E1D4")
	l.ProjectTabHover = s.Hex("#DFD8C9")
	l.ProjectTabSeparator = s.Hex("#D2CBB9")
	l.TabIndicator = s.Hex("#2F8FA6")
	l.TabIndicatorInactive = s.Hex("#B8B3A7")
	l.Separator = s.Hex("#E3DDD0")
	l.Hairline = s.Hex("#E8E2D6")
	l.Text = s.Hex("#3D4652")
	l.Muted = s.Hex("#6E7580")
	l.Dim = s.Hex("#8F949C")
	l.Pill = s.RGBA(0x3d, 0x46, 0x52, 0.06)
	l.Popover = s.Hex("#FCF9F2")
	l.PopoverEdge = s.Hex("#D7D0C2")
	l.WelcomeLeft = lFrame
	l.WelcomeRight = s.Hex("#FAF6EE")
	l.WelcomeTile = s.Hex("#E6DFD2")
	l.Settings = lFrame
	l.Card = s.RGBA(0x3d, 0x46, 0x52, 0.04)
	l.SelectedRow = s.RGBA(0x3d, 0x46, 0x52, 0.075)
	l.ListSelection = s.Hex("#CBE5E8")
	l.ListSelectionInactive = s.Hex("#E4DFD4")
	l.ReaderHeading = s.Hex("#2D3540")
	l.ReaderStrong = s.Hex("#353E49")
	l.ReaderText = s.Hex("#424B56")
	l.ReaderQuoteBar = s.Hex("#C7C1B4")
	l.ReaderQuoteText = s.Hex("#6B737E")
	l.ReaderLink = s.Hex("#3A74AD")
	l.ReaderCanvas = s.Hex("#EFE9DD")
	l.ReaderPageBorder = s.Hex("#DDD6C7")

	return Preset{
		ID:    PresetJuniper,
		Name:  "Juniper Smoke",
		Light: l,
		Dark:  d,
		darkChrome: uiChrome{
			border:         s.Hex("#38423A"),
			selection:      s.RGBA(0x8e, 0xa8, 0xc0, 0.28),
			surface:        s.Hex("#222823"),
			surfaceHover:   s.Hex("#2B332D"),
			surfacePressed: s.Hex("#343E36"),
		},
		lightChrome: uiChrome{
			border:         s.Hex("#D4CDBE"),
			selection:      s.Hex("#CBE5E8"),
			surface:        s.Hex("#FCF9F2"),
			surfaceHover:   s.Hex("#F2ECE0"),
			surfacePressed: s.Hex("#E8E1D3"),
		},
		darkEditor: editorScheme{
			text:              s.Hex("#C5CFC6"),
			cursor:            s.Hex("#A9C7AD"),
			lineNumber:        s.Hex("#4C584F"),
			activeLineNumber:  s.Hex("#95A498"),
			activeLine:        s.Hex("#1F2520"),
			selection:         s.Hex("#303A32"),
			indentGuide:       s.Hex("#273029"),
			activeIndentGuide: s.Hex("#4E5B51"),
			wrapGuide:         s.Hex("#2D362F"),
			whitespace:        s.Hex("#657268"),
			commentItalic:     false,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#D59090", editor.TokenEscape: "#D59090",
				editor.TokenType: "#D3BB8B", editor.TokenConstant: "#D3BB8B",
				editor.TokenFunction: "#8EA8C0", editor.TokenMeta: "#B8B093",
				editor.TokenNumber: "#92BAB2", editor.TokenProperty: "#B39CBB",
				editor.TokenString: "#99BD9B", editor.TokenRegexp: "#99BD9B", editor.TokenCode: "#99BD9B",
				editor.TokenComment: "#6D7A70", editor.TokenOperator: "#B0BCB2", editor.TokenPunctuation: "#B0BCB2",
				editor.TokenTag: "#D3BB8B", editor.TokenAttribute: "#B0BCB2",
				editor.TokenHeading: "#B39CBB", editor.TokenLink: "#8EA8C0",
				editor.TokenInserted: "#99BD9B", editor.TokenDeleted: "#D59090", editor.TokenInvalid: "#DF8282",
			},
		},
		lightEditor: editorScheme{
			text:              s.Hex("#3D4652"),
			cursor:            s.Hex("#2F8FA6"),
			lineNumber:        s.Hex("#ADA99E"),
			activeLineNumber:  s.Hex("#6A727D"),
			activeLine:        s.Hex("#F3EEE3"),
			selection:         s.Hex("#CBE5E8"),
			indentGuide:       s.Hex("#E7E1D5"),
			activeIndentGuide: s.Hex("#BDB7AA"),
			wrapGuide:         s.Hex("#E3DDD0"),
			whitespace:        s.Hex("#B6B0A4"),
			commentItalic:     true,
			tokens: map[editor.TokenKind]string{
				editor.TokenKeyword: "#C25547", editor.TokenEscape: "#C25547",
				editor.TokenType: "#AC8125", editor.TokenConstant: "#AC8125",
				editor.TokenFunction: "#3A74AD", editor.TokenMeta: "#3D4652",
				editor.TokenNumber: "#2F8FA6", editor.TokenProperty: "#91589A",
				editor.TokenString: "#57904D", editor.TokenRegexp: "#57904D", editor.TokenCode: "#57904D",
				editor.TokenComment: "#878B91", editor.TokenOperator: "#3D4652", editor.TokenPunctuation: "#3D4652",
				editor.TokenTag: "#C25547", editor.TokenAttribute: "#3A74AD",
				editor.TokenHeading: "#91589A", editor.TokenLink: "#3A74AD",
				editor.TokenInserted: "#57904D", editor.TokenDeleted: "#C25547", editor.TokenInvalid: "#CC4439",
			},
		},
	}
}
