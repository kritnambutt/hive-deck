package office

// Learning from chats, by itself (internal/learn/chat.go): each prompt a session's CLI takes is
// watched, and when it reads as a correction of what the session just did, the exchange is looked
// at in the background and a mistake becomes a case on the floor, without asking anyone. The
// floor's lessons then go into the rules of every new session on it.

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/kritnambutt/hive-deck/internal/convo"
	"github.com/kritnambutt/hive-deck/internal/custom"
	"github.com/kritnambutt/hive-deck/internal/events"
	"github.com/kritnambutt/hive-deck/internal/learn"
	"github.com/kritnambutt/hive-deck/internal/protocol"
)

// MaxSessionLessons is how many of a floor's lessons go into a new session's rules, and
// MaxEverywhereLessons how many of the ones that hold on every project.
const (
	MaxSessionLessons    = 8
	MaxEverywhereLessons = 6
)

// chatLearning is a worker's chat being looked at, so a quick second reply waits its turn.
var chatLearning sync.Map

// observeForLearning is told of each event a floor's workers log (with the workers' lock held), and
// hands a prompt to learnFromChat.
func (o *Office) observeForLearning(f *Floor) func(events.Event) {
	return func(e events.Event) {
		if e.Kind != events.Prompt || e.Agent != "" || strings.TrimSpace(e.Text) == "" {
			return
		}
		go o.learnFromChat(f, e.Worker, e.Text)
	}
}

// learnFromChat keeps the mistake that reply shows in worker's chat, if it shows one.
func (o *Office) learnFromChat(f *Floor, worker, reply string) {
	if f.workers == nil {
		return
	}
	info, ok := f.workers.Get(worker)
	if !ok || info.Kind != "agent" {
		return
	}
	if _, busy := chatLearning.LoadOrStore(worker, true); busy {
		return
	}
	defer chatLearning.Delete(worker)
	var chat convo.Chat
	if file, format := f.workers.Conversation(worker); file != "" {
		chat, _ = convo.Read(file, format)
	}
	if j := f.workers.Journal(); len(chat.Messages) == 0 && j != nil {
		chat = convo.FromLog(j.Tail(worker, 2000))
	}
	turn, ok := learn.TurnBefore(chat.Messages, reply)
	if !ok || !learn.MaybeMistake(turn) {
		return
	}
	l, ok, err := learn.FromChat(context.Background(), askerOf(o), turn)
	if err != nil || !ok || casesOf(f).Has(l.Lesson) || o.machineCases().Has(l.Lesson) {
		return
	}
	cases, where := casesOf(f), ""
	if l.Everywhere {
		cases, where = o.machineCases(), " (for every project)"
	}
	k, err := cases.Add(protocol.LearnCase{Kind: "chat", Goal: turn.Goal, By: info.Name, Report: turn.Report(), Lesson: l.Lesson, Session: &worker})
	if err != nil {
		return
	}
	o.learnChanged(f)
	o.learnToast(f, "Learned from "+info.Name+"'s chat"+where+": "+l.Lesson, "info")
	// Drafted at once from this lesson, so the chat it came from can show the change to apply there.
	o.proposeFrom(f, []protocol.LearnCase{k}, l.Everywhere, draftFor{session: worker})
}

// withLessons is a floor's customization with its lessons, and the ones that hold everywhere, added
// to the rules.
func (o *Office) withLessons(f *Floor, set custom.Set) custom.Set {
	lessons := casesOf(f).Lessons("", MaxSessionLessons)
	for _, l := range o.machineCases().Lessons("", MaxEverywhereLessons) {
		if !slices.Contains(lessons, l) {
			lessons = append(lessons, l)
		}
	}
	set.Rules = learn.RulesWith(set.Rules, lessons)
	return set
}
