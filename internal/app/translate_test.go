package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"revtrail/internal/commitai"
)

func TestTranslateUnconfiguredOpensAISettingsHint(t *testing.T) {
	root := gitRepo(t, map[string]string{"readme.md": "Frontier firms lead adoption.\n"})
	h := newHarness(t, root)
	h.a.translateText("Frontier firms", "", nil)
	h.frame()

	if !h.tt.HasText("Open AI Settings") {
		t.Fatalf("expected Open AI Settings button when AI is not configured: %q", h.tt.Texts())
	}
	if err := h.tt.Click("Open AI Settings"); err != nil {
		t.Fatalf("could not click Open AI Settings: %v", err)
	}
	h.frame()
	if h.a.translate != nil {
		t.Fatal("translate modal should close when opening AI settings")
	}
}

func TestTranslateStreamSwitchLangAndSaveAsNote(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 {
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"前沿"}}]}`)
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"企业"}}]}`)
			fmt.Fprintln(w, `data: [DONE]`)
			return
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Leading enterprises"}}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer srv.Close()

	origResolve := resolveAIClient
	resolveAIClient = func(base string) (commitai.Client, error) {
		return commitai.Client{BaseURL: base, Key: "k"}, nil
	}
	t.Cleanup(func() { resolveAIClient = origResolve })

	root := gitRepo(t, map[string]string{"doc.txt": "Frontier firms are scaling quickly.\n"})
	h := newHarness(t, root)
	h.a.cfg.AIBaseURL = srv.URL
	h.a.cfg.AIModel = "test-model"

	var savedNote string
	h.a.translateText("Frontier firms", "Frontier firms are scaling quickly.", func(note string) {
		savedNote = note
	})
	h.settle(func() bool { return h.a.translate != nil && !h.a.translate.loading })
	h.frame()

	if !h.tt.HasText("前沿企业") {
		t.Fatalf("expected streamed Chinese translation, got %q", h.tt.Texts())
	}
	if err := h.tt.Click("Save as Note"); err != nil {
		t.Fatalf("could not click Save as Note: %v", err)
	}
	h.frame()
	if savedNote != "前沿企业" {
		t.Fatalf("savedNote = %q, want 前沿企业", savedNote)
	}

	// Switch target language to English and confirm re-translation runs.
	if err := h.tt.Click("English"); err != nil {
		t.Fatalf("could not switch target language to English: %v", err)
	}
	h.settle(func() bool { return h.a.translate != nil && !h.a.translate.loading })
	h.frame()
	if !h.tt.HasText("Leading enterprises") {
		t.Fatalf("expected re-translated English output, got %q", h.tt.Texts())
	}

	h.a.closeTranslate()
	h.frame()
	if h.a.translate != nil {
		t.Fatal("expected translate state cleared on close")
	}
}

func TestTranslateActiveEditorSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"并发原语"}}]}`)
	}))
	defer srv.Close()

	origResolve := resolveAIClient
	resolveAIClient = func(base string) (commitai.Client, error) {
		return commitai.Client{BaseURL: base}, nil
	}
	t.Cleanup(func() { resolveAIClient = origResolve })

	root := gitRepo(t, map[string]string{"main.go": "// concurrency primitive\npackage main\n"})
	h := newHarness(t, root)
	h.a.cfg.AIBaseURL = srv.URL
	h.a.cfg.AIModel = "test-model"

	d := h.open("main.go")
	h.frame()
	st := h.a.focus.eds[d.path]
	st.Select(3, 24) // "concurrency primitive"

	h.a.translateActiveSelection()
	h.settle(func() bool { return h.a.translate != nil && !h.a.translate.loading })
	h.frame()
	if !h.tt.HasText("并发原语") {
		t.Fatalf("expected editor selection translation, got %q", h.tt.Texts())
	}
}
