package diagram

import (
	"slices"
	"strings"
	"testing"
)

func measure(s string, bold bool) (float32, float32) { return float32(len([]rune(s))) * 7, 16 }

func texts(d *Diagram) []string {
	var out []string
	for _, l := range d.Labels {
		out = append(out, l.Text)
	}
	return out
}

func lay(t *testing.T, lang, src string) *Diagram {
	t.Helper()
	d, err := Layout(lang, src, measure)
	if err != nil {
		t.Fatalf("Layout(%s): %v", lang, err)
	}
	if d.Width <= 0 || d.Height <= 0 || len(d.Shapes) == 0 {
		t.Fatalf("empty diagram: %+v", d)
	}
	return d
}

func hasAll(t *testing.T, d *Diagram, want ...string) {
	t.Helper()
	got := texts(d)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Fatalf("labels lack %q: %q", w, got)
		}
	}
}

func TestFlowchart(t *testing.T) {
	d := lay(t, "mermaid", `%%{init: {"theme": "dark"}}%%
flowchart LR
  A["Start<br>here"] -->|go| B{Choice} & C([Stop])
  B -- no --> D[(Store)]; B -.-> A
  subgraph S [Group]
    D
  end
  click A callback
  classDef x fill:#f00
`)
	hasAll(t, d, "Start", "here", "go", "Choice", "Stop", "no", "Store", "Group")
	g, err := parseFlowchart("LR", mermaidLines("flowchart LR\nA-->B-->C\nA---D\nA-.->E\nA==>F\nA--oG\nA--xH\nA<-->I\nnode-1 --> node-2")[1:])
	if err != nil {
		t.Fatal(err)
	}
	if len(g.edges) != 9 || g.ids["node-1"] == nil {
		t.Fatalf("edges %d, nodes %v", len(g.edges), g.ids)
	}
	kinds := []struct {
		line       lineStyle
		head, tail headKind
	}{{lineSolid, headArrow, headNone}, {lineSolid, headArrow, headNone}, {lineSolid, headNone, headNone},
		{lineDotted, headArrow, headNone}, {lineThick, headArrow, headNone}, {lineSolid, headCircle, headNone},
		{lineSolid, headCross, headNone}, {lineSolid, headArrow, headArrow}}
	for i, k := range kinds {
		e := g.edges[i]
		if e.line != k.line || e.head != k.head || e.tail != k.tail {
			t.Fatalf("edge %d: %+v, want %+v", i, e, k)
		}
	}
}

func TestFlowchartErrors(t *testing.T) {
	if _, err := Layout("mermaid", "flowchart TD\n  A -->", measure); err == nil {
		t.Fatal("a dangling link lays out")
	}
	if _, err := Layout("mermaid", "pie\n  \"a\": 1", measure); err != ErrUnsupported {
		t.Fatalf("pie: %v", err)
	}
}

func TestSequence(t *testing.T) {
	d := lay(t, "mermaid", `sequenceDiagram
  autonumber
  participant A as Alice
  actor B as Bob
  A->>+B: Hello
  loop Every minute
    B-->>A: Fine
  end
  alt sick
    B-xA: No
  else well
    B->>B: Think
  end
  Note over A,B: Both
  B-->>-A: Bye`)
	hasAll(t, d, "Alice", "Bob", "1. Hello", "2. Fine", "loop", "[Every minute]", "alt", "[sick]", "[well]", "4. Think", "Both", "5. Bye")
	for _, l := range d.Labels {
		if l.X < 0 || l.X > d.Width {
			t.Fatalf("label %q at %v outside 0..%v", l.Text, l.X, d.Width)
		}
	}
}

func TestStateAndClass(t *testing.T) {
	d := lay(t, "mermaid", `stateDiagram-v2
  [*] --> Idle
  Idle --> Busy : start
  state Busy {
    [*] --> Work
  }
  state pick <<choice>>
  Busy --> pick
  pick --> [*]
  note right of Idle : waits`)
	hasAll(t, d, "Idle", "start", "Busy", "Work", "waits")
	d = lay(t, "mermaid", `classDiagram
  Animal <|-- Duck
  Animal "1" *-- "many" Leg : has
  class Duck {
    +String beak
    +swim() void
  }
  class List~T~
  <<interface>> Animal`)
	hasAll(t, d, "Animal", "Duck", "+String beak", "+swim() void", "List<T>", "«interface»", "1", "many", "has")
}

func TestDOT(t *testing.T) {
	d := lay(t, "dot", `digraph { a -> b [label="go"]; subgraph cluster_x { label="X"; b } }`)
	hasAll(t, d, "a", "b", "go", "X")
	if _, err := Layout("graphviz", "digraph {", measure); err == nil {
		t.Fatal("broken DOT lays out")
	}
}

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{
		`"a<br/>b"`:        "a\nb",
		"`**bold** text`":  "bold text",
		"a #quot;b#quot;":  `a "b"`,
		"fa:fa-car Car":    "Car",
		"<b>x</b> &amp; y": "x & y",
	} {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
	if strings.Contains(strings.Join(splitStatements("A -->|&nbsp;x| B; C"), "|"), "nbsp|") {
		t.Fatal("an entity's semicolon splits the statement")
	}
}
