// Чтение законченных текстовых ответов из локальной истории текущей сессии.
package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type chatAnswer struct {
	id, text string
}

type ChatReq struct {
	Who       Who    `json:"who"`
	MessageID string `json:"messageId"`
	Content   string `json:"content"`
}

// ChatFromHistory выполняется в процессе CLI. Ядро получает одно сообщение.
func ChatFromHistory(w Who, selector string) (*ChatReq, error) {
	answers, err := readChat(w)
	if err != nil {
		return nil, err
	}
	a, err := selectAnswer(answers, selector)
	if err != nil {
		return nil, err
	}
	return &ChatReq{Who: w, MessageID: a.id, Content: a.text}, nil
}

func (s *Service) OpenChatAnswer(q ChatReq) (string, error) {
	if err := s.check(q.Who); err != nil {
		return "", err
	}
	if q.MessageID == "" || q.Content == "" {
		return "", problem("a completed chat message is required")
	}
	defer s.syncMarkers()
	id, err := s.core.OpenChatAnswer(q.Who.session(), q.Who.Agent+"/"+q.Who.Session+"/"+q.MessageID, chatTitle(q.Content), q.Content)
	return id, s.attachErr(err)
}

func ListChatAnswers(w Who, out io.Writer) error {
	answers, err := readChat(w)
	if err != nil {
		return err
	}
	if len(answers) == 0 {
		return errors.New("no completed text answer is available in this chat")
	}
	for _, a := range answers {
		fmt.Fprintf(out, "%s  %s\n", a.id, chatTitle(a.text))
	}
	return nil
}

func readChat(w Who) ([]chatAnswer, error) {
	if !safeID(w.Session) {
		return nil, errors.New("a chat answer requires an active session")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	switch w.Agent {
	case "codex":
		dir := w.Env["CODEX_HOME"]
		if dir == "" {
			dir = filepath.Join(home, ".codex")
		}
		return codexAnswers(dir, w.Session)
	case "claude":
		dir := os.Getenv("CLAUDE_CONFIG_DIR")
		if dir == "" {
			dir = filepath.Join(home, ".claude")
		}
		files, err := filepath.Glob(filepath.Join(dir, "projects", "*", w.Session+".jsonl"))
		if err != nil {
			return nil, err
		}
		if len(files) != 1 {
			return nil, errors.New("could not locate a unique transcript for this Claude Code session")
		}
		return claudeAnswers(files[0], w.Session)
	default:
		return nil, errors.New("chat answers require a Codex or Claude Code session")
	}
}

func selectAnswer(answers []chatAnswer, selector string) (chatAnswer, error) {
	if len(answers) == 0 {
		return chatAnswer{}, errors.New("no completed text answer is available in this chat")
	}
	if selector == "last" {
		return answers[len(answers)-1], nil
	}
	var matches []chatAnswer
	for _, a := range answers {
		if a.id == selector {
			return a, nil
		}
		if selector != "" && strings.Contains(a.text, selector) {
			matches = append(matches, a)
		}
	}
	switch len(matches) {
	case 0:
		return chatAnswer{}, errors.New("answer not found in this chat; use its message ID or an exact quote")
	case 1:
		return matches[0], nil
	default:
		var b strings.Builder
		b.WriteString("Several answers match. Identify the intended message before opening it:\n")
		for _, a := range matches {
			fmt.Fprintf(&b, "%s  %s\n", a.id, chatTitle(a.text))
		}
		return chatAnswer{}, errors.New(strings.TrimSpace(b.String()))
	}
}

func chatTitle(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	title := []rune(strings.TrimSpace(strings.TrimLeft(line, "#")))
	if len(title) > 80 {
		return string(title[:79]) + "…"
	}
	if len(title) == 0 {
		return "Chat answer"
	}
	return string(title)
}

// Каждая запись заканчивается переводом строки. Последняя запись активного
// журнала может ещё дописываться. Она не является завершённым сообщением.
func readRecords(r io.Reader, visit func([]byte) error) error {
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && !json.Valid(line) {
			return nil
		}
		if err != nil && err != io.EOF {
			return err
		}
		if e := visit(line); e != nil {
			return e
		}
		if err == io.EOF {
			return nil
		}
	}
}

type codexPage struct {
	path   string
	parent string
	cut    int64 // сколько байт родительской страницы входит в эту историю
}

func codexAnswers(home, session string) ([]chatAnswer, error) {
	root := filepath.Join(home, "sessions", "*", "*", "*")
	var paths []string
	for _, suffix := range []string{".jsonl", "_*.jsonl"} {
		found, err := filepath.Glob(filepath.Join(root, "rollout-*-"+session+suffix))
		if err != nil {
			return nil, err
		}
		paths = append(paths, found...)
	}
	if len(paths) == 0 {
		return nil, errors.New("the transcript for this Codex session is unavailable")
	}
	sort.Strings(paths)
	pages := make(map[string]codexPage)
	last := ""
	for _, path := range paths {
		p, err := codexHeader(path, session)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		last = session
		if _, tail, found := strings.Cut(name, "-"+session+"_"); found {
			last = tail
		}
		pages[last] = p
	}
	type segment struct {
		path  string
		limit int64
	}
	var chain []segment
	limit := int64(-1)
	for last != "" {
		p, ok := pages[last]
		if !ok {
			return nil, errors.New("part of this Codex chat history is unavailable")
		}
		delete(pages, last)
		chain = append(chain, segment{p.path, limit})
		last, limit = p.parent, p.cut
	}
	var history codexHistory
	for i := len(chain) - 1; i >= 0; i-- {
		if err := history.readPage(chain[i].path, chain[i].limit); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(history.turns, func(a chatAnswer) bool { return a.text == "" }), nil
}

func codexHeader(path, session string) (codexPage, error) {
	f, err := os.Open(path)
	if err != nil {
		return codexPage{}, err
	}
	defer f.Close()
	var meta struct {
		Type    string
		Payload struct {
			ID   string
			Base struct {
				Thread string `json:"thread_id"`
				Offset int64  `json:"end_byte_offset"`
			} `json:"history_base"`
		}
	}
	if err := json.NewDecoder(f).Decode(&meta); err != nil {
		return codexPage{}, err
	}
	if meta.Type != "session_meta" || meta.Payload.ID != session {
		return codexPage{}, errors.New("transcript does not identify this Codex session")
	}
	return codexPage{path, meta.Payload.Base.Thread, meta.Payload.Base.Offset}, nil
}

// Пустые места сохраняют счёт ходов для отката, включая прерванные ходы.
type codexHistory struct {
	turns   []chatAnswer
	started bool
	final   chatAnswer
}

func (h *codexHistory) readPage(path string, limit int64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	if limit >= 0 {
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if st.Size() < limit {
			return errors.New("Codex parent transcript is incomplete")
		}
		r = io.LimitReader(f, limit)
	}
	lineNumber := 0
	return readRecords(r, func(line []byte) error {
		lineNumber++
		var row struct {
			Type    string
			Payload struct {
				Type, Role, Phase, ID, Status string
				Rollback                      int    `json:"num_turns"`
				Text                          string `json:"last_agent_message"`
				Turn                          string `json:"turn_id"`
				Content                       json.RawMessage
			}
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		p := row.Payload
		if row.Type == "response_item" && p.Type == "message" && p.Role == "assistant" && p.Phase == "final_answer" && (p.Status == "" || p.Status == "completed") {
			var parts []struct{ Type, Text string }
			if err := json.Unmarshal(p.Content, &parts); err != nil {
				return err
			}
			h.final = chatAnswer{id: p.ID}
			for _, part := range parts {
				if part.Type == "output_text" {
					h.final.text += part.Text
				}
			}
		}
		if row.Type == "event_msg" {
			switch p.Type {
			case "task_started":
				h.turns = append(h.turns, chatAnswer{})
				h.started, h.final = true, chatAnswer{}
			case "turn_aborted":
				h.started, h.final = false, chatAnswer{}
			case "thread_rolled_back":
				n := min(max(0, p.Rollback), len(h.turns))
				h.turns = h.turns[:len(h.turns)-n]
				h.started, h.final = false, chatAnswer{}
			case "task_complete":
				a := h.final
				if a.text == "" {
					a = chatAnswer{p.Turn, p.Text}
				}
				if a.id == "" && a.text != "" {
					a.id = fmt.Sprintf("%s:%d", filepath.Base(path), lineNumber)
				}
				if h.started {
					h.turns[len(h.turns)-1] = a
				} else {
					h.turns = append(h.turns, a)
				}
				h.started, h.final = false, chatAnswer{}
			}
		}
		return nil
	})
}

func claudeAnswers(path, session string) ([]chatAnswer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// После возврата к более ранней реплике в JSONL остаются и прежние ветки.
	type node struct {
		parent, message, text                   string
		complete, assistant, prompt, toolResult bool
	}
	nodes := make(map[string]node)
	leaf := ""
	err = readRecords(f, func(line []byte) error {
		var row struct {
			Type, UUID, ParentUUID, LogicalParentUUID, SessionID string
			IsSidechain, IsApiErrorMessage, IsMeta               bool
			Message                                              json.RawMessage
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		if row.SessionID != session || row.IsSidechain || row.UUID == "" {
			return nil
		}
		n := node{parent: row.ParentUUID}
		if n.parent == "" {
			n.parent = row.LogicalParentUUID
		}
		if row.Type == "user" && !row.IsMeta {
			var user struct{ Content json.RawMessage }
			if len(row.Message) > 0 {
				if err := json.Unmarshal(row.Message, &user); err != nil {
					return err
				}
			}
			n.prompt = true
			if len(user.Content) > 0 && user.Content[0] == '[' {
				var parts []struct{ Type string }
				if err := json.Unmarshal(user.Content, &parts); err != nil {
					return err
				}
				for _, part := range parts {
					if part.Type == "tool_result" {
						n.prompt, n.toolResult = false, true
						break
					}
				}
			}
		}
		if row.Type == "assistant" && !row.IsApiErrorMessage && !row.IsMeta {
			n.assistant = true
			var m struct {
				ID      string
				Stop    string `json:"stop_reason"`
				Content []struct{ Type, Text string }
			}
			if err := json.Unmarshal(row.Message, &m); err != nil {
				return err
			}
			n.complete = m.Stop == "end_turn" || m.Stop == "stop_sequence"
			if n.complete || m.Stop == "" {
				n.message = m.ID
				for _, part := range m.Content {
					if part.Type == "text" {
						n.text += part.Text
					}
				}
			}
		}
		nodes[row.UUID] = n
		if row.Type == "user" || row.Type == "assistant" {
			leaf = row.UUID
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var reversed []chatAnswer
	beforePrompt := false
	for leaf != "" {
		n, ok := nodes[leaf]
		if !ok {
			break
		}
		delete(nodes, leaf)
		// В старых журналах stop_reason может быть пуст. Начало следующего
		// запроса владельца подтверждает, что предыдущий ответ закончился.
		sameMessage := n.message != "" && len(reversed) > 0 && reversed[len(reversed)-1].id == n.message
		if n.text != "" && (n.complete || beforePrompt || sameMessage) {
			id := n.message
			if id == "" {
				id = leaf
			}
			if sameMessage {
				reversed[len(reversed)-1].text = n.text + reversed[len(reversed)-1].text
			} else {
				reversed = append(reversed, chatAnswer{id, n.text})
			}
		}
		if n.prompt {
			beforePrompt = true
		} else if n.assistant || n.toolResult {
			beforePrompt = false
		}
		leaf = n.parent
	}
	slices.Reverse(reversed)
	return reversed, nil
}
