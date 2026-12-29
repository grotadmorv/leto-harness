package openrouter

import (
	"bufio"
	"io"
	"iter"
	"strings"
)

// maxLine bounds one SSE line. bufio.Scanner stops at 64 KiB by default, which
// a single large chunk can exceed.
const maxLine = 1 << 20

// sseData yields the data of each server-sent event in r.
//
// An event is one or more "data:" lines ended by a blank line. Lines starting
// with ":" are keep-alive comments.
func sseData(r io.Reader) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, maxLine)

		var data []string
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				if len(data) > 0 && !yield(strings.Join(data, "\n"), nil) {
					return
				}
				data = nil
				continue
			}
			if v, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, strings.TrimPrefix(v, " "))
			}
			// Comments and the other fields (event, id, retry) are not needed.
		}
		if err := sc.Err(); err != nil {
			yield("", err)
			return
		}
		// Be lenient about a last event without its blank line.
		if len(data) > 0 {
			yield(strings.Join(data, "\n"), nil)
		}
	}
}
