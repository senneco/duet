package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebChatAnswer(t *testing.T) {
	e := setup(t)
	dir := project(t)
	cmd := exec.Command("git", "init", "-q", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	projectFile := filepath.Join(dir, "work.md")
	if err := os.WriteFile(projectFile, []byte("prepared\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := "# Правила\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n```go\nrun()  \n```\n"
	last := "# Правила\n\nПоследняя версия  "
	settings := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", settings)
	logDir := filepath.Join(settings, "projects", "example")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(logDir, "s.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	prev := ""
	for _, m := range []struct{ id, text, stop string }{{"m1", original, "end_turn"}, {"m2", last, "end_turn"}, {"tool", "Сейчас открою", "tool_use"}} {
		row := map[string]any{"uuid": m.id, "parentUuid": prev, "sessionId": "s", "type": "assistant", "message": map[string]any{"id": m.id, "stop_reason": m.stop, "content": []map[string]string{{"type": "text", "text": m.text}}}}
		if err := enc.Encode(row); err != nil {
			t.Fatal(err)
		}
		prev = m.id
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	open := func(selector, want string) (string, string) {
		t.Helper()
		r := e.agentRun(dir, "s", "", "web", "--answer", selector)
		if r.code != 0 {
			t.Fatal(r)
		}
		id := filepath.Base(strings.TrimSpace(r.out))
		state := e.reviewState(id)
		path := state["start"].(string)
		if len(state["files"].([]any)) != 1 || !strings.HasPrefix(path, filepath.Join(e.home, "answers")+string(os.PathSeparator)) {
			t.Fatal(state)
		}
		if got := e.fileView(id, path); got.Current != want || got.Response != nil {
			t.Fatalf("review: %q", got.Current)
		}
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("disk: %q, %v", b, err)
		}
		return id, path
	}
	list := e.agentRun(dir, "s", "", "answers")
	if list.code != 0 || !strings.Contains(list.out, "m1") || strings.Contains(list.out, "Сейчас") {
		t.Fatal(list)
	}
	lastID, _ := open("last", last)
	if r := e.agentRun(dir, "no-transcript", "", "web", "--answer", "last"); r.code == 0 || len(e.openedLinks()) != 1 {
		t.Fatal("missing transcript", r)
	}
	for _, selector := range []string{"Правила", "missing"} {
		r := e.agentRun(dir, "s", "", "web", "--answer", selector)
		if r.code == 0 || len(e.openedLinks()) != 1 {
			t.Fatal(r)
		}
	}
	firstID, path := open("| A | B |", original)
	if firstID == lastID {
		t.Fatal("two different messages share a review")
	}
	e.owner(firstID, "comment", map[string]any{"path": path, "text": "Как проверить?"})
	if id, _ := open("m1", original); id != firstID || len(e.fileView(id, path).Comments) != 1 {
		t.Fatal("reopen lost the comment")
	}
	if r := e.hook(dir, "s", "Stop", nil); r.code != 0 {
		t.Fatal(r)
	}
	if files := e.reviewState(firstID)["files"].([]any); len(files) != 1 {
		t.Fatal(files)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	if b, err := os.ReadFile(projectFile); err != nil || string(b) != "prepared\n" {
		t.Fatal(string(b), err)
	}
	// После просмотра ответа обычная файловая задача использует своё ревью.
	if r := e.agentRun(dir, "s", "", "submit", "work.md"); r.code != 0 {
		t.Fatal(r)
	}
	fileReview := e.agentRun(dir, "s", "", "web", "--files", "work.md")
	if fileReview.code != 0 || strings.HasSuffix(strings.TrimSpace(fileReview.out), "/"+firstID) {
		t.Fatal(fileReview)
	}
	open("m1", original)
	if r := e.agentRun(dir, "s", "", "web", "--files", "work.md"); r.code != 0 || r.out != fileReview.out {
		t.Fatal("did not return to the file review", r)
	}
	if len(e.reviewState(firstID)["files"].([]any)) != 1 {
		t.Fatal("project file added to chat review")
	}
}
