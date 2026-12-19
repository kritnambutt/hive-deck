package voice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestThaiPhrasesGoToTyphoonWhisper(t *testing.T) {
	exe, _ := os.Executable()
	dir := t.TempDir()
	model := filepath.Join(dir, "model.bin")
	os.WriteFile(model, []byte("ggml"), 0o600)
	typhoon := filepath.Join(dir, "typhoon.bin")
	t.Setenv("FAKE_WHISPER", "1")
	log := filepath.Join(t.TempDir(), "asked")
	t.Setenv("FAKE_WHISPER_LOG", log)
	asked := func() []string {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	env := map[string]string{ServerEnv: exe, ModelEnv: model, ThaiModelEnv: typhoon, LanguagesEnv: "th,en"}
	e := newEars(t, env)

	// Not set up yet: Whisper hears it, as before.
	if s := e.Status().Thai; s.Model != "" {
		t.Fatalf("Typhoon Whisper before Setup: %+v", s)
	}
	heard, err := e.Hear(ctx, wav(16000), "", Options{Thai: true})
	if err != nil || heard.Model != "" || heard.Text != "เปิด Safari แล้วหา test" {
		t.Fatalf("heard %+v, %v", heard, err)
	}
	asked()

	os.WriteFile(typhoon, []byte("ggml"), 0o600)
	if s := e.Status().Thai; s.Model != typhoon || s.Running {
		t.Fatalf("status %+v", s)
	}
	// A Thai phrase: Whisper says only which language, Typhoon Whisper hears it, with what came
	// before as its prompt and no Whisper prompt.
	heard, err = e.Hear(ctx, wav(16000), "ก่อนหน้า", Options{Thai: true})
	if err != nil || heard.Model != "typhoon" || heard.Text != "ทดสอบ หนึ่ง สอง" || heard.Language != "thai" {
		t.Fatalf("heard %+v, %v", heard, err)
	}
	if got := asked(); len(got) != 2 || got[0] != "auto detect=true noprobs=false prompt=" || got[1] != "typhoon th detect=false noprobs=true prompt=ก่อนหน้า" {
		t.Errorf("asked %q", got)
	}
	if !e.Status().Thai.Running {
		t.Error("Typhoon Whisper isn't running after a phrase")
	}
	// An English one stays with Whisper, which keeps English words in English letters.
	heard, err = e.Hear(ctx, wav(20000), "", Options{Thai: true})
	if err != nil || heard.Model != "" || heard.Text != "Open the README." {
		t.Fatalf("heard %+v, %v", heard, err)
	}
	if got := asked(); len(got) != 2 || !strings.HasPrefix(got[1], "en detect=false noprobs=true") {
		t.Errorf("asked %q", got)
	}
	// Switched off, nothing goes to it.
	if heard, _ = e.Hear(ctx, wav(16000), "", Options{}); heard.Model != "" {
		t.Errorf("heard %+v with Typhoon Whisper off", heard)
	}
	asked()

	// Thai only: straight to Typhoon Whisper, Whisper not even started.
	env[LanguagesEnv] = "th"
	e2 := newEars(t, env)
	if heard, err = e2.Hear(ctx, wav(8000), "", Options{Thai: true}); err != nil || heard.Model != "typhoon" {
		t.Fatalf("heard %+v, %v", heard, err)
	}
	if got := asked(); len(got) != 1 || !strings.HasPrefix(got[0], "typhoon th") {
		t.Errorf("asked %q", got)
	}
	if e2.Status().Running {
		t.Error("started Whisper for a Thai-only phrase")
	}
	e.Close()
	e2.Close()
	if e.Status().Thai.Running {
		t.Error("Typhoon Whisper still running after Close")
	}

	// English only: never Typhoon Whisper.
	env[LanguagesEnv] = "en"
	if e3 := newEars(t, env); e3.useThai(true, e3.Status().Languages) {
		t.Error("would send an English-only Mac's phrases to Typhoon Whisper")
	}
}

func TestLikeliest(t *testing.T) {
	probs := map[string]float64{"id": 0.4, "th": 0.3, "en": 0.1}
	for _, c := range []struct {
		langs []string
		want  string
	}{{[]string{"th", "en"}, "th"}, {nil, "id"}, {[]string{"en"}, "en"}, {[]string{"ja"}, ""}} {
		if got := likeliest(c.langs, probs); got != c.want {
			t.Errorf("likeliest(%v) = %q, want %q", c.langs, got, c.want)
		}
	}
}
