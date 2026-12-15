package core

import "testing"

func TestUpdateWaitsForSentCommentsButNotPendingResponse(t *testing.T) {
	c, r := setup(t)
	id := addC(t, c, r, "/a", nil, "Вопрос")
	if issues := c.UpdateBlockers(); len(issues) != 0 {
		t.Fatal(issues)
	}
	sendTake(t, c, r)
	found := false
	for _, issue := range c.UpdateBlockers() {
		if issue.Review == r && issue.Kind == "comments" {
			found = true
		}
	}
	if !found {
		t.Fatal("нет причины ожидания отправленного комментария")
	}
	if unlock, err := c.FreezeForUpdate(); err == nil {
		unlock()
		t.Fatal("обновление во время работы")
	}
	_, err := c.AgentFinish(r, []Submission{{Path: "/a", Content: "новый текст"}}, []Answer{{CommentID: id, Text: "Ответ"}})
	must(t, err)
	review, err := c.Review(r)
	must(t, err)
	if !review.HasResponse {
		t.Fatal("нет ответа")
	}
	// Ответ уже пришёл, но сессия ещё занята до завершения захода.
	if issues := c.UpdateBlockers(); len(issues) != 1 || issues[0].Kind != "agent" {
		t.Fatal(issues)
	}
	must(t, c.Disconnect(r))
	unlock, err := c.FreezeForUpdate()
	must(t, err)
	unlock()
}
