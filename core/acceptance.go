package core

import (
	"log"
	"time"
)

type AcceptanceProgress struct {
	Stage string    `json:"stage"`
	Since time.Time `json:"since"`
}

// acceptanceStage вызывается под блокировкой ядра. В журнал пишутся только
// идентификатор ревью, этап и исход, без текста из репозитория или очереди.
func (c *Core) acceptanceStage(r *Review, stage, outcome string) {
	prev := r.acceptanceProgress
	if prev != nil && prev.Stage == stage || prev == nil && stage == "" {
		return
	}
	now := c.now()
	if prev != nil {
		log.Printf("acceptance review=%s stage=%s outcome=%s elapsed=%s", r.ID, prev.Stage, outcome, now.Sub(prev.Since).Round(time.Millisecond))
	}
	r.acceptanceProgress = nil
	if stage != "" {
		r.acceptanceProgress = &AcceptanceProgress{Stage: stage, Since: now}
		log.Printf("acceptance review=%s stage=%s outcome=started", r.ID, stage)
	}
	c.changed(r.ID)
}

func (c *Core) checkAcceptance(r *Review) error {
	if c.repositoryDir(r) == "" || c.disk == nil || c.repositoryChecks[r.ID] {
		_, err := c.finishCollected(r, nil, nil)
		return err
	}
	c.acceptanceStage(r, "checking", "ready")
	_, err := c.finishCollected(r, nil, nil)
	outcome := "complete"
	switch {
	case err == errRepositoryChanged:
		outcome = "review-changed"
	case err != nil:
		outcome = "check-error"
	case r.Completeness != nil && len(r.Completeness.Problems) > 0:
		outcome = r.Completeness.Problems[0].Code
	case !c.filesDone(r):
		outcome = "review-reopened"
	}
	c.acceptanceStage(r, "", outcome)
	if err != nil && c.filesDone(r) {
		c.acceptanceStage(r, "check-failed", "")
	}
	return err
}
