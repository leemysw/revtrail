// INPUT: Markdown 源码缓冲、宿主回调 Host 与主题配置。
// OUTPUT: Host 端口、State 每文档预览/大纲/统计状态、IsMarkdown 判断、图片加载与 Markdown 渲染视图入口。
// POS: internal/mdview 的主入口与状态容器。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/caelyreth/untie"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"

	"revtrail/internal/annotations"
	"revtrail/internal/annotui"
	"revtrail/internal/theme"
)

const maxImageBytes = 20 << 20

var imageHTTPClient = &http.Client{Timeout: 15 * time.Second}

// Host connects mdview to the enclosing app without importing internal/app or
// mygo's window/shell APIs.
type Host struct {
	Root           func() string
	Context        func() context.Context
	Post           func(func())
	OpenURL        func(string)
	WriteClipboard func(string)
	ShowInFolder   func(string)
	SelectDir      func(string)
	OpenFile       func(path string, line, col int, fragment string)
	JumpAnchor     func(fragment string)
	Translate      func(quote, contextText string, saveNote func(note string))
	ReaderFontSize func() float32
	ReaderWide     func() bool
	SetReaderPrefs func(fontSize float32, wide bool)
	SideBySide     func() bool
	// Track reads the app's state, so that a binding calling it runs
	// again as the state changes: the document's text among it.
	Track func()
}

// State holds per-document Markdown caches, preview scroll/disclosure state,
// and version-cached outline and word statistics.
type State struct {
	Options       *markdown.Options
	Text          string
	TextVersion   uint64
	TextCached    bool
	PendingAnchor string

	outlineVer uint64
	outlineSet bool
	headings   []Heading
	statsVer   uint64
	statsSet   bool
	stats      Stats

	inner     *markdown.Options // for Markdown inside HTML, without block marking
	plain     *markdown.Options // for blocks inside folded <details>, without block hooks
	html      map[string][]*html.Node
	images    map[string]*cachedImage
	details   map[string]*ui.Signal[bool]
	folds     map[int]string // an HTML block's start → the key of the <details> it leaves open
	codeLinks map[string]codeLinkCache
	codeVer   uint64

	Scroll   *ui.ScrollState
	scrollEl ui.Element
	page     ui.Element
	marks    map[*previewMark]struct{}
	kick     func() // runs the scroll sync on (KickSync)
	view     *markdown.ViewElement
	curSel   *ui.Signal[mdSelection]
	anchor   *ui.Signal[string] // the heading the preview shows first
	srcY     float32            // the editor's scroll as the last sync left it
	viewY    float32            // the preview's
	synced   bool

	annotsLoaded bool
	annotsPath   string
	annots       []annotations.Entry
	annotsRev    *ui.Signal[uint64]
	annotSidebar *ui.Signal[bool]
	annotFilter  *ui.Signal[annotations.Color]
	annotFocused *ui.Signal[string]
	annotEditor  *ui.Signal[*annotui.EditorState]
	annotTargets map[string]ui.Element
	pendingSel   mdSelection
	selAnchor    ui.Element

	resolvedDoc  *parser.Document
	resolvedSrc  string
	resolvedRev  uint64
	resolvedHits map[int][]annotHit

	lineStarts []int // offsets after each newline of Text, as of lineVer
	lineVer    uint64
}

// NewState constructs a Markdown state for one open document.
func NewState() *State {
	return &State{
		html:         map[string][]*html.Node{},
		images:       map[string]*cachedImage{},
		details:      map[string]*ui.Signal[bool]{},
		marks:        map[*previewMark]struct{}{},
		Scroll:       ui.NewScrollState(),
		curSel:       ui.NewSignal(mdSelection{}),
		anchor:       ui.NewSignal(""),
		annotsRev:    ui.NewSignal[uint64](0),
		annotSidebar: ui.NewSignal(false),
		annotFilter:  ui.NewSignal(annotations.Color("")),
		annotFocused: ui.NewSignal(""),
		annotEditor:  ui.NewSignal[*annotui.EditorState](nil),
		annotTargets: map[string]ui.Element{},
	}
}

// IsMarkdown reports whether path has a Markdown file extension.
func IsMarkdown(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".md" || ext == ".markdown" || ext == ".mdown" || ext == ".mkd"
}

// ImageCount returns how many badge/HTML image entries are tracked in this state.
func (s *State) ImageCount() int {
	if s == nil {
		return 0
	}
	return len(s.images)
}

// SetAnchor scrolls the preview to the heading of fragment, now or as it
// shows.
func (s *State) SetAnchor(fragment string) {
	if s == nil || fragment == "" {
		return
	}
	s.anchor.Set(fragment)
	if s.view != nil {
		s.view.ScrollToAnchor(fragment)
	}
}

// LoadImages builds a markdown.Options.LoadImage loader for files relative to dir
// as well as remote HTTP/HTTPS images (up to 20 MiB).
func LoadImages(dir string) func(string) (ui.ImageSource, error) {
	local := markdown.FileImages(dir)
	return func(src string) (ui.ImageSource, error) {
		u, err := url.Parse(src)
		if err != nil {
			return nil, err
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			decoded, err := url.PathUnescape(src)
			if err != nil {
				return nil, err
			}
			return local(decoded)
		}
		resp, err := imageHTTPClient.Get(src)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("image request: %s", resp.Status)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxImageBytes {
			return nil, fmt.Errorf("image exceeds %d bytes", maxImageBytes)
		}
		if strings.EqualFold(filepath.Ext(u.Path), ".svg") || strings.HasPrefix(strings.TrimSpace(string(data)), "<svg") || strings.Contains(resp.Header.Get("Content-Type"), "image/svg+xml") {
			return ui.ParseSVG(data)
		}
		return ui.DecodeBitmap(data)
	}
}

// EnsureOptions initializes s.Options once for the document.
func (s *State) EnsureOptions(docPath string, untitled bool, buf *editor.Buffer, readOnly bool, host Host) *markdown.Options {
	if s.Options != nil {
		return s.Options
	}
	mathColor := func() style.Color { return theme.Of().Text }
	s.Options = &markdown.Options{
		Extensions: parser.Default | parser.ExtDollarMath,
		Anchor:     s.anchor.Get,
		LoadImage:  LoadImages(filepath.Dir(docPath)),
		OnLink:     func(dest string) { s.OpenLink(docPath, untitled, dest, host) },
		LinkMenu:   func(m *ui.Menu, dest string) { s.LinkMenu(m, docPath, untitled, dest, host) },
		OnTask: func(line int, checked bool) {
			if !readOnly {
				ToggleTask(buf, line, checked)
			}
		},
		CodeLink: func(code string) (string, bool) {
			root := ""
			if host.Root != nil {
				root = host.Root()
			}
			return s.CodeLink(docPath, untitled, buf, root, code)
		},
		Math: func(tex string) { DisplayMath(tex, untie.TeX) },
		InlineMath: func(tex string, size float32) (markdown.InlineObject, bool) {
			return InlineMath(tex, size, mathColor)
		},
		Code: map[string]func(b *markdown.CodeBlockView){
			"math": func(b *markdown.CodeBlockView) {
				if !HasMathRenderer() {
					markdown.DefaultCodeBlock(b)
					return
				}
				DisplayMath(b.Code(), untie.TeX)
			},
			"typst": func(b *markdown.CodeBlockView) {
				if !HasMathRenderer() {
					markdown.DefaultCodeBlock(b)
					return
				}
				DisplayMath(b.Code(), untie.Typst)
			},
			"mermaid":  DiagramBlock,
			"dot":      DiagramBlock,
			"graphviz": DiagramBlock,
		},
		Block: func(md *parser.Document, i int) bool {
			return s.renderBlock(docPath, untitled, host, md, i)
		},
	}
	return s.Options
}

// View renders the scrollable Markdown preview for a document. edTheme
// is the editors' theme, which code blocks take in the dark appearance;
// the preview follows it, the appearance and the document's text.
func (s *State) View(docPath string, untitled bool, buf *editor.Buffer, readOnly bool, edTheme func() *editor.Theme, host Host, syncFocus func(scroll ui.Element)) {
	c := ui.Current()
	s.ensureAnnotationsLoaded(docPath, untitled)
	opts := s.EnsureOptions(docPath, untitled, buf, readOnly, host)
	track := func() {
		if host.Track != nil {
			host.Track()
		}
	}
	text := func() string {
		track()
		if v := buf.Version(); !s.TextCached || v != s.TextVersion {
			s.Text, s.TextVersion, s.TextCached = buf.String(), v, true
		}
		return s.Text
	}
	type look struct {
		dark      bool
		ed        *editor.Theme
		fontSize  float32
		wide      bool
		annotsRev uint64
	}
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
		ui.Show(func() bool {
			track()
			return host.SideBySide == nil || !host.SideBySide()
		}, func() {
			s.readerToolbar(host)
		})
		ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			readerWrap := ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill))
			readerWrap.Children(func() {
				scroll := ui.ScrollView().Key(docPath).Style(style.Width(style.Fill), style.Height(style.Fill)).Focusable().TrackScroll(s.Scroll)
				s.scrollEl = scroll
				if syncFocus != nil {
					syncFocus(scroll)
				}
				scroll.Children(func() {
					s.page = ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(markdownPadTop+4, 48, 84, 48)).Children(func() {
						// The options are read as each block shows: the preview is
						// made anew in another look or when highlights change.
						// Note: annotFocused is NOT in this key, so clicking a note
						// never rebuilds the whole document.
						ui.DynamicOn(func() look {
							track()
							var ed *editor.Theme
							if edTheme != nil {
								ed = edTheme()
							}
							return look{
								dark:      c.Theme().Dark,
								ed:        ed,
								fontSize:  s.readerFontSize(host),
								wide:      s.readerWide(host),
								annotsRev: s.annotsRev.Get(),
							}
						}, func(l look) {
							opts.Theme = readerMarkdownTheme(l.fontSize, l.dark, l.ed)
							s.inner, s.plain = nil, nil
							v := markdown.View(text, opts)
							maxW := comfortReaderWidth
							if l.wide {
								maxW = wideReaderWidth
							}
							v.Style(style.Width(style.Fill), style.MaxWidth(maxW))
							s.view = v
							type watchedSel struct {
								sel    mdSelection
								anchor ui.Element
							}
							ui.Watch(func() watchedSel {
								if v.Selecting() {
									return watchedSel{}
								}
								sel, anchor, _ := s.extractSelection(v.SelectedTexts())
								return watchedSel{sel: sel, anchor: anchor}
							}, func(ws, _ watchedSel) {
								s.selAnchor = ws.anchor
								s.curSel.Set(ws.sel)
							})
							ui.OnCleanup(func() {
								if s.view == v {
									s.view = nil
								}
							})
						})
					})
				})
				s.floatingSelectionBar(readerWrap, docPath, untitled, host)
			})
			ui.Show(s.annotSidebar.Get, func() {
				ui.Dynamic(func() {
					_ = s.annotsRev.Get()
					entries := s.annots
					focused := s.annotFocused.Get()
					annotui.Sidebar(
						entries,
						s.annotFilter,
						focused,
						s.jumpToAnnotation,
						func(e annotations.Entry) {
							s.annotFocused.Set(e.ID)
							s.annotEditor.Set(annotui.NewEditorState(e.ID, e.Quote, e.Color, e.Note))
						},
						func(e annotations.Entry) {
							s.deleteAnnotation(docPath, untitled, e.ID)
						},
						func() { s.annotSidebar.Set(false) },
					)
				})
			})
		})
	})
	ui.DynamicOn(s.annotEditor.Get, func(ed *annotui.EditorState) {
		if ed == nil {
			return
		}
		annotui.NoteModal(
			ed,
			func(color annotations.Color, note string) {
				if ed.EntryID == "" {
					s.addAnnotation(docPath, untitled, s.pendingSel, color, note)
					s.clearSelection()
				} else {
					s.updateAnnotation(docPath, untitled, ed.EntryID, color, note)
				}
				s.annotEditor.Set(nil)
			},
			func() {
				if ed.EntryID != "" {
					s.deleteAnnotation(docPath, untitled, ed.EntryID)
				}
				s.annotEditor.Set(nil)
			},
			func() { s.annotEditor.Set(nil) },
		)
	})
}
