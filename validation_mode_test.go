package valigo

import (
	"context"
	"slices"
	"testing"

	"github.com/insei/valigo/shared"
)

type validationModeModel struct {
	First  string
	Second string
	Values []int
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

	v, calls = newValidationModeValidator(WithValidationMode(StopAfterFirstFailure))
	errs = v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 2 || errs[0].Message != "first-required" || errs[1].Message != "first-min" {
		t.Fatalf("StopAfterFirstFailure = %+v, want both errors of the first field", errs)
	}
	wantCalls = []string{"first-required", "first-min"}
	if !slices.Equal(*calls, wantCalls) {
		t.Errorf("StopAfterFirstFailure calls = %v, want %v", *calls, wantCalls)
	}
	if got := v.Validate(context.Background(), &validationModeModel{}); len(got) != 2 {
		t.Errorf("Validate returned %d errors, want 2", len(got))
	}

	v, calls = newValidationModeValidator(WithValidationMode(StopAfterFirstFailure))
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "okay", Second: "okay"}); len(errs) != 0 {
		t.Errorf("valid object returned %v", errs)
	}
	if len(*calls) != 4 {
		t.Errorf("valid object calls = %v, want every check", *calls)
	}
}

func TestValidationModeCanReset(t *testing.T) {
	v, _ := newValidationModeValidator(WithValidationMode(StopAfterFirstFailure), WithValidationMode(CollectSequential))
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

func TestStopAfterFirstFailureKeepsCustomErrors(t *testing.T) {
	v := New(WithValidationMode(StopAfterFirstFailure))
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
	if len(errs) != 2 || errs[0].Message != "first" || errs[1].Message != "second" {
		t.Errorf("Custom errors = %+v, want the complete returned list", errs)
	}
	if nextCalled {
		t.Error("the field after a failed struct Custom was called")
	}
}

func TestStopAfterFirstFailureKeepsCollectionErrors(t *testing.T) {
	v := New(WithValidationMode(StopAfterFirstFailure))
	nextCalled := false
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Slice(&m.Values).Each(func(f *shared.Field[int]) {
			f.Check(func(v int) bool { return v >= 0 }, "nonnegative").
				Check(func(v int) bool { return v%2 == 0 }, "even")
		})
		b.Field(&m.Second).Check(func(string) bool {
			nextCalled = true
			return false
		}, "next")
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{Values: []int{-1, -2}})
	if len(errs) != 3 || errs[0].Location != "Values[0]" || errs[1].Location != "Values[0]" || errs[2].Location != "Values[1]" {
		t.Errorf("collection errors = %+v, want all errors of the collection", errs)
	}
	if nextCalled {
		t.Error("the field after a failed collection was called")
	}
}

func TestStopAfterFirstFailureWithWhen(t *testing.T) {
	for _, test := range []struct {
		name string
		obj  validationModeModel
		want string
	}{
		{name: "false condition skips its field", obj: validationModeModel{}, want: "second"},
		{name: "true condition stops the following fields", obj: validationModeModel{First: "apply"}, want: "conditional"},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := New(WithValidationMode(StopAfterFirstFailure))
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
}

func TestStopAfterFirstFailureByValue(t *testing.T) {
	v, _ := newValidationModeValidator(WithValidationMode(StopAfterFirstFailure))
	if errs := v.ValidateTyped(context.Background(), validationModeModel{}); len(errs) != 2 {
		t.Errorf("value validation returned %+v, want both errors of the first field", errs)
	}
}

func TestStopAfterFirstFailureWithoutRules(t *testing.T) {
	v := New(WithValidationMode(StopAfterFirstFailure))
	Configure[validationModeModel](v, func(Configurator[validationModeModel], *validationModeModel) {})
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 0 {
		t.Errorf("empty pipeline returned %v", errs)
	}
	if errs := v.ValidateTyped(context.Background(), &struct{ Name string }{}); len(errs) != 0 {
		t.Errorf("unknown type returned %v", errs)
	}
}

func BenchmarkValidationMode(b *testing.B) {
	for _, mode := range []ValidationMode{CollectSequential, StopAfterFirstFailure} {
		name := "collect"
		if mode == StopAfterFirstFailure {
			name = "first-failure"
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
