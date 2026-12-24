package httpapi

import "math"

type Status string

const (
	StatusActive   Status = "active"
	StatusAll      Status = "all"
	StatusArchived Status = "archived"
)

type Direction string

const (
	Ascending  Direction = "asc"
	Descending Direction = "desc"
)

type Paging struct {
	Page     int `query:"page" default:"1" minimum:"1"`
	PageSize int `query:"page_size" default:"20" minimum:"1" maximum:"100"`
}

type StatusFilter struct {
	Status Status `query:"status" default:"active" enum:"active,all,archived"`
}

type SortDirection struct {
	Direction Direction `query:"direction" default:"asc" enum:"asc,desc"`
}

func (p Paging) Limit() int {
	return p.PageSize
}

func (p Paging) Offset() int {
	previous := p.Page - 1
	if previous > math.MaxInt/p.PageSize {
		return math.MaxInt
	}
	return previous * p.PageSize
}
