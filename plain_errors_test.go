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
			v := New(WithErrorFields(PlainErrorFields), WithErrorMode(test.errorMode))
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
			wantLocations := []string{"First"}
			if test.errorMode != StopAfterFirstFailure {
				wantLocations = []string{"First", "Second"}
			}
			if test.parallel && test.errorMode == StopAfterFirstFailure {
				if location := errs[0].Location; location != "First" && location != "Second" {
					t.Fatalf("unexpected parallel winner location: %q", location)
				} else {
					wantLocations[0] = location
				}
			}
			for i, err := range errs {
				if err.Message != "invalid" || err.Location != wantLocations[i] || err.Value != nil || err.Code != "" || err.Params != nil {
					t.Errorf("plain error contains unexpected metadata: %+v", err)
				}
			}
			transformed := v.Validate(context.Background(), &validationModeModel{})
			if len(transformed) != want {
				t.Fatalf("plain Validate returned %d errors, want %d", len(transformed), want)
			}
			gotMessage := transformed[0].Error()
			if test.parallel && test.errorMode == StopAfterFirstFailure {
				if gotMessage != "invalid (First)" && gotMessage != "invalid (Second)" {
					t.Errorf("plain Validate = %v", transformed)
				}
				return
			}
			wantMessage := "invalid (" + wantLocations[0] + ")"
			if gotMessage != wantMessage {
				t.Errorf("plain Validate = %v, want %q", transformed, wantMessage)
			}
		})
	}
}

func TestPlainErrorsFromCustom(t *testing.T) {
	v := New(WithErrorFields(PlainErrorFields))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Custom(func(ctx context.Context, h shared.StructCustomHelper, obj *validationModeModel) []shared.Error {
			return []shared.Error{h.ErrorT(ctx, &obj.First, obj.First, "custom")}
		})
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "custom" || errs[0].Location != "First" || errs[0].Value != nil || errs[0].Code != "" {
		t.Errorf("custom plain error = %+v", errs)
	}
}

func TestCustomTransformerRetainsErrors(t *testing.T) {
	var retained []shared.Error
	v := New(WithErrorFields(PlainErrorFields), WithErrorsTransformer(func(errs []shared.Error) []error {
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

type countingErrorTranslator struct {
	calls int
}

func (t *countingErrorTranslator) ErrorT(_ context.Context, format string, _ ...any) error {
	t.calls++
	return errors.New(format)
}

func (t *countingErrorTranslator) T(_ context.Context, format string, _ ...any) string {
	t.calls++
	return format
}

func TestStructuredErrorFields(t *testing.T) {
	tr := &countingErrorTranslator{}
	v := New(WithTranslator(tr), WithErrorFields(StructuredErrorFields))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).As(str.Of).MinLen(3)
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "x"})
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1", len(errs))
	}
	err := errs[0]
	if err.Message != "" || err.Location != "First" || err.Value != "x" || err.Code != "string.min_len" || err.Params["min"] != 3 {
		t.Errorf("structured error = %+v", err)
	}
	if tr.calls != 0 {
		t.Error("structured mode translated a message")
	}
	if got := err.Error(); got != "string.min_len (First: x)" {
		t.Errorf("structured Error() = %q", got)
	}
}

func TestCustomErrorFields(t *testing.T) {
	v := New(WithErrorFields(ErrorLocation | ErrorCode))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "invalid")
	})
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "" || errs[0].Location != "First" || errs[0].Value != nil || errs[0].Code != "invalid" || errs[0].Params != nil {
		t.Errorf("custom error fields = %+v", errs)
	}
}

func TestErrorFieldsRejectsUnknownBits(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithErrorFields accepted unknown bits")
		}
	}()
	New(WithErrorFields(ErrorFields(255)))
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
								v = New(WithErrorFields(PlainErrorFields))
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
				v = New(WithErrorFields(PlainErrorFields))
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
