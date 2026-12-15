package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/senneco/duet/core"
)

const staleTab = time.Minute
const tabTimeout = 4 * time.Second

type tabIssue struct {
	WasReady bool     `json:"wasReady"`
	ID       string   `json:"id"`
	Review   string   `json:"review"`
	Title    string   `json:"title"`
	File     string   `json:"file"`
	Reasons  []string `json:"reasons"`
	Seen     int64    `json:"seen"`
	Silent   bool     `json:"silent"`
	CanSkip  bool     `json:"canSkip"`
}

type updateIssues struct {
	Attempt string               `json:"attempt"`
	Tabs    []tabIssue           `json:"tabs"`
	Reviews []core.UpdateBlocker `json:"reviews"`
}

func (c updateClient) ignored(now time.Time, attempt string) bool {
	return now.Sub(c.last) >= staleTab && (c.Ready || attempt != "" && c.skip == attempt)
}

// Опрос без остановки записей. Окончательная проверка остаётся в prepare.
func (s *Server) updateIssues(now time.Time) updateIssues {
	u := &s.updates
	issues := updateIssues{Attempt: u.attempt, Reviews: s.core.UpdateBlockers()}
	for id, c := range u.clients {
		if c.ignored(now, u.attempt) {
			continue
		}
		silent := now.Sub(c.last) >= tabTimeout
		if c.Ready && !silent {
			continue
		}
		t := c.tabIssue
		t.WasReady = c.Ready
		t.ID = id
		t.Seen = c.last.UnixMilli()
		t.Silent = silent
		t.CanSkip = now.Sub(c.last) >= staleTab
		issues.Tabs = append(issues.Tabs, t)
	}
	sort.Slice(issues.Tabs, func(i, j int) bool { return issues.Tabs[i].ID < issues.Tabs[j].ID })
	return issues
}

func (s *Server) waitRoutes() {
	u := &s.updates
	for _, action := range []string{"begin", "probe", "later", "skip"} {
		s.mux.HandleFunc("POST /api/update/"+action, func(w http.ResponseWriter, r *http.Request) {
			var b struct {
				Attempt, ID string
				Seen        int64
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil || b.Attempt == "" {
				writeErr(w, 400, "bad-request", "Invalid attempt", nil)
				return
			}
			u.mu.Lock()
			defer u.mu.Unlock()
			if u.token != "" {
				writeErr(w, 409, "update-busy", "Already applying", nil)
				return
			}
			if action == "begin" {
				u.attempt = b.Attempt
				u.issues = nil
			} else if b.Attempt != u.attempt {
				writeJSON(w, map[string]bool{"cancelled": true})
				return
			}
			switch action {
			case "later":
				u.attempt = ""
				u.issues = nil
			case "skip":
				c, ok := u.clients[b.ID]
				if !ok || c.last.UnixMilli() != b.Seen || time.Since(c.last) < staleTab || c.Ready {
					writeErr(w, 409, "tab-changed", "Tab status changed", nil)
					return
				}
				c.skip = u.attempt
				u.clients[b.ID] = c
			case "probe":
				issues := s.updateIssues(time.Now())
				u.issues = &issues
				writeJSON(w, map[string]bool{"ready": len(issues.Reviews)+len(issues.Tabs) == 0})
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		})
	}
}
