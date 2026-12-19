package office

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kritnambutt/hive-deck/internal/custom"
	"github.com/kritnambutt/hive-deck/internal/learn"
	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
	"github.com/kritnambutt/hive-deck/internal/workflow"
)

// What the office learns is drafted into a change of the place it belongs (here the web workflow's
// guidance), shown before and after, made only when applied, and undone on asking.
func TestALessonBecomesAWorkflowChangeShownBeforeItsMade(t *testing.T) {
	o, srv := building(t)
	old := askerOf
	t.Cleanup(func() { askerOf = old })
	webLine := regexp.MustCompile(`(?m)^(\d+)\. workflow "web-app"`)
	askerOf = func(*Office) *smallmodel.Asker {
		return &smallmodel.Asker{Run: func(system, input, schema string) ([]byte, error) {
			switch {
			case strings.Contains(schema, `"choice"`):
				m := webLine.FindStringSubmatch(input)
				if m == nil {
					t.Errorf("no web-app place in:\n%s", input)
					return json.Marshal(map[string]any{"choice": -1, "why": ""})
				}
				var n int
				json.Unmarshal([]byte(m[1]), &n)
				return json.Marshal(map[string]any{"choice": n, "why": "plan first"})
			case strings.Contains(schema, `"text"`):
				now := input[strings.Index(input, "<<<\n")+4 : strings.Index(input, "\n>>>")]
				return json.Marshal(map[string]any{"changed": true, "text": now + "\nShow a plan page for approval before building.", "note": "plan page first"})
			}
			return json.Marshal(map[string]any{"lesson": "x"})
		}}
	}
	ada := enter(t, srv, "name=ada&floor=alpha")
	ada.next("welcome")
	o.mu.Lock()
	f := o.floors[0]
	o.mu.Unlock()
	if _, err := o.machineCases().Add(protocol.LearnCase{Kind: "chat", By: "Byte", Lesson: "Show a plan page for approval before building a web page."}); err != nil {
		t.Fatal(err)
	}
	ada.send(`{"t":"learn.propose","floor":"alpha"}`)
	var p map[string]any
	for p == nil {
		s := ada.next("learn.state")["state"].(map[string]any)
		if ps := s["proposals"].([]any); len(ps) > 0 && s["busy"] == nil {
			p = ps[0].(map[string]any)
		}
	}
	if p["target"] != "workflow" || p["name"] != "web-app" || p["scope"] != "machine" || p["status"] != "open" || !strings.HasSuffix(strings.TrimSpace(p["after"].(string)), "Show a plan page for approval before building.") {
		t.Fatalf("proposal: %v", p)
	}
	if w, _ := workflow.Find(o.workflows(f), "web-app"); strings.Contains(*w.Guidance, "plan page") {
		t.Fatal("changed before it was applied")
	}

	ada.send(`{"t":"learn.apply","floor":"alpha","id":"` + p["id"].(string) + `"}`)
	waitState(t, ada, func(s map[string]any) bool { return s["proposals"].([]any)[0].(map[string]any)["status"] == "applied" })
	if w, _ := workflow.Find(o.workflows(f), "web-app"); !strings.Contains(*w.Guidance, "plan page") || *w.Source != "machine" {
		t.Fatalf("applied: %+v", w)
	}
	ada.send(`{"t":"learn.undo","floor":"alpha","id":"` + p["id"].(string) + `"}`)
	waitState(t, ada, func(s map[string]any) bool { return s["proposals"].([]any)[0].(map[string]any)["status"] == "undone" })
	if w, _ := workflow.Find(o.workflows(f), "web-app"); strings.Contains(*w.Guidance, "plan page") {
		t.Fatal("undo left the change in")
	}

	// The rules the loop keeps are a file of their own beside the person's.
	rules := protocol.LearnProposal{Target: "rules", Scope: "floor", Name: learn.RulesFile, After: "# Learned\n- Test first.\n"}
	if err := o.writeTo(f, rules, rules.After, "ada"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(custom.Dir(f.def.dataDir()), "rules", learn.RulesFile)); string(b) != rules.After {
		t.Fatalf("rules file: %q", b)
	}
	if set := custom.Load(custom.Dir(f.def.dataDir())); !strings.Contains(set.Rules, "- Test first.") {
		t.Fatalf("sessions don't read it: %q", set.Rules)
	}
}

func waitState(t *testing.T, c interface{ next(string) map[string]any }, ok func(map[string]any) bool) {
	t.Helper()
	for {
		if s := c.next("learn.state")["state"].(map[string]any); ok(s) {
			return
		}
	}
}
