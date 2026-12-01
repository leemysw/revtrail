// INPUT: Markdown 源码编辑器的键盘与文本输入事件（editor.State.OnInput）。
// OUTPUT: 列表与引用续行（含空项退出）、Tab / Shift+Tab 列表缩进、选区符号包裹与选中文本粘贴 URL 成链。
// POS: Markdown 源码模式的轻量写作辅助；只响应键盘输入，不触及非 Markdown 文件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"net/url"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// markdownInput handles Markdown-specific writing conveniences in source mode:
// list/quote continuation on Enter, list indent/outdent on Tab/Shift+Tab,
// wrapping a selection with emphasis/code/link delimiters, and pasting a URL
// over selected text as [text](url).
func (a *App) markdownInput(d *doc, st *editor.State, ev ui.InputEvent) bool {
	if st == nil || st.ReadOnly || d == nil || d.buf == nil || !isMarkdown(d.path) {
		return false
	}
	sels := st.Selections()
	if len(sels) != 1 {
		return false
	}
	sel := sels[0]

	switch ev.Kind {
	case ui.InputKeyDown:
		switch {
		case ev.Key == ui.KeyEnter && ev.Mods == 0 && sel.Anchor == sel.Head:
			return markdownHandleEnter(st, sel.Head)
		case ev.Key == ui.KeyTab && (ev.Mods == 0 || ev.Mods == ui.Shift) && sel.Anchor == sel.Head:
			return markdownHandleTab(st, sel.Head, ev.Mods == ui.Shift)
		case ev.Key == ui.KeyV && ev.Mods == markdownPasteMod() && sel.Anchor != sel.Head:
			return markdownHandleSmartURLPaste(st, sel, a.services.ReadClipboard())
		}
	case ui.InputText:
		if sel.Anchor != sel.Head {
			return markdownHandleWrap(st, sel, ev.Text)
		}
	}
	return false
}

func markdownPasteMod() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Cmd
	}
	return ui.Ctrl
}

type mdLinePrefix struct {
	prefixLen  int
	nextPrefix string
	isList     bool
	empty      bool
}

// parseMarkdownLinePrefix parses a blockquote and/or list marker prefix at the
// start of a Markdown line (e.g. "  - [x] ", "1. ", "> - ").
func parseMarkdownLinePrefix(line string) (mdLinePrefix, bool) {
	i := 0
	var quotePrefix strings.Builder
	hasQuote := false
	for i < len(line) {
		start := i
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i < len(line) && line[i] == '>' {
			hasQuote = true
			quotePrefix.WriteString(line[start : i+1])
			i++
			if i < len(line) && line[i] == ' ' {
				quotePrefix.WriteByte(' ')
				i++
			}
			continue
		}
		i = start
		break
	}

	indentStart := i
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	indent := line[indentStart:i]

	// Check for unordered list (- / * / +), task list, or ordered list (1. / 1)).
	if i < len(line) {
		switch line[i] {
		case '-', '*', '+':
			marker := line[i]
			if i+1 < len(line) && (line[i+1] == ' ' || line[i+1] == '\t') {
				sep := line[i+1]
				j := i + 2
				next := quotePrefix.String() + indent + string(marker) + string(sep)
				if j+3 <= len(line) && line[j] == '[' && line[j+2] == ']' &&
					(line[j+1] == ' ' || line[j+1] == 'x' || line[j+1] == 'X') &&
					(j+3 == len(line) || line[j+3] == ' ' || line[j+3] == '\t') {
					j += 3
					taskSep := byte(' ')
					if j < len(line) && (line[j] == ' ' || line[j] == '\t') {
						taskSep = line[j]
						j++
					}
					next += "[ ]" + string(taskSep)
				}
				return mdLinePrefix{
					prefixLen:  j,
					nextPrefix: next,
					isList:     true,
					empty:      strings.TrimSpace(line[j:]) == "",
				}, true
			}
		default:
			if line[i] >= '0' && line[i] <= '9' {
				numStart := i
				for i < len(line) && line[i] >= '0' && line[i] <= '9' {
					i++
				}
				if i < len(line) && (line[i] == '.' || line[i] == ')') &&
					i+1 < len(line) && (line[i+1] == ' ' || line[i+1] == '\t') {
					delim := line[i]
					sep := line[i+1]
					n, err := strconv.Atoi(line[numStart:i])
					if err == nil {
						j := i + 2
						next := fmt.Sprintf("%s%s%d%c%c", quotePrefix.String(), indent, n+1, delim, sep)
						return mdLinePrefix{
							prefixLen:  j,
							nextPrefix: next,
							isList:     true,
							empty:      strings.TrimSpace(line[j:]) == "",
						}, true
					}
				}
			}
		}
	}

	if hasQuote {
		qp := quotePrefix.String()
		return mdLinePrefix{
			prefixLen:  len(qp),
			nextPrefix: qp,
			isList:     false,
			empty:      strings.TrimSpace(line[len(qp):]) == "",
		}, true
	}
	return mdLinePrefix{}, false
}

// inMarkdownCodeFence reports whether 0-based line lies inside an open fenced
// code block (``` or ~~~).
func inMarkdownCodeFence(buf *editor.Buffer, line int) bool {
	var fenceChar byte
	fenceLen := 0
	limit := min(line, buf.LineCount())
	for i := 0; i < limit; i++ {
		trimmed := strings.TrimLeft(buf.Line(i), " \t")
		if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
			continue
		}
		ch := trimmed[0]
		n := 0
		for n < len(trimmed) && trimmed[n] == ch {
			n++
		}
		if n < 3 {
			continue
		}
		if fenceChar == 0 {
			fenceChar, fenceLen = ch, n
		} else if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
			fenceChar, fenceLen = 0, 0
		}
	}
	return fenceChar != 0
}

func markdownHandleEnter(st *editor.State, caret int) bool {
	pos := st.Buffer.Pos(caret)
	line := st.Buffer.Line(pos.Line)
	pref, ok := parseMarkdownLinePrefix(line)
	if !ok || pos.Col < pref.prefixLen || inMarkdownCodeFence(st.Buffer, pos.Line) {
		return false
	}
	if pref.empty {
		lineStart := st.Buffer.Offset(editor.Pos{Line: pos.Line, Col: 0})
		st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineStart + len(line), Text: ""})
		st.Select(lineStart, lineStart)
		return true
	}
	st.Insert("\n" + pref.nextPrefix)
	return true
}

func markdownHandleTab(st *editor.State, caret int, shift bool) bool {
	pos := st.Buffer.Pos(caret)
	line := st.Buffer.Line(pos.Line)
	pref, ok := parseMarkdownLinePrefix(line)
	if !ok || !pref.isList || inMarkdownCodeFence(st.Buffer, pos.Line) {
		return false
	}
	lineStart := st.Buffer.Offset(editor.Pos{Line: pos.Line, Col: 0})
	if !shift {
		st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineStart, Text: "  "})
		st.Select(caret+2, caret+2)
		return true
	}
	remove := 0
	switch {
	case strings.HasPrefix(line, "  "):
		remove = 2
	case strings.HasPrefix(line, "\t"), strings.HasPrefix(line, " "):
		remove = 1
	default:
		return true
	}
	st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineStart + remove, Text: ""})
	nextCaret := max(lineStart, caret-remove)
	st.Select(nextCaret, nextCaret)
	return true
}

func markdownHandleWrap(st *editor.State, sel editor.Selection, text string) bool {
	if len(text) != 1 {
		return false
	}
	switch text[0] {
	case '*', '_', '`', '~', '[':
	default:
		return false
	}
	lo, hi := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	selected := st.Buffer.Slice(lo, hi)
	if text == "[" {
		replacement := "[" + selected + "]()"
		st.Buffer.Edit(editor.Edit{Start: lo, End: hi, Text: replacement})
		cursor := lo + 1 + len(selected) + 2
		st.Select(cursor, cursor)
		return true
	}
	replacement := text + selected + text
	st.Buffer.Edit(editor.Edit{Start: lo, End: hi, Text: replacement})
	st.Select(lo+1, lo+1+len(selected))
	return true
}

func markdownHandleSmartURLPaste(st *editor.State, sel editor.Selection, clip string) bool {
	rawURL := strings.TrimSpace(clip)
	if !isHTTPURL(rawURL) {
		return false
	}
	lo, hi := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	selected := st.Buffer.Slice(lo, hi)
	if selected == "" || strings.ContainsAny(selected, "\r\n") || isHTTPURL(strings.TrimSpace(selected)) {
		return false
	}
	replacement := "[" + selected + "](" + rawURL + ")"
	st.Buffer.Edit(editor.Edit{Start: lo, End: hi, Text: replacement})
	end := lo + len(replacement)
	st.Select(end, end)
	return true
}

func isHTTPURL(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
