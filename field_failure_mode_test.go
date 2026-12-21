package valigo

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/insei/valigo/shared"
)

func TestStopFieldAfterFirstFailure(t *testing.T) {
	t.Run("rules", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		var skipped, nextCalled atomic.Bool
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Field(&m.First).Check(func(string) bool { return false }, "first").
				Check(func(string) bool { skipped.Store(true); return false }, "skipped")
			b.Field(&m.Second).Check(func(string) bool { nextCalled.Store(true); return false }, "next")
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{})
		if len(errs) != 2 || errs[0].Code != "first" || errs[1].Code != "next" {
			t.Fatalf("errors = %+v, want the first error of each field", errs)
		}
		if skipped.Load() {
			t.Error("the rule after a failure was called")
		}
		if !nextCalled.Load() {
			t.Error("the next field was not validated")
		}
	})

	t.Run("custom errors are preserved", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		var skipped atomic.Bool
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
				return []shared.Error{{Message: "one"}, {Message: "two"}}
			}).Check(func(string) bool { skipped.Store(true); return false }, "skipped")
			b.Field(&m.Second).Check(func(string) bool { return false }, "next")
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{})
		if len(errs) != 3 || errs[0].Message != "one" || errs[1].Message != "two" || errs[2].Code != "next" {
			t.Errorf("errors = %+v, want both custom errors and the next field", errs)
		}
		if skipped.Load() {
			t.Error("the rule after a failed Custom was called")
		}
	})

	t.Run("when", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.When(func(_ context.Context, obj *validationModeModel) bool { return obj.First == "apply" }).
				Field(&m.Second).Check(func(string) bool { return false }, "conditional").
				Check(func(string) bool { return false }, "skipped")
			b.Field(&m.Third).Check(func(string) bool { return false }, "next")
		})
		if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 1 || errs[0].Code != "next" {
			t.Errorf("false condition returned %+v", errs)
		}
		if errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "apply"}); len(errs) != 2 || errs[0].Code != "conditional" || errs[1].Code != "next" {
			t.Errorf("true condition returned %+v", errs)
		}
	})
}

func TestStopFieldAfterFirstFailureParallel(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	var skipped atomic.Int32
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		for _, field := range []*shared.Field[string]{b.Field(&m.First), b.Field(&m.Second)} {
			field.Check(func(string) bool { return false }, "failed").
				Check(func(string) bool { skipped.Add(1); return false }, "skipped")
		}
	})
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 2 {
		t.Errorf("parallel validation returned %d errors, want one per field", len(errs))
	}
	if skipped.Load() != 0 {
		t.Error("parallel fields ran rules after a failure")
	}
}

func TestStopFieldAfterFirstFailureSlice(t *testing.T) {
	t.Run("elements", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		calls := 0
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Slice(&m.Values).Each(func(f *shared.Field[int]) {
				f.Check(func(int) bool { calls++; return false }, "failed").
					Check(func(int) bool { calls++; return false }, "skipped")
			})
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{Values: []int{-1, -2}})
		if len(errs) != 1 || errs[0].Location != "Values[0]" {
			t.Errorf("errors = %+v, want only the first failed element", errs)
		}
		if calls != 1 {
			t.Errorf("predicates called %d times, want once", calls)
		}
	})

	t.Run("slice rules", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		called := false
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Slice(&m.Values).Custom(func(context.Context, *shared.FieldCustomHelper, shared.Elems[int]) []shared.Error {
				return []shared.Error{{Message: "failed"}}
			}).Custom(func(context.Context, *shared.FieldCustomHelper, shared.Elems[int]) []shared.Error {
				called = true
				return nil
			})
		})
		if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 1 {
			t.Errorf("slice returned %+v", errs)
		}
		if called {
			t.Error("the next rule of the slice was called")
		}
	})
}

func TestStopFieldAfterFirstFailureMap(t *testing.T) {
	type model struct {
		Labels map[string]int
		Next   string
	}
	t.Run("elements", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		calls := 0
		Configure[model](v, func(b Configurator[model], m *model) {
			b.Map(&m.Labels).EachValue(func(f *shared.Field[int]) {
				f.Check(func(int) bool { calls++; return false }, "failed").
					Check(func(int) bool { calls++; return false }, "skipped")
			})
			b.Field(&m.Next).Check(func(string) bool { return false }, "next")
		})
		errs := v.ValidateTyped(context.Background(), &model{Labels: map[string]int{"a": 1, "b": 2}})
		if len(errs) != 2 || calls != 1 {
			t.Errorf("errors = %+v, predicate calls = %d, want one map error and the next field", errs, calls)
		}
	})

	t.Run("map rules", func(t *testing.T) {
		v := New(WithErrorMode(StopFieldAfterFirstFailure))
		called := false
		Configure[model](v, func(b Configurator[model], m *model) {
			b.Map(&m.Labels).Custom(func(context.Context, *shared.FieldCustomHelper, map[string]int) []shared.Error {
				return []shared.Error{{Message: "failed"}}
			}).Custom(func(context.Context, *shared.FieldCustomHelper, map[string]int) []shared.Error {
				called = true
				return nil
			})
		})
		if errs := v.ValidateTyped(context.Background(), &model{}); len(errs) != 1 {
			t.Errorf("map returned %+v", errs)
		}
		if called {
			t.Error("the next rule of the map was called")
		}
	})
}
