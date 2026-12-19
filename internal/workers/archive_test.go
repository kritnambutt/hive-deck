package workers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenameAndArchive(t *testing.T) {
	e := setup(t)
	rec := &recorder{}
	m := e.open(t, rec)
	defer m.Shutdown(false)
	info, err := m.Spawn(Hire{DeskID: "desk-1", By: "ada", Prompt: "say hi", Kind: "agent"})
	if err != "" {
		t.Fatal(err)
	}
	id := info.Id
	waitFor(t, "its screen", func() bool { return strings.Contains(rec.screenText(id), "fake agent ready") })

	if m.Rename("nobody", "x") || m.Archive("nobody", true) {
		t.Fatal("no such worker")
	}
	m.Rename(id, "  Fix   the login \n page ")
	waitFor(t, "its name", func() bool { w, _ := rec.last(id); return deref(w.Label) == "Fix the login page" })

	m.Archive(id, true)
	waitFor(t, "archived and asleep", func() bool {
		w, _ := rec.last(id)
		return deref(w.Archived) && w.Status == "exited"
	})
	// Its program stays stopped: the exit it was put away with doesn't start it again.
	time.Sleep(300 * time.Millisecond)
	if w, _ := m.Get(id); w.Status != "exited" || !deref(w.Archived) {
		t.Fatalf("woke up: %s", w.Status)
	}
	m.mu.Lock()
	m.persist()
	m.mu.Unlock()
	raw, _ := os.ReadFile(filepath.Join(e.data, "workers.json"))
	var saved []map[string]any
	if json.Unmarshal(raw, &saved) != nil || saved[0]["label"] != "Fix the login page" || saved[0]["archived"] != true {
		t.Fatalf("saved %s", raw)
	}

	// Opening it wakes it, which brings it back on the list.
	if err := m.Resume(id, ""); err != "" {
		t.Fatal(err)
	}
	if w, _ := m.Get(id); w.Archived != nil {
		t.Fatal("still archived after waking")
	}
	m.Archive(id, true)
	m.Archive(id, false)
	if w, _ := m.Get(id); w.Archived != nil || w.Status != "exited" {
		t.Fatalf("unarchived %+v", w.Status)
	}
	m.Rename(id, "")
	if w, _ := m.Get(id); w.Label != nil {
		t.Fatal("label kept")
	}
}
