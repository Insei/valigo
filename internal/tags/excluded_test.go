package tags_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/insei/valigo"
	"github.com/insei/valigo/internal/testenv"
	"github.com/insei/valigo/shared"
)

func validateTagRules[T any](t *testing.T, obj *T) []shared.Error {
	t.Helper()
	v := valigo.New()
	valigo.Configure[T](v, func(b valigo.Configurator[T], _ *T) { b.Tags("validate") })
	return v.ValidateTyped(context.Background(), obj)
}

type excludedConditions struct {
	IfFirst       string
	IfSecond      string
	UnlessFirst   string
	UnlessSecond  string
	WithFirst     string
	WithSecond    string
	WithAllFirst  string
	WithAllSecond string
	WithoutFirst  string
	WithoutSecond string
	NoneFirst     string
	NoneSecond    string
	FlagCondition bool
	Limit         *int

	If         string `validate:"excluded_if=IfFirst yes IfSecond true"`
	Unless     string `validate:"excluded_unless=UnlessFirst yes UnlessSecond true"`
	With       string `validate:"excluded_with=WithFirst WithSecond"`
	WithAll    string `validate:"excluded_with_all=WithAllFirst WithAllSecond"`
	Without    string `validate:"excluded_without=WithoutFirst WithoutSecond"`
	WithoutAll string `validate:"excluded_without_all=NoneFirst NoneSecond"`
	Flag       *int   `validate:"excluded_if=FlagCondition true"`
	Note       string `validate:"excluded_if=Limit 3"`
}

func allowedExcludedConditions() *excludedConditions {
	zero := 0
	return &excludedConditions{
		IfFirst: "no", IfSecond: "true", UnlessFirst: "yes", UnlessSecond: "true",
		WithAllFirst: "yes", WithoutFirst: "yes", WithoutSecond: "yes", NoneFirst: "yes",
		If: "x", Unless: "x", With: "x", WithAll: "x", Without: "x", WithoutAll: "x", Flag: &zero, Note: "x",
	}
}

func TestExcludedConditions(t *testing.T) {
	assert.Empty(t, codes(t, &excludedConditions{}), "zero values are always excluded")
	assert.Empty(t, codes(t, allowedExcludedConditions()), "the conditions allow the values")

	partial := allowedExcludedConditions()
	partial.IfFirst, partial.IfSecond = "yes", "false"
	partial.UnlessSecond = "false"
	assert.Empty(t, codes(t, partial), "if needs every pair, unless needs any matching pair")

	zero, three := 0, 3
	invalid := &excludedConditions{
		IfFirst: "yes", IfSecond: "true", UnlessFirst: "no", UnlessSecond: "no",
		WithFirst: "yes", WithAllFirst: "yes", WithAllSecond: "yes",
		FlagCondition: true, Limit: &three,
		If: "x", Unless: "x", With: "x", WithAll: "x", Without: "x", WithoutAll: "x", Flag: &zero, Note: "x",
	}
	errs := validateTagRules(t, invalid)
	if assert.Len(t, errs, 8) {
		for i, location := range []string{"If", "Unless", "With", "WithAll", "Without", "WithoutAll", "Flag", "Note"} {
			assert.Equal(t, location, errs[i].Location)
			assert.Equal(t, "value.excluded", errs[i].Code)
			assert.Equal(t, "Should be empty", errs[i].Message)
		}
		assert.Equal(t, 0, errs[6].Value, "a non-nil pointer is present even when its value is zero")
	}
}

type excludedNestedValue struct {
	Text string
}

type excludedTypes struct {
	Condition string
	Text      *string              `validate:"excluded_with=Condition"`
	List      []string             `validate:"excluded_with=Condition"`
	Labels    map[string]string    `validate:"excluded_with=Condition"`
	Number    int                  `validate:"excluded_with=Condition"`
	Boolean   bool                 `validate:"excluded_with=Condition"`
	At        time.Time            `validate:"excluded_with=Condition"`
	Nested    *excludedNestedValue `validate:"excluded_with=Condition"`
}

func excludedTypesValidator() *valigo.Validator {
	v := valigo.New()
	valigo.Configure[excludedTypes](v, func(b valigo.Configurator[excludedTypes], _ *excludedTypes) { b.Tags("validate") })
	return v
}

func TestExcludedTypes(t *testing.T) {
	v := excludedTypesValidator()
	empty := ""
	at := time.Now()
	allowed := &excludedTypes{
		Text: &empty, List: []string{}, Labels: map[string]string{}, Number: 1, Boolean: true, At: at,
		Nested: &excludedNestedValue{},
	}
	assert.Empty(t, v.ValidateTyped(context.Background(), allowed), "the condition is false")

	excluded := &excludedTypes{Condition: "yes"}
	assert.Empty(t, v.ValidateTyped(context.Background(), excluded), "nil pointers, slices, maps and zero values are excluded")

	excluded.Text, excluded.List, excluded.Labels = &empty, []string{}, map[string]string{}
	excluded.Number, excluded.Boolean, excluded.At, excluded.Nested = 1, true, at, &excludedNestedValue{}
	errs := v.ValidateTyped(context.Background(), excluded)
	locations := []string{"Text", "List", "Labels", "Number", "Boolean", "At", "Nested"}
	values := []any{"", []string{}, map[string]string{}, 1, true, at, excludedNestedValue{}}
	if assert.Len(t, errs, len(locations)) {
		for i := range locations {
			assert.Equal(t, locations[i], errs[i].Location)
			assert.Equal(t, "value.excluded", errs[i].Code)
			assert.Equal(t, values[i], errs[i].Value)
		}
	}

	if !testenv.RaceEnabled {
		for name, obj := range map[string]*excludedTypes{"allowed": allowed, "excluded": {Condition: "yes"}} {
			t.Run(name, func(t *testing.T) {
				assert.Zero(t, testing.AllocsPerRun(20, func() { v.ValidateTyped(context.Background(), obj) }))
			})
		}
	}
}

type excludedInner struct {
	Condition string
	Value     string `validate:"excluded_if=Condition yes"`
}

type excludedOuter struct {
	Inner *excludedInner
	Value string `validate:"excluded_if=Inner.Condition yes"`
}

func TestExcludedNested(t *testing.T) {
	assert.Empty(t, codes(t, &excludedOuter{Value: "allowed by a missing nested condition"}))
	assert.Equal(t, []string{"Inner.Value value.excluded", "Value value.excluded"}, codes(t, &excludedOuter{
		Inner: &excludedInner{Condition: "yes", Value: "x"}, Value: "x",
	}))
}
