// INPUT: 工作区根路径、相对文件列表与查询词。
// OUTPUT: BuildFilterTree：命中文件及其所在目录构成的树。
// POS: 项目树筛选的数据构建。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package workspace

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
)

// BuildFilterTree returns, for the files under root, the matching entries of
// each folder, the root's entries, and how many files matched. Paths are
// absolute, as the tree keeps them.
func BuildFilterTree(root string, files []string, query string) (map[string][]string, []string, int) {
	words := strings.Fields(strings.ToLower(query))
	tree := map[string][]string{}
	seen := map[string]bool{}
	matches := 0
	for _, rel := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if !Within(root, p) || !holdsWords(RelPath(root, p), words) {
			continue
		}
		matches++
		for p != root {
			parent := filepath.Dir(p)
			if !seen[p] {
				seen[p] = true
				tree[parent] = append(tree[parent], p)
			}
			if !Within(root, parent) {
				break
			}
			p = parent
		}
	}
	for _, entries := range tree {
		sortFilterEntries(tree, entries)
	}
	return tree, tree[root], matches
}

// holdsWords reports whether path holds every word, ignoring case.
func holdsWords(path string, words []string) bool {
	path = strings.ToLower(filepath.ToSlash(path))
	for _, w := range words {
		if !strings.Contains(path, w) {
			return false
		}
	}
	return true
}

// sortFilterEntries puts a folder's directories before its files, each by name
// ignoring case, as the navigator shows them.
func sortFilterEntries(tree map[string][]string, entries []string) {
	slices.SortFunc(entries, func(a, b string) int {
		if da, db := tree[a] != nil, tree[b] != nil; da != db {
			if da {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(filepath.Base(a)), strings.ToLower(filepath.Base(b)))
	})
}
