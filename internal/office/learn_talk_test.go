package office

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
)

// Told in words what to improve, Learning keeps it, drafts a change at once and says so; a word on
// the draft changes it, or moves it to the place named. A lesson from a session's chat is drafted
// for that chat, which shows it to apply there.
func TestTalkingToLearningDraftsAndChangesTheChange(t *testing.T) {
	o, srv := building(t)
	old := askerOf
	t.Cleanup(func() { askerOf = old })
	webLine := regexp.MustCompile(`(?m)^(\d+)\. workflow "web-app"`)
	inPlace := regexp.MustCompile(`The draft is in place (\d+)`)
	num := func(re *regexp.Regexp, s string) int {
		var n int
		if m := re.FindStringSubmatch(s); m != nil {
			json.Unmarshal([]byte(m[1]), &n)
		}
		return n
	}
	askerOf = func(*Office) *smallmodel.Asker {
		return &smallmodel.Asker{Run: func(system, input, schema string) ([]byte, error) {
			switch {
			case strings.Contains(schema, `"choice"`) && strings.Contains(schema, `"changed"`):
				if strings.Contains(input, "every project's rules") {
					return json.Marshal(map[string]any{"choice": 1, "changed": true, "text": "", "note": "moved"})
				}
				draft := input[strings.Index(input, "Your draft:\n<<<\n")+16:]
				draft = draft[:strings.Index(draft, "\n>>>")]
				return json.Marshal(map[string]any{"choice": num(inPlace, input), "changed": true, "text": draft + "\nUse real product names.", "note": "added real names"})
			case strings.Contains(schema, `"choice"`):
				return json.Marshal(map[string]any{"choice": num(webLine, input), "why": "plan first"})
			case strings.Contains(schema, `"text"`):
				now := input[strings.Index(input, "<<<\n")+4 : strings.Index(input, "\n>>>")]
				return json.Marshal(map[string]any{"changed": true, "text": now + "\nShow a plan page for approval before building.", "note": "plan page first"})
			}
			return json.Marshal(map[string]any{})
		}}
	}
	ada := enter(t, srv, "name=ada&floor=alpha")
	ada.next("welcome")
	o.mu.Lock()
	f := o.floors[0]
	o.mu.Unlock()

	ada.send(`{"t":"learn.talk","floor":"alpha","text":"Show me a plan page before you build a web page."}`)
	var p map[string]any
	waitState(t, ada, func(s map[string]any) bool {
		talk, _ := s["talk"].([]any)
		if len(talk) < 2 || s["busy"] != nil {
			return false
		}
		said := talk[1].(map[string]any)
		if len(s["proposals"].([]any)) == 0 {
			t.Fatalf("no proposal: %v", talk)
		}
		p = s["proposals"].([]any)[0].(map[string]any)
		if said["from"] != "learning" || said["proposal"] != p["id"] || !strings.Contains(said["text"].(string), "web-app") {
			t.Fatalf("answer: %v", said)
		}
		return true
	})
	if p["name"] != "web-app" || p["status"] != "open" || len(casesOf(f).Open(5)) != 1 {
		t.Fatalf("proposal: %v", p)
	}
	id := p["id"].(string)

	ada.send(`{"t":"learn.talk","floor":"alpha","id":"` + id + `","text":"Also use real product names."}`)
	waitState(t, ada, func(s map[string]any) bool {
		p = s["proposals"].([]any)[0].(map[string]any)
		talk, _ := p["talk"].([]any)
		return len(talk) == 2 && s["busy"] == nil
	})
	if after := p["after"].(string); !strings.Contains(after, "plan page") || !strings.HasSuffix(strings.TrimSpace(after), "Use real product names.") {
		t.Fatalf("redraft: %q", after)
	}

	ada.send(`{"t":"learn.talk","floor":"alpha","id":"` + id + `","text":"Put it in every project's rules instead."}`)
	waitState(t, ada, func(s map[string]any) bool {
		p = s["proposals"].([]any)[0].(map[string]any)
		talk, _ := p["talk"].([]any)
		return len(talk) == 4 && s["busy"] == nil
	})
	if p["target"] != "rules" || p["scope"] != "machine" || p["before"] != "" || !strings.Contains(p["after"].(string), "plan page") {
		t.Fatalf("moved: %v", p)
	}

	// From a session's chat: drafted for that chat.
	k, _ := casesOf(f).Add(protocol.LearnCase{Kind: "chat", By: "Byte", Lesson: "Show a plan page first."})
	o.proposeFrom(f, []protocol.LearnCase{k}, false, draftFor{session: "w-7"})
	got := proposalsOf(f).List()[0]
	if got.Session == nil || *got.Session != "w-7" || len(got.Talk) != 1 || got.Talk[0].From != "learning" {
		t.Fatalf("chat draft: %+v", got)
	}
}
