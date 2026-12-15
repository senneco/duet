package core

import (
	"errors"
	"sort"
	"sync"
)

// FreezeForUpdate проверяет занятость и удерживает состояние неизменным до
// остановки процесса или отмены обновления. Проверка и остановка записей атомарны.
func (c *Core) FreezeForUpdate() (func(), error) {
	c.mu.Lock()
	if len(c.updateBlockers()) != 0 {
		c.mu.Unlock()
		return nil, errors.New("finish agent work and save open edits before applying the update")
	}
	return sync.OnceFunc(c.mu.Unlock), nil
}

type UpdateBlocker struct {
	Review string `json:"review"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
}

func (c *Core) UpdateBlockers() []UpdateBlocker {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.updateBlockers()
}

func (c *Core) updateBlockers() []UpdateBlocker {
	var out []UpdateBlocker
	for _, r := range c.s.Reviews {
		add := func(kind string) { out = append(out, UpdateBlocker{r.ID, r.Title, kind}) }
		if r.Working || r.Busy || r.Stopping {
			add("agent")
		}
		if r.Editing {
			add("editor")
		}
		if c.count(r, CommentWaiting, CommentWorking) != 0 {
			add("comments")
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Review < out[j].Review })
	return out
}
