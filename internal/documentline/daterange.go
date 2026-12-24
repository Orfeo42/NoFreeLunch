package documentline

const (
	beforeEveryDocument = "1999-12-31"
	afterEveryDocument  = "9999-12-31"
)

func DateRange(from, to string) (string, string) {
	first, last := beforeEveryDocument, afterEveryDocument
	if from != "" {
		first = max(from, beforeEveryDocument)
	}
	if to != "" {
		last = max(to, beforeEveryDocument)
	}
	return first, last
}
