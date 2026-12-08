package core

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestChatAnswerRetryAndOwnerEdit(t *testing.T) {
	data := t.TempDir()
	c, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	s := Session{ID: "chat", Cwd: t.TempDir()}
	const original = "# Источник\n\nТекст  "
	var wg sync.WaitGroup
	ids := make([]string, 4)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := c.OpenChatAnswer(s, "one", "Источник", original)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = id
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatal(ids)
		}
	}
	r, err := c.Review(ids[0])
	if err != nil || len(r.Files) != 1 {
		t.Fatal(r, err)
	}
	// Хук записи проекта из этой сессии не добавляет материал к ответу.
	if err := c.WriteCheck(s.ID, filepath.Join(s.Cwd, "other.md"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddFiles(r.ID, []Submission{{Path: filepath.Join(s.Cwd, "other.md")}}); err == nil {
		t.Fatal("mixed project and chat review")
	}
	if _, err := c.Stop(s.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.Start, []byte("Правка владельца"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Sync(r.ID, nil); err != nil {
		t.Fatal(err)
	}
	c, err = Open(data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.OpenChatAnswer(s, "one", "Источник", original)
	if err != nil || second == r.ID {
		t.Fatal(second, err)
	}
	f, err := c.File(r.ID, r.Start)
	if err != nil || f.Current != "Правка владельца" {
		t.Fatal(f, err)
	}
	reopened, err := c.OpenChatAnswer(s, "one", "Источник", original)
	if err != nil || reopened != second {
		t.Fatal(reopened, err)
	}
}
