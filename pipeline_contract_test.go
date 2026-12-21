package valigo

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/insei/valigo/shared"
)

func TestCollectErrorsPreservesCustomResultsAndOrder(t *testing.T) {
	v := New()
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			return []shared.Error{{Message: "first-custom-1"}, {Message: "first-custom-2"}}
		}).Check(func(string) bool { return false }, "first-check")
		b.Field(&m.Second).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			return []shared.Error{{Message: "second-custom-1"}, {Message: "second-custom-2"}}
		})
		b.Custom(func(context.Context, shared.StructCustomHelper, *validationModeModel) []shared.Error {
			return []shared.Error{{Message: "struct-custom-1"}, {Message: "struct-custom-2"}}
		})
	})

	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	got := make([]string, len(errs))
	for i, err := range errs {
		got[i] = err.Message
	}
	want := []string{
		"first-custom-1", "first-custom-2", "first-check",
		"second-custom-1", "second-custom-2",
		"struct-custom-1", "struct-custom-2",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("errors = %v, want %v", got, want)
	}
}

func TestValidatorConcurrentCalls(t *testing.T) {
	v := New()
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Check(func(v string) bool { return v != "" }, "required").
			Check(func(v string) bool { return len(v) >= 3 }, "min")
		b.Custom(func(ctx context.Context, h shared.StructCustomHelper, obj *validationModeModel) []shared.Error {
			if obj.Second == "invalid" {
				return []shared.Error{h.ErrorT(ctx, &obj.Second, obj.Second, "invalid")}
			}
			return nil
		})
	})

	const goroutines = 16
	const iterations = 50
	var wg sync.WaitGroup
	failures := make(chan string, goroutines)
	for i := range goroutines {
		wg.Go(func() {
			for j := range iterations {
				obj := &validationModeModel{First: "okay", Second: "okay"}
				want := 0
				if (i+j)%2 == 0 {
					obj.First = ""
					obj.Second = "invalid"
					want = 3
				}
				errs := v.ValidateTyped(context.Background(), obj)
				if len(errs) != want {
					failures <- fmt.Sprintf("goroutine %d, iteration %d: got %d errors, want %d", i, j, len(errs), want)
					return
				}
			}
		})
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}
