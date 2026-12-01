// INPUT: 文档路径、尺寸与 internal/hexui。
// OUTPUT: 十六进制视图与 *App 的桥接（canViewBytes、hexView）。
// POS: 二进制查看器的应用层适配。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/hexui"
	"revtrail/internal/workspace"
)

func (a *App) canViewBytes(path string) bool {
	d := a.docs[path]
	return d != nil && !d.untitled && !d.loading && d.err == nil && !(d.kind == workspace.Binary && d.image == nil)
}

func (a *App) hexHost(d *doc, h *hexui.State) hexui.Host {
	path, gen, seq := d.path, a.gen, d.seq
	return hexui.Host{
		Context: func() context.Context { return a.wsCtx },
		Post:    a.post.Post,
		Stale: func() bool {
			return a.gen != gen || a.docs[path] != d || d.seq != seq || (h != nil && d.hex != h)
		},
		ResetState: func() { d.hex = nil },
	}
}

func (a *App) hexView(c *ui.Context, g *group, d *doc) {
	if d.hex == nil {
		d.hex = hexui.NewState()
	}
	if g.hexLists == nil {
		g.hexLists = map[string]*ui.ListState{}
	}
	if g.hexLists[d.path] == nil {
		g.hexLists[d.path] = &ui.ListState{}
	}
	if g.hexControls == nil {
		g.hexControls = map[string]*hexui.Control{}
	}
	if g.hexControls[d.path] == nil {
		g.hexControls[d.path] = &hexui.Control{}
	}
	hexui.View(c, d.path, d.size, d.seq, d.hex, g.hexLists[d.path], g.hexControls[d.path], a.focusGroupTarget == g, a.hexHost(d, d.hex))
}
