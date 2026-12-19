package voice

import (
	"strings"
	"unicode/utf8"
)

// The person's dictionary: words dictation should get right, such as ทดสอบ, a project's name or a
// file's. They go to Whisper in the prompt, ahead of what was said before, which is how a speech
// model is told how words are written (ChatGPT's dictation sends its dictionary the same way, as
// keywords with the sound). It biases the words Whisper picks; it doesn't change what you said.

// maxWords and maxWord are the dictionary's limits as Settings shows them (100 words of up to 50
// letters); maxVocabulary keeps the words that go with a phrase to a part of Whisper's prompt (224
// tokens, of which what was said before takes up to 200 letters), so only the first of a long
// dictionary go: the page sends the newest first.
const (
	maxWords      = 100
	maxWord       = 50
	maxVocabulary = 300
)

// vocabulary is the words as they go in the prompt: trimmed, each once, as many as fit.
func vocabulary(words []string) string {
	var out []string
	seen := map[string]bool{}
	n := 0
	for _, w := range words {
		w = strings.Join(strings.Fields(w), " ")
		if w == "" || seen[strings.ToLower(w)] || len(out) == maxWords {
			continue
		}
		size := utf8.RuneCountInString(w) + 2
		if size-2 > maxWord || n+size > maxVocabulary {
			continue
		}
		seen[strings.ToLower(w)] = true
		out = append(out, w)
		n += size
	}
	return strings.Join(out, ", ")
}

// ParseWords reads a dictionary as the page sends it: one word or phrase a line, or separated by
// commas.
func ParseWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' || r == '\r' })
}
