// INPUT: LSP 回复的 JSON。
// OUTPUT: Position、Range、Diagnostic、Location、ParseHover、Signature / ParseSignatureHelp 等。
// POS: 协议类型与解析。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Position is a place in a document: a line, from 0, and a character
// offset in the negotiated encoding.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is a span of a document.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location is a range of a document named by its URI.
type Diagnostic struct {
	Range    Range  `json:"range"`
	Severity int    `json:"severity,omitempty"`
	Message  string `json:"message"`
	Source   string `json:"source,omitempty"`
	// Code and Data go back to the server unread, with a request for
	// the fixes of the diagnostic.
	Code json.RawMessage `json:"code,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type Location struct {
	Name  string `json:"-"`
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type locationLink struct {
	OriginSelectionRange *Range `json:"originSelectionRange,omitempty"`
	TargetURI            string `json:"targetUri"`
	TargetRange          Range  `json:"targetRange"`
	TargetSelectionRange Range  `json:"targetSelectionRange"`
}

// ParseLocations decodes the result of textDocument/definition and its
// kin: null, a Location, Location[] or LocationLink[]. Links become the
// Location of their target's selection range, the name rather than the
// whole declaration.
func ParseLocations(raw json.RawMessage) ([]Location, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	switch raw[0] {
	case '{':
		loc, err := parseOne(raw)
		if err != nil {
			return nil, err
		}
		return []Location{loc}, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("lsp: bad locations: %w", err)
		}
		out := make([]Location, 0, len(items))
		for _, it := range items {
			loc, err := parseOne(it)
			if err != nil {
				return nil, err
			}
			out = append(out, loc)
		}
		return out, nil
	}
	return nil, fmt.Errorf("lsp: bad locations: unexpected %.20q", raw)
}

func parseOne(raw json.RawMessage) (Location, error) {
	var probe struct {
		URI       *string `json:"uri"`
		TargetURI *string `json:"targetUri"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Location{}, fmt.Errorf("lsp: bad location: %w", err)
	}
	switch {
	case probe.TargetURI != nil:
		var l locationLink
		if err := json.Unmarshal(raw, &l); err != nil {
			return Location{}, fmt.Errorf("lsp: bad location link: %w", err)
		}
		return Location{URI: l.TargetURI, Range: l.TargetSelectionRange}, nil
	case probe.URI != nil:
		var l Location
		if err := json.Unmarshal(raw, &l); err != nil {
			return Location{}, fmt.Errorf("lsp: bad location: %w", err)
		}
		return l, nil
	}
	return Location{}, fmt.Errorf("lsp: location without uri or targetUri")
}

// Text document sync kinds.
const (
	SyncNone        = 0
	SyncFull        = 1
	SyncIncremental = 2
)

// serverCapabilities holds the parts of the server's capabilities the
// client reads.
type serverCapabilities struct {
	PositionEncoding           string          `json:"positionEncoding"`
	TextDocumentSync           json.RawMessage `json:"textDocumentSync"`
	DefinitionProvider         json.RawMessage `json:"definitionProvider"`
	DiagnosticProvider         json.RawMessage `json:"diagnosticProvider"`
	RenameProvider             json.RawMessage `json:"renameProvider"`
	CodeActionProvider         json.RawMessage `json:"codeActionProvider"`
	DocumentFormattingProvider json.RawMessage `json:"documentFormattingProvider"`
}

// syncKind reads textDocumentSync, a number or TextDocumentSyncOptions,
// and whether the server wants didOpen and didClose.
func (s serverCapabilities) syncKind() (kind int, openClose bool) {
	raw := bytes.TrimSpace(s.TextDocumentSync)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return SyncNone, false
	}
	if raw[0] == '{' {
		var opts struct {
			OpenClose bool `json:"openClose"`
			Change    int  `json:"change"`
		}
		if json.Unmarshal(raw, &opts) != nil {
			return SyncNone, false
		}
		return opts.Change, opts.OpenClose
	}
	var n int
	if json.Unmarshal(raw, &n) != nil {
		return SyncNone, false
	}
	// A bare kind implies open and close notifications.
	return n, n != SyncNone
}

func (s serverCapabilities) hasDefinition() bool {
	raw := bytes.TrimSpace(s.DefinitionProvider)
	return len(raw) > 0 && !bytes.Equal(raw, []byte("false")) && !bytes.Equal(raw, []byte("null"))
}

// ParseHover decodes a Hover result into Markdown: its contents are
// MarkupContent, a MarkedString or MarkedString[]; plain text is fenced
// as text so that it shows as written.
func ParseHover(raw json.RawMessage) (string, *Range, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil, nil
	}
	var h struct {
		Contents json.RawMessage `json:"contents"`
		Range    *Range          `json:"range"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return "", nil, fmt.Errorf("lsp: bad hover: %w", err)
	}
	md, err := markedToMarkdown(bytes.TrimSpace(h.Contents))
	return md, h.Range, err
}

func markedToMarkdown(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil
	}
	switch raw[0] {
	case '"':
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return "", fmt.Errorf("lsp: bad hover contents: %w", err)
		}
		var parts []string
		for _, it := range items {
			s, err := markedToMarkdown(bytes.TrimSpace(it))
			if err != nil {
				return "", err
			}
			if s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n\n---\n\n"), nil
	case '{':
		var m struct {
			Kind     string `json:"kind"`
			Language string `json:"language"`
			Value    string `json:"value"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return "", fmt.Errorf("lsp: bad hover contents: %w", err)
		}
		switch {
		case m.Language != "": // a MarkedString of code
			return "```" + m.Language + "\n" + m.Value + "\n```", nil
		case m.Kind == "plaintext":
			return "```text\n" + m.Value + "\n```", nil
		}
		return m.Value, nil
	}
	return "", fmt.Errorf("lsp: bad hover contents %.20q", raw)
}

// Signature is the signature of a call, and the byte range of its label
// that is the parameter the caret is at: Start == End when none is.
type Signature struct {
	Label      string
	Start, End int
}

// ParseSignatureHelp reads a textDocument/signatureHelp result: its
// active signature, with its active parameter as a byte range of the
// label, the parameter's label offsets read in enc.
func ParseSignatureHelp(raw json.RawMessage, enc string) (*Signature, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var h struct {
		Signatures []struct {
			Label      string `json:"label"`
			Parameters []struct {
				Label json.RawMessage `json:"label"`
			} `json:"parameters"`
			ActiveParameter *int `json:"activeParameter"`
		} `json:"signatures"`
		ActiveSignature int `json:"activeSignature"`
		ActiveParameter int `json:"activeParameter"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, fmt.Errorf("lsp: bad signature help: %w", err)
	}
	if len(h.Signatures) == 0 {
		return nil, nil
	}
	s := h.Signatures[min(max(h.ActiveSignature, 0), len(h.Signatures)-1)]
	out := &Signature{Label: s.Label}
	active := h.ActiveParameter
	if s.ActiveParameter != nil {
		active = *s.ActiveParameter
	}
	if active < 0 || active >= len(s.Parameters) {
		return out, nil
	}
	label := s.Parameters[active].Label
	var name string
	var offsets [2]int
	switch {
	case json.Unmarshal(label, &name) == nil:
		if i := strings.Index(s.Label, name); i >= 0 && name != "" {
			out.Start, out.End = i, i+len(name)
		}
	case json.Unmarshal(label, &offsets) == nil:
		out.Start, out.End = ColumnFromLSP(s.Label, offsets[0], enc), ColumnFromLSP(s.Label, offsets[1], enc)
	}
	return out, nil
}
