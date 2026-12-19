package workers

// What a worker last said at the end of a turn, as its CLI's Stop hook hands it over (Claude Code's
// last_assistant_message). Its chat shows it when the transcript doesn't have it (yet): the hook
// can come before the transcript's last line is written, and a line the reader can't take would
// otherwise leave the turn without its answer (internal/convo, WithAnswer).

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// maxAnswer is the most of an answer kept with the worker.
const maxAnswer = 16 << 10

type lastAnswer struct {
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// keepAnswer keeps text, when it is some, as the worker's last answer, given at now (ms).
func keepAnswer(h handle, text any, now float64) {
	s, _ := text.(string)
	if s = strings.TrimSpace(s); s == "" {
		return
	}
	if len(s) > maxAnswer {
		n := maxAnswer
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	h.Keep("lastAnswer", lastAnswer{Text: s, At: int64(now)})
	h.Persist()
}

// LastAnswer is what worker id said at the end of its last turn, and when (ms); "" when the office
// wasn't handed it.
func (m *Manager) LastAnswer(id string) (text string, at int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.workers[id]
	if w == nil {
		return "", 0
	}
	var a lastAnswer
	if raw, ok := w.extra["lastAnswer"]; ok && json.Unmarshal(raw, &a) == nil {
		return a.Text, a.At
	}
	return "", 0
}
