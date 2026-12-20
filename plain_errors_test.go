package valigo

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/insei/valigo/rules/str"
	"github.com/insei/valigo/shared"
)

func TestPlainErrors(t *testing.T) {
	tests := []struct {
		name      string
		parallel  bool
		errorMode ErrorMode
	}{
		{name: "sequential"},
		{name: "parallel", parallel: true},
		{name: "first failure", errorMode: StopAfterFirstFailure},
		{name: "parallel first failure", parallel: true, errorMode: StopAfterFirstFailure},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			v := New(WithPlainErrors(), WithErrorMode(test.errorMode))
			configure := func(b Configurator[validationModeModel], m *validationModeModel) {
				b.Field(&m.First).Check(func(string) bool { return false }, "invalid")
				b.Field(&m.Second).Check(func(string) bool { return false }, "invalid")
			}
			if test.parallel {
				configureParallel(v, configure)
			} else {
				Configure(v, configure)
			}
			errs := v.ValidateTyped(context.Background(), &validationModeModel{})
			want := 2
			if test.errorMode == StopAfterFirstFailure {
				want = 1
			}
			if len(errs) != want {
				t.Fatalf("got %d errors, want %d", len(errs), want)
			}
			for _, err := range errs {
				if err.Message != "invalid" || err.Location != "" || err.Value != nil || err.Code != "" || err.Params != nil {
					t.Errorf("plain error contains metadata: %+v", err)
				}
			}
			transformed := v.Validate(context.Background(), &validationModeModel{})
			if len(transformed) != want || transformed[0].Error() != "invalid" {
				t.Errorf("plain Validate = %v", transformed)
			}
		})
	}
}

func TestPlainErrorsFromCustom(t *testing.T) {
	v := New(WithPlainErrors())
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Custom(func(ctx context.Context, h shared.StructCustomHelper, obj *validationModeModel) []shared.Error {
			return []shared.Error{h.ErrorT(ctx, &obj.First, obj.First, "custom")}
		})
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "custom" || errs[0].Location != "" || errs[0].Value != nil || errs[0].Code != "" {
		t.Errorf("custom plain error = %+v", errs)
	}
}

func TestCustomTransformerRetainsErrors(t *testing.T) {
	var retained []shared.Error
	v := New(WithPlainErrors(), WithErrorsTransformer(func(errs []shared.Error) []error {
		retained = errs
		return []error{errors.New(errs[0].Message)}
	}))
	configure := func(message string) {
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Field(&m.First).Check(func(string) bool { return false }, message)
		})
	}
	configure("first")
	if got := v.Validate(context.Background(), &validationModeModel{}); len(got) != 1 || got[0].Error() != "first" {
		t.Fatalf("custom transform = %v", got)
	}
	first := retained
	configure("second")
	_ = v.Validate(context.Background(), &validationModeModel{})
	if first[0].Message != "first" {
		t.Errorf("the retained error was cleared: %+v", first[0])
	}
	if retained[0].Message != "second" {
		t.Errorf("second transform = %+v", retained[0])
	}
}

func BenchmarkPlainErrors(b *testing.B) {
	for _, count := range []int{1, 4, 25} {
		b.Run(fmt.Sprintf("errors=%d", count), func(b *testing.B) {
			for _, plain := range []bool{false, true} {
				name := "typed"
				if plain {
					name = "plain"
				}
				b.Run(name, func(b *testing.B) {
					for _, read := range []bool{false, true} {
						name := "validate"
						if read {
							name = "read"
						}
						b.Run(name, func(b *testing.B) {
							v := New()
							if plain {
								v = New(WithPlainErrors())
							}
							Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
								for range count {
									c.Field(&m.First).As(str.Of).MinLen(3)
								}
							})
							obj := &validationModeModel{}
							b.ReportAllocs()
							for b.Loop() {
								errs := v.ValidateTyped(context.Background(), obj)
								if read {
									for _, err := range errs {
										_ = err.Error()
									}
								}
							}
						})
					}
				})
			}
		})
	}
}

func BenchmarkPlainValidate(b *testing.B) {
	for _, plain := range []bool{false, true} {
		name := "typed"
		if plain {
			name = "plain"
		}
		b.Run(name, func(b *testing.B) {
			v := New()
			if plain {
				v = New(WithPlainErrors())
			}
			Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
				for range 25 {
					c.Field(&m.First).As(str.Of).MinLen(3)
				}
			})
			obj := &validationModeModel{}
			b.ReportAllocs()
			for b.Loop() {
				_ = v.Validate(context.Background(), obj)
			}
		})
	}
}
