// INPUT: hexview 的分页读取、字节查找模式与宿主调度回调 Host。
// OUTPUT: State 分页缓存、Control 选择/查找状态与十六进制查看器的绘制和交互。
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

	"github.com/egoist/mygo/ui"

	"revtrail/internal/hexview"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	cachePages = 8
	maxCopy    = 1 << 20
)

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
}

// NewState creates an empty page cache for one document.
func NewState() *State {
	return &State{
		pages:   map[int64]*page{},
		pending: map[int64]bool{},
	}
}

// Control holds per-group selection, jump, and search state for a hex tab.
type Control struct {
	Anchor, Cursor       int64
	Selected             bool
	Jump, Query, Message string
	Searching            bool
	cancel               context.CancelFunc
	seq                  uint64
	version              int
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
}

func (s *Control) move(delta, size int64, extend bool, list *ui.ListState) {
	if size <= 0 {
		return
	}
	pos := int64(0)
	if s.Selected {
		pos = s.Cursor + delta
	}
	pos = max(0, min(size-1, pos))
	s.selectByte(pos, extend)
	list.ScrollIntoView(int(pos / hexview.RowBytes))
}

// View renders the hex viewer toolbar, header, virtualized byte list, and footer.
func View(c *ui.Context, path string, size int64, docSeq int, h *State, list *ui.ListState, control *Control, focus bool, host Host) {
	if control.version != docSeq {
		control.Cancel()
		control.version = docSeq
		control.Selected = false
		control.Message = ""
	}
	services := c.Services()
	for _, item := range []struct {
		key   ui.Key
		delta int64
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyUp, -16}, {ui.KeyDown, 16}} {
		item := item
		list.Handle.OnShortcut(c, 0, item.key, func() { control.move(item.delta, size, false, list) })
		list.Handle.OnShortcut(c, ui.Shift, item.key, func() { control.move(item.delta, size, true, list) })
	}
	list.Handle.OnShortcut(c, ui.Cmd, ui.KeyC, func() { Copy(path, control, services, host) })
	if focus {
		list.Handle.Focus(c)
	}
	count := hexview.Rows(size)
	if count > int64(math.MaxInt) {
		count = int64(math.MaxInt)
	}
	needed := map[int64]bool{}
	charWidth, _ := c.MeasureText(0, ui.Span{Text: "0", Font: "monospace", Size: 12})
	digits := offsetDigits(size)
	offsetWidth := float32(digits+3) * charWidth
	hexWidth := float32(49) * charWidth
	rowWidth := 32 + offsetWidth + hexWidth + 16*charWidth
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Padding(8, 14).Gap(7).AlignItems(ui.Center).Background(theme.Of(c).Toolbar).BorderWidth(0, 0, 1, 0).BorderColor(theme.Of(c).Hairline).Children(func() {
			ui.Text(c, locales.MsgHEXVIEW()).FontSize(widget.FontSize(c, 10)).Bold().TextColor(theme.Of(c).Muted).Shrink(0)
			ui.Box(c).Width(1).Height(18).Background(theme.Of(c).Separator).Shrink(0)
			jump := ui.TextInput(c, &control.Jump).Label(locales.MsgHexOffset()).Placeholder(locales.MsgOffset()).Width(105).Height(26).Padding(0, 6).FontSize(widget.FontSize(c, 12))
			if jump.Submitted() {
				Jump(control, list, size)
			}
			if ui.Button(c, "Go").Height(26).Clicked() {
				Jump(control, list, size)
			}
			ui.Box(c).Width(1).Height(18).Background(theme.Of(c).Separator).Shrink(0)
			search := ui.TextInput(c, &control.Query).Label(locales.MsgFindBytes()).Placeholder(locales.MsgFindTextOrHex00FF()).Grow(1).MinWidth(80).Height(26).Padding(0, 6).FontSize(widget.FontSize(c, 12))
			if search.Changed() && control.Searching {
				control.Cancel()
				control.Message = ""
			}
			if search.Submitted() {
				Find(path, size, control, list, host)
			}
			if ui.Button(c, locales.MsgFindNext()).Height(26).Disabled(control.Searching).Clicked() {
				Find(path, size, control, list, host)
			}
			if control.Searching && ui.Button(c, locales.MsgCancelSearch()).Height(26).Clicked() && control.cancel != nil {
				control.cancel()
			}
			if ui.Button(c, locales.MsgCopyHex()).Height(26).Disabled(!control.Selected).Clicked() {
				Copy(path, control, services, host)
			}
		})
		head := ui.Row(c).FillWidth().Clip().Height(30).AlignItems(ui.Center).Background(theme.Of(c).TabBar).BorderWidth(0, 0, 1, 0).BorderColor(theme.Of(c).Hairline)
		head.Children(func() {
			ui.Row(c).Width(rowWidth).Shrink(0).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "OFFSET").Width(offsetWidth).Font("monospace").FontSize(10).TextColor(theme.Of(c).Muted).Shrink(0)
				for i := 0; i < hexview.RowBytes; i++ {
					if i == 8 {
						ui.Box(c).Width(charWidth).Shrink(0)
					}
					ui.Text(c, fmt.Sprintf("%02X", i)).Width(charWidth * 3).Font("monospace").FontSize(10).TextColor(theme.Of(c).Muted).Shrink(0)
				}
				ui.Text(c, "ASCII").Width(16 * charWidth).Font("monospace").FontSize(10).TextColor(theme.Of(c).Muted).Shrink(0)
			})
		})
		if h.err != nil {
			ui.Row(c).Gap(8).Padding(12, 16).Children(func() {
				ui.Text(c, locales.MsgCouldNotReadFileBytes()+h.err.Error()).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Err)
				if ui.Button(c, locales.Retry()).Clicked() && host.ResetState != nil {
					host.ResetState()
				}
			})
		} else if count == 0 {
			ui.Text(c, locales.MsgEmptyFile()).Padding(12, 16)
		} else {
			el := ui.List(c.Key(path), list, int(count)).Grow(1).FillWidth().RowWidth(rowWidth).Label(locales.MsgFileBytes())
			el.Rows(func(row ui.ListRow) {
				offset := int64(row.Index) * hexview.RowBytes
				pageOffset := offset / hexview.PageBytes * hexview.PageBytes
				if p := h.pages[pageOffset]; p != nil {
					h.clock++
					p.used = h.clock
					start := int(offset - pageOffset)
					end := min(start+hexview.RowBytes, len(p.data))
					if start < end {
						drawRow(c, list, control, offset, p.data[start:end], digits, charWidth, offsetWidth)
						return
					}
				}
				needed[pageOffset] = true
				ui.Text(c, fmt.Sprintf("%0*X  …", digits, offset)).Font("monospace").FontSize(12).SingleLine().Padding(3, 16)
			})
			head.ScrollWith(el)
		}
		ui.Row(c).FillWidth().Padding(6, 16).Gap(12).AlignItems(ui.Center).Background(theme.Of(c).TabBar).BorderWidth(1, 0, 0, 0).BorderColor(theme.Of(c).Hairline).Children(func() {
			ui.Text(c, locales.MsgREADONLY()).FontSize(widget.FontSize(c, 10)).Bold().TextColor(theme.Of(c).Muted)
			ui.Text(c, widget.ByteSize(size)).FontSize(widget.FontSize(c, 11)).TextColor(theme.Of(c).Muted)
			if control.Selected {
				lo, hi := control.Bounds()
				ui.Text(c, fmt.Sprintf("0x%X – 0x%X  ·  %s", lo, hi-1, selectionSize(hi-lo))).Font("monospace").FontSize(11).TextColor(theme.Of(c).Text)
			}
			ui.Box(c).Grow(1)
			if control.Message != "" {
				ui.Text(c, control.Message).FontSize(widget.FontSize(c, 11)).TextColor(theme.Of(c).Muted).SingleLine().Shrink(1)
			}
		})
	})

	for offset := range needed {
		requestPage(path, size, h, offset, host)
	}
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
		})
	}()
}

// Jump moves selection and viewport to the hexadecimal offset in control.Jump.
func Jump(s *Control, list *ui.ListState, size int64) {
	text := strings.TrimSpace(s.Jump)
	text = strings.TrimPrefix(strings.TrimPrefix(text, "0x"), "0X")
	n, err := strconv.ParseUint(text, 16, 63)
	if err != nil || n >= uint64(size) {
		s.Message = "Enter a hexadecimal offset within the file."
		return
	}
	s.selectByte(int64(n), false)
	s.Message = ""
	list.ScrollTo(int(n/hexview.RowBytes), ui.Center)
}

// Find searches asynchronously for the pattern in control.Query starting after
// the current cursor.
func Find(path string, size int64, s *Control, list *ui.ListState, host Host) {
	pattern, err := hexview.Pattern(s.Query)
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
			list.ScrollTo(int(off/hexview.RowBytes), ui.Center)
		})
	}()
}

// Copy copies up to 1 MiB of selected bytes to the clipboard as space-separated hex.
func Copy(path string, s *Control, services ui.Services, host Host) {
	if !s.Selected {
		return
	}
	start, end := s.Bounds()
	if end-start > maxCopy {
		s.Message = "Select at most 1 MiB to copy."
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
			services.WriteClipboard(b.String())
			s.Message = fmt.Sprintf("Copied %d bytes as hex.", len(data))
		})
	}()
}

func drawRow(c *ui.Context, list *ui.ListState, s *Control, offset int64, data []byte, digits int, charWidth, offsetWidth float32) {
	ui.Row(c).Padding(3, 16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%0*X", digits, offset)).Width(offsetWidth).Font("monospace").FontSize(12).TextColor(theme.Of(c).Muted).SingleLine()
		for i := 0; i < hexview.RowBytes; i++ {
			if i == 8 {
				ui.Box(c).Width(charWidth).Shrink(0)
			}
			if i >= len(data) {
				ui.Box(c).Width(charWidth * 3).Shrink(0)
				continue
			}
			drawCell(c, list, s, offset+int64(i), fmt.Sprintf("%02X", data[i]), data[i], charWidth*3)
		}
		for i, b := range data {
			ch := byte('.')
			if b >= 32 && b <= 126 {
				ch = b
			}
			drawCell(c, list, s, offset+int64(i), string(ch), b, charWidth)
		}
	})
}

func drawCell(c *ui.Context, list *ui.ListState, s *Control, pos int64, text string, value byte, width float32) {
	cell := ui.ButtonBase(c.Key(fmt.Sprintf("%d:%s", pos, text))).Label(fmt.Sprintf(locales.MsgByteXS(), pos, text)).Width(width).Shrink(0).Padding(0).FocusRing(false)
	if s.Selected {
		lo, hi := s.Bounds()
		if pos >= lo && pos < hi {
			cell.Background(c.Theme().Accent.Alpha(0.25))
		}
	}
	cell.Children(func() {
		t := ui.Text(c, text).Font("monospace").FontSize(12).SingleLine()
		if value == 0 {
			t.TextColor(c.Theme().TextMuted)
		}
	})
	if cell.Clicked() {
		s.selectByte(pos, cell.ClickModifiers()&ui.Shift != 0)
		list.Handle.Focus(c)
	}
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
