package valigo

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/insei/valigo/shared"
)

type fieldFailureModel struct {
	First  string
	Second string
	Values []string
	Labels map[string]string
}

func TestStopFieldAfterFirstFailure(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	var calls []string
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Field(&m.First).Check(func(string) bool {
			calls = append(calls, "first")
			return false
		}, "first-error").Check(func(string) bool {
			calls = append(calls, "skipped")
			return false
		}, "skipped-error")
		b.Field(&m.Second).Check(func(string) bool {
			calls = append(calls, "second")
			return false
		}, "second-error")
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{})
	if !slices.Equal(calls, []string{"first", "second"}) {
		t.Fatalf("calls = %v, want the first rule of each field", calls)
	}
	if len(errs) != 2 || errs[0].Message != "first-error" || errs[1].Message != "second-error" {
		t.Fatalf("errors = %+v, want one error from each field", errs)
	}
}

func TestStopFieldValidObjectRunsEveryRule(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	calls := 0
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		for _, field := range []*shared.Field[string]{b.Field(&m.First), b.Field(&m.Second)} {
			field.Check(func(string) bool {
				calls++
				return true
			}, "first").Check(func(string) bool {
				calls++
				return true
			}, "second")
		}
	})
	if errs := v.ValidateTyped(context.Background(), &fieldFailureModel{}); len(errs) != 0 {
		t.Fatalf("valid object returned %+v", errs)
	}
	if calls != 4 {
		t.Fatalf("calls = %d, want all four rules", calls)
	}
}

func TestStopFieldKeepsCustomErrors(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	nextRule := false
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			return []shared.Error{{Message: "custom-1"}, {Message: "custom-2"}}
		}).Check(func(string) bool {
			nextRule = true
			return false
		}, "unexpected")
		b.Field(&m.Second).Check(func(string) bool { return false }, "second")
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{})
	if len(errs) != 3 || errs[0].Message != "custom-1" || errs[1].Message != "custom-2" || errs[2].Message != "second" {
		t.Fatalf("errors = %+v, want both Custom errors and the next field", errs)
	}
	if nextRule {
		t.Error("the rule after a failed Custom was called")
	}
}

func TestStopFieldAfterOr(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	nextRule := false
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Field(&m.First).Or(func(alternative *shared.Field[string]) {
			alternative.Check(func(string) bool { return false }, "first-alternative-1")
			alternative.Check(func(string) bool { return false }, "first-alternative-2")
		}, func(alternative *shared.Field[string]) {
			alternative.Check(func(string) bool { return false }, "second-alternative")
		}).Check(func(string) bool {
			nextRule = true
			return false
		}, "unexpected")
		b.Field(&m.Second).Check(func(string) bool { return false }, "second")
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{})
	if len(errs) != 3 || errs[0].Message != "first-alternative-1" || errs[1].Message != "first-alternative-2" || errs[2].Message != "second" {
		t.Fatalf("errors = %+v, want the first alternative and the next field", errs)
	}
	if nextRule {
		t.Error("the rule after a failed Or was called")
	}
}

func TestStopFieldSkipsConditionalField(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.When(func(context.Context, *fieldFailureModel) bool { return false }).
			Field(&m.First).Check(func(string) bool { return false }, "unexpected")
		b.Field(&m.Second).Check(func(string) bool { return false }, "second")
	})
	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{})
	if len(errs) != 1 || errs[0].Message != "second" {
		t.Fatalf("errors = %+v, want only the unconditional field", errs)
	}
}

func TestStopFieldStopsSliceAfterFirstFailure(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	var calls []string
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "previous-field")
		b.Slice(&m.Values).Each(func(field *shared.Field[string]) {
			field.Check(func(value string) bool {
				calls = append(calls, value+"-first")
				return false
			}, "first-rule")
			field.Check(func(value string) bool {
				calls = append(calls, value+"-skipped")
				return false
			}, "skipped-rule")
		})
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{Values: []string{"first-item", "later-item"}})
	if !slices.Equal(calls, []string{"first-item-first"}) {
		t.Fatalf("calls = %v, want only the first rule of the first invalid element", calls)
	}
	if len(errs) != 2 || errs[1].Location != "Values[0]" {
		t.Fatalf("errors = %+v, want the previous field error and Values[0]", errs)
	}
}

func TestStopFieldSkipsSliceElementsAfterCollectionError(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	eachCalled := false
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		slice := b.Slice(&m.Values).MaxLen(0)
		slice.Each(func(field *shared.Field[string]) {
			field.Check(func(string) bool {
				eachCalled = true
				return false
			}, "unexpected")
		})
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{Values: []string{"item"}})
	if len(errs) != 1 || errs[0].Location != "Values" {
		t.Fatalf("errors = %+v, want only the collection error", errs)
	}
	if eachCalled {
		t.Error("element rules ran after a collection-level error")
	}
}

func TestStopFieldStopsMapAfterFirstFailure(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	calls := 0
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "previous-field")
		b.Map(&m.Labels).EachValue(func(field *shared.Field[string]) {
			field.Check(func(string) bool {
				calls++
				return false
			}, "first-rule")
			field.Check(func(string) bool {
				t.Error("the second rule ran after a map value error")
				return false
			}, "skipped-rule")
		})
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{Labels: map[string]string{"a": "x", "b": "y"}})
	if calls != 1 {
		t.Fatalf("calls = %d, want only the first rule of the first invalid entry", calls)
	}
	if len(errs) != 2 || !strings.HasPrefix(errs[1].Location, "Labels[") {
		t.Fatalf("errors = %+v, want the previous field error and one indexed map error", errs)
	}
}

func TestStopFieldSkipsMapValuesAfterMapError(t *testing.T) {
	v := New(WithErrorMode(StopFieldAfterFirstFailure))
	eachCalled := false
	Configure[fieldFailureModel](v, func(b Configurator[fieldFailureModel], m *fieldFailureModel) {
		b.Map(&m.Labels).MaxLen(0).EachValue(func(field *shared.Field[string]) {
			field.Check(func(string) bool {
				eachCalled = true
				return false
			}, "unexpected")
		})
	})

	errs := v.ValidateTyped(context.Background(), &fieldFailureModel{Labels: map[string]string{"a": "x"}})
	if len(errs) != 1 || errs[0].Location != "Labels" {
		t.Fatalf("errors = %+v, want only the map error", errs)
	}
	if eachCalled {
		t.Error("map values ran after a map-level error")
	}
}
