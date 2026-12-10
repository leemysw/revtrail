// INPUT: langserver 槽位、lsp 请求与导航历史。
// OUTPUT: 语言服务器路由/重启（JavaScript 由设置开关决定是否交给 tsrs）、Go to Definition/Implementation/Type Declaration（在声明处改为查找用法）、Find Usages/Callers 与相关项预览加载。
// POS: 从 app.go 拆出的代码智能与导航实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/langserver"
	"revtrail/internal/languages"
	"revtrail/internal/lsp"
	"revtrail/internal/nav"
	"revtrail/internal/syntax"
	"revtrail/internal/tools"
	"revtrail/internal/uri"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// navKind is what a Go To asks the language server for: the
// definition, the implementations or the type's declaration.
type navKind uint8

const (
	navDefinition navKind = iota
	navImplementation
	navTypeDefinition
)

// goToDefinition asks the language server where the symbol at offset of d is defined
// and goes there, in g. Only the latest navigation the user asked for
// wins: a response to an older one is dropped.
func (a *App) goToDefinition(g *group, d *doc, offset int) {
	a.navigate(g, d, offset, navDefinition)
}

// navigateAtCaret is a Go To from the caret of the focused editor, as
// IntelliJ's Implementation(s) (Alt+Cmd+B) and Type Declaration
// (Ctrl+Shift+B).
func (a *App) navigateAtCaret(kind navKind) {
	g := a.focus
	if g == nil {
		return
	}
	if d, st := a.docs[g.active], g.eds[g.active]; d != nil && st != nil {
		a.navigate(g, d, st.Buffer.Offset(st.CursorPos()), kind)
	}
}

// navigate asks the language server for kind at offset of d and goes
// there, in g, or lists the places to choose from.
func (a *App) navigate(g *group, d *doc, offset int, kind navKind) {
	if d.buf == nil {
		return
	}
	a.focus = g
	m := a.serverFor(d.path)
	if m == nil {
		a.noServer(d.path)
		return
	}
	if !a.cfg.IsTrusted(a.root) {
		a.trustAsk = true
		a.afterTrust = func() { a.navigate(g, d, offset, kind) }
		return
	}
	a.cancelNav()
	a.hideLink()
	snap := d.buf.Snapshot()
	pos := snap.Pos(offset)
	from := nav.Entry{Path: d.path, Line: pos.Line, ByteColumn: pos.Col}
	line := snap.Line(pos.Line)
	seq, gen := a.navSeq, a.gen
	ctx, cancel := context.WithTimeout(a.wsCtx, 20*time.Second)
	a.navCancel = cancel
	a.finding = true
	a.findingLabel = "Finding definition…"
	switch kind {
	case navImplementation:
		a.findingLabel = locales.MsgFindingImplementations()
	case navTypeDefinition:
		a.findingLabel = locales.MsgFindingTypeDeclaration()
	}
	a.notice = ""
	go func() {
		defer cancel()
		locs, enc, err := locate(ctx, m, kind, d.uri, snap, pos, line)
		targets, skipped := targetsOf(locs)
		a.post.Post(func() {
			if a.gen != gen || a.navSeq != seq {
				return // the user has moved on
			}
			a.finding = false
			a.navCancel = nil
			if kind == navDefinition && err == nil && len(targets) == 1 && a.isDeclarationAt(targets[0], d.path, pos, line, enc) {
				// Already at the declaration: IntelliJ's Go to
				// Declaration or Usages shows its usages instead.
				a.findUsagesAt(g, d, pos, false, true)
				return
			}
			a.definitionFound(g, from, targets, enc, skipped, err, kind)
		})
	}()
}

func targetsOf(locs []lsp.Location) (targets []target, skipped int) {
	for _, l := range locs {
		p, err := uri.ToPath(l.URI)
		if err != nil {
			skipped++
			continue
		}
		targets = append(targets, target{name: l.Name, path: p, pos: l.Range.Start, end: l.Range.End})
	}
	return targets, skipped
}

// locate asks the server of a document for kind at pos.
func locate(ctx context.Context, m *langserver.Server, kind navKind, docURI string, snap editor.Snapshot, pos editor.Pos, line string) ([]lsp.Location, string, error) {
	c, err := m.Get(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := m.Sync(ctx, c, docURI, snap); err != nil {
		return nil, "", err
	}
	enc := c.Encoding()
	at := lsp.Position{Line: pos.Line, Character: lsp.ColumnToLSP(line, pos.Col, enc)}
	type locator = func(context.Context, string, lsp.Position) ([]lsp.Location, error)
	find := locator(c.Definition)
	switch kind {
	case navImplementation:
		cl, ok := c.(langserver.ImplementationClient)
		if !ok {
			return nil, enc, lsp.ErrUnsupported
		}
		find = cl.Implementation
	case navTypeDefinition:
		cl, ok := c.(langserver.TypeDefinitionClient)
		if !ok {
			return nil, enc, lsp.ErrUnsupported
		}
		find = cl.TypeDefinition
	}
	locs, err := find(ctx, docURI, at)
	return locs, enc, err
}

func (a *App) definitionFound(g *group, from nav.Entry, targets []target, enc string, skipped int, err error, kind navKind) {
	none, title := locales.MsgNoDefinitionFound(), "definitions"
	switch kind {
	case navImplementation:
		none, title = locales.MsgNoImplementationsFound(), locales.NavImplementations()
	case navTypeDefinition:
		none, title = locales.MsgNoTypeDeclarationFound(), locales.NavTypeDeclarations()
	}
	switch {
	case err != nil:
		a.lspFailure(err)
	case len(targets) == 0 && skipped > 0:
		a.note(locales.MsgTheDefinitionIsInAPlaceThatIs(), false)
	case len(targets) == 0:
		a.note(none, false)
	case len(targets) == 1:
		a.jump(g, from, targets[0], enc)
	default:
		a.choices = &defChoices{g: g, from: from, enc: enc, locs: targets, title: title}
		a.git.peek = nil
		a.loadRelatedPreviews(a.choices)
	}
}

// lspFailure reports why a language server request failed.
func (a *App) lspFailure(err error) {
	switch {
	case errors.Is(err, languages.ErrNoGopls):
		a.note(locales.MsgGoToDefinitionNeedsGoplsInstallItWith(), true)
	case errors.Is(err, languages.ErrNoCMakeServer):
		a.note(locales.MsgInstallCmakeLanguageServerAndMakeItAvailable(), true)
	case errors.Is(err, languages.ErrNoClangd):
		a.note(locales.MsgInstallClangdAndMakeItAvailableOnPATH(), true)
	case errors.Is(err, languages.ErrNoTypeScriptServer):
		a.note(locales.MsgInstallTheTypeScriptLanguageServerInSettingsThen(), true)
	case errors.Is(err, context.DeadlineExceeded):
		a.note(locales.MsgTheLanguageServerTookTooLongToAnswer(), true)
	case errors.Is(err, context.Canceled):
	case errors.Is(err, lsp.ErrUnsupported):
		a.note(locales.MsgLanguageServerCannotDoThis(), false)
	default:
		a.note(locales.MsgLanguageServerFailed()+err.Error(), true)
	}
}

// jump goes to a definition in g, recording where it came from.
func (a *App) jump(g *group, from nav.Entry, t target, enc string) {
	a.choices = nil
	a.leave(from)
	pos := t.pos
	a.openIn(g, t.path, goTo{lsp: &pos, enc: enc})
}

// trust records that the user trusts the workspace to run language servers in.
func (a *App) trust() {
	a.cfg.Trust(a.root)
	a.saveConfig()
	a.trustAsk = false
	a.openServerDocuments(nil)
	if fn := a.afterTrust; fn != nil {
		a.afterTrust = nil
		fn()
	}
}

func (a *App) serverStateCallback(kind langKind, name string, gen int, epoch uint64) func(langserver.State, error) {
	return func(s langserver.State, err error) {
		a.post.Post(func() {
			if a.gen == gen && a.langs[kind].epoch == epoch {
				a.langs[kind].state, a.langs[kind].err = s, err
				a.serverStateLog(name, s, err)
			}
		})
	}
}

func (a *App) retryServer(kind langKind) {
	sl := &a.langs[kind]
	if sl.server == nil {
		return
	}
	a.invalidateHover()
	sl.server.Retry()
	sl.state, sl.err = sl.server.Status()
	a.notice = ""
	a.openServerDocuments(sl.server)
}

func (a *App) stopServersWait(timeout time.Duration) {
	for i := range a.langs {
		if a.langs[i].server != nil {
			a.langs[i].server.StopWait(timeout)
		}
	}
}

func (a *App) allServers() []*langserver.Server {
	servers := make([]*langserver.Server, 0, len(a.langs))
	for i := range a.langs {
		if a.langs[i].server != nil {
			servers = append(servers, a.langs[i].server)
		}
	}
	return servers
}

// describeErr phrases a file error for the user, without the path.
func describeErr(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "it does not exist"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, workspace.ErrNotDir):
		return "it is not a folder"
	case errors.Is(err, workspace.ErrNotRegular):
		return "it is not a regular file"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func (a *App) serverFor(path string) *langserver.Server {
	switch {
	case strings.EqualFold(filepath.Ext(path), ".go"):
		return a.langs[langGo].server
	case languages.JavaScript(path):
		if !a.cfg.JavaScript {
			return nil
		}
		return a.langs[langTS].server
	case languages.TypeScriptLanguage(path) != "":
		return a.langs[langTS].server
	case languages.PythonLanguage(path) != "":
		return a.langs[langPython].server
	case languages.CMakeLanguage(path) != "":
		return a.langs[langCMake].server
	case languages.ClangLanguage(path) != "":
		return a.langs[langClang].server
	}
	return nil
}

// noServerMessage says why path has no language server.
func (a *App) noServerMessage(path string) string {
	if languages.JavaScript(path) && !a.cfg.JavaScript {
		return locales.MsgJavaScriptIntelligenceIsOff()
	}
	return locales.MsgNoLanguageServerIsConfiguredForThisFile()
}

// noServer says that path has no language server; for JavaScript, whose
// is off until Settings turns it on, it offers those settings.
func (a *App) noServer(path string) {
	msg := a.noServerMessage(path)
	a.note(msg, false)
	if languages.JavaScript(path) && !a.cfg.JavaScript {
		a.notify(msg, false, action{locales.Settings(), func() {
			a.host.OpenSettings()
			a.settingsGo("intelligence")
			a.host.RefreshSettings()
		}})
	}
}

// syncJavaScript follows Settings' JavaScript switch, which every window
// shares: turned on, the open JavaScript documents go to tsrs; turned
// off, they leave it, and their diagnostics go.
func (a *App) syncJavaScript() {
	on := a.cfg.JavaScript
	if on == a.javaScript {
		return
	}
	a.javaScript = on
	m := a.langs[langTS].server
	if m == nil {
		return
	}
	a.invalidateHover()
	if on {
		a.openServerDocuments(m)
		return
	}
	for _, d := range a.docs {
		if !languages.JavaScript(d.path) || d.buf == nil {
			continue
		}
		m.Close(d.uri)
		d.diagnostics, d.diagnosed, d.lspDiagnostics = nil, false, nil
		for _, g := range a.groups() {
			if st := g.eds[d.path]; st != nil {
				st.SetDiagnostics(d.buf.Version(), nil)
			}
		}
	}
}

func (a *App) resetGoServer() {
	sl := &a.langs[langGo]
	if sl.server != nil {
		sl.server.Stop()
		sl.server = nil
	}
	sl.state, sl.err = langserver.Off, nil
	sl.epoch++
	if a.root == "" {
		return
	}
	gen := a.gen
	sl.server = langserver.New(langserver.Options{
		Name:          "gopls",
		Root:          a.root,
		Start:         a.startLSP(a.serverLog("gopls"), a.goEnv()),
		OnState:       a.serverStateCallback(langGo, "gopls", gen, sl.epoch),
		OnDiagnostics: a.diagnosticsHandler(gen),
		Logf:          a.serverLog("gopls"),
	})
}

func (a *App) resetTypeScriptServer() {
	sl := &a.langs[langTS]
	sl.epoch++
	sl.state, sl.err = langserver.Off, nil
	sl.server = nil
	if a.root == "" {
		return
	}
	sl.server = languages.NewTypeScriptServer(
		a.root,
		languages.StartTypeScript(a.serverLog("tsrs")),
		a.serverStateCallback(langTS, "tsrs", a.gen, sl.epoch),
		a.diagnosticsHandler(a.gen),
		a.serverLog("tsrs"),
	)
}

func (a *App) resetPythonServer() {
	sl := &a.langs[langPython]
	if sl.server != nil {
		sl.server.Stop()
		sl.server = nil
	}
	sl.epoch++
	sl.state, sl.err = langserver.Off, nil
	if a.root == "" {
		return
	}
	tyPath := tools.TyPath()
	sl.server = languages.NewPythonServer(
		a.root,
		languages.StartTy(a.serverLog("ty"), a.pythonPath(), tyPath),
		a.serverStateCallback(langPython, "ty", a.gen, sl.epoch),
		a.diagnosticsHandler(a.gen),
		a.serverLog("ty"),
		tyPath,
	)
}

func (a *App) openLanguageDocument(m *langserver.Server, ctx context.Context, d *doc, docURI string, snap editor.Snapshot) {
	client, err := m.Get(ctx)
	if err != nil {
		return
	}
	if err = m.Sync(ctx, client, docURI, snap); err != nil {
		return
	}
	a.post.Post(func() {
		if d.uri == docURI && a.docs[d.path] == d && a.serverFor(d.path) == m && d.buf != nil && d.buf.Version() != snap.Version() {
			m.Changed(docURI, d.buf.Snapshot())
		}
	})
}

func (a *App) openServerDocuments(only *langserver.Server) {
	if a.root == "" || a.wsCtx == nil || !a.cfg.IsTrusted(a.root) {
		return
	}
	for _, d := range a.docs {
		if d.buf == nil {
			continue
		}
		m := a.serverFor(d.path)
		if m == nil || (only != nil && only != m) {
			continue
		}
		go a.openLanguageDocument(m, a.wsCtx, d, d.uri, d.buf.Snapshot())
	}
}

// isDeclarationAt reports whether the definition t found for pos of the
// document at path, whose line is line, is the word at pos itself.
func (a *App) isDeclarationAt(t target, path string, pos editor.Pos, line, enc string) bool {
	if workspace.DocPath(a.root, a.realRoot, t.path) != path || t.pos.Line != pos.Line {
		return false
	}
	end := len(line)
	if t.end.Line == pos.Line {
		end = lsp.ColumnFromLSP(line, t.end.Character, enc)
	}
	return lsp.ColumnFromLSP(line, t.pos.Character, enc) <= pos.Col && pos.Col <= end
}

// findUsages requests references or incoming calls for the focused symbol.
func (a *App) findUsages(callers bool) {
	g := a.focus
	if g == nil {
		return
	}
	d := a.docs[g.active]
	st := g.eds[g.active]
	if d == nil || d.buf == nil || st == nil {
		return
	}
	a.findUsagesAt(g, d, st.CursorPos(), callers, false)
}

// findUsagesAt requests references or incoming calls for the symbol at
// pos of d. From a declaration clicked to, a single usage is gone to
// straight away, as IntelliJ's Go to Declaration or Usages does.
func (a *App) findUsagesAt(g *group, d *doc, pos editor.Pos, callers, fromDeclaration bool) {
	m := a.serverFor(d.path)
	if m == nil {
		a.noServer(d.path)
		return
	}
	if !a.cfg.IsTrusted(a.root) {
		a.trustAsk = true
		a.afterTrust = func() { a.findUsagesAt(g, d, pos, callers, fromDeclaration) }
		return
	}
	a.focus = g
	a.term.maximized = noToolWin
	a.cancelNav()
	a.hideLink()
	snap := d.buf.Snapshot()
	from := nav.Entry{Path: d.path, Line: pos.Line, ByteColumn: pos.Col}
	ctx, cancel := context.WithTimeout(a.wsCtx, 20*time.Second)
	a.navCancel = cancel
	a.finding = true
	a.findingLabel = "Finding references…"
	if callers {
		a.findingLabel = "Finding callers…"
	}
	a.notice = ""
	seq, gen := a.navSeq, a.gen
	go func() {
		defer cancel()
		c, err := m.Get(ctx)
		var locations []lsp.Location
		enc := ""
		if err == nil {
			err = m.Sync(ctx, c, d.uri, snap)
		}
		if err == nil {
			enc = c.Encoding()
			at := lsp.Position{Line: pos.Line, Character: lsp.ColumnToLSP(snap.Line(pos.Line), pos.Col, enc)}
			if callers {
				if client, ok := c.(langserver.CallersClient); ok {
					locations, err = client.Callers(ctx, d.uri, at)
				} else {
					err = errors.New("this language server does not support finding callers")
				}
			} else {
				if client, ok := c.(langserver.ReferencesClient); ok {
					locations, err = client.References(ctx, d.uri, at)
				} else {
					err = errors.New("this language server does not support references")
				}
			}
		}
		targets, skipped := targetsOf(locations)
		a.post.Post(func() {
			if a.gen != gen || a.navSeq != seq {
				return
			}
			a.finding = false
			a.navCancel = nil
			if err != nil {
				a.lspFailure(err)
				return
			}
			name := "references"
			if callers {
				name = "callers"
			}
			if len(targets) == 0 {
				if skipped > 0 {
					a.note(locales.MsgResultsAreNotInLocalFiles(), false)
				} else if callers {
					a.note(locales.MsgNoCallersFound(), false)
				} else {
					a.note(locales.MsgNoReferencesFound(), false)
				}
				return
			}
			if fromDeclaration && len(targets) == 1 {
				a.jump(g, from, targets[0], enc)
				return
			}
			a.choices = &defChoices{g: g, from: from, enc: enc, locs: targets, title: name}
			a.git.peek = nil
			a.loadRelatedPreviews(a.choices)
		})
	}()
}

func (a *App) loadRelatedPreviews(ch *defChoices) {
	// Snapshots preserve unsaved edits without reading editor state in a worker.
	snapshots := make(map[string]editor.Snapshot)
	for _, t := range ch.locs {
		path := workspace.DocPath(a.root, a.realRoot, t.path)
		if d := a.docs[path]; d != nil && d.buf != nil {
			snapshots[t.path] = d.buf.Snapshot()
		}
	}
	targets := slices.Clone(ch.locs)
	ctx, gen := a.wsCtx, a.gen
	go func() {
		files := make(map[string][]string)
		buffers := make(map[string]*editor.Buffer)
		for i := range targets {
			if ctx.Err() != nil {
				return
			}
			t := &targets[i]
			if snap, ok := snapshots[t.path]; ok {
				if buffers[t.path] == nil {
					buffers[t.path] = editor.NewBuffer(snap.String())
					buffers[t.path].SetLanguage(syntax.For(t.path))
				}
				if t.pos.Line >= 0 && t.pos.Line < snap.LineCount() {
					t.previewStart = max(0, t.pos.Line-2)
					for line := t.previewStart; line < min(snap.LineCount(), t.pos.Line+3); line++ {
						t.preview = append(t.preview, snap.Line(line))
					}
				}
				continue
			}
			lines, ok := files[t.path]
			if !ok {
				if f, err := workspace.ReadFile(t.path); err == nil && f.Kind == workspace.Text {
					lines = strings.Split(f.Text, "\n")
					buffers[t.path] = editor.NewBuffer(f.Text)
					buffers[t.path].SetLanguage(syntax.For(t.path))
				}
				files[t.path] = lines
			}
			if t.pos.Line >= 0 && t.pos.Line < len(lines) {
				t.previewStart = max(0, t.pos.Line-2)
				t.preview = slices.Clone(lines[t.previewStart:min(len(lines), t.pos.Line+3)])
			}
		}
		a.post.Post(func() {
			if a.gen == gen && a.choices == ch {
				ch.locs = targets
				ch.buffers = buffers
				a.selectRelated(ch, ch.selected)
			}
		})
	}()
}

func (a *App) selectRelated(ch *defChoices, index int) {
	if index < 0 || index >= len(ch.locs) {
		return
	}
	ch.selected = index
	t := ch.locs[index]
	buf := ch.buffers[t.path]
	if buf == nil {
		ch.previewEditor = nil
		ch.previewPath = ""
		return
	}
	if ch.previewEditor == nil || ch.previewPath != t.path {
		label := "Reference code preview"
		if ch.title == "definitions" {
			label = "Definition code preview"
		}
		ch.previewEditor = &editor.State{Buffer: buf, ReadOnly: true, Label: label, Theme: a.edTheme}
		a.applyEditorPrefs(ch.previewEditor)
		ch.previewPath = t.path
	}
	line := min(max(t.pos.Line, 0), buf.LineCount()-1)
	col := lsp.ColumnFromLSP(buf.Line(line), t.pos.Character, ch.enc)
	ch.previewEditor.LineBackgrounds = []editor.LineBackground{{First: line, Last: line, Color: a.colors().Pill}}
	ch.previewEditor.GoTo(editor.Pos{Line: line, Col: col})
	if t.end.Line == t.pos.Line && t.end.Character > t.pos.Character {
		end := lsp.ColumnFromLSP(buf.Line(line), t.end.Character, ch.enc)
		ch.previewEditor.TextBackgrounds = []editor.TextBackground{{Start: buf.Offset(editor.Pos{Line: line, Col: col}), End: buf.Offset(editor.Pos{Line: line, Col: end}), Color: a.colors().Match}}
	} else {
		ch.previewEditor.TextBackgrounds = nil
	}
}

func (a *App) openProject(path string) {
	if a.root != "" && a.host.OpenProjectWindow(path) {
		return
	}
	a.openWorkspace(path)
}
