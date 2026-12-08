package app

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestSessionEndBudget(t *testing.T) {
	for _, slow := range []bool{false, true} {
		name := "responsive"
		if slow {
			name = "blocked"
		}
		t.Run(name, func(t *testing.T) {
			received := make(chan struct{}, 1)
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/agent/hook" {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				received <- struct{}{}
				if slow {
					<-release
				}
				w.Write([]byte(`{}`))
			}))
			defer srv.Close()
			defer close(release)
			_, portText, _ := net.SplitHostPort(srv.Listener.Addr().String())
			port, _ := strconv.Atoi(portText)
			cfg := Config{Home: t.TempDir()}
			data, _ := json.Marshal(info{Port: port, Build: "old-build"})
			if err := os.WriteFile(cfg.infoPath(), data, 0600); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			cfg.endSession("codex", []byte(`{"session_id":"s1","hook_event_name":"SessionEnd"}`))
			elapsed := time.Since(start)
			if elapsed >= 2500*time.Millisecond {
				t.Fatalf("SessionEnd took %s", elapsed)
			}
			select {
			case <-received:
			default:
				t.Fatal("hook was not delivered")
			}
			if slow && elapsed < 1800*time.Millisecond {
				t.Fatalf("did not exercise timeout: %s", elapsed)
			}
		})
	}
}

func TestSessionEndWithoutServer(t *testing.T) {
	cfg := Config{Home: t.TempDir()}
	cfg.endSession("codex", []byte(`{}`))
	entries, err := os.ReadDir(cfg.Home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("SessionEnd created server files")
	}
}
