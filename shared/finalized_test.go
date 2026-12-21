package shared

import (
	"context"
	"testing"

	"github.com/insei/valigo/translator"
)

func finalizedTestField[T any](t *testing.T, path string, h Helper, obj *sample, configure func(*Field[T]), stopField ...bool) []Error {
	t.Helper()
	if h == nil {
		h = &plainErrorTestHelper{errorPlanTestHelper: &errorPlanTestHelper{}, fields: TypedErrorFields}
	}
	var r rules
	var finalizers []func()
	add := func(fn ValidationFn) func(ValidationFn) {
		r.add(fn)
		index := len(r) - 1
		return func(fn ValidationFn) { r[index] = fn }
	}
	f := NewValueFieldFinalized[T](sampleField(t, path), h, sampleFields, add, func(fn func()) {
		finalizers = append(finalizers, fn)
	}, nil, stopField...)
	configure(f)
	for _, finalize := range finalizers {
		finalize()
	}
	return r.validateFull(obj)
}

func requireValues(t *testing.T, errs []Error, want ...any) {
	t.Helper()
	if len(errs) != len(want) {
		t.Fatalf("got %d errors, want %d: %+v", len(errs), len(want), errs)
	}
	for i := range errs {
		if errs[i].Value != want[i] {
			t.Errorf("error %d value = %v (%T), want %v (%T)", i, errs[i].Value, errs[i].Value, want[i], want[i])
		}
	}
}

func TestFinalizedField(t *testing.T) {
	t.Run("eager", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			f.Check(func(string) bool { return false }, "invalid")
		})
		requireValues(t, errs, "x")
	})

	t.Run("deferred", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			for range 3 {
				f.Check(func(string) bool { return false }, "invalid")
			}
		})
		requireValues(t, errs, "x", "x", "x")
	})

	t.Run("valid deferred", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			for range 3 {
				f.Check(func(string) bool { return true }, "invalid")
			}
		})
		requireValues(t, errs)
	})

	t.Run("custom between checks", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			f.Check(func(string) bool { return false }, "first")
			f.Custom(func(ctx context.Context, h *FieldCustomHelper, value string) []Error {
				return []Error{h.ErrorT(ctx, value, "custom")}
			})
			f.Check(func(string) bool { return false }, "second")
			f.Check(func(string) bool { return false }, "third")
		})
		requireValues(t, errs, "x", "x", "x", "x")
	})

	t.Run("or between checks", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			f.Check(func(string) bool { return false }, "first")
			f.Or(func(alt *Field[string]) {
				alt.Check(func(string) bool { return false }, "alternative")
			})
			f.Check(func(string) bool { return false }, "second")
			f.Check(func(string) bool { return false }, "third")
		})
		requireValues(t, errs, "x", "x", "x", "x")
	})

	t.Run("modify", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "original"}, func(f *Field[string]) {
			f.Check(func(string) bool { return false }, "first").
				Check(func(string) bool { return false }, "second").
				Modify(func(v *string) { *v = "modified" }).
				Check(func(string) bool { return false }, "third")
		})
		requireValues(t, errs, "original", "original", "modified")
	})

	t.Run("required nil", func(t *testing.T) {
		errs := finalizedTestField(t, "TextPtr", nil, &sample{}, func(f *Field[*string]) {
			for range 3 {
				Deref(f).Required(func(string) bool { return false }, "required")
			}
		})
		requireValues(t, errs, nil, nil, nil)
	})

	t.Run("required valid", func(t *testing.T) {
		value := "x"
		errs := finalizedTestField(t, "TextPtr", nil, &sample{TextPtr: &value}, func(f *Field[*string]) {
			for range 3 {
				Deref(f).Required(func(string) bool { return true }, "required")
			}
		})
		requireValues(t, errs)
	})
}

func TestFinalizedFieldConversions(t *testing.T) {
	t.Run("retype", func(t *testing.T) {
		type named string
		errs := finalizedTestField(t, "Label", nil, &sample{Label: "value"}, func(f *Field[named]) {
			f.Check(func(named) bool { return false }, "base-before")
			Retype[named, string](f).Check(func(string) bool { return false }, "converted")
			f.Check(func(named) bool { return false }, "base-after")
		})
		requireValues(t, errs, named("value"), "value", named("value"))
	})

	t.Run("deref", func(t *testing.T) {
		value := "x"
		errs := finalizedTestField(t, "TextPtr", nil, &sample{TextPtr: &value}, func(f *Field[*string]) {
			for range 3 {
				Deref(f).Check(func(string) bool { return false }, "invalid")
			}
		})
		requireValues(t, errs, "x", "x", "x")
	})

	t.Run("deref nil", func(t *testing.T) {
		errs := finalizedTestField(t, "TextPtr", nil, &sample{}, func(f *Field[*string]) {
			for range 3 {
				Deref(f).Check(func(string) bool { return false }, "invalid")
			}
		})
		requireValues(t, errs)
	})

	t.Run("retype stops after failure", func(t *testing.T) {
		called := false
		errs := finalizedTestField(t, "Label", nil, &sample{Label: "value"}, func(f *Field[label]) {
			Retype[label, string](f).Check(func(string) bool { return false }, "failed").
				Check(func(string) bool { called = true; return false }, "skipped")
			f.Check(func(label) bool { called = true; return false }, "also skipped")
		}, true)
		requireValues(t, errs, "value")
		if called {
			t.Error("a converted field ran a rule after a failure")
		}
	})
}

func TestFinalizedFieldWhen(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		count int
	}{
		{name: "skip", value: "skip"},
		{name: "apply", value: "apply", count: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			errs := finalizedTestField(t, "Text", nil, &sample{Text: test.value}, func(f *Field[string]) {
				conditional := f.When(func(_ context.Context, value string) bool { return value == "apply" })
				for range 3 {
					conditional.Check(func(string) bool { return false }, "invalid")
				}
			})
			if len(errs) != test.count {
				t.Errorf("got %d errors, want %d", len(errs), test.count)
			}
		})
	}

	t.Run("eager", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "apply"}, func(f *Field[string]) {
			f.When(func(_ context.Context, value string) bool { return value == "apply" }).
				Check(func(string) bool { return false }, "invalid")
		})
		requireValues(t, errs, "apply")
	})

	t.Run("custom", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "apply"}, func(f *Field[string]) {
			f.When(func(_ context.Context, value string) bool { return value == "apply" }).
				Custom(func(ctx context.Context, h *FieldCustomHelper, value string) []Error {
					return []Error{h.ErrorT(ctx, value, "custom")}
				})
		})
		requireValues(t, errs, "apply")
	})
}

func TestFinalizedFieldCheckWith(t *testing.T) {
	t.Run("failure", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x", Label2: "y"}, func(f *Field[string]) {
			for range 3 {
				f.CheckWith(&sampleModel.Label2, func(v, other string) bool { return v == other }, "equal")
			}
		})
		requireValues(t, errs, "x", "x", "x")
	})

	t.Run("valid", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x", Label2: "x"}, func(f *Field[string]) {
			for range 3 {
				f.CheckWith(&sampleModel.Label2, func(v, other string) bool { return v == other }, "equal")
			}
		})
		requireValues(t, errs)
	})

	t.Run("absent value", func(t *testing.T) {
		errs := finalizedTestField(t, "TextPtr", nil, &sample{}, func(f *Field[*string]) {
			for range 3 {
				Deref(f).CheckWith(&sampleModel.Label2, func(v, other string) bool { return v == other }, "equal")
			}
		})
		requireValues(t, errs)
	})

	t.Run("absent other", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			for range 3 {
				f.CheckWith(&sampleModel.Inner.Text, func(v, other string) bool { return v == other }, "equal")
			}
		})
		requireValues(t, errs)
	})
}

func TestFinalizedFieldPreparedMessages(t *testing.T) {
	storage := translator.NewInMemStorage()
	msg := M("invalid", "invalid")
	prepared := translator.New(translator.WithStorage(storage)).(translator.Preparer).Prepare(msg.Key, msg.Args, msg.Params)
	for _, fields := range []ErrorFields{TypedErrorFields, StructuredErrorFields} {
		h := &plainErrorTestHelper{errorPlanTestHelper: &errorPlanTestHelper{}, fields: fields, prepared: prepared}
		errs := finalizedTestField(t, "Text", h, &sample{Text: "x"}, func(f *Field[string]) {
			for range 3 {
				f.Check(func(string) bool { return false }, "invalid")
			}
		})
		requireValues(t, errs, "x", "x", "x")
	}
}

func TestFinalizedFieldSlicePtr(t *testing.T) {
	errs := finalizedTestField(t, "TextsPtr", nil, &sample{}, func(f *Field[*[]string]) {
		SlicePtr(f).Required()
	})
	requireValues(t, errs, nil)
}

func TestDeferredErrorValueHelpers(t *testing.T) {
	first, second := "first", "second"
	marker := deferredErrorValue[string](&first)
	errs := []Error{
		{Value: marker},
		{Value: deferredErrorValueOf(&first, []Error{{Value: marker}})},
		{Value: "already materialized"},
		{Value: deferredErrorValue[string](&second)},
	}
	materializeErrorValues[string](errs)
	requireValues(t, errs, "first", "first", "already materialized", "second")

	plain := Error{Value: "plain"}
	materializeErrorValue[string](&plain)
	if plain.Value != "plain" {
		t.Errorf("materializeErrorValue changed a concrete value: %v", plain.Value)
	}
	materializeErrorValues[string](nil)

	var f Field[string]
	if f.planGroup() == nil || f.planGroup() != f.plans {
		t.Error("planGroup did not initialize and retain the group")
	}
}

func TestFinalizedFieldStopsAfterFailure(t *testing.T) {
	t.Run("eager", func(t *testing.T) {
		called := false
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			f.Check(func(string) bool { return false }, "first")
			f.Check(func(string) bool { called = true; return false }, "skipped")
		}, true)
		requireValues(t, errs, "x")
		if called {
			t.Error("the eager field ran a rule after a failure")
		}
	})

	t.Run("deferred custom errors", func(t *testing.T) {
		called := false
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			f.Custom(func(context.Context, *FieldCustomHelper, string) []Error {
				return []Error{{Message: "one"}, {Message: "two"}}
			})
			for range 3 {
				f.Check(func(string) bool { called = true; return false }, "skipped")
			}
		}, true)
		if len(errs) != 2 || errs[0].Message != "one" || errs[1].Message != "two" {
			t.Errorf("custom errors = %+v", errs)
		}
		if called {
			t.Error("the deferred field ran a rule after a failure")
		}
	})

	t.Run("valid", func(t *testing.T) {
		errs := finalizedTestField(t, "Text", nil, &sample{Text: "x"}, func(f *Field[string]) {
			for range 3 {
				f.Check(func(string) bool { return true }, "valid")
			}
		}, true)
		requireValues(t, errs)
	})
}

func TestStopCollectionAfterFirstFailure(t *testing.T) {
	t.Run("slice elements", func(t *testing.T) {
		var r rules
		calls := 0
		s := NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil, true)
		s.Each(func(f *Field[string]) {
			f.Check(func(string) bool { calls++; return false }, "failed").
				Check(func(string) bool { calls++; return false }, "skipped")
		})
		errs := r.validateFull(&sample{Texts: []string{"a", "b"}})
		if len(errs) != 1 || errs[0].Location != "Texts[0]" || calls != 1 {
			t.Errorf("errors = %+v, calls = %d", errs, calls)
		}
	})

	t.Run("slice rules", func(t *testing.T) {
		var r rules
		called := false
		s := NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil, true)
		s.Custom(func(context.Context, *FieldCustomHelper, Elems[string]) []Error {
			return []Error{{Message: "failed"}}
		}).Custom(func(context.Context, *FieldCustomHelper, Elems[string]) []Error {
			called = true
			return nil
		})
		errs := r.validateFull(&sample{})
		if len(errs) != 1 || called {
			t.Errorf("errors = %+v, next rule called = %t", errs, called)
		}
	})

	t.Run("map elements", func(t *testing.T) {
		var r rules
		calls := 0
		m := NewMapFieldConfigurator[string, string](mapsFields(&mapsModel.Labels), pathHelper{}, mapsFields, r.add, nil, true)
		m.EachValue(func(f *Field[string]) {
			f.Check(func(string) bool { calls++; return false }, "failed").
				Check(func(string) bool { calls++; return false }, "skipped")
		})
		errs := r.validateFull(&mapsSample{Labels: map[string]string{"a": "x", "b": "y"}})
		if len(errs) != 1 || calls != 1 {
			t.Errorf("errors = %+v, calls = %d", errs, calls)
		}
	})

	t.Run("map rules", func(t *testing.T) {
		var r rules
		called := false
		m := NewMapFieldConfigurator[string, string](mapsFields(&mapsModel.Labels), pathHelper{}, mapsFields, r.add, nil, true)
		m.Custom(func(context.Context, *FieldCustomHelper, map[string]string) []Error {
			return []Error{{Message: "failed"}}
		}).Custom(func(context.Context, *FieldCustomHelper, map[string]string) []Error {
			called = true
			return nil
		})
		errs := r.validateFull(&mapsSample{Labels: map[string]string{"a": "x"}})
		if len(errs) != 1 || called {
			t.Errorf("errors = %+v, next rule called = %t", errs, called)
		}
	})
}

func TestStopMapNilAndSort(t *testing.T) {
	t.Run("nil map", func(t *testing.T) {
		var r rules
		m := NewMapFieldConfigurator[string, bool](mapsFields(&mapsModel.Inner.Tags), pathHelper{}, mapsFields, r.add, nil, true)
		m.EachValue(func(f *Field[bool]) {
			f.Check(func(bool) bool { return false }, "invalid")
		})
		if errs := r.validateFull(&mapsSample{}); len(errs) != 0 {
			t.Errorf("nil map returned %+v", errs)
		}
	})

	t.Run("multiple custom errors", func(t *testing.T) {
		var r rules
		m := NewMapFieldConfigurator[string, string](mapsFields(&mapsModel.Labels), pathHelper{}, mapsFields, r.add, nil, true)
		m.EachValue(func(f *Field[string]) {
			f.Custom(func(context.Context, *FieldCustomHelper, string) []Error {
				return []Error{{Message: "one"}, {Message: "two"}}
			})
		})
		if errs := r.validateFull(&mapsSample{Labels: map[string]string{"a": "x"}}); len(errs) != 2 {
			t.Errorf("map custom errors = %+v", errs)
		}
	})
}
