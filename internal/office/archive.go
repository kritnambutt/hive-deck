package office

// The harness's session menu: naming a session and archiving it (sending it home is 'worker.kill').

func init() {
	handle(map[string]handler{
		"worker.rename":  workerRename,
		"worker.archive": workerArchive,
	})
}

func workerRename(o *Office, c *Client, msg Msg) {
	f, info, ok := o.workerOf(msg["workerId"])
	if !ok {
		o.warn(c, "No such worker")
		return
	}
	label, _ := msg["label"].(string)
	f.workers.Rename(info.Id, label)
}

func workerArchive(o *Office, c *Client, msg Msg) {
	f, info, ok := o.workerOf(msg["workerId"])
	if !ok {
		o.warn(c, "No such worker")
		return
	}
	f.workers.Archive(info.Id, msg["archived"] == true)
}
