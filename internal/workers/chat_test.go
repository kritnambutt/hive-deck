//go:build !windows

package workers

import (
	"os"
	"strings"
	"testing"

	"github.com/kritnambutt/hive-deck/internal/pty"
)

// The chat changes a running session's model: it starts again on it, carrying on its conversation.
// An answer to its question closes the menu (Esc) and goes in as its next message.
func TestChatConfigureAndAnswer(t *testing.T) {
	e := setup(t)
	onPath(t, "claude", "#!/bin/sh\nprintf 'ARGS=[%s]\\r\\n' \"$*\"\nexec cat >/dev/null\n")
	rec := &recorder{}
	host := pty.NewClient(e.data, nil)
	host.Exe = []string{os.Args[0], "-test.run=^TestHelperHost$", "--"}
	m := New(Options{Dir: e.dir, DataDir: e.data, AgentCmd: "claude", Events: rec, Host: host, HookURL: "http://127.0.0.1:4999"})
	m.Start()
	defer m.Shutdown(false)

	info, msg := m.Spawn(Hire{DeskID: "desk-1", By: "ada", Kind: "agent", Provider: "claude"})
	if msg != "" {
		t.Fatal(msg)
	}
	waitFor(t, "it to start", func() bool { return strings.Contains(rec.screenText(info.Id), "ARGS=") })
	token := m.workers[info.Id].hookToken
	m.HandleHook("claude", info.Id, token, "SessionStart", map[string]any{"session_id": "s1", "source": "startup"})

	bad := "no such model!"
	if err := m.Configure(info.Id, &bad, nil); err == "" {
		t.Fatal("took a model id its provider doesn't")
	}
	sonnet, high := "sonnet", "high"
	if err := m.Configure(info.Id, &sonnet, &high); err != "" {
		t.Fatal(err)
	}
	w, _ := m.Get(info.Id)
	if deref(w.Model) != "sonnet" || w.Effort == nil || *w.Effort != "high" {
		t.Fatalf("not saved: %+v", w)
	}
	waitFor(t, "it to start again on sonnet, carrying on", func() bool {
		s := rec.screenText(info.Id)
		return strings.Contains(s, "--model sonnet") && strings.Contains(s, "--resume s1")
	})
	// The same again changes nothing, and doesn't start it again.
	if err := m.Configure(info.Id, &sonnet, nil); err != "" {
		t.Fatal(err)
	}

	if err := m.Answer("w-nobody", "x", "ada"); err == "" {
		t.Fatal("answered for nobody")
	}
	if err := m.Answer(info.Id, "  ", "ada"); err == "" {
		t.Fatal("took an empty answer")
	}
	token = m.workers[info.Id].hookToken
	m.HandleHook("claude", info.Id, token, "SessionStart", map[string]any{"session_id": "s1", "source": "resume"})
	m.HandleHook("claude", info.Id, token, "PreToolUse", map[string]any{"session_id": "s1", "tool_name": "AskUserQuestion"})
	if w, _ := m.Get(info.Id); w.Status != "needs_input" {
		t.Fatalf("not asking: %+v", w)
	}
	if err := m.Answer(info.Id, "Calm", "ada"); err != "" {
		t.Fatal(err)
	}
	waitFor(t, "the answer to go in as its message", func() bool {
		w, _ := m.Get(info.Id)
		return deref(w.Activity) == "Calm"
	})

	// Its Stop hook hands over what it said last: kept for its chat, a blank one changes nothing.
	m.HandleHook("claude", info.Id, token, "Stop", map[string]any{"session_id": "s1", "last_assistant_message": "  Done: dark style, https://example.com/page \n"})
	if text, at := m.LastAnswer(info.Id); text != "Done: dark style, https://example.com/page" || at == 0 {
		t.Fatalf("last answer not kept: %q %d", text, at)
	}
	m.HandleHook("claude", info.Id, token, "Stop", map[string]any{"session_id": "s1", "last_assistant_message": " "})
	if text, _ := m.LastAnswer(info.Id); text != "Done: dark style, https://example.com/page" {
		t.Fatalf("a blank answer replaced it: %q", text)
	}
}
