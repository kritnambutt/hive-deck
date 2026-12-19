package learn

// Proposals: what the lessons should change, drafted as a whole new text for one place agents read
// before they work (a rules file the learning loop keeps, the project's AGENTS.md, a skill, a
// workflow's guidance) and kept with the text it replaces, so a person sees the change line by line
// and makes it or not. Pick chooses the place, Draft writes the new text.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
)

// MaxProposals is how many proposals a floor keeps; the oldest go first.
const MaxProposals = 30

// RulesFile is the rules file the learning loop keeps in a scope's custom folder, beside the
// person's own rules (custom.Load reads every rules/*.md).
const RulesFile = "learned.md"

// Proposals are one floor's proposals, in <data>/learn/proposals.json.
type Proposals struct {
	mu   sync.Mutex
	file string
	Now  func() time.Time
}

// OpenProposals is the proposals kept in dataDir.
func OpenProposals(dataDir string) *Proposals {
	return &Proposals{file: filepath.Join(dataDir, "learn", "proposals.json"), Now: time.Now}
}

func (p *Proposals) read() []protocol.LearnProposal {
	var out []protocol.LearnProposal
	if b, err := os.ReadFile(p.file); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

func (p *Proposals) write(all []protocol.LearnProposal) error {
	if len(all) > MaxProposals {
		all = all[len(all)-MaxProposals:]
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.file), 0o700); err != nil {
		return err
	}
	tmp := p.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.file)
}

// List is every proposal, the newest first.
func (p *Proposals) List() []protocol.LearnProposal {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := p.read()
	slices.Reverse(all)
	if all == nil {
		all = []protocol.LearnProposal{}
	}
	return all
}

// Add keeps a proposal, giving it an id, a time and the open status.
func (p *Proposals) Add(x protocol.LearnProposal) (protocol.LearnProposal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := make([]byte, 6)
	rand.Read(b)
	x.Id = hex.EncodeToString(b)
	x.At = float64(p.Now().UnixMilli())
	x.Status = "open"
	return x, p.write(append(p.read(), x))
}

// Update changes the proposal with id; false when there's none.
func (p *Proposals) Update(id string, f func(*protocol.LearnProposal)) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := p.read()
	for i := range all {
		if all[i].Id == id {
			f(&all[i])
			return true, p.write(all)
		}
	}
	return false, nil
}

// Get is the proposal with id.
func (p *Proposals) Get(id string) (protocol.LearnProposal, bool) {
	for _, x := range p.List() {
		if x.Id == id {
			return x, true
		}
	}
	return protocol.LearnProposal{}, false
}

// Fresh are the cases no proposal came from yet.
func (p *Proposals) Fresh(cases []protocol.LearnCase) []protocol.LearnCase {
	used := map[string]bool{}
	for _, x := range p.List() {
		for _, id := range x.Cases {
			used[id] = true
		}
	}
	var out []protocol.LearnCase
	for _, k := range cases {
		if !used[k.Id] {
			out = append(out, k)
		}
	}
	return out
}

// ---- Choosing what to change ----------------------------------------------------------------

// Place is somewhere a lesson can go: its kind (rules, agents-md, skill, workflow), whose it is,
// its name and what it's for.
type Place struct {
	Target string
	Scope  protocol.WorkflowScope
	Name   string
	About  string
}

const pickSchema = `{"type":"object","properties":{"choice":{"type":"integer"},"why":{"type":"string","maxLength":200}},"required":["choice","why"],"additionalProperties":false}`

const pickSystem = `Coding agents read some texts before they work: rules files, the project's AGENTS.md, skills (instructions for one kind of task) and workflows (the steps and guidance for one kind of job). You get lessons learned from a person's feedback, and the numbered places they could go.

Choose the ONE place where writing these lessons in would most improve future work:
- a workflow, when a lesson is about the steps of that kind of job (for example: show a plan or mock-up for approval before building a web page belongs in the web workflow);
- a skill, when it is about how to do the task that skill covers;
- the project's AGENTS.md, when it is about this project (what it is, its tools, its checks);
- the project rules, for other things about this project; the rules for every project, for how the person likes to work anywhere.
Answer the place's number as choice, or -1 when none of the lessons is worth writing in anywhere. why: one line, in the language of the lessons, on what will change.`

// Pick chooses where cases' lessons should go, from places; false when nowhere.
func Pick(ctx context.Context, ask *smallmodel.Asker, cases []protocol.LearnCase, places []Place) (Place, string, bool, error) {
	if len(cases) == 0 || len(places) == 0 {
		return Place{}, "", false, nil
	}
	var b strings.Builder
	b.WriteString("Lessons:\n")
	for _, k := range cases {
		fmt.Fprintf(&b, "- %s\n", k.Lesson)
	}
	b.WriteString("\nPlaces:\n")
	for i, p := range places {
		fmt.Fprintf(&b, "%d. %s %q (%s): %s\n", i, p.Target, p.Name, p.Scope, Cut(oneLine(p.About), 300))
	}
	var out struct {
		Choice int
		Why    string
	}
	if err := ask.Ask(ctx, pickSystem, b.String(), pickSchema, &out); err != nil {
		return Place{}, "", false, err
	}
	if out.Choice < 0 || out.Choice >= len(places) {
		return Place{}, "", false, nil
	}
	return places[out.Choice], Cut(oneLine(out.Why), 200), true, nil
}

// ---- Writing the change ---------------------------------------------------------------------

const draftSchema = `{"type":"object","properties":{"changed":{"type":"boolean"},"text":{"type":"string"},"note":{"type":"string","maxLength":200}},"required":["changed","text","note"],"additionalProperties":false}`

const draftSystem = `You maintain one text coding agents read before they work (%s). You get the text as it is now (it may be empty) and lessons learned from the person's feedback. Write the WHOLE new text so an agent following it works the way the lessons say.

Rules:
- Merge each lesson into the part it belongs to, as a plain instruction. Replace what a lesson shows was wrong. Never add a "lessons learned" list at the end.
- Keep everything that still holds, word for word where you can, so the change is easy to review. Grow only by what the lessons need.
- An empty text becomes a short file with a heading or two that holds the lessons.
- Write in the language the text is in; an empty one in the language of the lessons.
- When none of the lessons belongs in this text, answer changed false and give it back as it is.
- note: one line on what you changed, in the language of the lessons.`

var what = map[string]string{
	"rules":     "a rules file every session reads",
	"agents-md": "the project's AGENTS.md, which Claude Code, Codex and Antigravity read in the project's folder",
	"workflow":  "a workflow's guidance, which every worker on that kind of job is told",
}

// Draft writes place's new text from its current one and the cases; changed is false when the
// lessons don't belong there. A skill is rewritten the way Revise does it.
func Draft(ctx context.Context, ask *smallmodel.Asker, place Place, current string, cases []protocol.LearnCase) (text, note string, changed bool, err error) {
	if place.Target == "skill" {
		return Revise(ctx, ask, place.Name, current, cases)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The text (%s %q) now:\n<<<\n%s\n>>>\n\nLessons:\n", place.Target, place.Name, current)
	for _, k := range cases {
		fmt.Fprintf(&b, "- %s\n", k.Lesson)
	}
	var out struct {
		Changed    bool
		Text, Note string
	}
	if err := ask.Ask(ctx, fmt.Sprintf(draftSystem, what[place.Target]), b.String(), draftSchema, &out); err != nil {
		return "", "", false, err
	}
	text = strings.TrimSpace(out.Text)
	if !out.Changed || text == "" || text == strings.TrimSpace(current) {
		return current, "", false, nil
	}
	if len(text) > MaxSkill || len(text) > 2*len(current)+4000 {
		return "", "", false, errors.New("the change came back far longer than the text, so it was left out")
	}
	return text + "\n", Cut(oneLine(out.Note), 200), true, nil
}

// ---- Changing a draft the way the person asks ------------------------------------------------

const steerSchema = `{"type":"object","properties":{"choice":{"type":"integer"},"changed":{"type":"boolean"},"text":{"type":"string"},"note":{"type":"string","maxLength":300}},"required":["choice","changed","text","note"],"additionalProperties":false}`

const steerSystem = `You drafted a change to one text coding agents read before they work, and the person tells you, in their own words, what they want instead. You get the numbered places a change can go, which one the draft is in, that text as it was, your draft, and what the person said.

- When they want it somewhere else (for example "put it in the project context, not the workflow"), answer that place's number as choice, changed true and text "" (it will be drafted there).
- Otherwise keep choice and write the WHOLE new draft of the same text the way they asked: keep what still holds word for word, never add a "lessons learned" list. changed false when what they said needs no change to it.
- note: one or two lines to the person, in their language, saying what you changed (or why nothing).`

// Steer changes a draft of places[at]'s text (before → after) the way said asks. When the person
// wants it in another place, choice is that place's index and text is empty: draft it there.
func Steer(ctx context.Context, ask *smallmodel.Asker, places []Place, at int, before, after, said string) (choice int, text, note string, changed bool, err error) {
	var b strings.Builder
	b.WriteString("Places:\n")
	for i, p := range places {
		fmt.Fprintf(&b, "%d. %s %q (%s): %s\n", i, p.Target, p.Name, p.Scope, Cut(oneLine(p.About), 200))
	}
	fmt.Fprintf(&b, "\nThe draft is in place %d. The text as it was:\n<<<\n%s\n>>>\n\nYour draft:\n<<<\n%s\n>>>\n\nThe person said: %s\n", at, before, after, Cut(said, MaxReport))
	var out struct {
		Choice     int
		Changed    bool
		Text, Note string
	}
	if err := ask.Ask(ctx, steerSystem, b.String(), steerSchema, &out); err != nil {
		return at, "", "", false, err
	}
	note = Cut(oneLine(out.Note), 300)
	if out.Choice != at && out.Choice >= 0 && out.Choice < len(places) {
		return out.Choice, "", note, true, nil
	}
	text = strings.TrimSpace(out.Text)
	if !out.Changed || text == "" || text == strings.TrimSpace(after) {
		return at, after, note, false, nil
	}
	if places[at].Target == "skill" {
		text = keepFrontmatter(before, text)
	}
	if len(text) > MaxSkill || len(text) > 2*len(before)+4000 {
		return at, "", "", false, errors.New("the change came back far longer than the text, so it was left out")
	}
	return at, strings.TrimRight(text, "\n") + "\n", note, true, nil
}
