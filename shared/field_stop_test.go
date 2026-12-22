package shared

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFieldStopAfterFirstFailure(t *testing.T) {
	var r rules
	calls := 0
	field := NewValueField[string](sampleField(t, "Text"), pathHelper{}, sampleFields, r.add, nil, true)
	field.Check(func(string) bool {
		calls++
		return false
	}, "first")
	field.Check(func(string) bool {
		t.Error("the rule after a failed field rule ran")
		return false
	}, "second")

	errs := r.validate(&sample{})
	assert.Equal(t, 1, calls)
	assert.Equal(t, []Error{{Location: "Text", Message: "first", Value: ""}}, errs)
}

func TestEachStopAfterFirstFailure(t *testing.T) {
	var r rules
	calls := 0
	slice := NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil, true)
	slice.MaxLen(10)
	slice.Each(func(field *Field[string]) {
		field.Check(func(string) bool {
			calls++
			return false
		}, "first")
		field.Check(func(string) bool {
			t.Error("the rule after a failed element rule ran")
			return false
		}, "second")
	})

	errs := r.validate(&sample{Texts: []string{"a", "b"}})
	assert.Equal(t, 1, calls)
	assert.Equal(t, []Error{{Location: "Texts[0]", Message: "first", Value: "a"}}, errs)
}

func TestMapStopAfterFirstFailure(t *testing.T) {
	var r rules
	calls := 0
	m := NewMapFieldConfigurator[string, string](mapsFields(&mapsModel.Labels), pathHelper{}, mapsFields, r.add, nil, true)
	m.EachValue(func(field *Field[string]) {
		field.Custom(func(ctx context.Context, h *FieldCustomHelper, value string) []Error {
			calls++
			return []Error{h.ErrorT(ctx, value, "first-1"), h.ErrorT(ctx, value, "first-2")}
		})
		field.Check(func(string) bool {
			t.Error("the rule after a failed map value rule ran")
			return false
		}, "second")
	})

	errs := r.validate(&mapsSample{Labels: map[string]string{"a": "x", "b": "y"}})
	assert.Equal(t, 1, calls)
	assert.Len(t, errs, 2)
	assert.Contains(t, errs[0].Location, "Labels[")
	assert.Contains(t, errs[1].Location, "Labels[")
	assert.Empty(t, r.validate(&mapsSample{}))

	var absentRules rules
	absent := NewMapFieldConfigurator[string, bool](mapsFields(&mapsModel.Inner.Tags), pathHelper{}, mapsFields, absentRules.add, nil, true)
	absent.EachValue(func(field *Field[bool]) {
		field.Check(func(bool) bool { return true }, "valid")
	})
	assert.Empty(t, absentRules.validate(&mapsSample{}))
}
