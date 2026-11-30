package nav

import (
	"slices"
	"testing"
)

func TestPlacesMergeNearOnes(t *testing.T) {
	var p Places
	p.Add(Entry{Path: "a", Line: 10})
	p.Add(Entry{Path: "b", Line: 1})
	p.Add(Entry{Path: "a", Line: 12}) // near a:10, which it replaces
	p.Add(Entry{Path: "a", Line: 40})
	want := []Entry{{Path: "b", Line: 1}, {Path: "a", Line: 12}, {Path: "a", Line: 40}}
	if !slices.Equal(p.List, want) {
		t.Fatalf("places %v, want %v", p.List, want)
	}
	p.Forget("a")
	if !slices.Equal(p.List, want[:1]) {
		t.Fatalf("after Forget: %v", p.List)
	}
	p = Places{Limit: 2}
	for i := range 5 {
		p.Add(Entry{Path: "a", Line: i * 10})
	}
	if len(p.List) != 2 || p.List[1].Line != 40 {
		t.Fatalf("bounded: %v", p.List)
	}
}
