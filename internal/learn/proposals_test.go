package learn

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
)

func TestProposalsKeepWhichCasesTheyCameFrom(t *testing.T) {
	p := OpenProposals(t.TempDir())
	a, b := protocol.LearnCase{Id: "a", Lesson: "x"}, protocol.LearnCase{Id: "b", Lesson: "y"}
	x, err := p.Add(protocol.LearnProposal{Target: "rules", Scope: "floor", Name: RulesFile, Cases: []string{"a"}})
	if err != nil || x.Status != "open" || x.Id == "" {
		t.Fatalf("added %+v, %v", x, err)
	}
	if fresh := p.Fresh([]protocol.LearnCase{a, b}); len(fresh) != 1 || fresh[0].Id != "b" {
		t.Fatalf("fresh: %v", fresh)
	}
	p.Update(x.Id, func(y *protocol.LearnProposal) { y.Status = "dismissed" })
	if got, _ := p.Get(x.Id); got.Status != "dismissed" {
		t.Fatalf("status: %+v", got)
	}
	if fresh := p.Fresh([]protocol.LearnCase{a}); len(fresh) != 0 {
		t.Fatal("a set-aside change still covers its cases")
	}
}

func TestDraftWritesTheWholeTextAndPickChoosesAPlace(t *testing.T) {
	reply := map[string]any{}
	ask := &smallmodel.Asker{Run: func(system, input, schema string) ([]byte, error) { return json.Marshal(reply) }}
	cases := []protocol.LearnCase{{Id: "a", Lesson: "Run the tests before saying done."}}
	places := []Place{{Target: "rules", Scope: "floor", Name: RulesFile}, {Target: "agents-md", Scope: "floor", Name: "AGENTS.md"}}

	reply = map[string]any{"choice": 1, "why": "project checks"}
	if got, why, ok, err := Pick(context.Background(), ask, cases, places); err != nil || !ok || got.Target != "agents-md" || why != "project checks" {
		t.Fatalf("pick %+v %q %v %v", got, why, ok, err)
	}
	reply = map[string]any{"choice": -1, "why": ""}
	if _, _, ok, _ := Pick(context.Background(), ask, cases, places); ok {
		t.Fatal("nowhere")
	}

	reply = map[string]any{"changed": true, "text": "# App\n\nRun the tests before saying done.", "note": "tests"}
	text, note, changed, err := Draft(context.Background(), ask, places[1], "# App\n", cases)
	if err != nil || !changed || text != "# App\n\nRun the tests before saying done.\n" || note != "tests" {
		t.Fatalf("draft %q %q %v %v", text, note, changed, err)
	}
	reply = map[string]any{"changed": true, "text": strings.Repeat("x", 9000), "note": ""}
	if _, _, _, err := Draft(context.Background(), ask, places[1], "# App\n", cases); err == nil {
		t.Fatal("a far longer text is refused")
	}
	reply = map[string]any{"changed": false, "text": "", "note": ""}
	if _, _, changed, _ := Draft(context.Background(), ask, places[1], "# App\n", cases); changed {
		t.Fatal("not changed")
	}
}

func TestSteerChangesTheDraftOrMovesIt(t *testing.T) {
	reply := map[string]any{}
	ask := &smallmodel.Asker{Run: func(system, input, schema string) ([]byte, error) { return json.Marshal(reply) }}
	places := []Place{{Target: "rules", Scope: "floor", Name: RulesFile}, {Target: "workflow", Scope: "machine", Name: "web-app"}}
	ctx := context.Background()

	reply = map[string]any{"choice": 1, "changed": true, "text": "Plan first.\nReal names.", "note": "added names"}
	if at, text, note, changed, err := Steer(ctx, ask, places, 1, "", "Plan first.\n", "use real names"); err != nil || at != 1 || !changed || text != "Plan first.\nReal names.\n" || note != "added names" {
		t.Fatalf("same place: %d %q %q %v %v", at, text, note, changed, err)
	}
	reply = map[string]any{"choice": 0, "changed": true, "text": "", "note": "moved"}
	if at, text, _, changed, err := Steer(ctx, ask, places, 1, "", "Plan first.\n", "put it in the rules"); err != nil || at != 0 || !changed || text != "" {
		t.Fatalf("moved: %d %q %v %v", at, text, changed, err)
	}
	reply = map[string]any{"choice": 1, "changed": false, "text": "", "note": "it already says that"}
	if at, text, note, changed, _ := Steer(ctx, ask, places, 1, "", "Plan first.\n", "plan first"); changed || at != 1 || text != "Plan first.\n" || note != "it already says that" {
		t.Fatalf("no change: %d %q %q %v", at, text, note, changed)
	}
	reply = map[string]any{"choice": 1, "changed": true, "text": strings.Repeat("x", 9000), "note": ""}
	if _, _, _, _, err := Steer(ctx, ask, places, 1, "", "Plan first.\n", "longer"); err == nil {
		t.Fatal("a far longer draft was kept")
	}
}
