package cashreceipt

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

const (
	listPath   = "/cash-receipts"
	itemPath   = "/cash-receipts/{id}"
	cancelPath = "/cash-receipts/{id}/cancel"
)

type cashReceiptInput struct {
	Date       string                `json:"date" format:"date"`
	GrossCents amount.Money          `json:"gross_cents" minimum:"1" maximum:"99999999999"`
	VatRateID  *int64                `json:"vat_rate_id"`
	Method     invoice.PaymentMethod `json:"method"`
	Note       string                `json:"note" maxLength:"500"`
}

type cancelCashReceiptBody struct {
	Reason string `json:"reason" minLength:"1" maxLength:"500"`
}

type cashReceiptPage struct {
	Items      []CashReceipt `json:"items" nullable:"false"`
	Total      int64         `json:"total"`
	GrossCents amount.Money  `json:"gross_cents"`
}

type listInput struct {
	Search    string            `query:"search" maxLength:"100"`
	Status    Status            `query:"status" default:"all" enum:"active,all,cancelled"`
	From      string            `query:"from" format:"date"`
	To        string            `query:"to" format:"date"`
	Sort      Sort              `query:"sort" default:"date" enum:"date,gross"`
	Direction httpapi.Direction `query:"direction" default:"desc" enum:"asc,desc"`

	httpapi.Paging
}

type itemInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body cashReceiptInput
}

type cancelInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body cancelCashReceiptBody
}

type cashReceiptOutput struct {
	Body CashReceipt
}

type pageOutput struct {
	Body cashReceiptPage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-cash-receipts", Method: http.MethodGet, Path: listPath},
		func(ctx context.Context, input *listInput) (*pageOutput, error) {
			page, err := s.List(ctx, Filter{
				Search:    input.Search,
				Status:    input.Status,
				From:      input.From,
				To:        input.To,
				Sort:      input.Sort,
				Direction: input.Direction,
				Paging:    input.Paging,
			})
			if err != nil {
				return nil, err
			}
			return &pageOutput{Body: cashReceiptPage(page)}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-cash-receipt", Method: http.MethodPost, Path: listPath,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*cashReceiptOutput, error) {
		recorded, err := s.Record(ctx, Draft(input.Body))
		if err != nil {
			return nil, err
		}
		return &cashReceiptOutput{Body: recorded}, nil
	})
	httpapi.Register(api, huma.Operation{OperationID: "get-cash-receipt", Method: http.MethodGet, Path: itemPath},
		func(ctx context.Context, input *itemInput) (*cashReceiptOutput, error) {
			found, err := s.get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &cashReceiptOutput{Body: found}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "cancel-cash-receipt", Method: http.MethodPost, Path: cancelPath},
		func(ctx context.Context, input *cancelInput) (*cashReceiptOutput, error) {
			cancelled, err := s.Cancel(ctx, input.ID, input.Body.Reason)
			if err != nil {
				return nil, err
			}
			return &cashReceiptOutput{Body: cancelled}, nil
		})
}
