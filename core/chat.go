package core

import (
	"errors"
	"os"
	"path/filepath"
)

// IsChatReview отличает ревью одного сообщения от файловой задачи сессии.
func (c *Core) IsChatReview(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.s.Reviews[id]
	return r != nil && r.ChatAnswer != ""
}

// OpenChatAnswer открывает точную копию сообщения. У копии обычные комментарии
// и версии, но единственный файл лежит в папке данных duet, вне проекта.
func (c *Core) OpenChatAnswer(s Session, source, title, content string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var previous *Review
	kicked := ""
	if se := c.s.Sessions[s.ID]; se != nil {
		kicked = se.Kicked
		previous = c.s.Reviews[se.Review]
		if previous != nil && previous.Stopping {
			return "", ErrStopping
		}
	}
	review, err := c.matchChatAnswer(source, content, previous)
	if err != nil {
		return "", err
	}
	if previous != nil && previous != review && previous.Working {
		return "", errors.New("finish the current review turn before switching reviews")
	}
	if review != nil {
		if review.ID == kicked {
			return "", errors.New("another agent picked up this review; an explicit handoff is needed")
		}
		if review.Editing {
			return "", ErrEditing
		}
		if review.Stopping {
			return "", ErrStopping
		}
		return review.ID, c.attach(s, review)
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(c.path), "answers"))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(root, "chat-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "answer.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	r := c.newReview(title, []Submission{{Path: path, Content: content}})
	r.ChatAnswer, r.Start = source, path
	return r.ID, c.attach(s, r)
}

// Изменённая владельцем копия сохраняет переписку. Для запроса исходного
// сообщения подходит только ревью, где видимый текст и файл ещё совпадают с ним.
func (c *Core) matchChatAnswer(source, content string, active *Review) (*Review, error) {
	var match *Review
	for _, r := range c.s.Reviews {
		if r.ChatAnswer != source || r.pending() != nil {
			continue
		}
		f := c.s.Files[r.Start]
		if f == nil || f.ReviewID != r.ID || f.Current < 0 {
			continue
		}
		v := f.Versions[f.Current]
		if v.Deleted || v.Content != content {
			continue
		}
		b, err := os.ReadFile(r.Start)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if string(b) != content {
			continue
		}
		if r == active {
			return r, nil
		}
		if match == nil || r.Created.After(match.Created) {
			match = r
		}
	}
	return match, nil
}
