package valigo

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/internal/tags"
	"github.com/insei/valigo/shared"
)

// Configurator configures validation rules for the struct type T.
// Field pointers passed to its methods must point to the fields of the model passed to the Configure function.
type Configurator[T any] struct {
	b *builder[T]
}

// builder holds the configuration state shared by Configurator copies.
type builder[T any] struct {
	v          *Validator
	obj        *T
	fields     fmap.Storage
	rules      *[]shared.ValidationFn
	parallel   *bool
	when       func(ctx context.Context, obj *T) bool
	finalizers *[]func()
}

// field returns the model field by the pointer to it.
func (c Configurator[T]) field(fieldPtr any) fmap.Field {
	field, err := c.b.fields.GetFieldByPtr(c.b.obj, fieldPtr)
	if err != nil {
		panic(fmt.Sprintf("valigo: %T is not a pointer to a field of %T: %v", fieldPtr, c.b.obj, err))
	}
	return field
}

func (c Configurator[T]) applyWhen(fn shared.ValidationFn) shared.ValidationFn {
	when := c.b.when
	if when == nil {
		return fn
	}
	return func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
		if !when(ctx, obj.(*T)) {
			return errs
		}
		return fn(ctx, h, obj, errs)
	}
}

// add registers a validation function, the struct level condition is applied if set.
func (c Configurator[T]) add(fn shared.ValidationFn) {
	*c.b.rules = append(*c.b.rules, c.applyWhen(fn))
}

func (c Configurator[T]) addReplaceable(fn shared.ValidationFn) func(shared.ValidationFn) {
	fn = c.applyWhen(fn)
	index := len(*c.b.rules)
	*c.b.rules = append(*c.b.rules, fn)
	return func(fn shared.ValidationFn) {
		(*c.b.rules)[index] = c.applyWhen(fn)
	}
}

func (c Configurator[T]) finalize(fn func()) {
	*c.b.finalizers = append(*c.b.finalizers, fn)
}

// describe returns the registration of the constraints of the rules of T, nil under the struct level When:
// the conditional rules aren't described.
func (c Configurator[T]) describe() shared.Describe {
	if c.b.when != nil {
		return nil
	}
	v, t := c.b.v, reflect.TypeFor[T]()
	return func(constraint shared.Constraint) {
		constraint.Struct = t
		v.constraints[t] = append(v.constraints[t], constraint)
	}
}

// When returns a Configurator whose rules are applied only if fn returns true.
// Conditions of chained When calls are combined with AND.
func (c Configurator[T]) When(fn func(ctx context.Context, obj *T) bool) Configurator[T] {
	if fn == nil {
		return c
	}
	when := fn
	if prev := c.b.when; prev != nil {
		when = func(ctx context.Context, obj *T) bool {
			return prev(ctx, obj) && fn(ctx, obj)
		}
	}
	b := *c.b
	b.when = when
	return Configurator[T]{b: &b}
}

// structHelper implements shared.StructCustomHelper for a single struct Custom call.
type structHelper struct {
	h      shared.Helper
	fields fmap.Storage
	obj    any
}

// ErrorT returns a shared.Error for the field of the validated object by the pointer to it.
func (s *structHelper) ErrorT(ctx context.Context, ptrToField, fieldValue any, localeKey string, args ...any) shared.Error {
	field, err := s.fields.GetFieldByPtr(s.obj, ptrToField)
	if err != nil {
		panic(fmt.Sprintf("valigo: %T is not a pointer to a field of %T: %v", ptrToField, s.obj, err))
	}
	return s.h.ErrorT(ctx, field, fieldValue, localeKey, args...)
}

// structHelpers reuses helpers, so struct Custom rules don't allocate on valid objects.
var structHelpers = sync.Pool{New: func() any { return new(structHelper) }}

// Parallel runs independent validation functions of T concurrently.
// It usually slows down lightweight rules because of scheduling overhead, but can significantly speed up heavy independent rules.
// Rule predicates, custom rules and struct-level When conditions must be safe for concurrent use.
// Fields must not modify values read by other fields, including through Modify, CheckWith or struct-level When.
// With StopAfterFirstFailure, the first observed failed function wins; running functions finish and pending functions are skipped.
func (c Configurator[T]) Parallel() {
	*c.b.parallel = true
}

// Custom adds a custom validation function on the whole struct.
// The helper passed to fn is valid only during the fn call.
func (c Configurator[T]) Custom(fn func(ctx context.Context, h shared.StructCustomHelper, obj *T) []shared.Error) {
	fields := c.b.fields
	c.add(func(ctx context.Context, h shared.Helper, obj any, errs []shared.Error) []shared.Error {
		sh := structHelpers.Get().(*structHelper)
		sh.h, sh.fields, sh.obj = h, fields, obj
		errs = append(errs, fn(ctx, sh, obj.(*T))...)
		*sh = structHelper{}
		structHelpers.Put(sh)
		return errs
	})
}

// Field returns the base configurator of the field, convert it to a typed one with As:
// b.Field(&m.Name).As(str.Of), b.Field(&m.Discount).As(num.Ptr).
func (c Configurator[T]) Field[F any](fieldPtr *F) *shared.Field[F] {
	field := c.field(fieldPtr)
	return shared.NewValueFieldFinalized[F](field, c.b.v.helper, c.field, c.addReplaceable, c.finalize, c.describe(), c.b.v.errorMode == StopFieldAfterFirstFailure)
}

// Slice returns the configurator of the slice field with the rules of the slice itself,
// convert it to a typed one with As for the rules of elements: b.Slice(&m.Tags).As(str.Slice).
// A pointer to a slice field is converted from its field: b.Field(&m.Tags).As(shared.SlicePtr).
func (c Configurator[T]) Slice[E any](sliceFieldPtr *[]E) *shared.SliceFieldConfigurator[E] {
	field := c.field(sliceFieldPtr)
	return shared.NewSliceFieldConfigurator[E](field, c.b.v.helper, c.field, c.add, c.describe(), c.b.v.errorMode == StopFieldAfterFirstFailure)
}

// Map returns the configurator of the map field with the rules of the map itself, EachKey and EachValue:
// b.Map(&m.Labels).MaxLen(10).EachKey(func(k *shared.Field[string]) { k.As(str.Of).Hostname() }).
func (c Configurator[T]) Map[K comparable, V any](mapFieldPtr *map[K]V) *shared.MapFieldConfigurator[K, V] {
	field := c.field(mapFieldPtr)
	return shared.NewMapFieldConfigurator[K, V](field, c.b.v.helper, c.field, c.add, c.describe(), c.b.v.errorMode == StopFieldAfterFirstFailure)
}

// Tags configures the rules of the tag name of the fields of T and of its nested structs in the syntax of
// go-playground/validator, validate:"required,max=64", for a migration from it: the tags and the rules in code
// can be mixed in one Configure. The rules are the rules of valigo with their messages, codes and constraints:
// required is Required, min and max are the lengths in characters of strings, the values of numbers and the lengths
// of slices and maps, dive applies the next rules to the elements of a slice or the values of a map[string]V.
// The rules of the fields of a nil nested struct are skipped, like by go-playground/validator, unlike the rules in code.
// See the documentation for the list of the rules. Tags panics on an unknown rule, like Configure on invalid rules.
func (c Configurator[T]) Tags(name string) {
	tags.Apply(tags.Struct{Storage: c.b.fields, Model: c.b.obj, Helper: c.b.v.helper, Fields: c.field,
		Add: c.add, Describe: c.describe()}, name)
}
