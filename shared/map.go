package shared

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/insei/fmap/v3"
)

const (
	mapRequiredLocaleKey = "validation:map:Should be fulfilled"
	mapMaxLenLocaleKey   = "validation:map:Cannot contain more than %d elements"
	mapMinLenLocaleKey   = "validation:map:Cannot contain less than %d elements"
)

// MapFieldConfigurator configures rules for a map field: the map itself, its keys and its values.
type MapFieldConfigurator[K comparable, V any] struct {
	field     fmap.Field
	h         Helper
	fields    Fields
	get       func(obj any) *map[K]V
	add       func(fn ValidationFn)
	stopField bool
	schema    constraints
}

// NewMapFieldConfigurator creates a MapFieldConfigurator for the field of type map[K]V,
// fields resolves the pointers to other fields of the model, add registers a validation function of the configured struct,
// describe registers the constraints of its rules, it can be nil. stopField stops the field after the first returned error.
func NewMapFieldConfigurator[K comparable, V any](field fmap.Field, h Helper, fields Fields, add func(fn ValidationFn), describe Describe, stopField ...bool) *MapFieldConfigurator[K, V] {
	stop := len(stopField) > 0 && stopField[0]
	if stop {
		add = stopValidationSource(add)
	}
	return &MapFieldConfigurator[K, V]{field: field, h: h, fields: fields, get: valueGetter[map[K]V](field), add: add, stopField: stop,
		schema: newConstraints(describe, field)}
}

// As converts the map configurator to a typed one by conv.
func (m *MapFieldConfigurator[K, V]) As[R any](conv func(m *MapFieldConfigurator[K, V]) R) R {
	return conv(m)
}

func (m *MapFieldConfigurator[K, V]) check(ok func(n int) bool, msg Msg) {
	get := m.get
	plan := newErrorPlan[int](m.h, m.field, msg)
	m.add(func(ctx context.Context, h Helper, obj any, errs []Error) []Error {
		v := get(obj)
		if v == nil || ok(len(*v)) {
			return errs
		}
		n := len(*v)
		return append(errs, plan.build(ctx, &n))
	})
}

// MaxLen checks that the map contains no more than maxLen elements. Absent map is skipped.
func (m *MapFieldConfigurator[K, V]) MaxLen(maxLen int) *MapFieldConfigurator[K, V] {
	m.schema.add("maxProperties", maxLen)
	m.check(func(n int) bool { return n <= maxLen }, M("map.max_len", mapMaxLenLocaleKey, P("max", maxLen)))
	return m
}

// MinLen checks that the map contains at least minLen elements. Absent map is skipped.
func (m *MapFieldConfigurator[K, V]) MinLen(minLen int) *MapFieldConfigurator[K, V] {
	m.schema.add("minProperties", minLen)
	m.check(func(n int) bool { return n >= minLen }, M("map.min_len", mapMinLenLocaleKey, P("min", minLen)))
	return m
}

// Required checks that the map is present and not empty.
func (m *MapFieldConfigurator[K, V]) Required() *MapFieldConfigurator[K, V] {
	m.schema.add(KeywordRequired, true)
	m.schema.add("minProperties", 1)
	get := m.get
	plan := newErrorPlan[int](m.h, m.field, M("map.required", mapRequiredLocaleKey))
	m.add(func(ctx context.Context, h Helper, obj any, errs []Error) []Error {
		if v := get(obj); v != nil && len(*v) > 0 {
			return errs
		}
		return append(errs, plan.build(ctx, nil))
	})
	return m
}

// Custom allows for custom validation logic on the whole map. Absent map is skipped.
func (m *MapFieldConfigurator[K, V]) Custom(f func(ctx context.Context, h *FieldCustomHelper, value map[K]V) []Error) *MapFieldConfigurator[K, V] {
	customHelper := NewFieldCustomHelper(m.field, m.h)
	get := m.get
	m.add(func(ctx context.Context, _ Helper, obj any, errs []Error) []Error {
		v := get(obj)
		if v == nil {
			return errs
		}
		return append(errs, f(ctx, customHelper, *v)...)
	})
	return m
}

// When returns a MapFieldConfigurator whose rules are applied only if whenFn returns true.
// whenFn receives a nil map when the map is absent.
func (m *MapFieldConfigurator[K, V]) When(whenFn func(ctx context.Context, value map[K]V) bool) *MapFieldConfigurator[K, V] {
	if whenFn == nil {
		return m
	}
	add, get := m.add, m.get
	return &MapFieldConfigurator[K, V]{field: m.field, h: m.h, fields: m.fields, get: get, stopField: m.stopField, add: func(fn ValidationFn) {
		add(func(ctx context.Context, h Helper, obj any, errs []Error) []Error {
			var v map[K]V
			if p := get(obj); p != nil {
				v = *p
			}
			if !whenFn(ctx, v) {
				return errs
			}
			return fn(ctx, h, obj, errs)
		})
	}}
}

// EachKey configures rules applied to every key of the map, the location of an error is Labels[key].
func (m *MapFieldConfigurator[K, V]) EachKey(fn func(key *Field[K])) *MapFieldConfigurator[K, V] {
	fn(&Field[K]{field: m.field, h: m.h, fields: m.fields, add: mapSource(m.add, m.get, func(k K, _ V) K { return k }, m.stopField),
		schema: m.schema.child(PathPropertyNames)})
	return m
}

// EachValue configures rules applied to every value of the map, the location of an error is Labels[key].
// The values of a map aren't addressable: Modify rules, e.g. Trim, change a copy that is checked by the next rules,
// the map keeps the original value.
func (m *MapFieldConfigurator[K, V]) EachValue(fn func(value *Field[V])) *MapFieldConfigurator[K, V] {
	fn(&Field[V]{field: m.field, h: m.h, fields: m.fields, add: mapSource(m.add, m.get, func(_ K, v V) V { return v }, m.stopField),
		schema: m.schema.child(PathAdditionalProperties)})
	return m
}

// mapSource applies checks to the keys or the values of the map read by get, pick selects the checked one.
// All checks are registered as a single validation function. The checked value is copied to a pooled slot,
// so valid maps are validated without allocations. Errors are sorted by location, the order of a map is random.
func mapSource[K comparable, V, T any](add func(fn ValidationFn), get func(obj any) *map[K]V, pick func(k K, v V) T, stopField bool) func(fn checkFn[T]) {
	var checks []checkFunc[T]
	return func(fn checkFn[T]) {
		checks = append(checks, fn.run)
		if len(checks) > 1 {
			return
		}
		add(mapValidation(&checks, get, pick, stopField))
	}
}

func mapValidation[K comparable, V, T any](checks *[]checkFunc[T], get func(obj any) *map[K]V, pick func(k K, v V) T, stopField bool) ValidationFn {
	slots := &sync.Pool{New: func() any { return new(T) }}
	if stopField {
		return func(ctx context.Context, h Helper, obj any, errs []Error) []Error {
			m := get(obj)
			if m == nil {
				return errs
			}
			slot, start := slots.Get().(*T), len(errs)
			for k, v := range *m {
				*slot = pick(k, v)
				n := len(errs)
				for _, check := range *checks {
					checkStart := len(errs)
					errs = check(ctx, h, obj, slot, errs)
					if len(errs) > checkStart {
						break
					}
				}
				for j := n; j < len(errs); j++ {
					errs[j].Location += "[" + fmt.Sprint(k) + "]"
				}
				if len(errs) > n {
					break
				}
			}
			var zero T
			*slot = zero
			slots.Put(slot)
			slices.SortStableFunc(errs[start:], func(a, b Error) int { return cmp.Compare(a.Location, b.Location) })
			return errs
		}
	}
	return func(ctx context.Context, h Helper, obj any, errs []Error) []Error {
		m := get(obj)
		if m == nil {
			return errs
		}
		slot, start := slots.Get().(*T), len(errs)
		for k, v := range *m {
			*slot = pick(k, v)
			n := len(errs)
			for _, check := range *checks {
				errs = check(ctx, h, obj, slot, errs)
			}
			for j := n; j < len(errs); j++ {
				errs[j].Location += "[" + fmt.Sprint(k) + "]"
			}
		}
		var zero T
		*slot = zero
		slots.Put(slot)
		slices.SortStableFunc(errs[start:], func(a, b Error) int { return cmp.Compare(a.Location, b.Location) })
		return errs
	}
}
