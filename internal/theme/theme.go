// INPUT: 外观（明 / 暗）、当前主题预设（presets.go）与系统强调色。
// OUTPUT: Palette、Dark / Light、Of（随外观解析的明暗色对）/ Both（两套调色板各自混色）/ For、New：当前主题预设的调色板及 ui / editor 主题。
// POS: 随外观与主题预设变化的颜色入口；不随外观变化的在 fixed.go，四套内置预设在 presets.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Palette is the app's colors in one appearance of the active theme preset.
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
	CodeBlock                                            s.Color // code blocks of rendered Markdown and of hover documentation
	GitUntracked, GitAdded, GitModified, GitDeleted      s.Color
	GitConflict, GitIgnored, ListSelection               s.Color
	ListSelectionInactive                                s.Color // a list's selection while it has not the keyboard
	// RefHead, RefLocal, RefRemote and RefTag color the label icons of the
	// Git log's refs: the current branch, local and remote branches, tags.
	RefHead, RefLocal, RefRemote, RefTag s.Color
	Warn, Ok                             s.Color // the warning and all-clear marks of the inspection widget
	// Diagram* paint the Markdown preview's Mermaid and DOT diagrams:
	// nodes, their edges' lines, groups, notes and edge label backgrounds.
	DiagramNode, DiagramNodeEdge, DiagramLine        s.Color
	DiagramCluster, DiagramClusterEdge, DiagramLabel s.Color
	DiagramNote, DiagramNoteEdge, DiagramNoteText    s.Color
	// Reader* tune long-form Markdown and PDF reading comfort.
	ReaderHeading, ReaderStrong, ReaderText, ReaderQuoteBar, ReaderQuoteText, ReaderLink s.Color
	ReaderCanvas, ReaderPageBorder                                                       s.Color
	// Highlight* are the five highlighter marker fills and muted dot/accent colors.
	HighlightYellow, HighlightGreen, HighlightBlue, HighlightPink, HighlightPurple                s.Color
	HighlightYellowDot, HighlightGreenDot, HighlightBlueDot, HighlightPinkDot, HighlightPurpleDot s.Color
	PDFSelection, PDFSearchMatch, PDFSearchCurrent                                                s.Color
}

// Dark and Light are the two appearances of the active preset (updated by SetPreset).
var (
	Dark     Palette
	Light    Palette
	adaptive *Palette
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

// Of returns the palette that follows the appearance for the active preset:
// each color is a pair of Light's and Dark's, which resolves as it paints.
func Of() *Palette { return adaptive }

// Both is the color f makes of each appearance's palette, following the
// appearance as Of's colors do: for a color mixed of the palette's, which
// Of's pairs cannot be mixed into.
func Both(f func(p *Palette) s.Color) s.Color { return s.LightDark(f(&Light), f(&Dark)) }

// For returns the palette of an appearance for the active preset.
func For(dark bool) *Palette {
	if dark {
		return &Dark
	}
	return &Light
}

// New takes the desktop's theme, its appearance and accent, and gives the
// app's: the active preset's colors, with the desktop's accent, contrast and
// text size, and the editors' theme with them.
func New(base *ui.Theme, textScale float32) (*ui.Theme, *editor.Theme) {
	p := For(base.Dark)
	chrome := activePreset.lightChrome
	if base.Dark {
		chrome = activePreset.darkChrome
	}
	t := *base // keeps the desktop's accent, contrast and text size
	t.Background = p.Editor
	t.Text = p.Text
	t.TextMuted = p.Muted
	t.Border = chrome.border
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
	t.Selection = chrome.selection
	t.Surface = chrome.surface
	t.SurfaceHover = chrome.surfaceHover
	t.SurfacePressed = chrome.surfacePressed
	ed := editor.DefaultTheme(&t)
	applyEditorColors(ed, base.Dark)
	return &t, ed
}

// applyEditorColors gives an editor theme the active preset's editor scheme.
func applyEditorColors(ed *editor.Theme, dark bool) {
	sc := activePreset.lightEditor
	if dark {
		sc = activePreset.darkEditor
	}
	ed.Text = sc.text
	ed.Cursor = sc.cursor
	ed.LineNumber = sc.lineNumber
	ed.ActiveLineNumber = sc.activeLineNumber
	ed.ActiveLine = sc.activeLine
	ed.Selection = sc.selection
	ed.IndentGuide = sc.indentGuide
	ed.ActiveIndentGuide = sc.activeIndentGuide
	ed.WrapGuide = sc.wrapGuide
	ed.Whitespace = sc.whitespace
	ed.InactiveSelection = ed.Selection.Alpha(0.55)
	for kind := range ed.Tokens {
		ed.Tokens[kind] = editor.TokenStyle{}
	}
	for kind, color := range sc.tokens {
		ed.Tokens[kind].Color = s.Hex(color)
	}
	ed.Tokens[editor.TokenComment].Italic = sc.commentItalic
	ed.Tokens[editor.TokenStrong].Bold = true
	ed.Tokens[editor.TokenEmphasis].Italic = true
}
