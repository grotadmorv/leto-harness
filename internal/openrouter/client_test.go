package openrouter

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

func stream(t *testing.T, ctx context.Context, h http.HandlerFunc, emit func(string)) (agent.Completion, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	req := agent.Request{Model: "a/b", Messages: []message.Message{message.NewText(message.User, "hi")}}
	return New(srv.URL, "secret").Stream(ctx, req, func(e agent.Event) {
		emit(e.(agent.TextDelta).Text)
	})
}

func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

func TestStream(t *testing.T) {
	const body = ": OPENROUTER PROCESSING\n\n" +
		`data: {"choices":[{"delta":{"content":"Hel"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}` + "\n\n" +
		`data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":5,"cache_write_tokens":1}}}` + "\n\n" +
		"data: [DONE]\n\n"

	var deltas []string
	got, err := stream(t, t.Context(), func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "Bearer secret" {
			t.Errorf("Authorization = %q", a)
		}
		io.WriteString(w, body)
	}, func(s string) { deltas = append(deltas, s) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(deltas, []string{"Hel", "lo"}) {
		t.Errorf("deltas = %q", deltas)
	}
	if got.Message.Text() != "Hello" || got.Message.Role != message.Assistant || got.Finish != agent.FinishStop {
		t.Errorf("completion = %+v", got)
	}
	if want := (agent.Usage{Input: 9, Output: 2, Cached: 5, CacheWrite: 1}); got.Usage != want {
		t.Errorf("usage = %+v, want %+v", got.Usage, want)
	}
}

func TestStreamToolCalls(t *testing.T) {
	recorded, err := os.ReadFile("testdata/tool_calls.sse")
	if err != nil {
		t.Fatal(err)
	}
	got, err := stream(t, t.Context(), reply(200, string(recorded)), func(s string) { t.Errorf("unexpected delta %q", s) })
	if err != nil {
		t.Fatal(err)
	}
	want := []message.ToolCall{
		{ID: "gCt46tRve", Name: "read_file", Args: `{"path": "a.txt"}`},
		{ID: "nyA1LjbpR", Name: "read_file", Args: `{"path": "b.txt"}`},
	}
	if calls := got.Message.ToolCalls(); !slices.Equal(calls, want) {
		t.Errorf("calls = %+v, want %+v", calls, want)
	}
	if got.Finish != agent.FinishTools || got.Usage.Total() != 101 || got.Usage.Cost != 0.0000255 {
		t.Errorf("completion = %+v", got)
	}
}

func TestStreamErrors(t *testing.T) {
	const partial = `data: {"choices":[{"delta":{"content":"Hel"}}]}` + "\n\n"
	for name, c := range map[string]struct {
		status int
		body   string
		want   agent.ErrorKind
	}{
		"before stream": {401, `{"error":{"code":401,"message":"no key"}}`, agent.ErrAuth},
		"not json":      {502, `<html>bad gateway</html>`, agent.ErrUnavailable},
		"mid-stream":    {200, partial + `data: {"error":{"code":429,"message":"slow down"},"choices":[{"delta":{"content":""},"finish_reason":"error"}]}` + "\n\n", agent.ErrRateLimited},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := stream(t, t.Context(), reply(c.status, c.body), func(string) {})
			var me *agent.ModelError
			if !errors.As(err, &me) || me.Kind != c.want {
				t.Fatalf("got %v, want kind %q", err, c.want)
			}
			if got.Message.Parts != nil {
				t.Errorf("partial message returned: %+v", got)
			}
		})
	}

	t.Run("truncated", func(t *testing.T) {
		_, err := stream(t, t.Context(), reply(200, partial), func(string) {})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("got %v, want ErrUnexpectedEOF", err)
		}
	})
}

func TestStreamCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	disconnected := make(chan struct{})
	_, err := stream(t, ctx, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"x"}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(disconnected)
	}, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	select {
	case <-disconnected:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection stayed open")
	}
}
