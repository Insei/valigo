package uuid_test

import (
	"context"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/insei/valigo"
	vuuid "github.com/insei/valigo/rules/uuid"
	"github.com/insei/valigo/shared"
)

type testUUID [16]byte

func (u testUUID) String() string {
	return hex.EncodeToString(u[:])
}

func (u testUUID) Version() byte {
	return u[6] >> 4
}

type ids struct {
	ID      testUUID
	IDPtr   *testUUID
	IDs     []testUUID
	IDPtrs  []*testUUID
	IDsPtr  *[]testUUID
	Parents *[]*testUUID
}

var (
	id1 = testUUID{1}
	id2 = testUUID{2}
)

func validate(t *testing.T, cfg func(c valigo.Configurator[ids], m *ids), obj *ids) []shared.Error {
	t.Helper()
	v := valigo.New()
	valigo.Configure[ids](v, cfg)
	return v.ValidateTyped(context.Background(), obj)
}

func TestRules(t *testing.T) {
	tests := []struct {
		name string
		cfg  func(c valigo.Configurator[ids], m *ids)
		obj  *ids
		want []shared.Error
	}{
		{
			name: "required zero uuid",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Field(&m.ID).As(vuuid.Of).Required() },
			obj:  &ids{},
			want: []shared.Error{{Location: "ID", Message: "Should be fulfilled", Value: testUUID{}, Code: "uuid.required"}},
		},
		{
			name: "required ok",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Field(&m.ID).As(vuuid.Of).Required() },
			obj:  &ids{ID: id1},
		},
		{
			name: "required nil pointer",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Field(&m.IDPtr).As(vuuid.Ptr).Required() },
			obj:  &ids{},
			want: []shared.Error{{Location: "IDPtr", Message: "Should be fulfilled", Code: "uuid.required"}},
		},
		{
			name: "any of",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Field(&m.ID).As(vuuid.Of).AnyOf(id1) },
			obj:  &ids{ID: id2},
			want: []shared.Error{{Location: "ID", Message: "Only [" + id1.String() + "] values is allowed", Value: id2, Code: "uuid.any_of"}},
		},
		{
			name: "any of skips nil pointer",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Field(&m.IDPtr).As(vuuid.Ptr).AnyOf(id1) },
			obj:  &ids{},
		},
		{
			name: "custom",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Field(&m.ID).As(vuuid.Of).Custom(func(ctx context.Context, h *shared.FieldCustomHelper, v testUUID) []shared.Error {
					if v.Version() != 7 {
						return []shared.Error{h.ErrorT(ctx, v, "Should be v7")}
					}
					return nil
				})
			},
			obj:  &ids{ID: id1},
			want: []shared.Error{{Location: "ID", Message: "Should be v7", Value: id1, Code: "Should be v7"}},
		},
		{
			name: "when",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Field(&m.ID).As(vuuid.Of).When(func(_ context.Context, v testUUID) bool { return v != id1 }).AnyOf(id2)
			},
			obj: &ids{ID: id1},
		},
		{
			name: "slice length",
			cfg:  func(c valigo.Configurator[ids], m *ids) { c.Slice(&m.IDs).MinLen(1).MaxLen(1) },
			obj:  &ids{IDs: []testUUID{id1, id2}},
			want: []shared.Error{{Location: "IDs", Message: "Cannot contain more than 1 element", Value: 2, Code: "slice.max_len"}},
		},
		{
			name: "slice required",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Field(&m.IDsPtr).As(shared.SlicePtr).Required()
			},
			obj:  &ids{},
			want: []shared.Error{{Location: "IDsPtr", Message: "Should be fulfilled", Code: "slice.required"}},
		},
		{
			name: "slice any of",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Slice(&m.IDPtrs).Each(func(e *shared.Field[*testUUID]) { e.As(vuuid.Ptr).AnyOf(id1) })
			},
			obj:  &ids{IDPtrs: []*testUUID{&id1, nil, &id2}},
			want: []shared.Error{{Location: "IDPtrs[2]", Message: "Only [" + id1.String() + "] values is allowed", Value: id2, Code: "uuid.any_of"}},
		},
		{
			name: "slice each",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Field(&m.Parents).As(shared.SlicePtr).Each(func(e *shared.Field[*testUUID]) { e.As(vuuid.Ptr).Required() })
			},
			obj:  &ids{Parents: &[]*testUUID{nil, &id1}},
			want: []shared.Error{{Location: "Parents[0]", Message: "Should be fulfilled", Code: "uuid.required"}},
		},
		{
			name: "slice custom",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Slice(&m.IDs).Custom(func(ctx context.Context, h *shared.FieldCustomHelper, v shared.Elems[testUUID]) []shared.Error {
					seen := map[testUUID]bool{}
					for _, id := range v.All() {
						if seen[*id] {
							return []shared.Error{h.ErrorT(ctx, *id, "Should be unique")}
						}
						seen[*id] = true
					}
					return nil
				})
			},
			obj:  &ids{IDs: []testUUID{id1, id2, id1}},
			want: []shared.Error{{Location: "IDs", Message: "Should be unique", Value: id1, Code: "Should be unique"}},
		},
		{
			name: "slice when",
			cfg: func(c valigo.Configurator[ids], m *ids) {
				c.Slice(&m.IDs).When(func(_ context.Context, v shared.Elems[testUUID]) bool { return v.Len() > 2 }).Each(func(e *shared.Field[testUUID]) {
					e.As(vuuid.Of).AnyOf(id1)
				})
			},
			obj: &ids{IDs: []testUUID{id2}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, validate(t, tt.cfg, tt.obj))
		})
	}
}

func TestZeroAllocationsOnValid(t *testing.T) {
	if raceEnabled {
		t.Skip("allocations are not stable under the race detector")
	}
	v := valigo.New()
	valigo.Configure[ids](v, func(c valigo.Configurator[ids], m *ids) {
		c.Field(&m.ID).As(vuuid.Of).Required().AnyOf(id1, id2)
		c.Field(&m.IDPtr).As(vuuid.Ptr).Required()
		c.Slice(&m.IDPtrs).Required().Each(func(e *shared.Field[*testUUID]) { e.As(vuuid.Ptr).AnyOf(id1) })
	})
	obj := &ids{ID: id1, IDPtr: &id2, IDPtrs: []*testUUID{&id1}}
	ctx := context.Background()
	assert.Nil(t, v.Validate(ctx, obj))
	assert.Zero(t, testing.AllocsPerRun(100, func() { v.Validate(ctx, obj) }))
}
