package httpapi

type Status string

const (
	StatusActive   Status = "active"
	StatusAll      Status = "all"
	StatusArchived Status = "archived"
)

type Direction string

const (
	DirectionAscending  Direction = "asc"
	DirectionDescending Direction = "desc"
)

type StatusInput struct {
	Status Status `query:"status" default:"active" enum:"active,all,archived"`
}

type DirectionInput struct {
	Direction Direction `query:"direction" default:"asc" enum:"asc,desc"`
}
