// INPUT: workspace 包与文件列表。
// OUTPUT: 项目树筛选状态与同步。
// POS: Filter Files 的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/workspace"
)

// treeFilter is the file tree's filter, as Xcode's navigator filter: the
// files whose paths hold every word of the query, and the folders they are
// in, open. It filters the workspace's file list, so it finds files in
// folders the tree has not opened yet.
type treeFilter struct {
	speed     treeSearch
	query     string              // what the field holds
	tree      map[string][]string // a folder's matching entries, by path
	roots     []string            // the root's entries
	forQuery  string              // the query tree is built for
	matches   int                 // the files that match, not counting their folders
	field     ui.Element          // the field, which Filter Files focuses
	focus     bool                // the field is to take the keys
	toList    bool                // the tree is to take the keys, as Down in the field asks
	savedOpen []string            // the folders open before filtering began
	saved     bool
}

// filtering reports whether the tree shows a filter's matches.
func (a *App) filtering() bool { return strings.TrimSpace(a.filter.query) != "" }

// syncFilter builds the tree of the filter's matches when the query or the
// file list changed, and puts the tree back as it was when the filter
// clears.
func (a *App) syncFilter() {
	f := &a.filter
	q := strings.TrimSpace(f.query)
	if q == "" {
		if f.saved {
			a.tree.Open.Replace(f.savedOpen...)
			f.saved = false
		}
		f.forQuery, f.tree, f.roots, f.matches = "", nil, nil, 0
		return
	}
	if f.forQuery == q {
		return
	}
	if a.quick.files == nil {
		a.ensureFiles()
		f.forQuery, f.tree, f.roots, f.matches = q, nil, nil, 0
		return
	}
	f.forQuery = q
	files := slices.DeleteFunc(slices.Clone(a.quick.files), a.hiddenPath)
	f.tree, f.roots, f.matches = workspace.BuildFilterTree(a.root, files, q)
	if !f.saved {
		f.saved = true
		f.savedOpen = a.tree.Open.PeekKeys()
	}
	// Every folder a match is in opens, as a filter's outline shows its
	// matches at once; clearing the filter puts back the folders that
	// were open before.
	a.tree.Open.Replace(slices.Collect(maps.Keys(f.tree))...)
	if p := a.tree.Cur.Peek(); p != "" && !slices.Contains(a.treeItems(), p) {
		a.chooseInTree("")
	}
}
