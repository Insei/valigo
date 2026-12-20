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
	// Location returns the location of a field in errors.
	Location func(field fmap.Field) string
	// Fields selects the populated error fields.
	Fields shared.ErrorFields
}

// ErrorT returns a shared.Error with the selected fields.
func (h *Helper) ErrorT(ctx context.Context, field fmap.Field, value any, localeKey string, args ...any) shared.Error {
	var err shared.Error
	if h.Fields&shared.ErrorMessage != 0 {
		err.Message = h.Translator.T(ctx, localeKey, args...)
	}
	if h.Fields&shared.ErrorLocation != 0 {
		err.Location = h.Location(field)
	}
	if h.Fields&shared.ErrorValue != 0 {
		err.Value = value
	}
	if h.Fields&shared.ErrorCode != 0 {
		err.Code = localeKey
	}
	return err
}

// paramsTranslator is a translator that passes the named parameters to its sources, the translator of valigo is.
type paramsTranslator interface {
	TParams(ctx context.Context, key string, args []any, params map[string]any) string
}

// ErrorParams is ErrorT with the named parameters of the message for the sources of the translator.
func (h *Helper) ErrorParams(ctx context.Context, field fmap.Field, value any, localeKey string, args []any, params map[string]any) shared.Error {
	var err shared.Error
	if h.Fields&shared.ErrorMessage != 0 {
		err.Message = h.MessageParams(ctx, localeKey, args, params)
	}
	if h.Fields&shared.ErrorLocation != 0 {
		err.Location = h.Location(field)
	}
	if h.Fields&shared.ErrorValue != 0 {
		err.Value = value
	}
	if h.Fields&shared.ErrorCode != 0 {
		err.Code = localeKey
	}
	if h.Fields&shared.ErrorParams != 0 {
		err.Params = params
	}
	return err
}

// PrepareMessage prepares an immutable message when the translator supports it.
func (h *Helper) PrepareMessage(msg shared.Msg) *translator.PreparedMessage {
	if preparer, ok := h.Translator.(translator.Preparer); ok {
		return preparer.Prepare(msg.Key, msg.Args, msg.Params)
	}
	return nil
}

// FieldSet returns the selected error fields.
func (h *Helper) FieldSet() shared.ErrorFields {
	return h.Fields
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
		Fields:     shared.TypedErrorFields,
		Location: func(field fmap.Field) string {
			return field.GetStructPath()
		},
	}
}
