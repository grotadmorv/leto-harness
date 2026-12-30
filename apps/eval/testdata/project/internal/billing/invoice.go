package billing

type Line struct {
	Label    string
	Quantity int
	Price    int
}

type Invoice struct {
	Customer string
	Lines    []Line
}

func (i Invoice) Net() int {
	total := 0
	for _, l := range i.Lines {
		total += l.Quantity * l.Price
	}
	return total
}

func (i Invoice) Total() int {
	return withTax(i.Net())
}
