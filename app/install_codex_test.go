package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallCodexSessionEndTimeout(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "fresh"
		if existing {
			name = "reinstall"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "hooks.json")
			if existing {
				err := os.WriteFile(path, []byte(`{"hooks":{"SessionEnd":[{"hooks":[{"type":"command","command":"duet hook codex","timeout":30},{"type":"command","command":"other-hook","timeout":2}]}]}}`), 0600)
				if err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				if err := installCodex(dir, "duet", "/tmp/duet"); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var config struct {
					Hooks map[string][]struct {
						Hooks []struct {
							Command string
							Timeout int
						}
					}
				}
				if err := json.Unmarshal(data, &config); err != nil {
					t.Fatal(err)
				}
				for event, groups := range config.Hooks {
					count := 0
					for _, group := range groups {
						for _, hook := range group.Hooks {
							if hook.Command == "other-hook" {
								if hook.Timeout != 2 {
									t.Fatal("changed foreign hook")
								}
								continue
							}
							if hook.Command != "duet hook codex" {
								t.Fatalf("unexpected hook: %s", hook.Command)
							}
							count++
							want := 30
							if event == "SessionEnd" {
								want = 3
							}
							if hook.Timeout != want {
								t.Fatalf("%s timeout = %d, want %d", event, hook.Timeout, want)
							}
						}
					}
					if count != 1 {
						t.Fatalf("%s: got %d duet hooks", event, count)
					}
				}
				if len(config.Hooks) != 5 {
					t.Fatalf("got %d events", len(config.Hooks))
				}
			}
		})
	}
}
