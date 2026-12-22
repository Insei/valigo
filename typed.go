package valigo

import (
	"time"

	"github.com/insei/valigo/rules/eq"
	"github.com/insei/valigo/rules/num"
	"github.com/insei/valigo/rules/str"
	"github.com/insei/valigo/rules/timex"
	"github.com/insei/valigo/rules/uuid"
	"github.com/insei/valigo/shared"
)

// String converts a string, *string or named string field to the string configurator.
// A nil pointer is absent; Required checks that the value is present and not empty.
func String[S ~string | *string](f *shared.Field[S]) *str.BaseConfigurator {
	return str.Of(f)
}

// Number converts a numeric or named numeric field to the number configurator.
// For a pointer to a number use NumberPtr.
func Number[N num.Number](f *shared.Field[N]) *num.BaseConfigurator[N] {
	return num.Of(f)
}

// NumberPtr converts a pointer to a numeric or named numeric field to the number configurator.
// A nil pointer is absent; Required checks presence and allows zero.
func NumberPtr[N num.Number](f *shared.Field[*N]) *num.BaseConfigurator[N] {
	return num.Ptr(f)
}

// Time converts a time.Time or *time.Time field to the time configurator.
// A nil pointer is absent; Required checks that the value is present and not zero.
func Time[V time.Time | *time.Time](f *shared.Field[V]) *timex.BaseConfigurator {
	return timex.Of(f)
}

// Comparable converts a comparable field to the equality configurator.
// For a pointer to a comparable value use ComparablePtr.
func Comparable[V comparable](f *shared.Field[V]) *eq.BaseConfigurator[V] {
	return eq.Of(f)
}

// ComparablePtr converts a pointer to a comparable field to the equality configurator.
// A nil pointer is absent; Required checks presence and allows the zero value.
func ComparablePtr[V comparable](f *shared.Field[*V]) *eq.BaseConfigurator[V] {
	return eq.Ptr(f)
}

// UUID converts a 128-bit identifier field to the UUID configurator.
// It accepts UUID types based on [16]byte, including google/uuid, gofrs/uuid and satori/go.uuid.
// For a pointer to an identifier use UUIDPtr.
func UUID[T uuid.Value](f *shared.Field[T]) *uuid.BaseConfigurator[T] {
	return uuid.Of(f)
}

// UUIDPtr converts a pointer to a 128-bit identifier field to the UUID configurator.
// A nil pointer is absent; Required checks that the identifier is present and not zero.
func UUIDPtr[T uuid.Value](f *shared.Field[*T]) *uuid.BaseConfigurator[T] {
	return uuid.Ptr(f)
}
