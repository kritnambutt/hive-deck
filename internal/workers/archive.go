package workers

// Naming a session and putting it away: what the harness's session menu does besides sending it
// home (Kill).

import "strings"

// labelMax is the longest name a session can be given.
const labelMax = 120

// Rename gives a worker a name of its own, shown in place of its task's name; an empty one drops it.
// False when there's no such worker.
func (m *Manager) Rename(id, label string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.workers[id]
	if w == nil {
		return false
	}
	label = truncate(strings.Join(strings.Fields(label), " "), labelMax)
	if label == deref(w.info.Label) {
		return true
	}
	if label == "" {
		w.info.Label = nil
	} else {
		w.info.Label = &label
	}
	m.update(w)
	m.persist()
	return true
}

// Archive puts a worker away from the session list, or brings it back. Put away, its program is
// stopped and its session kept, so it sleeps at its desk until it's opened again (Resume, which
// brings it back too). False when there's no such worker.
func (m *Manager) Archive(id string, archived bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.workers[id]
	if w == nil {
		return false
	}
	if archived {
		yes := true
		w.info.Archived = &yes
		m.putAway(w)
	} else {
		w.info.Archived = nil
	}
	m.update(w)
	m.persist()
	return true
}

// putAway ends a worker's program and leaves it asleep, its session kept for when it's woken; m.mu is
// held.
func (m *Manager) putAway(w *worker) {
	proc, session := w.proc, w.acp
	if proc == nil && session == nil {
		return
	}
	// Dropped first, so their exits stay quiet and don't start it again.
	w.proc, w.acp = nil, nil
	w.interrupted = false
	if proc != nil {
		proc.Kill()
		m.exited(w)
	}
	if session != nil {
		session.Close()
	}
	clockWork(&w.info, "exited")
	w.info.Status = "exited"
	m.write(w, "\r\n\x1b[2m[archived: open it to resume]\x1b[0m\r\n")
}
