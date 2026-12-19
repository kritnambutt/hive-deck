package workers

// What the harness's chat asks of a session beyond a prompt: an answer to the question it's
// waiting on, and another model or effort while it's going.

import (
	"strings"
	"time"

	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/providers"
)

// answerGap is how long its CLI gets to close the question's menu (Esc) before the answer is typed.
const answerGap = 700 * time.Millisecond

// Answer answers the question a worker is waiting on with text. A menu in its terminal (Claude
// Code's AskUserQuestion) can't take typing, so it's closed with Esc first and the answer goes in
// as its next message; one not waiting on anything just gets text as a prompt. It says what's
// wrong, if anything.
func (m *Manager) Answer(id, text, by string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.workers[id]
	switch {
	case w == nil:
		return "No such worker"
	case !isRunning(w):
		return "Worker is not running"
	case strings.TrimSpace(text) == "":
		return "Empty answer"
	case w.bootBlocked:
		return w.info.Name + " is stuck on a screen in its terminal: answer it there"
	}
	if w.info.Status != "needs_input" || w.acp != nil {
		return m.prompt(w, text, by)
	}
	proc := w.proc
	proc.Write("\x1b")
	time.AfterFunc(answerGap, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if w.proc == proc && m.workers[id] == w {
			m.prompt(w, text, by)
		}
	})
	return ""
}

// Configure gives an agent another model or effort (nil: keep it; "": its provider's default).
// One that's running starts again on them, carrying on its conversation; in the middle of a turn
// it's told to carry on. It says what's wrong, if anything.
func (m *Manager) Configure(id string, model, effort *string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.workers[id]
	if w == nil {
		return "No such worker"
	}
	info := &w.info
	if info.Kind != "agent" {
		return "Only an agent has a model"
	}
	provider := deref((*string)(info.Provider))
	changed := false
	if model != nil {
		if *model == "" {
			changed = info.Model != nil
			info.Model = nil
		} else {
			if err := providers.ValidateModel("agent", provider, model); err != "" {
				return err
			}
			changed = changed || deref(info.Model) != *model
			v := *model
			info.Model = &v
		}
	}
	if effort != nil {
		if err := providers.ValidateEffort("agent", provider, *effort); err != "" {
			return err
		}
		was := string(deref(info.Effort))
		if *effort == "" {
			info.Effort = nil
		} else {
			e := protocol.AgentEffort(*effort)
			info.Effort = &e
		}
		changed = changed || was != *effort
	}
	if !changed {
		return ""
	}
	m.update(w)
	m.persist()
	if isRunning(w) && info.Status != "starting" {
		m.restartIn(w)
	}
	return ""
}
