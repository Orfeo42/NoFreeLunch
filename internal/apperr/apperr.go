package apperr

import (
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
)

type KindError string

func (k KindError) Error() string {
	return string(k)
}

const (
	ErrNotFound     KindError = "not found"
	ErrValidation   KindError = "validation failed"
	ErrConflict     KindError = "conflict"
	ErrUnauthorized KindError = "unauthorized"
	ErrForbidden    KindError = "forbidden"
)

const callerDepth = 2

type annotated struct {
	cause  error
	msg    string
	public bool
	attrs  []slog.Attr
	origin string
}

func (e *annotated) Error() string {
	if e.public {
		return e.msg
	}
	return e.msg + ": " + e.cause.Error()
}

func (e *annotated) Unwrap() error {
	return e.cause
}

func New(kind KindError, public string, attrs ...slog.Attr) error {
	return &annotated{cause: kind, msg: public, public: true, attrs: attrs, origin: origin()}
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

func PublicMessage(err error) string {
	var current *annotated
	for errors.As(err, &current) {
		if current.public {
			return current.msg
		}
		err = current.cause
	}
	return ""
}

func origin() string {
	_, file, line, ok := runtime.Caller(callerDepth)
	if !ok {
		return "unknown"
	}
	return filepath.Base(file) + ":" + strconv.Itoa(line)
}
