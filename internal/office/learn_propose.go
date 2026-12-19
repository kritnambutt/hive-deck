package office

// Proposals (internal/learn/proposals.go): after the office learns something, it drafts what that
// should change (the rules it keeps for this project or every project, the project's AGENTS.md, a
// skill, a workflow's guidance) as a whole new text beside the old one. Settings › Learning shows
// the change line by line; nothing is written until an admin applies it, and an applied one can be
// undone while what it wrote is still there.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kritnambutt/hive-deck/internal/custom"
	"github.com/kritnambutt/hive-deck/internal/learn"
	"github.com/kritnambutt/hive-deck/internal/protocol"
	"github.com/kritnambutt/hive-deck/internal/workflow"
)

func init() {
	handle(map[string]handler{
		"learn.propose": proposalMsg,
		"learn.apply":   proposalMsg,
		"learn.reject":  proposalMsg,
		"learn.undo":    proposalMsg,
	})
}

// floorProposals is a floor's data folder → *learn.Proposals.
var floorProposals sync.Map

func proposalsOf(f *Floor) *learn.Proposals {
	p, _ := floorProposals.LoadOrStore(f.def.dataDir(), learn.OpenProposals(f.def.dataDir()))
	return p.(*learn.Proposals)
}

// machineCases are the lessons that hold on every project, kept for the whole machine.
func (o *Office) machineCases() *learn.Cases {
	c, _ := floorCases.LoadOrStore(o.cfg.DataDir+"#everywhere", learn.OpenEverywhere(o.cfg.DataDir))
	return c.(*learn.Cases)
}

// scopeDir is the data folder of a scope: the machine's or f's.
func (o *Office) scopeDir(f *Floor, scope protocol.WorkflowScope) string {
	if scope == "machine" {
		return o.cfg.DataDir
	}
	return f.def.dataDir()
}

// places are where f's lessons could be written in.
func (o *Office) places(f *Floor, everywhere bool) []learn.Place {
	out := []learn.Place{
		{Target: "rules", Scope: "floor", Name: learn.RulesFile, About: "rules every session on this project reads"},
		{Target: "rules", Scope: "machine", Name: learn.RulesFile, About: "rules every session on every project reads"},
	}
	if st, err := os.Stat(f.dir); err == nil && st.IsDir() {
		out = append(out, learn.Place{Target: "agents-md", Scope: "floor", Name: "AGENTS.md", About: "the project's own instructions file, in its folder"})
	}
	for _, scope := range []protocol.WorkflowScope{"machine", "floor"} {
		if sk, ok := o.skillsOf(f, string(scope)); ok {
			for _, s := range sk.List() {
				out = append(out, learn.Place{Target: "skill", Scope: scope, Name: s.Name, About: s.Description})
			}
		}
	}
	for _, w := range o.workflows(f) {
		scope := protocol.WorkflowScope("floor")
		if w.Source != nil && *w.Source == "machine" || (w.Source == nil || *w.Source == "built-in") && everywhere {
			scope = "machine"
		}
		about := w.About
		if w.Guidance != nil {
			about += ". Guidance now: " + *w.Guidance
		}
		out = append(out, learn.Place{Target: "workflow", Scope: scope, Name: w.Name, About: about})
	}
	return out
}

var errGone = errors.New("it isn't there any more")

// textOf is what a place holds now.
func (o *Office) textOf(f *Floor, target string, scope protocol.WorkflowScope, name string) (string, error) {
	switch target {
	case "rules":
		b, err := os.ReadFile(filepath.Join(custom.Dir(o.scopeDir(f, scope)), "rules", learn.RulesFile))
		if os.IsNotExist(err) {
			return "", nil
		}
		return string(b), err
	case "agents-md":
		b, err := os.ReadFile(filepath.Join(f.dir, "AGENTS.md"))
		if os.IsNotExist(err) {
			return "", nil
		}
		return string(b), err
	case "skill":
		sk, ok := o.skillsOf(f, string(scope))
		if !ok {
			return "", errGone
		}
		text, _, err := sk.Live(name)
		return text, err
	case "workflow":
		w, ok := workflow.Find(o.workflows(f), name)
		if !ok {
			return "", errGone
		}
		if w.Guidance == nil {
			return "", nil
		}
		return *w.Guidance, nil
	}
	return "", errGone
}

// writeTo puts text in a place.
func (o *Office) writeTo(f *Floor, p protocol.LearnProposal, text, by string) error {
	switch p.Target {
	case "rules":
		dir := filepath.Join(custom.Dir(o.scopeDir(f, p.Scope)), "rules")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, learn.RulesFile), []byte(text), 0o600)
	case "agents-md":
		return os.WriteFile(filepath.Join(f.dir, "AGENTS.md"), []byte(text), 0o644)
	case "skill":
		sk, ok := o.skillsOf(f, string(p.Scope))
		if !ok {
			return errGone
		}
		n, err := sk.Propose(p.Name, text, by, p.Why)
		if err != nil {
			return err
		}
		return sk.Use(p.Name, n, "live")
	case "workflow":
		w, ok := workflow.Find(o.workflows(f), p.Name)
		if !ok {
			return errGone
		}
		g := strings.TrimSpace(text)
		w.Guidance = &g
		w.Source = nil
		return workflow.Save(o.scopeDir(f, p.Scope), w)
	}
	return errGone
}

// propose drafts a change from the lessons no proposal came from yet; asked says someone asked for
// it, so they hear when there's nothing to draft.
func (o *Office) propose(f *Floor, asked bool) {
	floorOnes, machineOnes := casesOf(f).Open(12), o.machineCases().Open(6)
	fresh := proposalsOf(f).Fresh(append(append([]protocol.LearnCase{}, floorOnes...), machineOnes...))
	if len(fresh) == 0 {
		if asked {
			o.learnToast(f, "Every lesson here already has a drafted change.", "info")
		}
		return
	}
	if len(fresh) > 8 {
		fresh = fresh[:8]
	}
	everywhere := false
	for _, k := range fresh {
		for _, m := range machineOnes {
			everywhere = everywhere || m.Id == k.Id
		}
	}
	o.proposeFrom(f, fresh, everywhere, draftFor{asked: asked})
}

// draftFor is who a draft is for: someone who asked for one in Settings (asked), what they told
// Learning there (said), or the session whose chat the lesson came from.
type draftFor struct {
	asked   bool
	said    string
	session string
}

// placeLabel names a place for a person.
func placeLabel(target string, scope protocol.WorkflowScope, name string) string {
	whose := "this project"
	if scope == "machine" {
		whose = "every project"
	}
	switch target {
	case "rules":
		return "the rules for " + whose
	case "agents-md":
		return "the project's AGENTS.md"
	}
	return "the " + target + " " + name + " (" + whose + ")"
}

// proposeFrom drafts one change from fresh's lessons, telling who it's for how it went.
func (o *Office) proposeFrom(f *Floor, fresh []protocol.LearnCase, everywhere bool, to draftFor) {
	tell := func(text string, proposal *string) {
		if to.said != "" {
			o.learnSays(f, text, proposal)
		} else if to.asked {
			o.learnToast(f, text, "info")
		}
	}
	if !o.claimLearning(f, "Drafting a change from what was learned") {
		tell("The office is still busy with this project's learning. Try again in a minute.", nil)
		return
	}
	defer func() {
		learnBusy.Delete(f.id)
		o.learnChanged(f)
	}()
	o.learnChanged(f)
	ctx, ask := context.Background(), askerOf(o)
	place, why, ok, err := learn.Pick(ctx, ask, fresh, o.places(f, everywhere))
	if err != nil || !ok {
		tell("Kept it as a lesson every new session reads. Nothing in the rules, skills or workflows needs to change for it.", nil)
		return
	}
	before, err := o.textOf(f, place.Target, place.Scope, place.Name)
	if err != nil {
		return
	}
	after, note, changed, err := learn.Draft(ctx, ask, place, before, fresh)
	if err != nil || !changed {
		tell("Kept it as a lesson every new session reads. "+place.Name+" already says what it needs.", nil)
		return
	}
	p := protocol.LearnProposal{Target: place.Target, Scope: place.Scope, Name: place.Name, Why: why, Before: before, After: after}
	if note != "" {
		p.Why = note
	}
	for _, k := range fresh {
		p.Lessons = append(p.Lessons, k.Lesson)
		p.Cases = append(p.Cases, k.Id)
	}
	where := placeLabel(place.Target, place.Scope, place.Name)
	now := float64(time.Now().UnixMilli())
	if to.session != "" {
		s := to.session
		p.Session = &s
		p.Talk = []protocol.LearnTalk{{From: "learning", At: now, Text: "From what you said, I'd change " + where + ": " + p.Why + " Apply it, or tell me what to change."}}
	}
	p, err = proposalsOf(f).Add(p)
	if err != nil {
		return
	}
	if to.said != "" {
		tell("I'd change "+where+": "+p.Why+" It's below: Apply it, or tell me what to change.", &p.Id)
		return
	}
	if to.session == "" {
		o.learnToast(f, "Drafted a change to "+place.Name+" from what was learned. See it in Settings › Learning.", "info")
	}
}

// claimLearning waits (up to two minutes) until nothing else works on f's learning, and marks it
// busy with what; false when it stayed busy.
func (o *Office) claimLearning(f *Floor, what string) bool {
	for range 240 {
		if _, busy := learnBusy.LoadOrStore(f.id, what); !busy {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func proposalMsg(o *Office, c *Client, msg Msg) {
	f := o.floorOf(c)
	if f == nil || f.id != msg["floor"] {
		o.warn(c, "Choose the current project floor first.")
		return
	}
	fail := func(why string) { o.sendTo(c, protocol.LearnErrorMsg{T: "learn.error", Floor: f.id, Error: why}) }
	if !c.admin {
		fail("Only admins can change what the office has learned.")
		return
	}
	if msg["t"] == "learn.propose" {
		go o.propose(f, true)
		return
	}
	id, _ := msg["id"].(string)
	p, ok := proposalsOf(f).Get(id)
	if !ok {
		fail("That change isn't kept any more.")
		return
	}
	by := c.peer.Name
	go func() {
		defer o.learnChanged(f)
		status := "dismissed"
		switch msg["t"] {
		case "learn.apply", "learn.undo":
			from, to := p.Before, p.After
			status = "applied"
			if msg["t"] == "learn.undo" {
				from, to, status = p.After, p.Before, "undone"
			}
			now, err := o.textOf(f, p.Target, p.Scope, p.Name)
			if err != nil {
				o.learnToast(f, "Couldn't change "+p.Name+": "+err.Error(), "warn")
				return
			}
			if strings.TrimSpace(now) != strings.TrimSpace(from) {
				o.learnToast(f, p.Name+" has changed since, so this was left alone. Set it aside and draft again.", "warn")
				return
			}
			if err := o.writeTo(f, p, to, by); err != nil {
				o.learnToast(f, "Couldn't change "+p.Name+": "+err.Error(), "warn")
				return
			}
		}
		proposalsOf(f).Update(p.Id, func(x *protocol.LearnProposal) { x.Status = status })
	}()
}
