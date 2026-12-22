package uuid

import (
	"context"
	"slices"

	"github.com/insei/valigo/shared"
)

const (
	requiredLocaleKey = "validation:uuid:Should be fulfilled"
	anyOfLocaleKey    = "validation:uuid:Only %s values is allowed"
)

// Value is a 128-bit identifier represented by an array of 16 bytes.
// It accepts UUID types from google/uuid, gofrs/uuid, satori/go.uuid and user-defined types.
type Value interface {
	~[16]byte
}

// BaseConfigurator configures rules for a 128-bit identifier value.
type BaseConfigurator[T Value] struct {
	f *shared.Field[T]
}

// NewBaseConfigurator creates a new BaseConfigurator.
func NewBaseConfigurator[T Value](f *shared.Field[T]) *BaseConfigurator[T] {
	return &BaseConfigurator[T]{f: f}
}

// Of converts a field of a 128-bit identifier to its configurator: b.Field(&m.ID).As(uuid.Of).
// For a pointer field use Ptr.
func Of[T Value](f *shared.Field[T]) *BaseConfigurator[T] {
	return NewBaseConfigurator(f)
}

// Ptr converts a pointer to a 128-bit identifier field: b.Field(&m.ID).As(uuid.Ptr).
// A nil pointer is absent.
func Ptr[T Value](f *shared.Field[*T]) *BaseConfigurator[T] {
	return NewBaseConfigurator(shared.Deref(f))
}

// Required checks if the identifier is present and not zero.
func (i *BaseConfigurator[T]) Required() *BaseConfigurator[T] {
	i.f.Schema(shared.KeywordRequired, true)
	i.f.RequiredMsg(func(v T) bool {
		var zero T
		return v != zero
	}, shared.M("uuid.required", requiredLocaleKey))
	return i
}

// AnyOf checks if the identifier value is one of the allowed values.
func (i *BaseConfigurator[T]) AnyOf(allowed ...T) *BaseConfigurator[T] {
	i.f.Schema("enum", shared.Values(allowed))
	i.f.CheckMsg(func(v T) bool { return slices.Contains(allowed, v) }, shared.M("uuid.any_of", anyOfLocaleKey, shared.P("values", allowed)))
	return i
}

// Custom allows for custom validation logic to be applied to the identifier value.
func (i *BaseConfigurator[T]) Custom(f func(ctx context.Context, h *shared.FieldCustomHelper, value T) []shared.Error) *BaseConfigurator[T] {
	i.f.Custom(f)
	return i
}

// When allows for conditional validation logic to be applied to the identifier value.
func (i *BaseConfigurator[T]) When(whenFn func(ctx context.Context, value T) bool) *BaseConfigurator[T] {
	return NewBaseConfigurator(i.f.When(whenFn))
}
