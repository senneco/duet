package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCodexChatReadsOnlyCompletedAnswersOnCurrentBranch(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "2026", "11", "21")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root := `{"type":"session_meta","payload":{"id":"thread"}}` + "\n" +
		`{"type":"response_item","payload":{"type":"message","id":"a","phase":"final_answer","role":"assistant","content":[{"type":"output_text","text":"# Развилки\r\n\r\n"},{"type":"output_text","text":"| A | B |  \n"}]}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"task_complete","turn_id":"one","last_agent_message":"fallback"}}` + "\n"
	discarded := `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"discarded","last_agent_message":"old branch"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "rollout-00-thread.jsonl"), []byte(root+discarded), 0o600); err != nil {
		t.Fatal(err)
	}
	page := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","history_base":{"thread_id":"thread","end_byte_offset":%d}}}`, len(root)) + "\n" +
		`{"type":"response_item","payload":{"type":"message","id":"abort","phase":"final_answer","role":"assistant","content":[{"type":"output_text","text":"interrupted"}]}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"turn_aborted"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"task_complete","turn_id":"two","last_agent_message":"# Развилки\n\nОтвет без переноса"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"task_complete","turn_id":"undone","last_agent_message":"rolled back"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"thread_rolled_back","num_turns":1}}` + "\n" +
		`{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"opening now"}]}}` + "\n" +
		`{"type":"event_msg","payload":`
	if err := os.WriteFile(filepath.Join(dir, "rollout-01-thread_page.jsonl"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	answers, err := readChat(Who{Agent: "codex", Session: "thread", Env: map[string]string{"CODEX_HOME": home}})
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 2 {
		t.Fatal(answers)
	}
	for selector, want := range map[string]string{"a": "# Развилки\r\n\r\n| A | B |  \n", "last": "# Развилки\n\nОтвет без переноса"} {
		got, err := selectAnswer(answers, selector)
		if err != nil || got.text != want {
			t.Fatalf("%s: %q, %v", selector, got.text, err)
		}
	}
	for _, selector := range []string{"Развилки", "discarded", "opening now", "interrupted", "rolled back"} {
		if _, err := selectAnswer(answers, selector); err == nil {
			t.Fatalf("unexpected match: %q", selector)
		}
	}
}

func TestClaudeChatFollowsSelectedBranch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	data := `{"type":"user","uuid":"u","sessionId":"s"}
{"type":"assistant","parentUuid":"u","uuid":"x","sessionId":"s","message":{"id":"old","stop_reason":"end_turn","content":[{"type":"text","text":"abandoned"}]}}
{"type":"assistant","parentUuid":"u","uuid":"a1","sessionId":"s","message":{"id":"answer","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"private"},{"type":"text","text":"first\n"}]}}
{"type":"assistant","parentUuid":"a1","uuid":"a2","sessionId":"s","message":{"id":"answer","stop_reason":"end_turn","content":[{"type":"text","text":"\nsecond "}]}}
{"type":"user","parentUuid":"a2","uuid":"oldPrompt","sessionId":"s"}
{"type":"assistant","parentUuid":"oldPrompt","uuid":"a3","sessionId":"s","message":{"id":"older-format","stop_reason":null,"content":[{"type":"text","text":"finished before next user prompt"}]}}
{"type":"user","parentUuid":"a3","uuid":"u2","sessionId":"s"}
{"type":"assistant","parentUuid":"u2","uuid":"tool","sessionId":"s","message":{"stop_reason":"tool_use","content":[{"type":"text","text":"progress"}]}}
{"type":"assistant","parentUuid":"u","uuid":"side","sessionId":"s","isSidechain":true,"message":{"stop_reason":"end_turn","content":[{"type":"text","text":"sidechain"}]}}
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := claudeAnswers(path, "s")
	if err != nil || len(got) != 2 || got[0] != (chatAnswer{"answer", "first\n\nsecond "}) || got[1].id != "older-format" {
		t.Fatal(got, err)
	}
}
