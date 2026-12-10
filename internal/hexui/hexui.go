// INPUT: hexview 的分页读取、字节查找模式与宿主调度回调 Host。
// OUTPUT: State 分页缓存、Control 选择/查找/滚动状态与十六进制查看器的绘制和交互（只绘制可见的行）。
// POS: 二进制与大文件字节查看的独立 UI 包。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package hexui

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/hexview"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	cachePages = 8
	maxCopy    = 1 << 20

	rowHeight    = 22
	headerHeight = 30
	padX         = 16
	fontSize     = 12
)

var mono = style.Of(style.Font("monospace"), style.FontSize(fontSize))

// Host binds hexui's background I/O and stale checks to the enclosing app.
type Host struct {
	Context    func() context.Context
	Post       func(func())
	Stale      func() bool
	ResetState func()
}

type page struct {
	data []byte
	used uint64
}

// State holds the LRU page cache shared across groups viewing the same file.
type State struct {
	pages   map[int64]*page
	pending map[int64]bool
	clock   uint64
	err     error
	rev     *ui.Signal[uint64] // changes as pages come and as err does
}

// NewState creates an empty page cache for one document.
func NewState() *State {
	return &State{
		pages:   map[int64]*page{},
		pending: map[int64]bool{},
		rev:     ui.NewSignal(uint64(0)),
	}
}

func (h *State) changed() { h.rev.Update(func(v uint64) uint64 { return v + 1 }) }

// Control holds per-group selection, jump, search and scroll state for a
// hex tab. Its fields change in its methods, which tell the view.
type Control struct {
	Anchor, Cursor int64
	Selected       bool
	Jump, Query    *ui.Signal[string]
	Message        string
	Searching      bool
	Scroll         *ui.ScrollState
	cancel         context.CancelFunc
	seq            uint64
	version        int
	rev            *ui.Signal[uint64] // changes with the fields above
	view           ui.Element         // the scrolled bytes, as last shown
}

// NewControl returns the state of a hex tab with nothing selected.
func NewControl() *Control {
	return &Control{
		Jump: ui.NewSignal(""), Query: ui.NewSignal(""),
		Scroll: ui.NewScrollState(), rev: ui.NewSignal(uint64(0)),
	}
}

func (s *Control) changed() { s.rev.Update(func(v uint64) uint64 { return v + 1 }) }

// track reads the control's state, so that what calls it follows it.
func (s *Control) track() { s.rev.Get() }

// Focus gives the keyboard to the bytes, as the view last showed them.
func (s *Control) Focus() {
	if s != nil && s.view != (ui.Element{}) {
		s.view.Focus()
	}
}

// Cancel stops any in-flight search without resetting selection.
func (s *Control) Cancel() {
	if s == nil {
		return
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.seq++
	s.Searching = false
	s.changed()
}

// Bounds returns the half-open byte range [lo, hi) of the current selection.
func (s *Control) Bounds() (int64, int64) {
	return min(s.Anchor, s.Cursor), max(s.Anchor, s.Cursor) + 1
}

func (s *Control) selectByte(pos int64, extend bool) {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.seq++
		s.Searching = false
		s.Message = ""
	}
	if !extend || !s.Selected {
		s.Anchor = pos
	}
	s.Cursor, s.Selected = pos, true
	s.changed()
}

func (s *Control) move(delta, size int64, extend bool) {
	if size <= 0 {
		return
	}
	pos := int64(0)
	if s.Selected {
		pos = s.Cursor + delta
	}
	pos = max(0, min(size-1, pos))
	s.selectByte(pos, extend)
	s.reveal(pos/hexview.RowBytes, false)
}

// reveal scrolls row into view: to the middle when center, else just far
// enough.
func (s *Control) reveal(row int64, center bool) {
	top := headerHeight + float32(row)*rowHeight
	view := float32(0)
	if s.view != (ui.Element{}) {
		view = s.view.LayoutBounds().H
	}
	y := ui.Untrack(s.Scroll.Y)
	switch {
	case center || view <= 0:
		y = top - max(view-rowHeight, 0)/2
	case top-headerHeight < y:
		y = top - headerHeight
	case top+rowHeight > y+view:
		y = top + rowHeight - view
	default:
		return
	}
	s.Scroll.ScrollTo(ui.Untrack(s.Scroll.X), max(0, y))
}

// geometry is where a row's columns are, in a monospaced font of char
// width cw.
type geometry struct {
	cw, offsetWidth, hexX, asciiX, width float32
	digits                               int
}

func newGeometry(size int64) geometry {
	cw := ui.ShapeText("0", mono, 0).Width
	g := geometry{cw: cw, digits: offsetDigits(size)}
	g.offsetWidth = float32(g.digits+3) * cw
	g.hexX = padX + g.offsetWidth
	g.asciiX = g.hexX + 49*cw
	g.width = g.asciiX + 16*cw + padX
	return g
}

// cellX returns where byte i of a row shows in the hex column.
func (g geometry) cellX(i int) float32 {
	x := g.hexX + float32(i*3)*g.cw
	if i >= 8 {
		x += g.cw
	}
	return x
}

// byteAt returns the byte of a row at x, in the hex or the ASCII column.
func (g geometry) byteAt(x float32) (int, bool) {
	switch {
	case x >= g.hexX && x < g.asciiX:
		c := int((x - g.hexX) / g.cw)
		switch {
		case c < 24:
			return c / 3, true
		case c == 24:
			return 8, true
		default:
			return min(8+(c-25)/3, 15), true
		}
	case x >= g.asciiX && x < g.asciiX+16*g.cw:
		return min(int((x-g.asciiX)/g.cw), 15), true
	}
	return 0, false
}

// View renders the hex viewer toolbar, header, the bytes in view, and
// footer, for the file as it is: make it anew as the file changes.
func View(path string, size int64, docSeq int, h *State, control *Control, host Host) {
	c := ui.Current()
	if control.version != docSeq {
		control.Cancel()
		control.version = docSeq
		control.Selected = false
		control.Message = ""
	}
	count := hexview.Rows(size)
	if count > int64(math.MaxInt) {
		count = int64(math.MaxInt)
	}
	g := newGeometry(size)
	pal := theme.Of()
	muted := style.TextColor(pal.Muted)
	ui.Column().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 14), style.Gap(7), style.Align(style.Center), style.Background(pal.Toolbar), style.BorderColor(pal.Hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(locales.MsgHEXVIEW()).Style(style.FontSize(widget.FontSize(10)), style.FontWeight(style.Bold), muted, style.NoShrink(true))
			ui.Box().Style(style.Width(1), style.Height(18), style.Background(pal.Separator), style.NoShrink(true))
			ui.TextInput(control.Jump).OnSubmit(func() { Jump(control, size) }).Placeholder(locales.MsgOffset()).
				Label(locales.MsgHexOffset()).Style(style.Width(105), style.Height(26), style.Padding(0, 6), style.FontSize(widget.FontSize(12)))
			ui.Button("Go").Style(style.Height(26)).OnClick(func() { Jump(control, size) })
			ui.Box().Style(style.Width(1), style.Height(18), style.Background(pal.Separator), style.NoShrink(true))
			ui.TextInput(control.Query).
				OnChange(func() {
					if control.Searching {
						control.Message = ""
						control.Cancel()
					}
				}).
				OnSubmit(func() { Find(path, size, control, host) }).
				Placeholder(locales.MsgFindTextOrHex00FF()).Label(locales.MsgFindBytes()).
				Style(style.Grow(1), style.MinWidth(80), style.Height(26), style.Padding(0, 6), style.FontSize(widget.FontSize(12)))
			searching := func() bool { control.track(); return control.Searching }
			ui.Button(locales.MsgFindNext()).Style(style.Height(26)).Disabled(searching).OnClick(func() { Find(path, size, control, host) })
			ui.Show(searching, func() {
				ui.Button(locales.MsgCancelSearch()).Style(style.Height(26)).OnClick(func() {
					if control.cancel != nil {
						control.cancel()
					}
				})
			})
			ui.Button(locales.MsgCopyHex()).Style(style.Height(26)).Disabled(func() bool { control.track(); return !control.Selected }).OnClick(func() {
				Copy(path, control, c, host)
			})
		})
		state := func() int {
			switch {
			case func() bool { h.rev.Get(); return h.err != nil }():
				return 1
			case count == 0:
				return 2
			}
			return 0
		}
		ui.DynamicOn(state, func(k int) {
			switch k {
			case 1:
				ui.Row().Style(style.Align(style.Stretch), style.Gap(8), style.Padding(12, 16), style.Grow(1)).Children(func() {
					ui.Text(locales.MsgCouldNotReadFileBytes()+h.err.Error()).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Err))
					ui.Button(locales.Retry()).OnClick(func() {
						if host.ResetState != nil {
							host.ResetState()
						}
					})
				})
			case 2:
				ui.Text(locales.MsgEmptyFile()).Style(style.Padding(12, 16), style.Grow(1))
			default:
				bytesView(path, size, count, g, h, control, c, host)
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Padding(6, 16), style.Gap(12), style.Align(style.Center), style.Background(pal.TabBar), style.BorderColor(pal.Hairline), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Text(locales.MsgREADONLY()).Style(style.FontSize(widget.FontSize(10)), style.FontWeight(style.Bold), muted)
			ui.Text(widget.ByteSize(size)).Style(style.FontSize(widget.FontSize(11)), muted)
			ui.Text(func() string {
				control.track()
				if !control.Selected {
					return ""
				}
				lo, hi := control.Bounds()
				return fmt.Sprintf("0x%X – 0x%X  ·  %s", lo, hi-1, selectionSize(hi-lo))
			}).Style(style.Font("monospace"), style.FontSize(11), style.TextColor(pal.Text))
			ui.Box().Style(style.Grow(1))
			ui.Text(func() string { control.track(); return control.Message }).Style(style.FontSize(widget.FontSize(11)), muted, style.SingleLine(true), style.Shrink(1))
		})
	})
}

// bytesView shows the rows of bytes in view, under a header that stays
// at the top, painted as they scroll.
func bytesView(path string, size, count int64, g geometry, h *State, control *Control, c *ui.Context, host Host) {
	scroll := ui.ScrollView().Key(path).Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Scroll)).Focusable().FocusRing(false).TrackScroll(control.Scroll).Label(locales.MsgFileBytes())
	control.view = scroll
	ui.OnCleanup(func() {
		if control.view == scroll {
			control.view = ui.Element{}
		}
	})
	for _, item := range []struct {
		key   ui.Key
		delta int64
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyUp, -16}, {ui.KeyDown, 16}} {
		scroll.OnShortcut(0, item.key, func() { control.move(item.delta, size, false) })
		scroll.OnShortcut(ui.Shift, item.key, func() { control.move(item.delta, size, true) })
	}
	scroll.OnShortcut(ui.Cmd, ui.KeyC, func() { Copy(path, control, c, host) })
	pal := theme.Of()
	scroll.Children(func() {
		box := ui.Box().Style(style.Width(g.width), style.Height(headerHeight+float32(count)*rowHeight), style.NoShrink(true))
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			paintBytes(p, r, path, size, count, g, h, control, ui.Untrack(control.Scroll.Y), scroll.LayoutBounds().H, pal, host)
		})
		box.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 || ev.Y < ui.Untrack(control.Scroll.Y)+headerHeight {
				return
			}
			row := int64((ev.Y - headerHeight) / rowHeight)
			i, ok := g.byteAt(ev.X)
			pos := row*hexview.RowBytes + int64(i)
			if !ok || row < 0 || row >= count || pos >= size {
				return
			}
			control.selectByte(pos, ev.Mods&ui.Shift != 0)
			scroll.Focus()
		})
		// Paint again as it scrolls, as pages come and as the selection
		// changes.
		ui.Effect(func() {
			control.Scroll.Y()
			control.track()
			h.rev.Get()
			box.Repaint()
		})
	})
}

// paintBytes paints the rows from y to y+view of the box r, and the
// header at y.
func paintBytes(p *ui.Painter, r ui.Rect, path string, size, count int64, g geometry, h *State, control *Control, y, view float32, pal *theme.Palette, host Host) {
	first := max(int64((y-headerHeight)/rowHeight), 0)
	last := min(int64((y+view)/rowHeight)+1, count-1)
	lo, hi := control.Bounds()
	sel := style.Palette.Accent.Alpha(0.25)
	var hexText, asciiText strings.Builder
	for row := first; row <= last; row++ {
		offset := row * hexview.RowBytes
		top := r.Y + headerHeight + float32(row)*rowHeight
		pageOffset := offset / hexview.PageBytes * hexview.PageBytes
		pg := h.pages[pageOffset]
		var data []byte
		if pg != nil {
			h.clock++
			pg.used = h.clock
			start := int(offset - pageOffset)
			if end := min(start+hexview.RowBytes, len(pg.data)); start < end {
				data = pg.data[start:end]
			}
		}
		off := ui.ShapeText(fmt.Sprintf("%0*X", g.digits, offset), mono, 0)
		ty := top + (rowHeight-off.Height)/2
		if data == nil {
			requestPage(path, size, h, pageOffset, host)
			p.Text(ui.ShapeText(fmt.Sprintf("%0*X  …", g.digits, offset), mono, 0), r.X+padX, ty, pal.Muted)
			continue
		}
		p.Text(off, r.X+padX, ty, pal.Muted)
		if control.Selected {
			for i := range data {
				if pos := offset + int64(i); pos >= lo && pos < hi {
					p.Fill(ui.Rect{X: r.X + g.cellX(i), Y: top, W: 3 * g.cw, H: rowHeight}, sel, 0)
					p.Fill(ui.Rect{X: r.X + g.asciiX + float32(i)*g.cw, Y: top, W: g.cw, H: rowHeight}, sel, 0)
				}
			}
		}
		hexText.Reset()
		asciiText.Reset()
		for i, b := range data {
			if i == 8 {
				hexText.WriteByte(' ')
			}
			fmt.Fprintf(&hexText, "%02X ", b)
			if b >= 32 && b <= 126 {
				asciiText.WriteByte(b)
			} else {
				asciiText.WriteByte('.')
			}
		}
		zero := func(i int) (style.Color, bool) {
			if i >= 0 && i < len(data) && data[i] == 0 {
				return pal.Muted, true
			}
			return style.Color{}, false
		}
		p.TextColored(ui.ShapeText(hexText.String(), mono, 0), r.X+g.hexX, ty, pal.Text, func(ru int) (style.Color, bool) {
			if ru >= 24 {
				ru--
			}
			return zero(ru / 3)
		})
		p.TextColored(ui.ShapeText(asciiText.String(), mono, 0), r.X+g.asciiX, ty, pal.Text, zero)
	}
	// The header, where the view's top is.
	head := ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: headerHeight}
	p.Fill(head, pal.TabBar, 0)
	p.Fill(ui.Rect{X: head.X, Y: head.Y + headerHeight - 1, W: head.W, H: 1}, pal.Hairline, 0)
	small := style.Of(style.Font("monospace"), style.FontSize(10))
	label := func(s string, x float32) {
		l := ui.ShapeText(s, small, 0)
		p.Text(l, r.X+x, head.Y+(headerHeight-l.Height)/2, pal.Muted)
	}
	label("OFFSET", padX)
	for i := range hexview.RowBytes {
		label(fmt.Sprintf("%02X", i), g.cellX(i))
	}
	label("ASCII", g.asciiX)
}

func requestPage(path string, size int64, h *State, offset int64, host Host) {
	if h.err != nil || h.pending[offset] || len(h.pending) >= cachePages {
		return
	}
	h.pending[offset] = true
	go func() {
		data, err := hexview.ReadPage(path, offset, size)
		host.Post(func() {
			if host.Stale != nil && host.Stale() {
				return
			}
			delete(h.pending, offset)
			if err != nil {
				h.err = err
				h.changed()
				return
			}
			if len(h.pages) >= cachePages {
				var oldest int64
				age := uint64(math.MaxUint64)
				for key, p := range h.pages {
					if p.used < age {
						oldest, age = key, p.used
					}
				}
				delete(h.pages, oldest)
			}
			h.clock++
			h.pages[offset] = &page{data: data, used: h.clock}
			h.changed()
		})
	}()
}

// Jump moves selection and viewport to the hexadecimal offset in control.Jump.
func Jump(s *Control, size int64) {
	defer s.changed()
	text := strings.TrimSpace(s.Jump.Peek())
	text = strings.TrimPrefix(strings.TrimPrefix(text, "0x"), "0X")
	n, err := strconv.ParseUint(text, 16, 63)
	if err != nil || n >= uint64(size) {
		s.Message = "Enter a hexadecimal offset within the file."
		return
	}
	s.selectByte(int64(n), false)
	s.Message = ""
	s.reveal(int64(n/hexview.RowBytes), true)
}

// Find searches asynchronously for the pattern in control.Query starting after
// the current cursor.
func Find(path string, size int64, s *Control, host Host) {
	defer s.changed()
	pattern, err := hexview.Pattern(s.Query.Peek())
	if err != nil || len(pattern) == 0 || len(pattern) > hexview.PageBytes {
		s.Message = "Enter text or hex: followed by pairs of hex digits."
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	start := int64(0)
	if s.Selected {
		start = min(size, s.Cursor+1)
	}
	parent := context.Background()
	if host.Context != nil {
		if ctx0 := host.Context(); ctx0 != nil {
			parent = ctx0
		}
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.seq++
	seq := s.seq
	s.Searching, s.Message = true, "Searching…"
	go func() {
		defer cancel()
		off, err := hexview.Find(ctx, path, size, start, pattern)
		host.Post(func() {
			if (host.Stale != nil && host.Stale()) || s.seq != seq {
				return
			}
			defer s.changed()
			s.cancel = nil
			s.Searching = false
			if errors.Is(err, context.Canceled) {
				s.Message = "Search canceled."
				return
			}
			if errors.Is(err, hexview.ErrNotFound) {
				s.Message = "No match after the current byte."
				return
			}
			if err != nil {
				s.Message = "Search failed: " + err.Error()
				return
			}
			s.selectByte(off, false)
			s.Cursor = off + int64(len(pattern)) - 1
			s.Message = fmt.Sprintf("Match at 0x%X", off)
			s.reveal(off/hexview.RowBytes, true)
		})
	}()
}

// Copy copies up to 1 MiB of selected bytes to the clipboard as space-separated hex.
func Copy(path string, s *Control, c *ui.Context, host Host) {
	if !s.Selected {
		return
	}
	start, end := s.Bounds()
	if end-start > maxCopy {
		s.Message = "Select at most 1 MiB to copy."
		s.changed()
		return
	}
	go func() {
		f, err := os.Open(path)
		var data []byte
		if err == nil {
			data = make([]byte, int(end-start))
			_, err = io.ReadFull(io.NewSectionReader(f, start, end-start), data)
			f.Close()
		}
		host.Post(func() {
			if host.Stale != nil && host.Stale() {
				return
			}
			defer s.changed()
			if err != nil {
				s.Message = "Could not copy bytes: " + err.Error()
				return
			}
			encoded := strings.ToUpper(hex.EncodeToString(data))
			var b strings.Builder
			b.Grow(len(encoded) + len(data) - 1)
			for i := 0; i < len(encoded); i += 2 {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(encoded[i : i+2])
			}
			c.WriteClipboard(b.String())
			s.Message = fmt.Sprintf("Copied %d bytes as hex.", len(data))
		})
	}()
}

func offsetDigits(size int64) int {
	if size <= 0 {
		return 8
	}
	digits := len(fmt.Sprintf("%X", size-1))
	return max(8, digits)
}

func selectionSize(n int64) string {
	if n == 1 {
		return "1 byte"
	}
	return fmt.Sprintf("%d bytes", n)
}
