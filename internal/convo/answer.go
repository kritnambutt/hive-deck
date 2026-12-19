package convo

import "strings"

// WithAnswer is chat with the answer its CLI's Stop hook handed over at at (ms) as the end of its
// last turn, when the conversation doesn't have it: the hook can come before the transcript's last
// line is written, and a line the reader couldn't take would leave the turn without its answer.
// An answer from before the last thing you said belongs to an earlier turn, and is left out.
func WithAnswer(chat Chat, text string, at int64) Chat {
	text = strings.TrimSpace(text)
	if text == "" {
		return chat
	}
	from := 0
	for i := len(chat.Messages) - 1; i >= 0; i-- {
		if m := chat.Messages[i]; m.Role == You {
			if m.At > at {
				return chat
			}
			from = i + 1
			break
		}
	}
	want := oneLine(text)
	for _, m := range chat.Messages[from:] {
		if m.Role != Agent {
			continue
		}
		have := oneLine(m.Text)
		if have == want || (m.Cut && strings.HasPrefix(want, have)) || strings.HasPrefix(have, want) {
			return chat
		}
	}
	chat.Messages = last(append(chat.Messages, clip(Message{Role: Agent, Text: text, At: at})))
	return chat
}

// oneLine is s with each run of white space as one space, to compare texts laid out differently.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
