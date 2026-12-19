package convo

import "testing"

func TestWithAnswer(t *testing.T) {
	turn := Chat{Messages: []Message{
		{Role: You, Text: "Make a page", At: 100},
		{Role: Agent, Text: "Publishing it", At: 150},
		{Role: Step, Tool: "mcp__claude-artifacts__publish_files", At: 160, State: Done},
	}}
	// The transcript stopped short of its answer: the hook's comes after the steps.
	got := WithAnswer(turn, "  Done.\n1. Dark style\n2. Link: https://claude.ai/x ", 200).Messages
	if n := len(got); n != 4 || got[3].Role != Agent || got[3].Text != "Done.\n1. Dark style\n2. Link: https://claude.ai/x" || got[3].At != 200 {
		t.Fatalf("answer not added: %+v", got)
	}
	// Once the transcript has it, laid out its own way, it isn't added twice.
	had := Chat{Messages: append(append([]Message{}, turn.Messages...), Message{Role: Agent, Text: "Done.\n\n1. Dark style\n2. Link: https://claude.ai/x", At: 199})}
	if got := WithAnswer(had, "Done.\n1. Dark style\n2. Link: https://claude.ai/x", 200).Messages; len(got) != 4 {
		t.Fatalf("answer added twice: %+v", got)
	}
	// An answer from before what you said last is the last turn's, not this one's.
	if got := WithAnswer(turn, "Old answer", 50).Messages; len(got) != 3 {
		t.Fatalf("an earlier turn's answer was added: %+v", got)
	}
	if got := WithAnswer(turn, "   ", 200).Messages; len(got) != 3 {
		t.Fatalf("an empty answer was added: %+v", got)
	}
}
