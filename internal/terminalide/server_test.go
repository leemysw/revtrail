package terminalide

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/net/websocket"
)

func TestServerConcurrentWritesAndIdempotentClose(t *testing.T) {
	claudeDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	srv, err := Start(t.TempDir())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		srv.Close()
		srv.Close() // idempotent
	}()

	lockBytes, err := os.ReadFile(filepath.Join(claudeDir, "ide", srv.Port+".lock"))
	if err != nil {
		t.Fatalf("read lock: %v", err)
	}
	var lock struct {
		AuthToken string `json:"authToken"`
	}
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		t.Fatal(err)
	}

	cfg, err := websocket.NewConfig("ws://127.0.0.1:"+srv.Port+"/", "http://127.0.0.1/")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Header = http.Header{"X-Claude-Code-Ide-Authorization": []string{lock.AuthToken}}
	conn, err := websocket.DialConfig(cfg)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if err := websocket.JSON.Send(conn, map[string]any{"jsonrpc": "2.0", "method": "ide_connected"}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := range 25 {
			srv.Update(Selection{FilePath: "a.go", Text: string(rune('a' + i%26))})
		}
	}()
	for i := range 10 {
		if err := websocket.JSON.Send(conn, map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": "ping"}); err != nil {
			t.Fatalf("send ping: %v", err)
		}
	}
	receivedPings := 0
	for receivedPings < 10 {
		var msg map[string]any
		if err := websocket.JSON.Receive(conn, &msg); err != nil {
			t.Fatalf("receive: %v", err)
		}
		if _, ok := msg["id"]; ok {
			receivedPings++
		}
	}
	wg.Wait()
}
