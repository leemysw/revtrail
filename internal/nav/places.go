// INPUT: 阅读位置。
// OUTPUT: Places：最近去过或改过的位置，相邻的合并，有上限。
// POS: Recent Locations 与 Last Edit Location 的数据。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package nav

// PlaceNear is how many lines apart two places of a file are one place.
const PlaceNear = 3

// Places are the places last visited or edited, the latest last, as
// IntelliJ's recent places: a place near one of the same file listed
// before takes its place, so a run of edits is one place.
type Places struct {
	List  []Entry
	Limit int
}

// Near reports whether a and b are one place.
func Near(a, b Entry) bool {
	d := a.Line - b.Line
	return a.Path == b.Path && d <= PlaceNear && d >= -PlaceNear
}

// Add records e as the latest place.
func (p *Places) Add(e Entry) {
	out := p.List[:0]
	for _, old := range p.List {
		if !Near(old, e) {
			out = append(out, old)
		}
	}
	limit := p.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	p.List = appendBounded(out, e, limit)
}

// Forget drops the places of a document, as one whose file is gone.
func (p *Places) Forget(path string) { p.List = without(p.List, path) }
