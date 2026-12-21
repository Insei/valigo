package valigo

import (
	"slices"

	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/shared"
	"github.com/insei/valigo/translator"
)

// ErrorMode determines how validation errors are collected.
type ErrorMode uint8

const (
	// CollectErrors runs every configured validation function and collects every error.
	CollectErrors ErrorMode = iota
	// StopAfterFirstFailure stops after the first validation function that returns errors.
	// In parallel mode the first observed failed function wins.
	// All errors returned by that function are kept.
	StopAfterFirstFailure
	// StopFieldAfterFirstFailure stops the remaining rules of a field after its first failed rule.
	// All errors returned by that rule, including a Custom rule, are kept; validation continues with the other fields.
	// Slice and map fields stop after the first element that returns errors.
	StopFieldAfterFirstFailure
)

// WithErrorMode returns an Option that sets the error collection mode.
// The default is CollectErrors. It panics on an unknown mode.
func WithErrorMode(mode ErrorMode) Option {
	return optionFunc(func(v *Validator) {
		if mode > StopFieldAfterFirstFailure {
			panic("valigo: unknown error mode")
		}
		v.errorMode = mode
	})
}

// ErrorFields selects the fields populated in validation errors.
type ErrorFields = shared.ErrorFields

const (
	ErrorMessage          = shared.ErrorMessage
	ErrorLocation         = shared.ErrorLocation
	ErrorValue            = shared.ErrorValue
	ErrorCode             = shared.ErrorCode
	ErrorParams           = shared.ErrorParams
	TypedErrorFields      = shared.TypedErrorFields
	PlainErrorFields      = shared.PlainErrorFields
	StructuredErrorFields = shared.StructuredErrorFields
	AllErrorFields        = shared.AllErrorFields
)

// WithErrorFields returns an Option that selects the populated error fields.
// The default is TypedErrorFields. PlainErrorFields and StructuredErrorFields are common presets.
// It panics when fields contain unknown bits.
func WithErrorFields(fields ErrorFields) Option {
	return optionFunc(func(v *Validator) {
		if fields & ^AllErrorFields != 0 {
			panic("valigo: unknown error fields")
		}
		v.helper.Fields = fields
	})
}

// Option is an interface that defines a single method, apply,
// which is used to apply an option to a Validator.
type Option interface {
	apply(v *Validator)
}

// optionFunc is a type that implements the Option interface.
// It is a function that takes a Validator as an argument.
type optionFunc func(*Validator)

// apply implements the Option interface for optionFunc.
// It calls the underlying function with the given Validator.
func (f optionFunc) apply(v *Validator) {
	f(v)
}

// WithTranslator returns an Option that sets the translator for the Validator.
func WithTranslator(t translator.Translator) Option {
	return optionFunc(func(v *Validator) {
		if t != nil {
			v.helper.Translator = t
		}
	})
}

// WithFieldLocationNamingFn returns an Option that sets the field location
// naming function for the Validator.
func WithFieldLocationNamingFn(fn func(field fmap.Field) string) Option {
	return optionFunc(func(v *Validator) {
		if fn != nil {
			v.helper.Location = fn
		}
	})
}

// WithErrorsTransformer returns an Option that sets the transformer for the Validator.
func WithErrorsTransformer(fn func(errs []shared.Error) []error) Option {
	return optionFunc(func(v *Validator) {
		if fn != nil {
			v.customTransform = true
			v.transformError = func(errs []shared.Error) []error {
				return fn(slices.Clone(errs))
			}
		}
	})
}
