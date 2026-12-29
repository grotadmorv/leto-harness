package tool

import (
	"testing"

	"github.com/grotadmorv/leto-harness/internal/memory"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

func TestMemoryShowsTheWholeEntryBeforeRemoving(t *testing.T) {
	m := Memory{memory.Open(t.TempDir(), "/work/app")}
	if _, err := run(t, m, map[string]string{"action": "add", "scope": "project", "text": "port 9000 is forbidden"}); err != nil {
		t.Fatal(err)
	}
	op, err := m.Plan(`{"action":"remove","scope":"project","text":"9000"}`)
	if want := (policy.Request{Action: policy.Remember, Resource: "project: remove port 9000 is forbidden"}); err != nil || op.Access != want {
		t.Errorf("got %+v, %v", op.Access, err)
	}
	if got, _ := m.Store.Text(); got == "" {
		t.Error("planning already changed the memory")
	}
}
