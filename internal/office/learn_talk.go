package office

// Talking to Learning (docs/learning.md): instead of writing lessons down line by line, a person
// tells Learning in their own words what to improve, in Settings › Learning or on a drafted change
// in a session's chat. Something new is kept as a lesson and drafted into a change at once; a word
// on a drafted change redrafts it the way they asked, or moves it to the place they name.

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/kritnambutt/hive-deck/internal/learn"
	"github.com/kritnambutt/hive-deck/internal/protocol"
)

// MaxTalk is how many lines of talk to Learning a floor keeps (in memory, for Settings).
const MaxTalk = 30

func init() {
	handle(map[string]handler{"learn.talk": talkMsg})
}

type talkLog struct {
	mu  sync.Mutex
	all []protocol.LearnTalk
}

func (t *talkLog) add(l protocol.LearnTalk) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.all = append(t.all, l)
	if len(t.all) > MaxTalk {
		t.all = t.all[len(t.all)-MaxTalk:]
	}
}

func (t *talkLog) lines() []protocol.LearnTalk {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]protocol.LearnTalk{}, t.all...)
}

// floorTalk is a floor's data folder → *talkLog.
var floorTalk sync.Map

func talkOf(f *Floor) *talkLog {
	t, _ := floorTalk.LoadOrStore(f.def.dataDir(), &talkLog{})
	return t.(*talkLog)
}

// learnSays is Learning's answer in Settings' talk, about a drafted change if proposal is one.
func (o *Office) learnSays(f *Floor, text string, proposal *string) {
	talkOf(f).add(protocol.LearnTalk{From: "learning", Text: text, At: float64(time.Now().UnixMilli()), Proposal: proposal})
	o.learnChanged(f)
}

func talkMsg(o *Office, c *Client, msg Msg) {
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
	text, _ := msg["text"].(string)
	text = strings.TrimSpace(text)
	if text == "" || len(text) > learn.MaxReport {
		fail("Say it in a few lines.")
		return
	}
	now := float64(time.Now().UnixMilli())
	if id, _ := msg["id"].(string); id != "" {
		p, ok := proposalsOf(f).Get(id)
		if !ok || p.Status != "open" {
			fail("That change isn't waiting any more.")
			return
		}
		proposalsOf(f).Update(id, func(x *protocol.LearnProposal) {
			x.Talk = append(x.Talk, protocol.LearnTalk{From: "you", Text: text, At: now})
		})
		o.learnChangedLocked(f)
		go o.steer(f, id, text)
		return
	}
	talkOf(f).add(protocol.LearnTalk{From: "you", Text: text, At: now})
	k, err := casesOf(f).Add(protocol.LearnCase{Kind: "note", By: c.peer.Name, Report: text, Lesson: learn.Cut(text, 300)})
	if err != nil {
		fail(err.Error())
		return
	}
	o.learnChangedLocked(f)
	go o.proposeFrom(f, []protocol.LearnCase{k}, false, draftFor{said: text})
}

// steer redrafts the open proposal id the way said asks.
func (o *Office) steer(f *Floor, id, said string) {
	answer := func(text string, change func(*protocol.LearnProposal)) {
		proposalsOf(f).Update(id, func(x *protocol.LearnProposal) {
			if change != nil {
				change(x)
			}
			x.Talk = append(x.Talk, protocol.LearnTalk{From: "learning", Text: text, At: float64(time.Now().UnixMilli())})
		})
	}
	if !o.claimLearning(f, "Changing the draft the way you asked") {
		answer("The office is still busy with this project's learning. Say it again in a minute.", nil)
		o.learnChanged(f)
		return
	}
	defer func() {
		learnBusy.Delete(f.id)
		o.learnChanged(f)
	}()
	o.learnChanged(f)
	p, ok := proposalsOf(f).Get(id)
	if !ok {
		return
	}
	places := o.places(f, p.Scope == "machine")
	at := -1
	for i, x := range places {
		if x.Target == p.Target && x.Scope == p.Scope && x.Name == p.Name {
			at = i
		}
	}
	if at < 0 {
		places = append(places, learn.Place{Target: p.Target, Scope: p.Scope, Name: p.Name})
		at = len(places) - 1
	}
	ctx, ask := context.Background(), askerOf(o)
	choice, text, note, changed, err := learn.Steer(ctx, ask, places, at, p.Before, p.After, said)
	if err != nil {
		answer("I couldn't change it: "+err.Error(), nil)
		return
	}
	if !changed {
		answer(orSay(note, "That needs no change to the draft."), nil)
		return
	}
	if choice == at {
		answer(orSay(note, "Changed the draft."), func(x *protocol.LearnProposal) { x.After = text })
		return
	}
	// Somewhere else: draft it there from the lessons and what was said.
	place := places[choice]
	before, err := o.textOf(f, place.Target, place.Scope, place.Name)
	if err != nil {
		answer("I couldn't read "+place.Name+": "+err.Error(), nil)
		return
	}
	cases := []protocol.LearnCase{{Lesson: said}}
	for _, l := range p.Lessons {
		cases = append(cases, protocol.LearnCase{Lesson: l})
	}
	after, why, changed, err := learn.Draft(ctx, ask, place, before, cases)
	if err != nil || !changed {
		answer("I looked at "+placeLabel(place.Target, place.Scope, place.Name)+", but it already says what it needs, so the draft stays where it was.", nil)
		return
	}
	answer("Moved it to "+placeLabel(place.Target, place.Scope, place.Name)+". "+orSay(why, note), func(x *protocol.LearnProposal) {
		x.Target, x.Scope, x.Name, x.Before, x.After = place.Target, place.Scope, place.Name, before, after
		if why != "" {
			x.Why = why
		}
	})
}

func orSay(s, otherwise string) string {
	if strings.TrimSpace(s) == "" {
		return otherwise
	}
	return s
}
