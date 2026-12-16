package commitai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDefaultTargetLanguage(t *testing.T) {
	if got := DefaultTargetLanguage("Frontier firms are scaling"); got != "Simplified Chinese" {
		t.Errorf("got %q, want Simplified Chinese", got)
	}
	if got := DefaultTargetLanguage("前沿企业正在加速扩张"); got != "English" {
		t.Errorf("got %q, want English", got)
	}
}

func TestTranslateStreamSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("auth header = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"前沿"}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"企业"}}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer srv.Close()

	var chunks []string
	c := Client{BaseURL: srv.URL, Key: "test-key"}
	got, err := c.TranslateStream(context.Background(), "gpt-4o-mini", "Simplified Chinese", "frontier firms", "Frontier firms lead.", func(chunk string) {
		chunks = append(chunks, chunk)
	})
	if err != nil {
		t.Fatalf("TranslateStream SSE failed: %v", err)
	}
	if got != "前沿企业" {
		t.Fatalf("got %q, want 前沿企业", got)
	}
	if strings.Join(chunks, "") != "前沿企业" || len(chunks) != 2 {
		t.Fatalf("unexpected chunks: %#v", chunks)
	}
}

func TestTranslateStreamJSONFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Frontier firms"}}]}`)
	}))
	defer srv.Close()

	c := Client{BaseURL: srv.URL}
	got, err := c.TranslateStream(context.Background(), "gpt-4o-mini", "English", "前沿企业", "", nil)
	if err != nil {
		t.Fatalf("TranslateStream JSON fallback failed: %v", err)
	}
	if got != "Frontier firms" {
		t.Fatalf("got %q, want Frontier firms", got)
	}
}
