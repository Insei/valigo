// Package helper builds the errors of the rules with the translated messages and the locations of the fields.
package helper

import (
	"context"

	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/shared"
	"github.com/insei/valigo/translator"
)

// Helper is the shared.Helper of a validator.
type Helper struct {
	// Translator translates the messages.
	Translator translator.Translator
	// Location returns the location of a field in the errors.
	Location func(field fmap.Field) string
	// Plain omits typed error metadata.
	Plain bool
}

// ErrorT returns a shared.Error with the given location, message, and value.
// The message is translated using the translator, the code of the error is the locale key.
func (h *Helper) ErrorT(ctx context.Context, field fmap.Field, value any, localeKey string, args ...any) shared.Error {
	if h.Plain {
		return shared.Error{Message: h.Translator.T(ctx, localeKey, args...)}
	}
	location := h.Location(field)
	msg := h.Translator.T(ctx, localeKey, args...)
	return shared.Error{
		Location: location,
		Message:  msg,
		Value:    value,
		Code:     localeKey,
	}
}

// paramsTranslator is a translator that passes the named parameters to its sources, the translator of valigo is.
type paramsTranslator interface {
	TParams(ctx context.Context, key string, args []any, params map[string]any) string
}

// ErrorParams is ErrorT with the named parameters of the message for the sources of the translator.
func (h *Helper) ErrorParams(ctx context.Context, field fmap.Field, value any, localeKey string, args []any, params map[string]any) shared.Error {
	if h.Plain {
		return shared.Error{Message: h.MessageParams(ctx, localeKey, args, params)}
	}
	pt, ok := h.Translator.(paramsTranslator)
	if !ok {
		return h.ErrorT(ctx, field, value, localeKey, args...)
	}
	return shared.Error{Location: h.Location(field), Message: pt.TParams(ctx, localeKey, args, params), Value: value, Code: localeKey}
}

// ErrorParamsAt builds an error with a precomputed field location.
func (h *Helper) ErrorParamsAt(ctx context.Context, value any, localeKey string, args []any, params map[string]any, location string) shared.Error {
	if h.Plain {
		return shared.Error{Message: h.MessageParams(ctx, localeKey, args, params)}
	}
	message := ""
	if pt, ok := h.Translator.(paramsTranslator); ok {
		message = pt.TParams(ctx, localeKey, args, params)
	} else {
		message = h.Translator.T(ctx, localeKey, args...)
	}
	return shared.Error{Location: location, Message: message, Value: value, Code: localeKey}
}

// PrepareMessage prepares an immutable message when the translator supports it.
func (h *Helper) PrepareMessage(msg shared.Msg) *translator.PreparedMessage {
	if preparer, ok := h.Translator.(translator.Preparer); ok {
		return preparer.Prepare(msg.Key, msg.Args, msg.Params)
	}
	return nil
}

// PlainErrors reports whether typed error metadata is omitted.
func (h *Helper) PlainErrors() bool {
	return h.Plain
}

// MessageParams translates a message with named parameters.
func (h *Helper) MessageParams(ctx context.Context, localeKey string, args []any, params map[string]any) string {
	if pt, ok := h.Translator.(paramsTranslator); ok {
		return pt.TParams(ctx, localeKey, args, params)
	}
	return h.Translator.T(ctx, localeKey, args...)
}

// FieldLocation returns the location of the field in errors.
func (h *Helper) FieldLocation(field fmap.Field) string {
	return h.Location(field)
}

// New returns a helper with the default translator and the struct paths of the fields as their locations.
func New() *Helper {
	return &Helper{
		Translator: translator.New(),
		Location: func(field fmap.Field) string {
			return field.GetStructPath()
		},
	}
}
