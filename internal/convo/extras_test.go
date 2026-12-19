package convo

import (
	"strings"
	"testing"
)

func TestClaudeQuestionsAndTodos(t *testing.T) {
	file := write(t,
		`{"type":"user","message":{"role":"user","content":"Make a launch page"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"TodoWrite","input":{"todos":[{"content":"Grill me","status":"completed","activeForm":"x"},{"content":"Spec","status":"in_progress"}]}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"q1","name":"AskUserQuestion","input":{"questions":[{"question":"Which style?","header":"Style","multiSelect":false,"options":[{"label":"Minimal (Recommended)","description":"Clean"},{"label":"Bold","description":"Loud"}]}]}}]}}`,
	)
	chat, err := Read(file, Claude)
	if err != nil {
		t.Fatal(err)
	}
	ms := chat.Messages
	if len(ms) != 3 {
		t.Fatalf("got %s", roles(ms))
	}
	if got := ms[1].Todos; len(got) != 2 || got[0] != (Todo{Text: "Grill me", State: "completed"}) || got[1].State != "in_progress" {
		t.Fatalf("todos %+v", got)
	}
	q := ms[2].Ask
	if len(q) != 1 || q[0].Question != "Which style?" || q[0].Header != "Style" || len(q[0].Options) != 2 || q[0].Options[0].Label != "Minimal (Recommended)" || q[0].Options[1].About != "Loud" {
		t.Fatalf("ask %+v", q)
	}
	if ms[2].State != Running {
		t.Fatalf("an unanswered question is still running: %q", ms[2].State)
	}
}

func TestCodexPlan(t *testing.T) {
	file := write(t,
		`{"type":"response_item","payload":{"type":"function_call","name":"update_plan","call_id":"c1","arguments":"{\"plan\":[{\"step\":\"Spec\",\"status\":\"completed\"},{\"step\":\"Build\",\"status\":\"in_progress\"}]}"}}`,
	)
	chat, _ := Read(file, Codex)
	if len(chat.Messages) != 1 || len(chat.Messages[0].Todos) != 2 || chat.Messages[0].Todos[1] != (Todo{Text: "Build", State: "in_progress"}) {
		t.Fatalf("got %+v", chat.Messages)
	}
}

func TestLongLineIsSkipped(t *testing.T) {
	huge := `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("x", MaxLine+10) + `"}}`
	file := write(t,
		`{"type":"user","message":{"role":"user","content":"Before"}}`,
		huge,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"After"}]}}`,
	)
	chat, err := Read(file, Claude)
	if err != nil {
		t.Fatal(err)
	}
	// The file is longer than Tail, so its start isn't read either: what matters is what comes after.
	if got := roles(chat.Messages); got != "agent::After|" {
		t.Fatalf("got %s", got)
	}
}
