package apperr

import (
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
)

type CodeError string

func (c CodeError) Error() string {
	return string(c)
}

const (
	ErrBadRequest           CodeError = "bad_request"
	ErrUnauthorized         CodeError = "unauthorized"
	ErrForbidden            CodeError = "forbidden"
	ErrNotFound             CodeError = "not_found"
	ErrNotAcceptable        CodeError = "not_acceptable"
	ErrRequestTimeout       CodeError = "request_timeout"
	ErrConflict             CodeError = "conflict"
	ErrOutdated             CodeError = "outdated"
	ErrVATNumberInUse       CodeError = "vat_number_in_use"
	ErrOrderNotOpen         CodeError = "order_not_open"
	ErrOrderInvoiced        CodeError = "order_invoiced"
	ErrInvoiceNotDraft      CodeError = "invoice_not_draft"
	ErrInvoiceNotIssued     CodeError = "invoice_not_issued"
	ErrInvoiceHasPayments   CodeError = "invoice_has_payments"
	ErrReceiptCancelled     CodeError = "receipt_cancelled"
	ErrNotAnInvoice         CodeError = "not_an_invoice"
	ErrNotACreditNote       CodeError = "not_a_credit_note"
	ErrInvoiceCredited      CodeError = "invoice_credited"
	ErrCreditUsed           CodeError = "credit_used"
	ErrNumberingRequired    CodeError = "numbering_required"
	ErrNumberingArchived    CodeError = "numbering_archived"
	ErrPayloadTooLarge      CodeError = "payload_too_large"
	ErrUnsupportedMediaType CodeError = "unsupported_media_type"
	ErrValidation           CodeError = "validation_failed"
	ErrStorageUnavailable   CodeError = "storage_unavailable"
	ErrInternal             CodeError = "internal_error"
)

func Codes() []CodeError {
	codes := []CodeError{
		ErrBadRequest,
		ErrUnauthorized,
		ErrForbidden,
		ErrNotFound,
		ErrNotAcceptable,
		ErrRequestTimeout,
		ErrConflict,
		ErrOutdated,
		ErrVATNumberInUse,
		ErrOrderNotOpen,
		ErrOrderInvoiced,
		ErrInvoiceNotDraft,
		ErrInvoiceNotIssued,
		ErrInvoiceHasPayments,
		ErrReceiptCancelled,
		ErrNotAnInvoice,
		ErrNotACreditNote,
		ErrInvoiceCredited,
		ErrCreditUsed,
		ErrNumberingRequired,
		ErrNumberingArchived,
		ErrPayloadTooLarge,
		ErrUnsupportedMediaType,
		ErrValidation,
		ErrStorageUnavailable,
		ErrInternal,
	}
	slices.Sort(codes)
	return codes
}

type FieldCode string

const (
	FieldAlreadyUsed       FieldCode = "already_used"
	FieldBelowInvoiced     FieldCode = "below_invoiced"
	FieldMoreThanRemaining FieldCode = "more_than_remaining"
	FieldInUse             FieldCode = "in_use"
	FieldInvalid           FieldCode = "invalid"
	FieldOtherYear         FieldCode = "other_year"
	FieldOutOfRange        FieldCode = "out_of_range"
	FieldRequired          FieldCode = "required"
	FieldStockTooLow       FieldCode = "stock_too_low"
	FieldTooLong           FieldCode = "too_long"
	FieldWrongCheckDigit   FieldCode = "wrong_check_digit"
)

func FieldCodes() []FieldCode {
	codes := []FieldCode{
		FieldAlreadyUsed,
		FieldBelowInvoiced,
		FieldMoreThanRemaining,
		FieldInUse,
		FieldInvalid,
		FieldOtherYear,
		FieldOutOfRange,
		FieldRequired,
		FieldStockTooLow,
		FieldTooLong,
		FieldWrongCheckDigit,
	}
	slices.Sort(codes)
	return codes
}

type FieldError struct {
	Location string    `json:"location"`
	Code     FieldCode `json:"code"`
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return ErrValidation.Error()
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

const callerDepth = 2

type annotated struct {
	cause  error
	msg    string
	root   bool
	attrs  []slog.Attr
	origin string
}

func (e *annotated) Error() string {
	if e.root {
		return e.cause.Error() + ": " + e.msg
	}
	return e.msg + ": " + e.cause.Error()
}

func (e *annotated) Unwrap() error {
	return e.cause
}

func New(code CodeError, msg string, attrs ...slog.Attr) error {
	return &annotated{cause: code, msg: msg, root: true, attrs: attrs, origin: origin()}
}

func NewValidation(msg string, fields []FieldError) error {
	return &annotated{
		cause:  &ValidationError{Fields: fields},
		msg:    msg,
		root:   true,
		attrs:  []slog.Attr{slog.Any("fields", fields)},
		origin: origin(),
	}
}

func Wrap(err error, msg string, attrs ...slog.Attr) error {
	if err == nil {
		return nil
	}
	return &annotated{cause: err, msg: msg, attrs: attrs, origin: origin()}
}

func Attrs(err error) []slog.Attr {
	var attrs []slog.Attr
	var origins []string
	var current *annotated
	for errors.As(err, &current) {
		attrs = append(attrs, current.attrs...)
		origins = append(origins, current.origin)
		err = current.cause
	}
	if len(origins) == 0 {
		return nil
	}
	slices.Reverse(origins)
	return append(attrs, slog.Any("origin", origins))
}

func origin() string {
	_, file, line, ok := runtime.Caller(callerDepth)
	if !ok {
		return "unknown"
	}
	return filepath.Base(file) + ":" + strconv.Itoa(line)
}
