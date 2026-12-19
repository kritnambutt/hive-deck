package office

// The harness chat's own asks of a session: answering the question it's waiting on, and changing
// its model or effort while it's going (internal/workers/chat.go).

func init() {
	handle(map[string]handler{
		"worker.answer":    chatAnswer,
		"worker.configure": chatConfigure,
	})
}

func chatAnswer(o *Office, c *Client, msg Msg) {
	f, info, ok := o.workerOf(msg["workerId"])
	if !ok {
		o.warn(c, "No such worker")
		return
	}
	o.warn(c, f.workers.Answer(info.Id, str(msg["answer"], 20000), c.peer.Name))
}

func chatConfigure(o *Office, c *Client, msg Msg) {
	f, info, ok := o.workerOf(msg["workerId"])
	if !ok {
		o.warn(c, "No such worker")
		return
	}
	text := func(key string) *string {
		v, ok := msg[key].(string)
		if !ok {
			return nil
		}
		v = str(v, 256)
		return &v
	}
	o.warn(c, f.workers.Configure(info.Id, text("model"), text("effort")))
}
