package learn

// Learning from a chat, by itself: when the person's next message to a session reads as a
// correction ("that's not it", "it errors", "I said…") or as a standing wish ("from now on",
// "every time", "always show me a plan first"), the exchange before it is looked at by the small
// model. A mistake, a preference or know-how about the project becomes a case with a lesson, kept
// without asking, for this project or for every project. Lessons go into every new session (the
// office's rules), and the proposals (proposals.go) turn them into changes someone can look at.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/kritnambutt/hive-deck/internal/convo"
	"github.com/kritnambutt/hive-deck/internal/smallmodel"
)

// Turn is the exchange before a person's reply: what the session was first asked (Goal), what it
// was asked last (Asked), what it said back (Answer), which of its steps failed, and the reply.
type Turn struct {
	Goal, Asked, Answer string
	Failed              []string
	Reply               string
}

// MaxFailed is how many failed steps a Turn keeps.
const MaxFailed = 5

// TurnBefore is the exchange that reply answers, from a session's conversation: false when there is
// none (reply is the session's first prompt, or nothing was done since the last one).
func TurnBefore(msgs []convo.Message, reply string) (Turn, bool) {
	reply = strings.TrimSpace(escapes.ReplaceAllString(reply, ""))
	// The reply itself may be in the conversation already, with what happened after it.
	end := len(msgs)
	for end > 0 && (msgs[end-1].Role == convo.Note || msgs[end-1].Role == convo.You && same(msgs[end-1].Text, reply)) {
		end--
	}
	asked := -1
	for i := end - 1; i >= 0; i-- {
		if msgs[i].Role == convo.You {
			asked = i
			break
		}
	}
	if asked < 0 || asked == end-1 {
		// A first prompt can still say how things should always be done.
		if reply != "" && standing.MatchString(reply) && !slices.ContainsFunc(msgs[:end], func(m convo.Message) bool { return m.Role == convo.Agent }) {
			return Turn{Reply: Cut(reply, 1500)}, true
		}
		return Turn{}, false
	}
	t := Turn{Asked: Cut(oneLine(msgs[asked].Text), 800), Reply: Cut(reply, 1500)}
	for _, m := range msgs[:asked+1] {
		if m.Role == convo.You {
			t.Goal = Cut(oneLine(m.Text), 500)
			break
		}
	}
	for _, m := range msgs[asked+1 : end] {
		switch {
		case m.Role == convo.Agent && strings.TrimSpace(m.Text) != "":
			t.Answer = m.Text
		case m.Role == convo.Step && m.State == convo.Failed && len(t.Failed) < MaxFailed:
			t.Failed = append(t.Failed, Cut(oneLine(m.Tool+": "+m.Text), 200))
		}
	}
	t.Answer = Cut(strings.TrimSpace(t.Answer), 1500)
	return t, true
}

// escapes are terminal escape sequences a prompt can carry in, like a paste's \x1b[200~ … \x1b[201~.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func same(a, b string) bool {
	a, b = escapes.ReplaceAllString(a, ""), escapes.ReplaceAllString(b, "")
	a, b = oneLine(a), oneLine(b)
	if len(a) > 200 {
		a = a[:200]
	}
	if len(b) > 200 {
		b = b[:200]
	}
	return a != "" && a == b
}

// correction is what a reply says when the work before it went wrong, in Thai or English. It only
// decides whether the small model is asked: the model says whether it really was a mistake.
var correction = regexp.MustCompile(`(?i)ไม่ใช่|ไม่ได้|ไม่ตรง|ไม่ถูก|ไม่ควร|ไม่เอา|ไม่ชอบ|ไม่ทำงาน|ไม่ขึ้น|ไม่เห็น|ไม่ครบ|ผิด|พัง|เออเร่อ|เอเร่อ|บั๊ก|ยังไม่|ทำไม|บอกแล้ว|บอกไป|อีกแล้ว|ทำใหม่|แก้ใหม่|ย้อน|หาย|ค้าง|\berr(or)?s?\b|\bbug|\bwrong\b|\bnot what\b|\bisn'?t (right|what|working)|\bdoesn'?t work|\bdidn'?t work|\bnot working\b|\bbroke|\bstill\b|\bagain\b|\bshould(n'?t| not)\b|\binstead\b|\bi (said|asked|told)\b|\bfix\b|\bfail|\bcrash|\bundo\b|\brevert|\bmissing\b|\bnot right\b|\bugly\b`)

// standing is a reply that says how things should be done from now on, in Thai or English.
var standing = regexp.MustCompile(`(?i)ต่อไป|ทุกครั้ง|เสมอ|คราวหน้า|ครั้งหน้า|ห้าม|อย่าลืม|ควรจะ|ควร|ก่อนทำ|ทำก่อน|ให้ดูก่อน|โปรเจกต์นี้|\bfrom now on\b|\balways\b|\bnever\b|\bevery time\b|\bnext time\b|\bremember\b|\bi prefer\b|\bin this project\b|\bbefore you\b|\bfirst show\b`)

// MaybeMistake says whether a reply is worth asking about: a correction, or a standing wish.
func MaybeMistake(t Turn) bool {
	return correction.MatchString(t.Reply) || standing.MatchString(t.Reply)
}

// Report is the exchange as a case keeps it.
func (t Turn) Report() string {
	var b strings.Builder
	if t.Asked != "" {
		fmt.Fprintf(&b, "Asked: %s\n", t.Asked)
	}
	if t.Answer != "" {
		fmt.Fprintf(&b, "Agent said: %s\n", Cut(oneLine(t.Answer), 600))
	}
	for _, f := range t.Failed {
		fmt.Fprintf(&b, "Failed: %s\n", f)
	}
	fmt.Fprintf(&b, "Person replied: %s", Cut(oneLine(t.Reply), 600))
	return b.String()
}

const chatSchema = `{"type":"object","properties":{"kind":{"type":"string","enum":["none","mistake","preference","knowhow"]},"lesson":{"type":"string","maxLength":240},"scope":{"type":"string","enum":["project","everywhere"]}},"required":["kind","lesson","scope"],"additionalProperties":false}`

const chatSystem = `You read one exchange between a person and a coding agent: what the agent was asked, what it said back, which of its steps failed, and the person's next message (or only the person's message, when it opens a session).

Decide what, if anything, a future agent should remember from that message:
- mistake: the agent got something wrong or not the way the person wanted (an error or broken result, the wrong look, style or direction, something the person had already said, a rule ignored).
- preference: how the person wants work done from now on (for example: show a plan or a mock-up for approval before building, which tools or style to use, test before saying done).
- knowhow: a fact about the project the agent needed and should know next time (what the project is for, its kinds of work, its tooling, its steps).
- none: a one-off request, a next step, a question, or the person changing their own mind.

For anything but none, write the one lesson as one plain sentence, an instruction (what to do or check), general enough to apply next time, in the language the person wrote in. No names, no links, no secrets.
scope: everywhere when it is about how the person likes to work in general (it would hold on any project); project when it is about this project.`

// Learned is what a turn taught: Kind is mistake, preference or knowhow; Everywhere is true when
// it holds on every project, not only this one.
type Learned struct {
	Kind, Lesson string
	Everywhere   bool
}

// FromChat asks the small model what a turn taught; ok is false when it taught nothing to keep.
func FromChat(ctx context.Context, ask *smallmodel.Asker, t Turn) (l Learned, ok bool, err error) {
	var b strings.Builder
	if t.Asked != "" {
		fmt.Fprintf(&b, "The session's first task: %s\n\nAsked: %s\n\n", t.Goal, t.Asked)
	}
	if t.Answer != "" {
		fmt.Fprintf(&b, "The agent said:\n%s\n\n", t.Answer)
	}
	if len(t.Failed) > 0 {
		fmt.Fprintf(&b, "Steps that failed:\n- %s\n\n", strings.Join(t.Failed, "\n- "))
	}
	fmt.Fprintf(&b, "The person's message:\n%s", t.Reply)
	var out struct{ Kind, Lesson, Scope string }
	if err := ask.Ask(ctx, chatSystem, b.String(), chatSchema, &out); err != nil {
		return Learned{}, false, err
	}
	l = Learned{Kind: out.Kind, Lesson: Cut(oneLine(out.Lesson), MaxLesson), Everywhere: out.Scope == "everywhere"}
	return l, l.Lesson != "" && (l.Kind == "mistake" || l.Kind == "preference" || l.Kind == "knowhow"), nil
}

// Has says whether an open case already has this lesson.
func (c *Cases) Has(lesson string) bool {
	for _, k := range c.Open(MaxCases) {
		if strings.EqualFold(k.Lesson, lesson) {
			return true
		}
	}
	return false
}

// RulesWith is rules with the floor's newest lessons after them, for every new session on it.
func RulesWith(rules string, lessons []string) string {
	if len(lessons) == 0 {
		return rules
	}
	var b strings.Builder
	if rules != "" {
		b.WriteString(rules + "\n\n")
	}
	b.WriteString("Learned from earlier sessions (mistakes not to repeat, how the person wants work done, what this project needs):\n")
	for _, l := range lessons {
		b.WriteString("- " + l + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
