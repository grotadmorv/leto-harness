package billing

import "testing"

func TestNet(t *testing.T) {
	i := Invoice{Customer: "Ada", Lines: []Line{{"box", 2, 1000}, {"tape", 1, 500}}}
	if got := i.Net(); got != 2500 {
		t.Errorf("net = %d, want 2500", got)
	}
}

func TestTotal(t *testing.T) {
	for net, want := range map[int]int{0: 0, 1000: 1055, 2000: 2110, 10000: 10550} {
		i := Invoice{Lines: []Line{{"box", 1, net}}}
		if got := i.Total(); got != want {
			t.Errorf("total of %d = %d, want %d", net, got, want)
		}
	}
}

func TestEmptyInvoice(t *testing.T) {
	if got := (Invoice{}).Total(); got != 0 {
		t.Errorf("total = %d, want 0", got)
	}
}
