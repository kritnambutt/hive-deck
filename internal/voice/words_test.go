package voice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVocabulary(t *testing.T) {
	if got := vocabulary(ParseWords(" ทดสอบ ,Hive  Deck\nREADME.md\n\nทดสอบ,hive deck")); got != "ทดสอบ, Hive Deck, README.md" {
		t.Errorf("vocabulary = %q", got)
	}
	if got := vocabulary([]string{strings.Repeat("ก", maxWord+1), "ทดสอบ"}); got != "ทดสอบ" {
		t.Errorf("a word over %d letters went: %q", maxWord, got)
	}
	var many []string
	for i := 0; i < 100; i++ {
		many = append(many, strings.Repeat("ก", 20)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if got := vocabulary(many); len([]rune(got)) > maxVocabulary || got == "" {
		t.Errorf("%d letters", len([]rune(got)))
	}
}

func TestDictionaryGoesToWhisperWithThePhrase(t *testing.T) {
	exe, _ := os.Executable()
	model := filepath.Join(t.TempDir(), "model.bin")
	os.WriteFile(model, []byte("ggml"), 0o600)
	t.Setenv("FAKE_WHISPER", "1")
	log := filepath.Join(t.TempDir(), "asked")
	t.Setenv("FAKE_WHISPER_LOG", log)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	e := newEars(t, map[string]string{ServerEnv: exe, ModelEnv: model, LanguagesEnv: "th"})
	// The fake hears "ทดสอบ" right only when it's in the prompt, as Whisper is helped to.
	heard, err := e.Hear(ctx, wav(12000), "", Options{Words: []string{"ทดสอบ", "Hive Deck"}})
	if err != nil || heard.Text != "ทดสอบ" {
		t.Fatalf("heard %+v, %v", heard, err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), prompts["th"]+" ทดสอบ, Hive Deck\n") {
		t.Errorf("asked %q", b)
	}
	heard, _ = e.Hear(ctx, wav(12000), "แล้ว", Options{Words: []string{"ทดสอบ"}})
	if heard.Text != "ทดสอบ" {
		t.Errorf("heard %+v", heard)
	}
	if b, _ = os.ReadFile(log); !strings.HasSuffix(string(b), " ทดสอบ แล้ว\n") {
		t.Errorf("the words go ahead of what came before: %q", b)
	}
}
