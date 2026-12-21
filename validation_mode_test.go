package valigo

import (
	"context"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insei/valigo/shared"
)

type validationModeModel struct {
	First  string
	Second string
	Third  string
	Fourth string
	Values []int
}

func newErrorModeValidator(opts ...Option) (*Validator, *[]string) {
	v := New(opts...)
	var calls []string
	var mu sync.Mutex
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		addChecks := func(field *shared.Field[string], name string) {
			field.Check(func(v string) bool {
				mu.Lock()
				calls = append(calls, name+"-required")
				mu.Unlock()
				return v != ""
			}, name+"-required").Check(func(v string) bool {
				mu.Lock()
				calls = append(calls, name+"-min")
				mu.Unlock()
				return len(v) >= 3
			}, name+"-min")
		}
		addChecks(b.Field(&m.First), "first")
		addChecks(b.Field(&m.Second), "second")
	})
	return v, &calls
}

func configureParallel[T any](v *Validator, configure func(Configurator[T], *T)) {
	Configure(v, func(b Configurator[T], m *T) {
		b.Parallel()
		configure(b, m)
	})
}

func TestErrorMode(t *testing.T) {
	v, calls := newErrorModeValidator()
	errs := v.ValidateTyped(context.Background(), &validationModeModel{})
	if len(errs) != 4 {
		t.Fatalf("CollectErrors returned %d errors, want 4", len(errs))
	}
	wantCalls := []string{"first-required", "first-min", "second-required", "second-min"}
	if !slices.Equal(*calls, wantCalls) {
		t.Errorf("CollectErrors calls = %v, want %v", *calls, wantCalls)
	}

	v, calls = newErrorModeValidator(WithErrorMode(StopAfterFirstFailure))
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

	v, calls = newErrorModeValidator(WithErrorMode(StopAfterFirstFailure))
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "okay", Second: "okay"}); len(errs) != 0 {
		t.Errorf("valid object returned %v", errs)
	}
	if len(*calls) != 4 {
		t.Errorf("valid object calls = %v, want every check", *calls)
	}
}

func TestCollectParallel(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })
	v := New()
	var started sync.WaitGroup
	started.Add(2)
	release := make(chan struct{})
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			started.Done()
			<-release
			return []shared.Error{{Message: "first-1"}, {Message: "first-2"}}
		})
		b.Field(&m.Second).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			started.Done()
			<-release
			return []shared.Error{{Message: "second-1"}, {Message: "second-2"}}
		})
	})
	done := make(chan []shared.Error, 1)
	go func() { done <- v.ValidateTyped(context.Background(), &validationModeModel{}) }()
	allStarted := make(chan struct{})
	go func() {
		started.Wait()
		close(allStarted)
	}()
	select {
	case <-allStarted:
	case <-time.After(5 * time.Second):
		close(release)
		<-done
		t.Fatal("fields did not run concurrently")
	}
	close(release)
	select {
	case errs := <-done:
		var messages []string
		for _, err := range errs {
			messages = append(messages, err.Message)
		}
		want := []string{"first-1", "first-2", "second-1", "second-2"}
		if !slices.Equal(messages, want) {
			t.Errorf("parallel errors = %v, want configuration order %v", messages, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("parallel validation did not finish")
	}
}

func TestCollectParallelNoRules(t *testing.T) {
	for _, mode := range []ErrorMode{CollectErrors, StopAfterFirstFailure} {
		v := New(WithErrorMode(mode))
		configureParallel(v, func(Configurator[validationModeModel], *validationModeModel) {})
		if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 0 {
			t.Errorf("empty parallel pipeline returned %v", errs)
		}
	}
}

func TestCollectParallelWhen(t *testing.T) {
	for _, test := range []struct {
		name     string
		obj      validationModeModel
		wantErrs int
	}{
		{name: "condition applies", obj: validationModeModel{First: "apply"}, wantErrs: 2},
		{name: "condition skips both fields", obj: validationModeModel{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := New()
			var calls atomic.Int32
			configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
				conditional := b.When(func(_ context.Context, obj *validationModeModel) bool {
					calls.Add(1)
					return obj.First == "apply"
				})
				conditional.Field(&m.First).Check(func(string) bool { return false }, "first")
				conditional.Field(&m.Second).Check(func(string) bool { return false }, "second")
			})
			errs := v.ValidateTyped(context.Background(), &test.obj)
			if len(errs) != test.wantErrs {
				t.Errorf("parallel When returned %d errors, want %d", len(errs), test.wantErrs)
			}
			if test.wantErrs == 2 && (errs[0].Message != "first" || errs[1].Message != "second") {
				t.Errorf("parallel When changed error order: %+v", errs)
			}
			if got := calls.Load(); got != 2 {
				t.Errorf("When was called %d times, want once per field", got)
			}
		})
	}
}

func TestCollectParallelFieldWhen(t *testing.T) {
	v := New()
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		for _, field := range []*shared.Field[string]{b.Field(&m.First), b.Field(&m.Second)} {
			field.Modify(func(v *string) { *v = "apply" }).
				When(func(_ context.Context, v string) bool { return v == "apply" }).
				Check(func(string) bool { return false }, "modified")
		}
	})
	obj := &validationModeModel{}
	errs := v.ValidateTyped(context.Background(), obj)
	if len(errs) != 2 || errs[0].Location != "First" || errs[1].Location != "Second" || obj.First != "apply" || obj.Second != "apply" {
		t.Errorf("parallel field When errors = %+v, object = %+v", errs, obj)
	}
}

func TestParallelStopAfterFirstFailure(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(previous) })
	v := New(WithErrorMode(StopAfterFirstFailure))
	var started sync.WaitGroup
	started.Add(2)
	release := make(chan struct{})
	pendingCalled := false
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			started.Done()
			<-release
			return []shared.Error{{Message: "first-1"}, {Message: "first-2"}}
		})
		b.Field(&m.Second).Custom(func(context.Context, *shared.FieldCustomHelper, string) []shared.Error {
			started.Done()
			<-release
			return []shared.Error{{Message: "second-1"}, {Message: "second-2"}, {Message: "second-3"}}
		})
		b.Custom(func(context.Context, shared.StructCustomHelper, *validationModeModel) []shared.Error {
			pendingCalled = true
			return []shared.Error{{Message: "pending"}}
		})
	})
	done := make(chan []shared.Error, 1)
	go func() { done <- v.ValidateTyped(context.Background(), &validationModeModel{}) }()
	allStarted := make(chan struct{})
	go func() {
		started.Wait()
		close(allStarted)
	}()
	select {
	case <-allStarted:
	case <-time.After(5 * time.Second):
		close(release)
		<-done
		t.Fatal("parallel fail-fast fields did not start")
	}
	close(release)
	select {
	case errs := <-done:
		var messages []string
		for _, err := range errs {
			messages = append(messages, err.Message)
		}
		first := []string{"first-1", "first-2"}
		second := []string{"second-1", "second-2", "second-3"}
		if !slices.Equal(messages, first) && !slices.Equal(messages, second) {
			t.Errorf("parallel fail-fast errors = %v, want one complete function result", messages)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("parallel fail-fast validation did not finish")
	}
	if pendingCalled {
		t.Error("a pending function ran after a concurrent failure")
	}
}

func TestParallelStopAfterFirstFailureValid(t *testing.T) {
	v := New(WithErrorMode(StopAfterFirstFailure))
	var calls atomic.Int32
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		for _, field := range []*shared.Field[string]{b.Field(&m.First), b.Field(&m.Second)} {
			field.Check(func(v string) bool {
				calls.Add(1)
				return v != ""
			}, "required")
		}
	})
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "okay", Second: "okay"}); len(errs) != 0 {
		t.Errorf("valid parallel fail-fast object returned %v", errs)
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("valid parallel fail-fast called %d functions, want 2", got)
	}
}

func TestErrorModeCanReset(t *testing.T) {
	v, _ := newErrorModeValidator(WithErrorMode(StopAfterFirstFailure), WithErrorMode(CollectErrors))
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 4 {
		t.Errorf("reset to CollectErrors returned %d errors, want 4", len(errs))
	}
}

func TestErrorModeRejectsUnknownValue(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithErrorMode accepted an unknown mode")
		}
	}()
	New(WithErrorMode(ErrorMode(255)))
}

func TestStopAfterFirstFailureKeepsCustomErrors(t *testing.T) {
	v := New(WithErrorMode(StopAfterFirstFailure))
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
	v := New(WithErrorMode(StopAfterFirstFailure))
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
			v := New(WithErrorMode(StopAfterFirstFailure))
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
	v, _ := newErrorModeValidator(WithErrorMode(StopAfterFirstFailure))
	if errs := v.ValidateTyped(context.Background(), validationModeModel{}); len(errs) != 2 {
		t.Errorf("value validation returned %+v, want both errors of the first field", errs)
	}
}

func TestStopAfterFirstFailureWithoutRules(t *testing.T) {
	v := New(WithErrorMode(StopAfterFirstFailure))
	Configure[validationModeModel](v, func(Configurator[validationModeModel], *validationModeModel) {})
	if errs := v.ValidateTyped(context.Background(), &validationModeModel{}); len(errs) != 0 {
		t.Errorf("empty pipeline returned %v", errs)
	}
	if errs := v.ValidateTyped(context.Background(), &struct{ Name string }{}); len(errs) != 0 {
		t.Errorf("unknown type returned %v", errs)
	}
}

func TestFinalizedFieldsPreserveOrder(t *testing.T) {
	for _, mode := range []ErrorMode{CollectErrors, StopAfterFirstFailure} {
		v := New(WithErrorMode(mode))
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.Field(&m.First).Check(func(string) bool { return false }, "first-1").
				Check(func(string) bool { return false }, "first-2").
				Check(func(string) bool { return false }, "first-3")
			b.Custom(func(ctx context.Context, h shared.StructCustomHelper, obj *validationModeModel) []shared.Error {
				return []shared.Error{h.ErrorT(ctx, &obj.First, obj.First, "custom")}
			})
			b.Field(&m.Second).Check(func(string) bool { return false }, "second-1").
				Check(func(string) bool { return false }, "second-2").
				Check(func(string) bool { return false }, "second-3")
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{})
		codes := make([]string, len(errs))
		for i := range errs {
			codes[i] = errs[i].Code
		}
		want := []string{"first-1", "first-2", "first-3"}
		if mode == CollectErrors {
			want = append(want, "custom", "second-1", "second-2", "second-3")
		}
		if !slices.Equal(codes, want) {
			t.Errorf("mode %d error order = %v, want %v", mode, codes, want)
		}
	}
}

func TestStopAfterFirstFailureWithFinalizedWhen(t *testing.T) {
	for _, apply := range []bool{false, true} {
		v := New(WithErrorMode(StopAfterFirstFailure))
		Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
			b.When(func(_ context.Context, obj *validationModeModel) bool { return obj.First == "apply" }).
				Field(&m.Second).Check(func(string) bool { return false }, "conditional-1").
				Check(func(string) bool { return false }, "conditional-2").
				Check(func(string) bool { return false }, "conditional-3")
			b.Field(&m.Third).Check(func(string) bool { return false }, "next")
		})
		obj := &validationModeModel{}
		if apply {
			obj.First = "apply"
		}
		errs := v.ValidateTyped(context.Background(), obj)
		want := []string{"next"}
		if apply {
			want = []string{"conditional-1", "conditional-2", "conditional-3"}
		}
		codes := make([]string, len(errs))
		for i := range errs {
			codes[i] = errs[i].Code
		}
		if !slices.Equal(codes, want) {
			t.Errorf("apply %t error codes = %v, want %v", apply, codes, want)
		}
	}
}

func BenchmarkErrorMode(b *testing.B) {
	tests := []struct {
		name      string
		parallel  bool
		errorMode ErrorMode
	}{
		{name: "collect"},
		{name: "parallel", parallel: true},
		{name: "first-failure", errorMode: StopAfterFirstFailure},
		{name: "parallel-first-failure", parallel: true, errorMode: StopAfterFirstFailure},
		{name: "per-field", errorMode: StopFieldAfterFirstFailure},
		{name: "parallel-per-field", parallel: true, errorMode: StopFieldAfterFirstFailure},
	}
	for _, test := range tests {
		b.Run(test.name, func(b *testing.B) {
			v := New(WithErrorMode(test.errorMode))
			Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
				if test.parallel {
					c.Parallel()
				}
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

func BenchmarkParallelValidation(b *testing.B) {
	tests := []struct {
		name     string
		parallel bool
	}{
		{name: "sequential"},
		{name: "parallel", parallel: true},
	}
	for _, test := range tests {
		b.Run(test.name, func(b *testing.B) {
			v := New()
			Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
				if test.parallel {
					c.Parallel()
				}
				check := func(v string) bool {
					sum := 0
					for i := 0; i < 100000; i++ {
						sum += i * len(v)
					}
					return sum >= 0
				}
				c.Field(&m.First).Check(check, "first")
				c.Field(&m.Second).Check(check, "second")
				c.Field(&m.Third).Check(check, "third")
				c.Field(&m.Fourth).Check(check, "fourth")
			})
			obj := &validationModeModel{First: "okay", Second: "okay", Third: "okay", Fourth: "okay"}
			b.ReportAllocs()
			for b.Loop() {
				_ = v.Validate(context.Background(), obj)
			}
		})
	}
}
