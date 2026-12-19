package convo

// What a few tools' calls carry that the chat shows as more than a line: the questions an agent
// asks the person (Claude Code's AskUserQuestion), and the to-do list it keeps (Claude Code's
// TodoWrite, Codex's update_plan), which the chat shows as the stages it's working through.

import (
	"encoding/json"
	"strings"
)

// Question is one question an agent asked, with the answers it offered.
type Question struct {
	Question string   `json:"question"`
	Header   string   `json:"header,omitempty"`
	Options  []Option `json:"options,omitempty"`
	Multi    bool     `json:"multi,omitempty"`
}

// Option is one answer to a Question.
type Option struct {
	Label string `json:"label"`
	About string `json:"about,omitempty"`
}

// Todo is one item of the list an agent keeps of what it's doing.
type Todo struct {
	Text string `json:"text"`
	// State is pending, in_progress or completed.
	State string `json:"state"`
}

// askTools are the tools by which an agent asks the person something and waits for the answer.
var askTools = map[string]bool{"AskUserQuestion": true}

// todoTools are the tools by which an agent writes down its list of what to do.
var todoTools = map[string]bool{"TodoWrite": true, "update_plan": true}

// withExtras puts the questions or to-dos a step's call carries on it.
func withExtras(m Message, args json.RawMessage) Message {
	switch {
	case askTools[m.Tool]:
		m.Ask = questions(args)
	case todoTools[m.Tool]:
		m.Todos = todos(args)
	}
	return m
}

// questions are AskUserQuestion's: {"questions":[{"question","header","options":[{"label","description"}],"multiSelect"}]}.
func questions(args json.RawMessage) []Question {
	var in struct {
		Questions []struct {
			Question    string `json:"question"`
			Header      string `json:"header"`
			MultiSelect bool   `json:"multiSelect"`
			Options     []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		} `json:"questions"`
	}
	if json.Unmarshal(args, &in) != nil {
		return nil
	}
	var out []Question
	for _, q := range in.Questions {
		if strings.TrimSpace(q.Question) == "" {
			continue
		}
		x := Question{Question: cut(q.Question, 2000), Header: cut(q.Header, 120), Multi: q.MultiSelect}
		for _, o := range q.Options {
			if strings.TrimSpace(o.Label) != "" {
				x.Options = append(x.Options, Option{Label: cut(o.Label, 300), About: cut(o.Description, 1000)})
			}
		}
		out = append(out, x)
	}
	return out
}

// todos are TodoWrite's ({"todos":[{"content","status"}]}) or update_plan's ({"plan":[{"step","status"}]},
// its arguments a JSON string).
func todos(args json.RawMessage) []Todo {
	var s string
	if json.Unmarshal(args, &s) == nil {
		args = json.RawMessage(s)
	}
	var in struct {
		Todos []struct {
			Content string `json:"content"`
			Status  string `json:"status"`
		} `json:"todos"`
		Plan []struct {
			Step   string `json:"step"`
			Status string `json:"status"`
		} `json:"plan"`
	}
	if json.Unmarshal(args, &in) != nil {
		return nil
	}
	out := []Todo{}
	for _, t := range in.Todos {
		out = append(out, Todo{Text: cut(t.Content, 300), State: t.Status})
	}
	for _, t := range in.Plan {
		out = append(out, Todo{Text: cut(t.Step, 300), State: t.Status})
	}
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}
