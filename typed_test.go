package valigo_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/insei/valigo"
)

type namedString string
type namedNumber int
type namedStatus string
type namedUUID [16]byte

type converterModel struct {
	Name       string
	Named      namedString
	NamePtr    *string
	Age        namedNumber
	AgePtr     *namedNumber
	At         time.Time
	AtPtr      *time.Time
	Status     namedStatus
	StatusPtr  *namedStatus
	Identifier namedUUID
	IDPtr      *namedUUID
}

func TestTypedConverters(t *testing.T) {
	stringValue := "name"
	numberZero, numberTooLarge := namedNumber(0), namedNumber(11)
	timeValue := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	statusActive, statusBlocked := namedStatus("active"), namedStatus("blocked")
	id1, id2 := namedUUID{1}, namedUUID{2}
	tests := []struct {
		name      string
		configure func(valigo.Configurator[converterModel], *converterModel)
		valid     *converterModel
		invalid   *converterModel
		location  string
	}{
		{
			name: "string",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.Name).As(valigo.String).Required()
			},
			valid: &converterModel{Name: "ok"}, invalid: &converterModel{}, location: "Name",
		},
		{
			name: "named string",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.Named).As(valigo.String).AnyOf("active")
			},
			valid: &converterModel{Named: "active"}, invalid: &converterModel{Named: "blocked"}, location: "Named",
		},
		{
			name: "string pointer",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.NamePtr).As(valigo.String).Required()
			},
			valid: &converterModel{NamePtr: &stringValue}, invalid: &converterModel{}, location: "NamePtr",
		},
		{
			name: "number",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.Age).As(valigo.Number).AnyOfInterval(1, 10)
			},
			valid: &converterModel{Age: 1}, invalid: &converterModel{Age: 11}, location: "Age",
		},
		{
			name: "number pointer allows zero",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.AgePtr).As(valigo.NumberPtr).Required().AnyOfInterval(0, 10)
			},
			valid: &converterModel{AgePtr: &numberZero}, invalid: &converterModel{AgePtr: &numberTooLarge}, location: "AgePtr",
		},
		{
			name: "time",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.At).As(valigo.Time).Required()
			},
			valid: &converterModel{At: timeValue}, invalid: &converterModel{}, location: "At",
		},
		{
			name: "time pointer",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.AtPtr).As(valigo.Time).Required()
			},
			valid: &converterModel{AtPtr: &timeValue}, invalid: &converterModel{}, location: "AtPtr",
		},
		{
			name: "comparable",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.Status).As(valigo.Comparable).OneOf(statusActive)
			},
			valid: &converterModel{Status: statusActive}, invalid: &converterModel{Status: statusBlocked}, location: "Status",
		},
		{
			name: "comparable pointer",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.StatusPtr).As(valigo.ComparablePtr).Required().OneOf(statusActive)
			},
			valid: &converterModel{StatusPtr: &statusActive}, invalid: &converterModel{StatusPtr: &statusBlocked}, location: "StatusPtr",
		},
		{
			name: "uuid",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.Identifier).As(valigo.UUID).AnyOf(id1)
			},
			valid: &converterModel{Identifier: id1}, invalid: &converterModel{Identifier: id2}, location: "Identifier",
		},
		{
			name: "uuid pointer",
			configure: func(b valigo.Configurator[converterModel], m *converterModel) {
				b.Field(&m.IDPtr).As(valigo.UUIDPtr).Required().AnyOf(id1)
			},
			valid: &converterModel{IDPtr: &id1}, invalid: &converterModel{IDPtr: &id2}, location: "IDPtr",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valigo.New()
			valigo.Configure[converterModel](v, tt.configure)
			assert.Nil(t, v.ValidateTyped(context.Background(), tt.valid))
			errs := v.ValidateTyped(context.Background(), tt.invalid)
			require.Len(t, errs, 1)
			assert.Equal(t, tt.location, errs[0].Location)
		})
	}
}
