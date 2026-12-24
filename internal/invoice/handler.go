package invoice

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	listPath        = "/invoices"
	itemPath        = "/invoices/{id}"
	invoiceablePath = "/orders/{id}/invoiceable-lines"
	proposedDuePath = "/proposed-due-date"
	issuePath       = "/invoices/{id}/issue"
	cancelPath      = "/invoices/{id}/cancel"
	nextNumberPath  = "/next-invoice-number"
	shortagesPath   = "/invoices/{id}/stock-shortages"
	paymentsPath    = "/invoices/{id}/payments"
	reversalPath    = "/payments/{id}/reverse"
	balancePath     = "/customers/{id}/balance"
	remainingPath   = "/invoices/{id}/creditable"
	usesPath        = "/invoices/{id}/credit-uses"
	useReversalPath = "/credit-uses/{id}/reverse"
)

type invoiceLineInput struct {
	ID           *int64 `json:"id"`
	OrderLineID  *int64 `json:"order_line_id"`
	ProductID    *int64 `json:"product_id"`
	Description  string `json:"description" minLength:"1" maxLength:"500"`
	Quantity     string `json:"quantity" maxLength:"30"`
	Unit         string `json:"unit" maxLength:"20"`
	NetUnitPrice string `json:"net_unit_price" maxLength:"30"`
	VatRateID    int64  `json:"vat_rate_id" minimum:"1"`

	CreditedLineID *int64 `json:"credited_line_id"`
	Returned       bool   `json:"returned"`
}

type invoiceInput struct {
	OrderID    *int64             `json:"order_id"`
	CustomerID int64              `json:"customer_id" minimum:"1"`
	Date       string             `json:"date" format:"date"`
	DueDate    *string            `json:"due_date" format:"date"`
	Notes      string             `json:"notes" maxLength:"2000"`
	Lines      []invoiceLineInput `json:"lines" minItems:"1" maxItems:"200" nullable:"false"`
	Version    int64              `json:"version" minimum:"0"`

	Kind              Kind   `json:"kind" enum:"invoice,credit_note"`
	CreditedInvoiceID *int64 `json:"credited_invoice_id"`
}

type invoiceSummary Summary

type InvoicePage struct {
	Items      []invoiceSummary `json:"items" nullable:"false"`
	Total      int64            `json:"total"`
	GrossCents amount.Money     `json:"gross_cents"`
	OwedCents  amount.Money     `json:"owed_cents"`
}

type listInput struct {
	httpapi.Paging

	Search     string            `query:"search" maxLength:"100"`
	CustomerID int64             `query:"customer_id" minimum:"1"`
	OrderID    int64             `query:"order_id" minimum:"1"`
	Status     Status            `query:"status" default:"all" enum:"all,cancelled,draft,issued"`
	From       string            `query:"from" format:"date"`
	To         string            `query:"to" format:"date"`
	Sort       Sort              `query:"sort" default:"date" enum:"customer,date,due_date,gross,number"`
	Direction  httpapi.Direction `query:"direction" default:"desc" enum:"asc,desc"`

	Kind Kind `query:"kind" default:"all" enum:"all,invoice,credit_note"`

	PaymentStatus string `query:"payment_status" default:"all" enum:"all,overdue,owed,paid,partly_paid,unpaid,credit_left"`
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body invoiceInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body invoiceInput
}

type invoiceableInput struct {
	ID        int64 `path:"id" minimum:"1"`
	InvoiceID int64 `query:"invoice_id" minimum:"1"`
}

type invoiceableLineList struct {
	Items []InvoiceableLine `json:"items" nullable:"false"`
}

type invoiceableOutput struct {
	Body invoiceableLineList
}

type proposedDueInput struct {
	CustomerID int64  `query:"customer_id" required:"true" minimum:"1"`
	Date       string `query:"date" required:"true" format:"date"`
}

type proposedDueOutput struct {
	Body ProposedDueDate
}

type issueInvoiceBody struct {
	Number  int64 `json:"number" minimum:"1" maximum:"999999999"`
	Version int64 `json:"version" minimum:"1"`
}

type cancelInvoiceBody struct {
	Reason  string `json:"reason" minLength:"1" maxLength:"500"`
	Version int64  `json:"version" minimum:"1"`
}

type issueInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body issueInvoiceBody
}

type cancelInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body cancelInvoiceBody
}

type stockShortages struct {
	Items []StockShortage `json:"items" nullable:"false"`
}

type shortagesOutput struct {
	Body stockShortages
}

type paymentInput struct {
	Date        string        `json:"date" format:"date"`
	AmountCents amount.Money  `json:"amount_cents" minimum:"1"`
	Method      PaymentMethod `json:"method"`
	Note        string        `json:"note" maxLength:"500"`
}

type createPaymentInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body paymentInput
}

type creditUseInput struct {
	InvoiceID   *int64          `json:"invoice_id"`
	Date        string          `json:"date" format:"date"`
	AmountCents amount.Money    `json:"amount_cents" minimum:"1"`
	Method      *PaidBackMethod `json:"method"`
	Note        string          `json:"note" maxLength:"500"`
}

type createCreditUseInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body creditUseInput
}

type creditableOutput struct {
	Body Creditable
}

type balanceOutput struct {
	Body CustomerBalance
}

type nextNumberInput struct {
	Year int64 `query:"year" required:"true" minimum:"2000" maximum:"2100"`
}

type nextInvoiceNumber NextNumber

type nextNumberOutput struct {
	Body nextInvoiceNumber
}

func (Invoice) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	for _, name := range []string{"company", "customer", "credited_invoice", "totals"} {
		schema.Properties[name] = &huma.Schema{
			AnyOf: []*huma.Schema{{Ref: schema.Properties[name].Ref}, {Type: "null"}},
		}
	}
	return schema
}

func (CreditableLine) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Properties["proposal"] = &huma.Schema{
		AnyOf: []*huma.Schema{{Ref: schema.Properties["proposal"].Ref}, {Type: "null"}},
	}
	return schema
}

type invoiceOutput struct {
	Body Invoice
}

type pageOutput struct {
	Body InvoicePage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-invoices", Method: http.MethodGet, Path: listPath},
		func(ctx context.Context, input *listInput) (*pageOutput, error) {
			page, err := s.List(ctx, Filter{
				Search:     input.Search,
				CustomerID: input.CustomerID,
				OrderID:    input.OrderID,
				Status:     input.Status,
				From:       input.From,
				To:         input.To,
				Sort:       input.Sort,
				Direction:  input.Direction,
				Paging:     input.Paging,

				PaymentStatus: PaymentStatus(input.PaymentStatus),
				Kind:          input.Kind,
			})
			if err != nil {
				return nil, err
			}
			return &pageOutput{Body: ToInvoicePage(page)}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-invoice", Method: http.MethodPost, Path: listPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*invoiceOutput, error) {
		created, err := s.Create(ctx, toDraft(input.Body), input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &invoiceOutput{Body: created}, nil
	})
	s.registerRecord(api)
	s.registerProposals(api)
	s.registerIssuing(api)
	s.registerPayments(api)
	s.registerCredits(api)
}

func (s *Service) registerCredits(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-creditable", Method: http.MethodGet, Path: remainingPath},
		func(ctx context.Context, input *idInput) (*creditableOutput, error) {
			found, err := s.Creditable(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &creditableOutput{Body: found}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-credit-use", Method: http.MethodPost, Path: usesPath,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createCreditUseInput) (*invoiceOutput, error) {
		used, err := s.RecordCreditUse(ctx, input.ID, CreditUseDraft(input.Body))
		if err != nil {
			return nil, err
		}
		return &invoiceOutput{Body: used}, nil
	})
	httpapi.Register(api, huma.Operation{
		OperationID: "reverse-credit-use", Method: http.MethodPost, Path: useReversalPath,
	}, func(ctx context.Context, input *idInput) (*invoiceOutput, error) {
		reversed, err := s.ReverseCreditUse(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &invoiceOutput{Body: reversed}, nil
	})
}

func (s *Service) registerProposals(api huma.API) {
	httpapi.Register(api, huma.Operation{
		OperationID: "list-invoiceable-lines", Method: http.MethodGet, Path: invoiceablePath,
	}, func(ctx context.Context, input *invoiceableInput) (*invoiceableOutput, error) {
		lines, err := s.InvoiceableLines(ctx, input.ID, input.InvoiceID)
		if err != nil {
			return nil, err
		}
		return &invoiceableOutput{Body: invoiceableLineList{Items: lines}}, nil
	})
	httpapi.Register(api, huma.Operation{
		OperationID: "get-proposed-due-date", Method: http.MethodGet, Path: proposedDuePath,
	}, func(ctx context.Context, input *proposedDueInput) (*proposedDueOutput, error) {
		proposed, err := s.ProposedDueDate(ctx, input.CustomerID, input.Date)
		if err != nil {
			return nil, err
		}
		return &proposedDueOutput{Body: proposed}, nil
	})
}

func (s *Service) registerRecord(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-invoice", Method: http.MethodGet, Path: itemPath},
		func(ctx context.Context, input *idInput) (*invoiceOutput, error) {
			found, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &invoiceOutput{Body: found}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-invoice", Method: http.MethodPut, Path: itemPath},
		func(ctx context.Context, input *updateInput) (*invoiceOutput, error) {
			saved, err := s.Update(ctx, input.ID, toDraft(input.Body), input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &invoiceOutput{Body: saved}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "delete-invoice", Method: http.MethodDelete, Path: itemPath, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, input *idInput) (*struct{}, error) {
		if err := s.Delete(ctx, input.ID); err != nil {
			return nil, err
		}
		return &struct{}{}, nil
	})
}

func (s *Service) registerIssuing(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "issue-invoice", Method: http.MethodPost, Path: issuePath},
		func(ctx context.Context, input *issueInput) (*invoiceOutput, error) {
			issued, err := s.Issue(ctx, input.ID, input.Body.Number, input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &invoiceOutput{Body: issued}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "cancel-invoice", Method: http.MethodPost, Path: cancelPath},
		func(ctx context.Context, input *cancelInput) (*invoiceOutput, error) {
			cancelled, err := s.Cancel(ctx, input.ID, input.Body.Reason, input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &invoiceOutput{Body: cancelled}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "get-next-invoice-number", Method: http.MethodGet, Path: nextNumberPath,
	}, func(ctx context.Context, input *nextNumberInput) (*nextNumberOutput, error) {
		next, err := s.NextNumber(ctx, input.Year)
		if err != nil {
			return nil, err
		}
		return &nextNumberOutput{Body: nextInvoiceNumber(next)}, nil
	})
	httpapi.Register(api, huma.Operation{
		OperationID: "list-stock-shortages", Method: http.MethodGet, Path: shortagesPath,
	}, func(ctx context.Context, input *idInput) (*shortagesOutput, error) {
		found, err := s.Shortages(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &shortagesOutput{Body: stockShortages{Items: found}}, nil
	})
}

func (s *Service) registerPayments(api huma.API) {
	httpapi.Register(api, huma.Operation{
		OperationID: "create-payment", Method: http.MethodPost, Path: paymentsPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createPaymentInput) (*invoiceOutput, error) {
		paid, err := s.RecordPayment(ctx, input.ID, PaymentDraft(input.Body))
		if err != nil {
			return nil, err
		}
		return &invoiceOutput{Body: paid}, nil
	})
	httpapi.Register(api, huma.Operation{OperationID: "reverse-payment", Method: http.MethodPost, Path: reversalPath},
		func(ctx context.Context, input *idInput) (*invoiceOutput, error) {
			reversed, err := s.ReversePayment(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &invoiceOutput{Body: reversed}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "get-customer-balance", Method: http.MethodGet, Path: balancePath,
	}, func(ctx context.Context, input *idInput) (*balanceOutput, error) {
		found, err := s.CustomerBalance(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &balanceOutput{Body: found}, nil
	})
}

func ToInvoicePage(page Page) InvoicePage {
	items := make([]invoiceSummary, 0, len(page.Items))
	for _, summary := range page.Items {
		items = append(items, invoiceSummary(summary))
	}
	return InvoicePage{Items: items, Total: page.Total, GrossCents: page.GrossCents, OwedCents: page.OwedCents}
}

func toDraft(input invoiceInput) Draft {
	lines := make([]LineDraft, 0, len(input.Lines))
	for _, line := range input.Lines {
		lines = append(lines, LineDraft{
			OrderLineID:    line.OrderLineID,
			CreditedLineID: line.CreditedLineID,
			Returned:       line.Returned,
			Draft: documentline.Draft{
				ID:           line.ID,
				ProductID:    line.ProductID,
				Description:  line.Description,
				Quantity:     line.Quantity,
				Unit:         line.Unit,
				NetUnitPrice: line.NetUnitPrice,
				VatRateID:    line.VatRateID,
			},
		})
	}
	return Draft{
		Kind:              input.Kind,
		CreditedInvoiceID: input.CreditedInvoiceID,

		OrderID:    input.OrderID,
		CustomerID: input.CustomerID,
		Date:       input.Date,
		DueDate:    input.DueDate,
		Notes:      input.Notes,
		Lines:      lines,
	}
}
