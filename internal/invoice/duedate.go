package invoice

import (
	"context"
	"errors"
	"time"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
)

type DueDateSource string

const (
	DueDateFromCustomer DueDateSource = "customer"
	DueDateFromDefault  DueDateSource = "default"
)

type ProposedDueDate struct {
	DueDate    string        `json:"due_date" format:"date"`
	Days       int           `json:"days"`
	EndOfMonth bool          `json:"end_of_month"`
	Source     DueDateSource `json:"source" enum:"customer,default"`
}

func (s *Service) ProposedDueDate(ctx context.Context, customerID int64, date string) (ProposedDueDate, error) {
	from, err := time.Parse(time.DateOnly, date)
	switch {
	case err != nil:
		return ProposedDueDate{}, apperr.NewValidation("invalid invoice date",
			[]apperr.FieldError{{Location: "query.date", Code: apperr.FieldInvalid}})
	case date < documentline.FirstDate || date > documentline.LastDate:
		return ProposedDueDate{}, apperr.NewValidation("invalid invoice date",
			[]apperr.FieldError{{Location: "query.date", Code: apperr.FieldOutOfRange}})
	}
	buyer, err := s.customers.Get(ctx, customerID)
	if err != nil {
		return ProposedDueDate{}, err
	}
	term, err := s.terms.Applied(ctx, buyer.PaymentTermID)
	if err != nil {
		return ProposedDueDate{}, err
	}
	proposed := ProposedDueDate{Days: term.Days, EndOfMonth: term.EndOfMonth, Source: DueDateFromCustomer}
	if buyer.PaymentTermID == nil {
		proposed.Source = DueDateFromDefault
	}
	proposed.DueDate = min(term.DueDate(from).Format(time.DateOnly), documentline.LastDate)
	return proposed, nil
}

func (s *Service) fillDueDate(ctx context.Context, draft Draft) (Draft, error) {
	if draft.DueDate != nil || draft.Kind == KindCreditNote {
		return draft, nil
	}
	proposed, err := s.ProposedDueDate(ctx, draft.CustomerID, draft.Date)
	if errors.Is(err, apperr.ErrValidation) || errors.Is(err, apperr.ErrNotFound) {
		return draft, nil
	}
	if err != nil {
		return Draft{}, err
	}
	draft.DueDate = &proposed.DueDate
	return draft, nil
}
