package main

import (
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWantsGuide(t *testing.T) {
	const at = "http://127.0.0.1:4319"
	main := &application.OriginInfo{Origin: at + "/harness", IsMainFrame: true}
	cases := []struct {
		name string
		msg  string
		from *application.OriginInfo
		want string
	}{
		{"accessibility", guidePrefix + "accessibility", main, "accessibility"},
		{"screen recording", guidePrefix + "screen-recording", main, "screen-recording"},
		{"done", guidePrefix + "done", main, "done"},
		{"one it has no guide for", guidePrefix + "camera", main, ""},
		{"another message", "hive-deck:focus", main, ""},
		{"from a frame", guidePrefix + "accessibility", &application.OriginInfo{Origin: at + "/", IsMainFrame: false}, ""},
		{"from another site", guidePrefix + "accessibility", &application.OriginInfo{Origin: "https://example.com/", IsMainFrame: true}, ""},
		{"no origin", guidePrefix + "accessibility", nil, ""},
	}
	for _, c := range cases {
		got, ok := wantsGuide(c.msg, c.from, at)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: got %q %v, want %q", c.name, got, ok, c.want)
		}
	}
	if _, ok := wantsGuide(guidePrefix+"accessibility", main, ""); ok {
		t.Error("opened a guide before the office was ready")
	}
}

func TestBundleOf(t *testing.T) {
	if got := bundleOf("/Applications/Hive Deck.app/Contents/MacOS/Hive Deck"); got != "/Applications/Hive Deck.app" {
		t.Errorf("in the app: %q", got)
	}
	if got := bundleOf("/home/me/hive-deck/bin/hive-deck-desktop"); got != "" {
		t.Errorf("outside an app: %q", got)
	}
}

func TestGuidePage(t *testing.T) {
	page := guidePage("screen-recording", "/Applications/Hive Deck.app", []byte{1, 2, 3})
	for _, want := range []string{
		"Allow Screen &amp; System Audio Recording",
		`href="file:///Applications/Hive%20Deck.app"`,
		"Quit &amp; Reopen",
		`"` + guideSettings + `:screen-recording"`,
		`"` + guideClose + `"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the guide lacks %s", want)
		}
	}
	if page := guidePage("accessibility", "", nil); strings.Contains(page, `class="tile"`) || strings.Contains(page, "Quit &amp; Reopen") {
		t.Error("outside an app there's nothing to drag, and Accessibility has no Quit & Reopen")
	}
}
