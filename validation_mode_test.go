package valigo

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/insei/valigo/shared"
)

type validationModeModel struct {
	First  string
	Second string
	Choice string
	Values []int
	Labels map[string]int
}

func newValidationModeValidator(opts ...Option) (*Validator, *[]string) {
	v := New(opts...)
	var calls []string
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		addChecks := func(field *shared.Field[string], name string) {
			field.Check(func(v string) bool {
				calls = append(calls, name+"-required")
				return v != ""
			}, name+"-required").Check(func(v string) bool {
				calls = append(calls, name+"-min")
				return len(v) >= 3
			}, name+"-min")
		}
		addChecks(b.Field(&m.First), "first")
		addChecks(b.Field(&m.Second), "second")
	})
	return v, &calls
}

func TestValidationMode(t *testing.T) {
	v, calls := newValidationModeValidator()
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 4 {
		t.Fatalf("CollectSequential returned %d errors, want 4", len(errs))
	}
	wantCalls := []string{"first-required", "first-min", "second-required", "second-min"}
	if !slices.Equal(*calls, wantCalls) {
		t.Errorf("CollectSequential calls = %v, want %v", *calls, wantCalls)
	}

	v, calls = newValidationModeValidator(WithValidationMode(StopOnFirstError))
	errs = v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "first-required" || errs[0].Location != "First" {
		t.Fatalf("StopOnFirstError = %+v, want the first field error", errs)
	}
	if !slices.Equal(*calls, []string{"first-required"}) {
		t.Errorf("StopOnFirstError calls = %v, want only first-required", *calls)
	}
	if got := v.Validate(context.Background(), &validationModeModel{}); len(got) != 1 {
		t.Errorf("Validate returned %d errors, want 1", len(got))
	}

	v, calls = newValidationModeValidator(WithValidationMode(StopOnFirstError))
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "okay", Second: "okay"}); len(errs) != 0 {
		t.Errorf("valid object returned %v", errs)
	}
	if len(*calls) != 4 {
		t.Errorf("valid object calls = %v, want every check", *calls)
	}
}

func TestValidationModeCanReset(t *testing.T) {
	v, _ := newValidationModeValidator(WithValidationMode(StopOnFirstError), WithValidationMode(CollectSequential))
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 4 {
		t.Errorf("reset to CollectSequential returned %d errors, want 4", len(errs))
	}
}

func TestValidationModeRejectsUnknownValue(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithValidationMode accepted an unknown mode")
		}
	}()
	New(WithValidationMode(ValidationMode(255)))
}

func TestStopOnFirstErrorInStructCustom(t *testing.T) {
	v := New(WithValidationMode(StopOnFirstError))
	nextCalled := false
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Custom(func(context.Context, shared.StructCustomHelper, *validationModeModel) []shared.Error {
			return []shared.Error{{Message: "first"}, {Message: "second"}}
		})
		b.Field(&m.Second).Check(func(string) bool {
			nextCalled = true
			return false
		}, "next")
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "first" {
		t.Errorf("Custom errors = %+v, want only the first", errs)
	}
	if nextCalled {
		t.Error("the field after a failed struct Custom was called")
	}
}

func TestStopOnFirstErrorInSlice(t *testing.T) {
	v := New(WithValidationMode(StopOnFirstError))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Slice(&m.Values).Each(func(f *shared.Field[int]) {
			f.Check(func(v int) bool { return v >= 0 }, "nonnegative").
				Check(func(v int) bool { return v%2 == 0 }, "even")
		})
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{Values: []int{-1, -2}})
	if len(errs) != 1 || errs[0].Message != "nonnegative" || errs[0].Location != "Values[0]" {
		t.Errorf("slice errors = %+v, want only Values[0] nonnegative", errs)
	}
}

func TestStopOnFirstErrorInMap(t *testing.T) {
	v := New(WithValidationMode(StopOnFirstError))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Map(&m.Labels).EachValue(func(f *shared.Field[int]) {
			f.Check(func(v int) bool { return v >= 0 }, "nonnegative").
				Check(func(v int) bool { return v%2 == 0 }, "even")
		})
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{Labels: map[string]int{"a": -1, "b": -2}})
	if len(errs) != 1 || errs[0].Message != "nonnegative" || !strings.HasPrefix(errs[0].Location, "Labels[") {
		t.Errorf("map errors = %+v, want one located error", errs)
	}
}

func TestStopOnFirstErrorInOr(t *testing.T) {
	for _, pass := range []bool{true, false} {
		t.Run(map[bool]string{true: "second passes", false: "all fail"}[pass], func(t *testing.T) {
			v := New(WithValidationMode(StopOnFirstError))
			secondCalled, firstSecondCalled := false, false
			Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
				b.Field(&m.Choice).Or(func(alt *shared.Field[string]) {
					alt.Check(func(string) bool { return false }, "first").Check(func(string) bool {
						firstSecondCalled = true
						return false
					}, "first-second")
				}, func(alt *shared.Field[string]) {
					alt.Check(func(string) bool {
						secondCalled = true
						return pass
					}, "second")
				})
			})
			errs := v.ValidateTyped(context.Background(), &validationModeModel{})
			if !secondCalled {
				t.Error("the second alternative was not checked")
			}
			if firstSecondCalled {
				t.Error("the rule after the first error was not stopped")
			}
			if pass && len(errs) != 0 {
				t.Errorf("passing alternative returned %v", errs)
			}
			if !pass && (len(errs) != 1 || errs[0].Message != "first") {
				t.Errorf("failed alternatives returned %+v, want the first error", errs)
			}
		})
	}
}

func TestStopOnFirstErrorWithWhen(t *testing.T) {
	for _, test := range []struct {
		name string
		obj  validationModeModel
		want string
	}{
		{name: "false condition skips its field", obj: validationModeModel{}, want: "second"},
		{name: "true condition can stop validation", obj: validationModeModel{First: "apply"}, want: "conditional"},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := New(WithValidationMode(StopOnFirstError))
			Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
				b.When(func(_ context.Context, obj *validationModeModel) bool { return obj.First == "apply" }).
					Field(&m.First).Check(func(string) bool { return false }, "conditional")
				b.Field(&m.Second).Check(func(string) bool { return false }, "second")
			})
			errs := v.ValidateTyped(context.Background(), &test.obj)
			if len(errs) != 1 || errs[0].Message != test.want {
				t.Errorf("errors = %+v, want %q", errs, test.want)
			}
		})
	}

	t.Run("field condition follows its modifier", func(t *testing.T) {
		v := New(WithValidationMode(StopOnFirstError))
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Field(&m.First).Modify(func(v *string) { *v = "apply" }).
				When(func(_ context.Context, v string) bool { return v == "apply" }).
				Check(func(string) bool { return false }, "conditional")
		})
		obj := &validationModeModel{}
		errs := v.ValidateTyped(context.Background(), obj)
		if len(errs) != 1 || errs[0].Message != "conditional" || obj.First != "apply" {
			t.Errorf("errors = %+v, modified value = %q", errs, obj.First)
		}
	})
}

func TestStopOnFirstErrorByValue(t *testing.T) {
	v, _ := newValidationModeValidator(WithValidationMode(StopOnFirstError))
	if errs := v.ValidateTyped(context.Background(), validationModeModel{}); len(errs) != 1 || errs[0].Message != "first-required" {
		t.Errorf("value validation returned %+v, want the first error", errs)
	}
}

func TestStopOnFirstErrorInFieldCustom(t *testing.T) {
	v := New(WithValidationMode(StopOnFirstError))
	nextCalled := false
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			return []shared.Error{{Message: "first"}, {Message: "second"}}
		})
		b.Field(&m.Second).Check(func(string) bool {
			nextCalled = true
			return false
		}, "next")
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "first" {
		t.Errorf("field Custom errors = %+v, want only the first", errs)
	}
	if nextCalled {
		t.Error("the field after a failed field Custom was called")
	}
}

func BenchmarkValidationMode(b *testing.B) {
	for _, mode := range []ValidationMode{CollectSequential, StopOnFirstError} {
		name := "collect"
		if mode == StopOnFirstError {
			name = "first"
		}
		b.Run(name, func(b *testing.B) {
			v := New(WithValidationMode(mode))
			Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
				c.Field(&m.First).Check(func(v string) bool { return v != "" }, "first-required").
					Check(func(v string) bool { return len(v) >= 3 }, "first-min")
				c.Field(&m.Second).Check(func(v string) bool { return v != "" }, "second-required").
					Check(func(v string) bool { return len(v) >= 3 }, "second-min")
			})
			obj := &validationModeModel{}
			b.ReportAllocs()
			for b.Loop() {
				_ = v.Validate(context.Background(), obj)
			}
		})
	}
}
