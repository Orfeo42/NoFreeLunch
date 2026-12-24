package httpapi

import "math"

type Paging struct {
	Page     int `query:"page" default:"1" minimum:"1"`
	PageSize int `query:"page_size" default:"20" minimum:"1" maximum:"100"`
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
