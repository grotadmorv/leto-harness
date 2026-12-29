package billing

const reduced = 55

func withTax(cents int) int {
	return cents + cents*reduced/1000
}
