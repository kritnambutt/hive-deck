package convo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kritnambutt/hive-deck/internal/events"
)

func write(t *testing.T, lines ...string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func roles(ms []Message) string {
	var b strings.Builder
	for _, m := range ms {
		b.WriteString(m.Role + ":" + m.Tool + ":" + m.Text + "|")
	}
	return b.String()
}

func TestClaude(t *testing.T) {
	file := write(t,
		`{"type":"summary","summary":"x"}`,
		`{"type":"user","timestamp":"2026-12-18T04:00:00Z","message":{"role":"user","content":"Fix the login page"}}`,
		`{"type":"user","isMeta":true,"message":{"role":"user","content":"Caveat: The messages below were generated"}}`,
		`{"type":"user","message":{"role":"user","content":"<command-name>/clear</command-name>"}}`,
		`{"type":"assistant","timestamp":"2026-12-18T04:00:02Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"Looking at it."},{"type":"tool_use","name":"Bash","input":{"command":"npm test\nmore"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":[{"type":"text","text":"subagent"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit","input":{"file_path":"/x/login.ts"}},{"type":"text","text":"Fixed."}]}}`,
		`not json`,
	)
	chat, err := Read(file, Claude)
	if err != nil {
		t.Fatal(err)
	}
	want := "you::Fix the login page|agent::Looking at it.|step:Bash:npm test …|step:Edit:/x/login.ts|agent::Fixed.|"
	if got := roles(chat.Messages); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if chat.Messages[0].At != time.Date(2026, 12, 18, 4, 0, 0, 0, time.UTC).UnixMilli() || chat.Mark == "" || chat.Source != Claude {
		t.Fatalf("at %d mark %q source %q", chat.Messages[0].At, chat.Mark, chat.Source)
	}
}

func TestCodex(t *testing.T) {
	file := write(t,
		`{"type":"session_meta","payload":{"id":"x"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>cwd</environment_context>"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Add a test"}]}}`,
		`{"type":"event_msg","payload":{"type":"user_message","message":"Add a test"}}`,
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","arguments":"{\"command\":[\"bash\",\"-lc\",\"go test ./...\"]}"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Done, it passes."}]}}`,
		`{"type":"event_msg","payload":{"type":"agent_message","message":"Done, it passes."}}`,
	)
	chat, _ := Read(file, Codex)
	want := "you::Add a test|step:shell:go test ./...|agent::Done, it passes.|"
	if got := roles(chat.Messages); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// An older rollout without its app's events: the items stand in.
	file = write(t,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Hi"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Hello"}]}}`,
	)
	chat, _ = Read(file, Codex)
	if got := roles(chat.Messages); got != "you::Hi|agent::Hello|" {
		t.Fatalf("items: %s", got)
	}
}

func TestReadOnlyTheEnd(t *testing.T) {
	big := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + strings.Repeat("x", 1000) + `"}]}}`
	lines := make([]string, 0, Tail/1000+Keep+10)
	for range Tail/1000 + 10 {
		lines = append(lines, big)
	}
	lines = append(lines, `{"type":"user","message":{"role":"user","content":"last"}}`)
	chat, err := Read(write(t, lines...), Claude)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(chat.Messages); n != Keep || chat.Messages[n-1].Text != "last" {
		t.Fatalf("%d messages, last %q", n, chat.Messages[len(chat.Messages)-1].Text)
	}
}

func TestFromLog(t *testing.T) {
	args, _ := json.Marshal(map[string]string{"command": "make check"})
	chat := FromLog([]events.Event{
		{Seq: 1, Kind: events.Hire, Text: "Build it"},
		{Seq: 2, Kind: events.Prompt, Text: "Build it", At: 5},
		{Seq: 3, Kind: events.ToolStart, Tool: "Bash", Args: args},
		{Seq: 4, Kind: events.ToolStart, Tool: "Read", Agent: "sub"},
		{Seq: 5, Kind: events.Permission, Tool: "Bash", Args: args},
		{Seq: 6, Kind: events.TurnEnd},
	})
	want := "you::Build it|step:Bash:make check|note::Wants permission: Bash make check|note::Finished|"
	if got := roles(chat.Messages); got != want || chat.Mark != "log-6" {
		t.Fatalf("got %s mark %s", got, chat.Mark)
	}
	// Without its CLI's prompts, the office's own stand in.
	chat = FromLog([]events.Event{{Seq: 1, Kind: events.Hire, Text: "Start"}, {Seq: 2, Kind: events.Ask, Text: "More"}})
	if got := roles(chat.Messages); got != "you::Start|you::More|" {
		t.Fatalf("asks: %s", got)
	}
}

func states(ms []Message) string {
	var b strings.Builder
	for _, m := range ms {
		if m.Role == Step {
			b.WriteString(m.Tool + "=" + m.State + "|")
		}
	}
	return b.String()
}

func TestClaudeStepStates(t *testing.T) {
	file := write(t,
		`{"type":"user","message":{"role":"user","content":"Go"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"ls"}},{"type":"tool_use","id":"b","name":"Read","input":{"file_path":"/x"}},{"type":"tool_use","id":"c","name":"Task","input":{"description":"look around"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":"ok"},{"type":"tool_result","tool_use_id":"b","is_error":true,"content":"no such file"}]}}`,
	)
	chat, _ := Read(file, Claude)
	if got := states(chat.Messages); got != "Bash=done|Read=failed|Task=running|" {
		t.Fatalf("got %s", got)
	}
	// A new prompt before it answered: it was cut short. Something said after: it finished.
	file = write(t,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"Bash","input":{}}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Done"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"b","name":"Bash","input":{}}]}}`,
		`{"type":"user","message":{"role":"user","content":"Stop that"}}`,
	)
	chat, _ = Read(file, Claude)
	if got := states(chat.Messages); got != "Bash=done|Bash=stopped|" {
		t.Fatalf("got %s", got)
	}
}

func TestCodexStepStates(t *testing.T) {
	file := write(t,
		`{"type":"event_msg","payload":{"type":"user_message","message":"Test it"}}`,
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"1","arguments":"{\"command\":[\"bash\",\"-lc\",\"go test\"]}"}}`,
		`{"type":"event_msg","payload":{"type":"exec_command_end","call_id":"1","exit_code":1}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"1","output":"FAIL"}}`,
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"2","arguments":"{\"command\":[\"ls\"]}"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"2","output":"x"}}`,
		`{"type":"response_item","payload":{"type":"function_call","name":"apply_patch","call_id":"3","arguments":"{}"}}`,
	)
	chat, _ := Read(file, Codex)
	if got := states(chat.Messages); got != "shell=failed|shell=done|apply_patch=running|" {
		t.Fatalf("got %s", got)
	}
}

func TestLogStepStates(t *testing.T) {
	no := false
	chat := FromLog([]events.Event{
		{Seq: 1, Kind: events.Prompt, Text: "Go"},
		{Seq: 2, Kind: events.ToolStart, Tool: "Bash", Call: "a"},
		{Seq: 3, Kind: events.ToolStart, Tool: "Read"},
		{Seq: 4, Kind: events.ToolStart, Tool: "Grep", Call: "c"},
		{Seq: 5, Kind: events.ToolEnd, Tool: "Bash", Call: "a", OK: &no},
		{Seq: 6, Kind: events.ToolEnd, Tool: "Read"},
	})
	if got := states(chat.Messages); got != "Bash=failed|Read=done|Grep=running|" {
		t.Fatalf("got %s", got)
	}
	chat = FromLog([]events.Event{
		{Seq: 1, Kind: events.Prompt, Text: "Go"},
		{Seq: 2, Kind: events.ToolStart, Tool: "Bash", Call: "a"},
		{Seq: 3, Kind: events.Interrupt},
	})
	if got := states(chat.Messages); got != "Bash=stopped|" {
		t.Fatalf("interrupted: %s", got)
	}
}
