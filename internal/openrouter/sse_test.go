package openrouter

import (
	"bufio"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestSSEData(t *testing.T) {
	in := ": OPENROUTER PROCESSING\n\n" + // comment
		"data: one\n\n" +
		"event: x\r\ndata: two\r\ndata: three\r\n\r\n" + // CRLF, several data lines
		"data:[DONE]" // no space, no trailing blank line
	var got []string
	for data, err := range sseData(strings.NewReader(in)) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, data)
	}
	if want := []string{"one", "two\nthree", "[DONE]"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSSEDataLineLimit(t *testing.T) {
	read := func(n int) (size int, last error) {
		for data, err := range sseData(strings.NewReader("data: " + strings.Repeat("a", n) + "\n\n")) {
			size, last = len(data), err
		}
		return size, last
	}
	if n, err := read(100 << 10); err != nil || n != 100<<10 {
		t.Errorf("100 KiB line: got %d bytes, %v", n, err)
	}
	if _, err := read(maxLine); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("oversized line: got %v, want ErrTooLong", err)
	}
}
