// INPUT: 文档路径、尺寸与 internal/hexui。
// OUTPUT: 十六进制视图与 *App 的桥接（canViewBytes、hexView）。
// POS: 二进制查看器的应用层适配。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"

	"revtrail/internal/hexui"
	"revtrail/internal/workspace"
)

func (a *App) canViewBytes(path string) bool {
	d := a.docs[path]
	return d != nil && !d.untitled && !d.loading && d.err == nil && !(d.kind == workspace.Binary && d.image == nil && !d.pdf)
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

func (a *App) hexView(g *group, d *doc) {
	if d.hex == nil {
		d.hex = hexui.NewState()
	}
	if g.hexControls == nil {
		g.hexControls = map[string]*hexui.Control{}
	}
	control := g.hexControls[d.path]
	if control == nil {
		control = hexui.NewControl()
		g.hexControls[d.path] = control
	}
	// The view is made anew as the file changes.
	type shown struct {
		size int64
		seq  int
		hex  *hexui.State
	}
	on(a, func() shown { return shown{d.size, d.seq, d.hex} }, func(v shown) {
		hexui.View(d.path, v.size, v.seq, v.hex, control, a.hexHost(d, v.hex))
	})
	a.groupFocusTo(g, control.Focus)
}
