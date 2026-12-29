package sandbox

import (
	"fmt"
	"strings"
)

const (
	keepHead  = 4 << 10
	keepTail  = 4 << 10
	maxOutput = 1 << 20
)

type output struct {
	head, tail []byte
	total      int
}

func (o *output) add(p []byte) {
	o.total += len(p)
	if room := keepHead - len(o.head); room > 0 {
		n := min(room, len(p))
		o.head = append(o.head, p[:n]...)
		p = p[n:]
	}
	o.tail = append(o.tail, p...)
	if extra := len(o.tail) - keepTail; extra > 0 {
		o.tail = append(o.tail[:0], o.tail[extra:]...)
	}
}

func (o *output) String() string {
	middle := ""
	if cut := o.total - len(o.head) - len(o.tail); cut > 0 {
		middle = fmt.Sprintf("\n[%d bytes cut]\n", cut)
	}
	return strings.ToValidUTF8(string(o.head)+middle+string(o.tail), "?")
}
