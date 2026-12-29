package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

func TestApprove(t *testing.T) {
	for in, want := range map[string]bool{
		"y\n": true, "YES\n": true, "n\n": false, "\n": false, "yep\n": false, "": false, "y": false,
	} {
		if got, _ := NewPrompter(strings.NewReader(in), io.Discard).Approve(t.Context(), agent.Approval{}); got != want {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestApproveRevealsHiddenCharacters(t *testing.T) {
	var out strings.Builder
	NewPrompter(strings.NewReader("n\n"), &out).Approve(t.Context(), agent.Approval{
		Tool:    "write_file",
		Access:  policy.Request{Action: policy.WriteFile, Resource: "a\u202eb"},
		Preview: "+ x\x1b[2K\n",
	})
	want := "\nwrite_file wants fs.write on a<U+202E>b\n+ x<U+001B>[2K\nAllow? [y/N] "
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestApproveStopsOnCancel(t *testing.T) {
	in, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ok, err := NewPrompter(in, io.Discard).Approve(ctx, agent.Approval{}); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, %v", ok, err)
	}
}
