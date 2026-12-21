package shared

import (
	"context"
	"maps"

	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/translator"
)

// Param is a named parameter of a message: P("max", 64).
type Param struct {
	Name  string
	Value any
}

// P creates a named parameter of a message.
func P(name string, value any) Param {
	return Param{Name: name, Value: value}
}

// Msg is the message of a rule.
type Msg struct {
	// Code is the stable code of the rule for the clients that translate the messages themselves, e.g. string.max_len.
	Code string
	// Key is the locale key of the translated message, Args are its format arguments.
	Key  string
	Args []any
	// Params are the named parameters of the message, e.g. {"max": 64}, shared by the errors of the rule.
	Params map[string]any
}

// M creates the message of a rule with the stable code, the locale key and the named parameters,
// the values of the parameters are the format arguments of the message in their order.
// Create the messages on the configuration, the errors share them.
func M(code, key string, params ...Param) Msg {
	m := Msg{Code: code, Key: key}
	if len(params) > 0 {
		m.Args = make([]any, len(params))
		m.Params = make(map[string]any, len(params))
		for i, p := range params {
			m.Args[i] = p.Value
			m.Params[p.Name] = p.Value
		}
	}
	return m
}

// with returns a copy of the message with one more parameter, it is the last format argument.
func (m Msg) with(name string, value any) Msg {
	params := make(map[string]any, len(m.Params)+1)
	maps.Copy(params, m.Params)
	params[name] = value
	return Msg{Code: m.Code, Key: m.Key, Args: append(m.Args[:len(m.Args):len(m.Args)], value), Params: params}
}

// Error builds the error of the field with the translated message, the code and the parameters of m.
// The helper of the validator passes the named parameters to the translator, for the sources with named placeholders.
func (m Msg) Error(ctx context.Context, h Helper, field fmap.Field, value any) Error {
	var err Error
	if ph, ok := h.(paramsHelper); ok {
		err = ph.ErrorParams(ctx, field, value, m.Key, m.Args, m.Params)
	} else {
		err = h.ErrorT(ctx, field, value, m.Key, m.Args...)
	}
	err.Code, err.Params = m.Code, m.Params
	return err
}

// paramsHelper is a Helper that passes the named parameters of the messages to the translator.
type paramsHelper interface {
	ErrorParams(ctx context.Context, field fmap.Field, value any, key string, args []any, params map[string]any) Error
}

type errorPlan[T any] struct {
	build    func(context.Context, *T) Error
	deferred func(context.Context, any) Error
}

type errorPlanGroup struct {
	active bool
}

type errorPreparer interface {
	PrepareMessage(msg Msg) *translator.PreparedMessage
}

type fieldSetHelper interface {
	FieldSet() ErrorFields
}

type messageHelper interface {
	MessageParams(ctx context.Context, key string, args []any, params map[string]any) string
}

func errorValue[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}

func emptyErrorValue[T any](*T) any {
	return nil
}

func emptyErrorMessage[T any](context.Context, *T, any) string {
	return ""
}

type deferredErrorValue[T any] *T

func deferredErrorValueOf[T any](value *T, errs []Error) any {
	if len(errs) > 0 {
		if previous, ok := errs[len(errs)-1].Value.(deferredErrorValue[T]); ok {
			return previous
		}
	}
	return deferredErrorValue[T](value)
}

func materializeErrorValue[T any](err *Error) {
	if marker, ok := err.Value.(deferredErrorValue[T]); ok {
		err.Value = errorValue((*T)(marker))
	}
}

func materializeErrorValues[T any](errs []Error) {
	if len(errs) == 1 {
		materializeErrorValue[T](&errs[0])
		return
	}
	materializeErrorValuesMany[T](errs)
}

func materializeErrorValuesMany[T any](errs []Error) {
	var previous *T
	var value any
	for i := range errs {
		marker, ok := errs[i].Value.(deferredErrorValue[T])
		if !ok {
			continue
		}
		current := (*T)(marker)
		if current != previous {
			value = errorValue(current)
			previous = current
		}
		errs[i].Value = value
	}
}

func newErrorPlan[T any](h Helper, field fmap.Field, msg Msg) errorPlan[T] {
	fields := TypedErrorFields
	if fh, ok := h.(fieldSetHelper); ok {
		fields = fh.FieldSet()
	}
	switch fields {
	case TypedErrorFields:
		return newTypedErrorPlan[T](h, field, msg)
	case PlainErrorFields:
		return newPlainErrorPlan[T](h, field, msg)
	case StructuredErrorFields:
		return newStructuredErrorPlan[T](h, field, msg)
	default:
		return newCustomErrorPlan[T](h, field, msg, fields)
	}
}

func newTypedErrorPlan[T any](h Helper, field fmap.Field, msg Msg) errorPlan[T] {
	location := h.FieldLocation(field)
	if preparer, ok := h.(errorPreparer); ok {
		if prepared := preparer.PrepareMessage(msg); prepared != nil {
			return errorPlan[T]{
				build: func(ctx context.Context, value *T) Error {
					return Error{Location: location, Message: prepared.Resolve(ctx), Value: errorValue(value), Code: msg.Code}
				},
				deferred: func(ctx context.Context, value any) Error {
					return Error{Location: location, Message: prepared.Resolve(ctx), Value: value, Code: msg.Code}
				},
			}
		}
	}
	if mh, ok := h.(messageHelper); ok {
		return errorPlan[T]{
			build: func(ctx context.Context, value *T) Error {
				return Error{Location: location, Message: mh.MessageParams(ctx, msg.Key, msg.Args, msg.Params), Value: errorValue(value), Code: msg.Code}
			},
			deferred: func(ctx context.Context, value any) Error {
				return Error{Location: location, Message: mh.MessageParams(ctx, msg.Key, msg.Args, msg.Params), Value: value, Code: msg.Code}
			},
		}
	}
	if ph, ok := h.(paramsHelper); ok {
		return errorPlan[T]{build: func(ctx context.Context, value *T) Error {
			err := ph.ErrorParams(ctx, field, errorValue(value), msg.Key, msg.Args, msg.Params)
			err.Location, err.Code, err.Params = location, msg.Code, nil
			return err
		}}
	}
	return errorPlan[T]{build: func(ctx context.Context, value *T) Error {
		err := h.ErrorT(ctx, field, errorValue(value), msg.Key, msg.Args...)
		err.Location, err.Code, err.Params = location, msg.Code, nil
		return err
	}}
}

func newPlainErrorPlan[T any](h Helper, field fmap.Field, msg Msg) errorPlan[T] {
	location := h.FieldLocation(field)
	if preparer, ok := h.(errorPreparer); ok {
		if prepared := preparer.PrepareMessage(msg); prepared != nil {
			return errorPlan[T]{build: func(ctx context.Context, _ *T) Error {
				return Error{Location: location, Message: prepared.Resolve(ctx)}
			}}
		}
	}
	if mh, ok := h.(messageHelper); ok {
		return errorPlan[T]{build: func(ctx context.Context, _ *T) Error {
			return Error{Location: location, Message: mh.MessageParams(ctx, msg.Key, msg.Args, msg.Params)}
		}}
	}
	return errorPlan[T]{build: func(ctx context.Context, value *T) Error {
		err := h.ErrorT(ctx, field, errorValue(value), msg.Key, msg.Args...)
		return Error{Location: err.Location, Message: err.Message}
	}}
}

func newStructuredErrorPlan[T any](h Helper, field fmap.Field, msg Msg) errorPlan[T] {
	location := h.FieldLocation(field)
	return errorPlan[T]{
		build: func(_ context.Context, value *T) Error {
			return Error{Location: location, Value: errorValue(value), Code: msg.Code, Params: msg.Params}
		},
		deferred: func(_ context.Context, value any) Error {
			return Error{Location: location, Value: value, Code: msg.Code, Params: msg.Params}
		},
	}
}

func newCustomErrorPlan[T any](h Helper, field fmap.Field, msg Msg, fields ErrorFields) errorPlan[T] {
	location := ""
	if fields&ErrorLocation != 0 {
		location = h.FieldLocation(field)
	}
	code := ""
	if fields&ErrorCode != 0 {
		code = msg.Code
	}
	var params map[string]any
	if fields&ErrorParams != 0 {
		params = msg.Params
	}
	valueFn := errorValue[T]
	if fields&ErrorValue == 0 {
		valueFn = emptyErrorValue[T]
	}
	var messageFn func(context.Context, *T, any) string
	if fields&ErrorMessage != 0 {
		if preparer, ok := h.(errorPreparer); ok {
			if prepared := preparer.PrepareMessage(msg); prepared != nil {
				messageFn = func(ctx context.Context, _ *T, _ any) string {
					return prepared.Resolve(ctx)
				}
			}
		}
		if messageFn == nil {
			if mh, ok := h.(messageHelper); ok {
				messageFn = func(ctx context.Context, _ *T, _ any) string {
					return mh.MessageParams(ctx, msg.Key, msg.Args, msg.Params)
				}
			}
		}
		if messageFn == nil {
			if ph, ok := h.(paramsHelper); ok {
				messageFn = func(ctx context.Context, _ *T, value any) string {
					return ph.ErrorParams(ctx, field, value, msg.Key, msg.Args, msg.Params).Message
				}
			}
		}
		if messageFn == nil {
			messageFn = func(ctx context.Context, _ *T, value any) string {
				return h.ErrorT(ctx, field, value, msg.Key, msg.Args...).Message
			}
		}
	}
	if messageFn == nil {
		messageFn = emptyErrorMessage[T]
	}
	return errorPlan[T]{build: func(ctx context.Context, value *T) Error {
		val := valueFn(value)
		return Error{Message: messageFn(ctx, value, val), Location: location, Value: val, Code: code, Params: params}
	}}
}

// key returns the message of a rule configured by a locale key, its code is the key.
func key(localeKey string, args []any) Msg {
	return Msg{Code: localeKey, Key: localeKey, Args: args}
}
