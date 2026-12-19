package voice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Typhoon Whisper Turbo is SCB 10X's Whisper large-v3-turbo trained further on Thai speech (MIT).
// It hears Thai better than Whisper itself, but writes the English words in a Thai sentence in
// Thai letters, so the ears send it only the phrases that are Thai: Whisper still tells the
// language and hears the English ones. SCB 10X publishes it only in Hugging Face's form, so Setup
// downloads that and makes it into a whisper.cpp model with ConvertHF (convert.go).

// ThaiModel is the whisper.cpp model Setup makes, in Ears.Dir.
const ThaiModel = "ggml-typhoon-whisper-turbo.bin"

// ThaiModelEnv names a Typhoon Whisper model file to use instead of Setup's.
const ThaiModelEnv = "AGENT_OFFICE_THAI_WHISPER_MODEL"

// thaiRev pins the Hugging Face revision, so the checksum below stays right.
const thaiRev = "3c03fa84c26f172944422ceb8a4e88a2dbc08b10"

// ThaiSource is one file of Typhoon Whisper in Hugging Face's form.
type ThaiSource struct {
	Name, URL string
	// Sum is its SHA-256, "" for the small JSON files.
	Sum string
}

// ThaiSources are the files ConvertHF needs (1.6 GB, nearly all of it model.safetensors).
var ThaiSources = []ThaiSource{
	{Name: "config.json", URL: thaiURL("config.json")},
	{Name: "vocab.json", URL: thaiURL("vocab.json")},
	{Name: "model.safetensors", URL: thaiURL("model.safetensors"), Sum: "31932069c4bd456ce934d0db18eb01e3c81d8976b9b87b313445b76a06b5bfa6"},
}

func thaiURL(name string) string {
	return "https://huggingface.co/typhoon-ai/typhoon-whisper-turbo/resolve/" + thaiRev + "/" + name
}

// ThaiSourceDir is where Setup downloads ThaiSources before it converts them.
func (e *Ears) ThaiSourceDir() string { return filepath.Join(e.Dir, "typhoon-whisper-turbo-hf") }

// ThaiStatus is what the page shows about Typhoon Whisper.
type ThaiStatus struct {
	// Model is the model file, "" until Setup has made it.
	Model string `json:"model"`
	// Running is whether its server is up now.
	Running bool `json:"running"`
	// Error is what went wrong last.
	Error string `json:"error,omitempty"`
}

// thaiModel is Typhoon Whisper's model file, or "".
func (e *Ears) thaiModel() string {
	if p := strings.TrimSpace(e.env(ThaiModelEnv)); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		return ""
	}
	p := filepath.Join(e.Dir, ThaiModel)
	if st, err := os.Stat(p); err == nil && st.Size() >= minModel {
		return p
	}
	return ""
}

// ThaiStatus is where Typhoon Whisper is now.
func (e *Ears) ThaiStatus() ThaiStatus {
	running, lastErr := e.thai.state()
	return ThaiStatus{Model: e.thaiModel(), Running: running, Error: lastErr}
}

// startThai brings Typhoon Whisper's server up: the same whisper-server, its own model.
func (e *Ears) startThai(ctx context.Context) (string, error) {
	return e.thai.start(ctx, e.client(), func() (string, string, string, error) {
		server, model := e.server(), e.thaiModel()
		if server == "" {
			return "", "", "", errors.New("whisper-server isn't installed")
		}
		if model == "" {
			return "", "", "", errors.New("Typhoon Whisper isn't set up yet")
		}
		return server, model, "th", nil
	})
}

// WarmThai starts Typhoon Whisper ahead of the first phrase, when it's set up.
func (e *Ears) WarmThai() {
	if e.server() == "" || e.thaiModel() == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = e.startThai(ctx)
	}()
}

// useThai is whether a phrase may go to Typhoon Whisper: it's asked for, set up, and Thai is
// one of the languages the ears listen for.
func (e *Ears) useThai(asked bool, langs []string) bool {
	if !asked || e.thaiModel() == "" {
		return false
	}
	if len(langs) == 0 {
		return true
	}
	for _, l := range langs {
		if l == "th" {
			return true
		}
	}
	return false
}

// hearThai hears a Thai phrase with Typhoon Whisper. Its prompt is only what came before: the
// one that keeps English words in Latin letters for Whisper is no use to a model trained to
// write them in Thai.
func (e *Ears) hearThai(ctx context.Context, wav []byte, before string) (Heard, error) {
	base, err := e.startThai(ctx)
	if err != nil {
		return Heard{}, err
	}
	out, err := e.infer(ctx, base, wav, phrasing{lang: "th", before: before, noProbs: true, bare: true})
	if err != nil {
		return Heard{}, err
	}
	out.Text, out.Model = Clean(out.Text), "typhoon"
	return out, nil
}

// likeliest is the likeliest of langs by Whisper's probs, or of every language with no langs;
// "" when there are no probs to go by.
func likeliest(langs []string, probs map[string]float64) string {
	best, bestP := "", -1.0
	if len(langs) == 0 {
		for code, p := range probs {
			if p > bestP {
				best, bestP = code, p
			}
		}
		return best
	}
	for _, code := range langs {
		if p, ok := probs[code]; ok && p > bestP {
			best, bestP = code, p
		}
	}
	return best
}
