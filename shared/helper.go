package shared

import (
	"context"

	"github.com/insei/fmap/v3"
)

// Helper interface defines a contract for error handling.
type Helper interface {
	// ErrorT method returns an error based on the provided context, field, value, locale key, and arguments.
	ErrorT(ctx context.Context, field fmap.Field, value any, localeKey string, args ...any) Error
	// FieldLocation returns the location of the field in errors, e.g. Address.City or the JSON path.
	FieldLocation(field fmap.Field) string
}

type failFastHelper interface {
	FailFast() bool
}

func stopAfterCheck(h Helper, errs []Error, start int) ([]Error, bool) {
	if len(errs) == start {
		return errs, false
	}
	if fh, ok := h.(failFastHelper); ok && fh.FailFast() {
		return errs[:start+1], true
	}
	return errs, false
}

// StructCustomHelper interface defines a contract for custom error handling in structs.
type StructCustomHelper interface {
	// ErrorT method returns an error based on the provided context,
	// pointer to field value, field value, locale key, and arguments.
	ErrorT(ctx context.Context, ptrToFieldValue, fieldValue any, localeKey string, args ...any) Error
}

// FieldCustomHelper struct implements the Helper interface and provides custom error handling for fields.
type FieldCustomHelper struct {
	// h is the underlying Helper implementation.
	h Helper
	// field is the fmap.Field instance associated with this helper.
	field fmap.Field
}

// ErrorT method implements the Helper interface and delegates
// error handling to the underlying Helper implementation.
func (h *FieldCustomHelper) ErrorT(ctx context.Context, value any, localeKey string, args ...any) Error {
	return h.h.ErrorT(ctx, h.field, value, localeKey, args...)
}

// ErrorMsg returns the error of the field with the translated message, the code and the parameters of msg.
func (h *FieldCustomHelper) ErrorMsg(ctx context.Context, value any, msg Msg) Error {
	return msg.Error(ctx, h.h, h.field, value)
}

// NewFieldCustomHelper function creates a new FieldCustomHelper
// instance with the provided field and Helper implementation.
func NewFieldCustomHelper(field fmap.Field, h Helper) *FieldCustomHelper {
	return &FieldCustomHelper{
		field: field,
		h:     h,
	}
}
