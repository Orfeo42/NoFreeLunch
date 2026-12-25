package invoice

import "strconv"

type Number struct {
	Year   int    `db:"year"`
	Number int64  `db:"number"`
	Mark   string `db:"number_mark"`
}

func (n Number) String() string {
	shown := strconv.FormatInt(n.Number, 10)
	if n.Mark != "" {
		shown += "/" + n.Mark
	}
	return shown + "/" + strconv.Itoa(n.Year)
}
