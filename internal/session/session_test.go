package session

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/message"
)

var first = []message.Message{
	message.NewText(message.System, "rules"),
	message.NewText(message.User, "read a"),
	{Role: message.Assistant, Parts: []message.Part{message.Text{Text: "ok"}, message.ToolCall{ID: "1", Name: "read_file", Args: `{"path":"a"}`}}},
	{Role: message.Tool, Parts: []message.Part{message.ToolResult{CallID: "1", Outcome: message.Denied, Content: "no\n"}}},
	message.NewText(message.Assistant, "refused"),
}

func save(t *testing.T, dir string) (*Session, []message.Message) {
	t.Helper()
	s := New(dir, "/project")
	second := append(first[:len(first):len(first)], message.NewText(message.User, "again"), message.NewText(message.Assistant, "done"))
	if err := errors.Join(s.Append(first), s.Append(second), s.Append(second)); err != nil {
		t.Fatal(err)
	}
	return s, second
}

func resume(t *testing.T, dir string, want []message.Message) *Session {
	t.Helper()
	s, got, err := Latest(dir, "/project")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	return s
}

func TestResume(t *testing.T) {
	dir := t.TempDir()
	s, history := save(t, dir)
	if _, _, err := Latest(dir, "/project"); err == nil {
		t.Error("a conversation was opened twice")
	}
	s.Close()
	if _, _, err := Latest(dir, "/other"); !errors.Is(err, ErrNone) {
		t.Errorf("another project: %v", err)
	}
	again := resume(t, dir, history)
	if again.ID != s.ID {
		t.Errorf("id = %s, want %s", again.ID, s.ID)
	}
	short := []message.Message{first[0], message.NewText(message.User, "summary"), message.NewText(message.Assistant, "done")}
	longer := append(short[:3:3], message.NewText(message.User, "next"), message.NewText(message.Assistant, "yes"))
	if err := errors.Join(again.Compact(short), again.Append(longer), again.Close()); err != nil {
		t.Fatal(err)
	}
	resume(t, dir, longer).Close()
}

func TestTornLastLineIsDropped(t *testing.T) {
	dir := t.TempDir()
	s, history := save(t, dir)
	name := s.file.Name()
	if _, err := s.file.WriteString(`{"kind":"turn","messages":[{"ro`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	again := resume(t, dir, history)
	more := append(history[:len(history):len(history)], message.NewText(message.User, "x"), message.NewText(message.Assistant, "y"))
	if err := errors.Join(again.Append(more), again.Close()); err != nil {
		t.Fatal(err)
	}
	resume(t, dir, more).Close()
	if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
}

func TestDamagedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	s, _ := save(t, dir)
	name := s.file.Name()
	s.Close()
	for _, content := range []string{"", "{}\n", "not json\n"} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Latest(dir, "/project"); err == nil {
			t.Errorf("%q: accepted", content)
		}
	}
}

func TestNothingIsCreatedBeforeTheFirstTurn(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir, "/project").Close(); err != nil {
		t.Fatal(err)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 0 {
		t.Errorf("created %v", files)
	}
}
