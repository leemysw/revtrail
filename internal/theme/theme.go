// INPUT: 外观（明 / 暗）与强调色。
// OUTPUT: Palette、Of（随外观解析的明暗色对）/ Both（两套调色板各自混色）/ For、New：两种外观的调色板及 ui / editor 主题。
// POS: 随外观变化的颜色，取自 GoLand New UI 主题（expUI_dark / expUI_light 与其编辑器配色）；不随外观变化的在 fixed.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package theme

import (
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Palette is the app's colors in one appearance, taken from GoLand's New
// UI themes (expUI_dark / expUI_light .theme.json and their editor
// schemes, in intellij.platform.ide.impl.jar); each value notes its key.
type Palette struct {
	Editor, Sidebar, TitleBar, Toolbar, TabBar, TabHover s.Color
	ProjectTabBar, ProjectTabHover, ProjectTabSeparator  s.Color
	Separator, Hairline                                  s.Color // Hairline: the boundaries between panels and split panes
	TabIndicator, TabIndicatorInactive                   s.Color // the selected editor tab's underline, in the focused group and the others
	Text, Muted, Dim, Err                                s.Color
	WarnBg, InfoBg, Pill                                 s.Color
	Folder, Link, Match                                  s.Color
	Popover, PopoverEdge, DropZone                       s.Color
	// DropArea washes where a tool window or a terminal tab dragged would
	// go; DropSlot and DropSlotEdge are the slot a stripe button dragged
	// would take, as IntelliJ's tool window drag and drop.
	DropArea, DropSlot, DropSlotEdge                     s.Color
	WelcomeLeft, WelcomeRight, WelcomeTile, WelcomeHover s.Color
	Settings, Card, SelectedRow                          s.Color
	CodeBlock                                            s.Color // code blocks of rendered Markdown (the preview's in dark only) and of hover documentation
	GitUntracked, GitAdded, GitModified, GitDeleted      s.Color
	GitConflict, GitIgnored, ListSelection               s.Color
	ListSelectionInactive                                s.Color // a list's selection while it has not the keyboard
	// RefHead, RefLocal, RefRemote and RefTag color the label icons of the
	// Git log's refs: the current branch, local and remote branches, tags.
	RefHead, RefLocal, RefRemote, RefTag s.Color
	Warn, Ok                             s.Color // the warning and all-clear marks of the inspection widget
	// Diagram* paint the Markdown preview's Mermaid and DOT diagrams in
	// the colors of Mermaid's default and dark themes, as IntelliJ's
	// preview shows them: nodes, their edges' lines, groups, notes and
	// the background behind an edge's text.
	DiagramNode, DiagramNodeEdge, DiagramLine        s.Color
	DiagramCluster, DiagramClusterEdge, DiagramLabel s.Color
	DiagramNote, DiagramNoteEdge, DiagramNoteText    s.Color
	// Reader* tune long-form Markdown and PDF reading comfort.
	ReaderHeading, ReaderText, ReaderQuoteBar, ReaderQuoteText s.Color
	ReaderCanvas, ReaderPageBorder                             s.Color
	// Highlight* are the five highlighter marker fills and saturated dot/underline accents.
	HighlightYellow, HighlightGreen, HighlightBlue, HighlightPink, HighlightPurple                s.Color
	HighlightYellowDot, HighlightGreenDot, HighlightBlueDot, HighlightPinkDot, HighlightPurpleDot s.Color
	PDFSelection, PDFSearchMatch, PDFSearchCurrent                                                s.Color
}

// Dark and Light are the two appearances the app draws.
var (
	darkFrame  = s.Hex("#2B2D30") // *.background, MainToolbar.background
	lightFrame = s.Hex("#F7F8FA") // *.background
	Dark       = Palette{
		Editor:                s.Hex("#1E1F22"), // editor scheme TEXT background, EditorTabs.background
		CodeBlock:             s.Hex("#303235"),
		TitleBar:              darkFrame,
		Sidebar:               darkFrame,
		Toolbar:               darkFrame,          // also MainWindow.Tab.selectedBackground
		TabBar:                darkFrame,          // tool window headers
		ProjectTabBar:         s.Hex("#131314"),   // MainWindow.Tab.background
		ProjectTabHover:       s.Hex("#1A1A1B"),   // MainWindow.Tab.hoverBackground
		ProjectTabSeparator:   darkFrame,          // MainWindow.Tab.separatorColor
		TabIndicator:          s.Hex("#3574F0"),   // *.underlineColor
		TabIndicatorInactive:  s.Hex("#5A5D63"),   // *.inactiveUnderlineColor
		TabHover:              s.RGBA(0, 0, 0, 0), // EditorTabs.hoverBackground
		Separator:             s.Hex("#393B40"),   // *.separatorColor
		Hairline:              s.Hex("#1E1F22"),   // *.borderColor
		Text:                  s.Hex("#DFE1E5"),   // *.foreground
		Muted:                 s.Hex("#9DA0A8"),   // StatusBar.Widget.foreground, ToolWindow.Button.foreground
		Dim:                   s.Hex("#6F737A"),   // *.infoForeground
		Err:                   s.Hex("#DB5C5C"),   // Label.errorForeground
		WarnBg:                s.Hex("#3D3223"),   // Notification.ToolWindow.warningBackground
		InfoBg:                s.Hex("#25324D"),   // editor scheme NOTIFICATION_BACKGROUND
		Pill:                  s.Hex("#FFFFFF16"), // ActionButton.hoverBackground
		Folder:                s.RGB(0x5a, 0xb0, 0xf7),
		Link:                  s.RGBA(0x0a, 0x84, 0xff, 0.28),
		Match:                 s.RGBA(0xff, 0xd6, 0x0a, 0.30),
		Popover:               darkFrame,        // Popup.background
		PopoverEdge:           s.Hex("#43454A"), // Popup.borderColor
		DropZone:              s.RGBA(0xff, 0xff, 0xff, 0.10),
		DropArea:              s.Hex("#366ACF4D"), // ToolWindow.DragAndDrop.areaBackground
		DropSlot:              s.Hex("#35538F99"), // ToolWindow.Button.DragAndDrop.buttonDropBackground
		DropSlotEdge:          s.Hex("#548AF7"),   // ToolWindow.Button.DragAndDrop.buttonDropBorderColor
		WelcomeLeft:           s.RGB(0x2a, 0x2a, 0x2c),
		WelcomeRight:          s.RGB(0x1e, 0x1e, 0x20),
		WelcomeTile:           s.RGB(0x3a, 0x3a, 0x3e),
		WelcomeHover:          s.RGBA(0xff, 0xff, 0xff, 0.07),
		Settings:              darkFrame,
		Card:                  s.RGBA(0xff, 0xff, 0xff, 0.05),
		SelectedRow:           s.RGBA(0xff, 0xff, 0xff, 0.10),
		GitUntracked:          s.RGB(0xe8, 0x8f, 0x89),
		GitAdded:              s.RGB(0x73, 0xbd, 0x79),
		GitModified:           s.RGB(0x70, 0xae, 0xff),
		GitDeleted:            s.RGB(0x6f, 0x73, 0x7a),
		GitConflict:           s.RGB(0xde, 0x6a, 0x66),
		GitIgnored:            s.RGB(0xd6, 0x9a, 0x6b),
		ListSelection:         s.Hex("#2E436E"), // *.selectionBackground
		ListSelectionInactive: s.Hex("#43454A"), // *.selectionInactiveBackground
		RefHead:               s.Hex("#F5D273"), // GitLog.headIconColor
		RefLocal:              s.Hex("#5FAD65"), // GitLog.localBranchIconColor
		RefRemote:             s.Hex("#B589EC"), // GitLog.remoteBranchIconColor
		RefTag:                s.Hex("#868A91"), // GitLog.tagIconColor
		Warn:                  s.Hex("#F2C55C"),
		Ok:                    s.Hex("#5FB865"),
		DiagramNode:           s.Hex("#1F2020"),   // mermaid dark mainBkg
		DiagramNodeEdge:       s.Hex("#81B1DB"),   // mermaid dark border1
		DiagramLine:           s.Hex("#CCCCCC"),   // mermaid dark lineColor
		DiagramCluster:        s.Hex("#474949"),   // mermaid dark clusterBkg
		DiagramClusterEdge:    s.Hex("#FFFFFF40"), // mermaid dark clusterBorder
		DiagramLabel:          s.Hex("#585858"),   // mermaid dark edgeLabelBackground
		DiagramNote:           s.Hex("#FFF5AD"),   // mermaid dark noteBkgColor
		DiagramNoteEdge:       s.Hex("#AAAA33"),
		DiagramNoteText:       s.Hex("#333333"), // mermaid dark noteTextColor
		ReaderHeading:         s.Hex("#F0F2F6"),
		ReaderText:            s.Hex("#D6DAE2"),
		ReaderQuoteBar:        s.Hex("#535866"),
		ReaderQuoteText:       s.Hex("#A6ACB8"),
		ReaderCanvas:          s.Hex("#18191C"),
		ReaderPageBorder:      s.Hex("#34373D"),
		HighlightYellow:       s.RGBA(0xf5, 0xc5, 0x24, 0.28),
		HighlightGreen:        s.RGBA(0x34, 0xd3, 0x99, 0.24),
		HighlightBlue:         s.RGBA(0x60, 0xa5, 0xfa, 0.28),
		HighlightPink:         s.RGBA(0xf4, 0x72, 0xb6, 0.28),
		HighlightPurple:       s.RGBA(0xc0, 0x84, 0xfc, 0.28),
		HighlightYellowDot:    s.Hex("#EAB308"),
		HighlightGreenDot:     s.Hex("#22C55E"),
		HighlightBlueDot:      s.Hex("#3B82F6"),
		HighlightPinkDot:      s.Hex("#EC4899"),
		HighlightPurpleDot:    s.Hex("#A855F7"),
		PDFSelection:          s.RGBA(0x4c, 0x8d, 0xf6, 0.34),
		PDFSearchMatch:        s.RGBA(0xf5, 0x9e, 0x0b, 0.38),
		PDFSearchCurrent:      s.RGBA(0xf9, 0x73, 0x16, 0.62),
	}

	Light = Palette{
		Editor:                s.RGB(0xff, 0xff, 0xff),
		CodeBlock:             s.Hex("#F0F1F2"), // Gray13
		TitleBar:              lightFrame,
		Sidebar:               lightFrame,
		Toolbar:               lightFrame,
		TabBar:                lightFrame,
		ProjectTabBar:         s.RGB(0xe4, 0xe4, 0xe6),
		ProjectTabHover:       s.RGB(0xda, 0xda, 0xdd),
		ProjectTabSeparator:   s.RGB(0xcc, 0xcc, 0xd0),
		TabIndicator:          s.Hex("#3574F0"), // *.underlineColor
		TabIndicatorInactive:  s.Hex("#A8ADBD"), // *.inactiveUnderlineColor
		TabHover:              s.RGBA(0, 0, 0, 0),
		Separator:             s.Hex("#EBECF0"), // *.separatorColor
		Hairline:              s.Hex("#EBECF0"), // *.borderColor
		Text:                  s.Hex("#000000"),
		Muted:                 s.Hex("#6C707E"), // StatusBar.Widget.foreground
		Dim:                   s.Hex("#818594"), // *.infoForeground
		Err:                   s.Hex("#DB3B4B"), // Label.errorForeground
		WarnBg:                s.RGB(0xff, 0xf4, 0xd4),
		InfoBg:                s.RGB(0xe3, 0xee, 0xfc),
		Pill:                  s.RGBA(0, 0, 0, 0.05),
		Folder:                s.RGB(0x2f, 0x8c, 0xe8),
		Link:                  s.RGBA(0x00, 0x7a, 0xff, 0.16),
		Match:                 s.RGBA(0xff, 0xcc, 0x00, 0.45),
		Popover:               s.RGB(0xff, 0xff, 0xff),
		PopoverEdge:           s.Hex("#B9BDC9"), // Popup.borderColor
		DropZone:              s.RGBA(0, 0, 0, 0.08),
		DropArea:              s.Hex("#A0BDF84D"), // ToolWindow.DragAndDrop.areaBackground
		DropSlot:              s.Hex("#D4E2FF"),   // ToolWindow.Button.DragAndDrop.buttonDropBackground
		DropSlotEdge:          s.Hex("#709CF5"),   // ToolWindow.Button.DragAndDrop.buttonDropBorderColor
		WelcomeLeft:           s.RGB(0xf5, 0xf5, 0xf7),
		WelcomeRight:          s.RGB(0xff, 0xff, 0xff),
		WelcomeTile:           s.RGB(0xe5, 0xe5, 0xea),
		WelcomeHover:          s.RGBA(0, 0, 0, 0.05),
		Settings:              s.RGB(0xf7, 0xf7, 0xf7),
		Card:                  s.RGBA(0, 0, 0, 0.04),
		SelectedRow:           s.RGBA(0, 0, 0, 0.07),
		GitUntracked:          s.RGB(0xb2, 0x32, 0x47),
		GitAdded:              s.RGB(0x06, 0x7d, 0x17),
		GitModified:           s.RGB(0x00, 0x33, 0xb3),
		GitDeleted:            s.RGB(0x6c, 0x70, 0x7e),
		GitConflict:           s.RGB(0xde, 0x1b, 0x2e),
		GitIgnored:            s.RGB(0x8c, 0x4f, 0x00),
		ListSelection:         s.RGB(0xd4, 0xe2, 0xff),
		ListSelectionInactive: s.Hex("#DFE1E5"),
		RefHead:               s.Hex("#FFAF0F"),
		RefLocal:              s.Hex("#369650"),
		RefRemote:             s.Hex("#834DF0"),
		RefTag:                s.Hex("#6C707E"),
		Warn:                  s.Hex("#C27D04"),
		Ok:                    s.Hex("#208A3C"),
		DiagramNode:           s.Hex("#ECECFF"), // mermaid default mainBkg
		DiagramNodeEdge:       s.Hex("#9370DB"), // mermaid default nodeBorder
		DiagramLine:           s.Hex("#333333"), // mermaid default lineColor
		DiagramCluster:        s.Hex("#FFFFDE"), // mermaid default clusterBkg
		DiagramClusterEdge:    s.Hex("#AAAA33"), // mermaid default clusterBorder
		DiagramLabel:          s.Hex("#E8E8E8"), // mermaid default edgeLabelBackground
		DiagramNote:           s.Hex("#FFF5AD"), // mermaid default noteBkgColor
		DiagramNoteEdge:       s.Hex("#AAAA33"), // mermaid default noteBorderColor
		DiagramNoteText:       s.Hex("#333333"), // mermaid default noteTextColor
		ReaderHeading:         s.Hex("#181A1F"),
		ReaderText:            s.Hex("#262930"),
		ReaderQuoteBar:        s.Hex("#C2C7D0"),
		ReaderQuoteText:       s.Hex("#5A606E"),
		ReaderCanvas:          s.Hex("#ECEEF2"),
		ReaderPageBorder:      s.Hex("#D6D9E0"),
		HighlightYellow:       s.RGBA(0xfe, 0xe4, 0x40, 0.48),
		HighlightGreen:        s.RGBA(0x4a, 0xde, 0x80, 0.38),
		HighlightBlue:         s.RGBA(0x60, 0xa5, 0xfa, 0.36),
		HighlightPink:         s.RGBA(0xf4, 0x72, 0xb6, 0.36),
		HighlightPurple:       s.RGBA(0xc0, 0x84, 0xfc, 0.36),
		HighlightYellowDot:    s.Hex("#CA8A04"),
		HighlightGreenDot:     s.Hex("#16A34A"),
		HighlightBlueDot:      s.Hex("#2563EB"),
		HighlightPinkDot:      s.Hex("#DB2777"),
		HighlightPurpleDot:    s.Hex("#9333EA"),
		PDFSelection:          s.RGBA(0x28, 0x76, 0xf5, 0.24),
		PDFSearchMatch:        s.RGBA(0xf5, 0x9e, 0x0b, 0.34),
		PDFSearchCurrent:      s.RGBA(0xf9, 0x73, 0x16, 0.56),
	}
)

// GitFileColor maps Git status to the filename color in the project tree and commit panel.
func (p *Palette) GitFileColor(status byte) s.Color {
	switch status {
	case 'U':
		return p.GitUntracked
	case 'A', 'C':
		return p.GitAdded
	case 'M', 'R', 'T':
		return p.GitModified
	case 'D':
		return p.GitDeleted
	case '!':
		return p.GitConflict
	default:
		return p.Text
	}
}

// Of returns the palette that follows the appearance: each color is a
// pair of Light's and Dark's, which resolves as it paints, so a style
// made once still shows the window's appearance. The accent is the
// theme's: s.Palette.Accent.
func Of() *Palette { return &adaptive }

// adaptive pairs Light's colors with Dark's.
var adaptive = func() Palette {
	var p Palette
	lv, dv, pv := reflect.ValueOf(Light), reflect.ValueOf(Dark), reflect.ValueOf(&p).Elem()
	for i := range pv.NumField() {
		pv.Field(i).Set(reflect.ValueOf(s.LightDark(lv.Field(i).Interface().(s.Color), dv.Field(i).Interface().(s.Color))))
	}
	return p
}()

// Both is the color f makes of each appearance's palette, following the
// appearance as Of's colors do: for a color mixed of the palette's, which
// Of's pairs cannot be mixed into.
func Both(f func(p *Palette) s.Color) s.Color { return s.LightDark(f(&Light), f(&Dark)) }

// For returns the palette of an appearance.
func For(dark bool) *Palette {
	if dark {
		return &Dark
	}
	return &Light
}

// New takes the desktop's theme, its appearance and accent, and gives the
// app's: the palette's colors, with the desktop's accent, contrast and
// text size, and the editors' theme with them.
func New(base *ui.Theme, textScale float32) (*ui.Theme, *editor.Theme) {
	p := For(base.Dark)
	t := *base // keeps the desktop's accent, contrast and text size
	t.Background = p.Editor
	t.Text = p.Text
	t.TextMuted = p.Muted
	t.Border = p.Separator
	if base.Dark {
		t.Border = s.Hex("#4E5157") // Component.borderColor: inputs and buttons
	} else {
		t.Border = s.Hex("#C9CCD6")
	}
	t.Spacing = 3
	t.ScrollbarWidth = 2
	t.FontSize = 13 * max(1, textScale)
	t.Radius = 6
	// IntelliJ's ide.tooltip.initialDelay: a tip waits for the pointer to rest.
	t.TooltipDelay = 1200 * time.Millisecond
	// Thumbs as faint as GoLand's, which barely stand out until used.
	t.Scrollbar = Glow(0.14)
	if !base.Dark {
		t.Scrollbar = Shade(0.16)
	}
	if base.Dark {
		t.Selection = s.RGB(0x3f, 0x63, 0x8b)
		t.Surface = darkFrame             // TextField.background, Button.startBackground
		t.SurfaceHover = s.Hex("#393B40") // *.hoverBackground
		t.SurfacePressed = s.Hex("#43454A")
	} else {
		t.Selection = s.RGB(0xb3, 0xd7, 0xff)
		t.Surface = s.RGB(0xff, 0xff, 0xff)
		t.SurfaceHover = s.RGB(0xf3, 0xf3, 0xf5)
		t.SurfacePressed = s.RGB(0xe6, 0xe6, 0xea)
	}
	ed := editor.DefaultTheme(&t)
	applyEditorColors(ed, base.Dark)
	return &t, ed
}

// codeColors are GoLand's colors of code (expUI_darkScheme.xml /
// expUI_lightScheme.xml, with the Go plugin's GoDarcula.xml): its
// language-neutral DEFAULT_* keys, and the Go ones where mygo's kinds are
// Go's. Type and Constant are Go's builtins (GO_BUILTIN_*), Function a
// declaration (DEFAULT_FUNCTION_DECLARATION), and Meta, besides
// annotations, a Go call (GO_*_FUNCTION_CALL), as syntax.For's Go tells
// them apart.
var codeColors = map[bool]map[editor.TokenKind]string{
	true: {
		editor.TokenKeyword: "#CF8E6D", editor.TokenEscape: "#CF8E6D",
		editor.TokenType: "#CC7832", editor.TokenConstant: "#CC7832",
		editor.TokenFunction: "#56A8F5", editor.TokenMeta: "#B09D79",
		editor.TokenNumber: "#2AACB8", editor.TokenProperty: "#C77DBB",
		editor.TokenString: "#6AAB73", editor.TokenRegexp: "#6AAB73", editor.TokenCode: "#6AAB73",
		editor.TokenComment: "#7A7E85", editor.TokenOperator: "#BCBEC4", editor.TokenPunctuation: "#BCBEC4",
		editor.TokenTag: "#D5B778", editor.TokenAttribute: "#BCBEC4",
		editor.TokenHeading: "#C77DBB", editor.TokenLink: "#56A8F5",
		editor.TokenInserted: "#73BD79", editor.TokenDeleted: "#E37774", editor.TokenInvalid: "#F75464",
	},
	false: {
		editor.TokenKeyword: "#0033B3", editor.TokenEscape: "#0037A6",
		editor.TokenType: "#0033B3", editor.TokenConstant: "#0033B3",
		editor.TokenFunction: "#00627A", editor.TokenMeta: "#080808",
		editor.TokenNumber: "#1750EB", editor.TokenProperty: "#871094",
		editor.TokenString: "#067D17", editor.TokenRegexp: "#067D17", editor.TokenCode: "#067D17",
		editor.TokenComment: "#8C8C8C", editor.TokenOperator: "#080808", editor.TokenPunctuation: "#080808",
		editor.TokenTag: "#0033B3", editor.TokenAttribute: "#174AD4",
		editor.TokenHeading: "#0033B3", editor.TokenLink: "#00627A",
		editor.TokenInserted: "#067D17", editor.TokenDeleted: "#C7222D", editor.TokenInvalid: "#F50000",
	},
}

// applyEditorColors gives an editor theme GoLand's editor scheme.
func applyEditorColors(ed *editor.Theme, dark bool) {
	if dark {
		ed.Text = s.Hex("#BCBEC4")             // TEXT
		ed.Cursor = s.Hex("#CED0D6")           // CARET_COLOR
		ed.LineNumber = s.Hex("#4B5059")       // LINE_NUMBERS_COLOR
		ed.ActiveLineNumber = s.Hex("#A1A3AB") // LINE_NUMBER_ON_CARET_ROW_COLOR
		ed.ActiveLine = s.Hex("#26282E")       // CARET_ROW_COLOR
		ed.Selection = s.Hex("#214283")        // SELECTION_BACKGROUND (Darcula)
		ed.IndentGuide = s.Hex("#313438")
		ed.ActiveIndentGuide = s.Hex("#666870")
		ed.WrapGuide = s.Hex("#393B40") // RIGHT_MARGIN_COLOR
		ed.Whitespace = s.Hex("#6F737A")
	} else {
		ed.Text = s.Hex("#080808")
		ed.Cursor = s.Hex("#000000")
		ed.LineNumber = s.Hex("#AEB3C2")
		ed.ActiveLineNumber = s.Hex("#767A8A")
		ed.ActiveLine = s.Hex("#F5F8FE")
		ed.Selection = s.Hex("#A6D2FF")
		ed.IndentGuide = s.Hex("#EBECF0")
		ed.ActiveIndentGuide = s.Hex("#AEB3C2")
		ed.WrapGuide = s.Hex("#EBECF0")
	}
	ed.InactiveSelection = ed.Selection.Alpha(0.55)
	for kind := range ed.Tokens {
		ed.Tokens[kind] = editor.TokenStyle{}
	}
	for kind, color := range codeColors[dark] {
		ed.Tokens[kind].Color = s.Hex(color)
	}
	// DEFAULT_LINE_COMMENT is italic in Light; DEFAULT_CONSTANT italic in both,
	// but Go's builtin constants are not.
	ed.Tokens[editor.TokenComment].Italic = !dark
	ed.Tokens[editor.TokenStrong].Bold = true
	ed.Tokens[editor.TokenEmphasis].Italic = true
}
