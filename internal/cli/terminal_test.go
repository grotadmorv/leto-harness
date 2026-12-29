package cli

import (
	"os"
	"testing"
)

func TestIsTerminal(t *testing.T) {
	for name, want := range map[string]bool{os.DevNull: false, "terminal.go": false, "/dev/ptmx": true} {
		f, err := os.Open(name)
		if err != nil {
			t.Logf("%s: %v", name, err)
			continue
		}
		defer f.Close()
		if got := IsTerminal(f); got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}
