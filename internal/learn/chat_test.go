package learn

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kritnambutt/hive-deck/internal/convo"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
)

func chatOf(ms ...convo.Message) []convo.Message { return ms }

func TestTurnBeforeIsTheExchangeTheReplyAnswers(t *testing.T) {
	msgs := chatOf(
		convo.Message{Role: convo.You, Text: "Make a landing page for our new headphones"},
		convo.Message{Role: convo.Step, Tool: "Write", Text: "index.html", State: convo.Done},
		convo.Message{Role: convo.Agent, Text: "Done: a dark page with a hero."},
		convo.Message{Role: convo.You, Text: "Add a price table"},
		convo.Message{Role: convo.Step, Tool: "Bash", Text: "pnpm build", State: convo.Failed},
		convo.Message{Role: convo.Agent, Text: "Added the table."},
		convo.Message{Role: convo.Note, Text: "finished"},
		// The reply may already be in the transcript.
		convo.Message{Role: convo.You, Text: "It doesn't build, and I said no dark theme"},
	)
	turn, ok := TurnBefore(msgs, "It doesn't build, and I said no dark theme")
	if !ok {
		t.Fatal("no turn")
	}
	if turn.Goal != "Make a landing page for our new headphones" || turn.Asked != "Add a price table" || turn.Answer != "Added the table." {
		t.Fatalf("turn: %+v", turn)
	}
	if len(turn.Failed) != 1 || turn.Failed[0] != "Bash: pnpm build" {
		t.Fatalf("failed steps: %v", turn.Failed)
	}
	if !MaybeMistake(turn) {
		t.Fatal("a correction is worth asking about")
	}
	if r := turn.Report(); !strings.Contains(r, "Person replied: It doesn't build") || !strings.Contains(r, "Failed: Bash: pnpm build") {
		t.Fatalf("report: %s", r)
	}

	if pasted, _ := TurnBefore(msgs, "\x1b[200~It doesn't build, and I said no dark theme\x1b[201~"); pasted.Reply != turn.Reply || pasted.Asked != turn.Asked {
		t.Fatalf("a pasted reply: %+v", pasted)
	}
	if _, ok := TurnBefore(chatOf(convo.Message{Role: convo.You, Text: "Start"}), "Start"); ok {
		t.Fatal("a session's first prompt answers nothing")
	}
	if _, ok := TurnBefore(chatOf(convo.Message{Role: convo.You, Text: "Start"}), "Something else"); ok {
		t.Fatal("nothing was done since the last prompt")
	}
}

func TestMaybeMistakeHearsThaiAndEnglishCorrections(t *testing.T) {
	for _, reply := range []string{"ไม่ใช่แบบนี้", "หน้าเว็บไม่ตรงกับที่อยากได้", "มันขึ้น error", "That's wrong", "it still crashes", "I said blue"} {
		if !MaybeMistake(Turn{Reply: reply}) {
			t.Errorf("%q isn't heard as a correction", reply)
		}
	}
	for _, reply := range []string{"เพิ่มหน้า About ด้วย", "Now add a footer", "Looks great, ship it"} {
		if MaybeMistake(Turn{Reply: reply}) {
			t.Errorf("%q is heard as a correction", reply)
		}
	}
}

func TestFromChatKeepsMistakesPreferencesAndKnowhow(t *testing.T) {
	answer := map[string]any{"kind": "mistake", "lesson": "  Use a light theme on this project.  ", "scope": "project"}
	ask := &smallmodel.Asker{Run: func(system, input, schema string) ([]byte, error) {
		if !strings.Contains(input, "I said no dark theme") || !strings.Contains(input, "pnpm build") {
			t.Errorf("input: %s", input)
		}
		return json.Marshal(answer)
	}}
	turn := Turn{Goal: "landing page", Asked: "Add a price table", Failed: []string{"Bash: pnpm build"}, Reply: "I said no dark theme"}
	l, ok, err := FromChat(context.Background(), ask, turn)
	if err != nil || !ok || l.Lesson != "Use a light theme on this project." || l.Kind != "mistake" || l.Everywhere {
		t.Fatalf("learned %+v, ok %v, err %v", l, ok, err)
	}
	answer = map[string]any{"kind": "preference", "lesson": "Show a plan page for approval before building a web page.", "scope": "everywhere"}
	if l, ok, _ := FromChat(context.Background(), ask, turn); !ok || !l.Everywhere || l.Kind != "preference" {
		t.Fatalf("a preference for everywhere: %+v", l)
	}
	answer = map[string]any{"kind": "none", "lesson": "", "scope": "project"}
	if _, ok, _ := FromChat(context.Background(), ask, turn); ok {
		t.Fatal("nothing to keep")
	}
}

func TestAFirstPromptCanSayHowThingsShouldAlwaysBeDone(t *testing.T) {
	msgs := chatOf(convo.Message{Role: convo.You, Text: "ต่อไปทำเว็บให้ทำ plan มาให้ดูก่อนทุกครั้ง"})
	turn, ok := TurnBefore(msgs, "ต่อไปทำเว็บให้ทำ plan มาให้ดูก่อนทุกครั้ง")
	if !ok || turn.Asked != "" || !MaybeMistake(turn) || strings.Contains(turn.Report(), "Asked:") {
		t.Fatalf("turn %+v, ok %v", turn, ok)
	}
	if _, ok := TurnBefore(chatOf(convo.Message{Role: convo.You, Text: "Make a page"}), "Make a page"); ok {
		t.Fatal("a plain first prompt teaches nothing")
	}
}

func TestRulesWithPutsLessonsAfterTheRules(t *testing.T) {
	if got := RulesWith("Be brief.", nil); got != "Be brief." {
		t.Fatalf("no lessons: %q", got)
	}
	got := RulesWith("Be brief.", []string{"Run the build before saying done."})
	if !strings.HasPrefix(got, "Be brief.\n\nLearned from earlier sessions") || !strings.HasSuffix(got, "- Run the build before saying done.") {
		t.Fatalf("rules: %q", got)
	}
	if got := RulesWith("", []string{"x"}); !strings.HasPrefix(got, "Learned from earlier sessions") {
		t.Fatalf("lessons alone: %q", got)
	}
}
