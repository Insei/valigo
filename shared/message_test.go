package shared

import (
	"context"
	"fmt"
	"testing"

	"github.com/insei/fmap/v3"
	"github.com/insei/valigo/translator"

	"github.com/stretchr/testify/assert"
)

func TestM(t *testing.T) {
	m := M("number.interval", "between %v and %v", P("min", 1), P("max", 5))
	assert.Equal(t, Msg{Code: "number.interval", Key: "between %v and %v", Args: []any{1, 5}, Params: map[string]any{"min": 1, "max": 5}}, m)
	assert.Equal(t, Msg{Code: "string.email", Key: "email"}, M("string.email", "email"))
}

func TestMsgWith(t *testing.T) {
	m := M("time.after_field", "after %s")
	with := m.with("field", "StartsAt")
	assert.Equal(t, Msg{Code: "time.after_field", Key: "after %s", Args: []any{"StartsAt"}, Params: map[string]any{"field": "StartsAt"}}, with)
	assert.Nil(t, m.Params, "with doesn't change the message")

	base := M("x", "%v %v", P("a", 1))
	base.with("field", "F")
	assert.Equal(t, []any{1}, base.Args, "with doesn't change the arguments")
}

func TestMessages(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rules)
		obj   *sample
		want  []Error
	}{
		{
			name: "check by a key",
			setup: func(r *rules) {
				NewValueField[string](sampleField(t, "Text"), pathHelper{}, sampleFields, r.add, nil).Check(notEmpty, "required %s", "x")
			},
			obj:  &sample{},
			want: []Error{{Location: "Text", Message: "required x", Value: "", Code: "required %s"}},
		},
		{
			name: "check by a message",
			setup: func(r *rules) {
				NewValueField[string](sampleField(t, "Text"), pathHelper{}, sampleFields, r.add, nil).CheckMsg(notEmpty, M("string.required", "required"))
			},
			obj:  &sample{},
			want: []Error{{Location: "Text", Message: "required", Value: "", Code: "string.required"}},
		},
		{
			name: "required by a message",
			setup: func(r *rules) {
				NewValueField[*string](sampleField(t, "TextPtr"), pathHelper{}, sampleFields, r.add, nil).As(Deref).RequiredMsg(notEmpty, M("string.required", "required"))
			},
			obj:  &sample{},
			want: []Error{{Location: "TextPtr", Message: "required", Code: "string.required"}},
		},
		{
			name: "check with another field",
			setup: func(r *rules) {
				NewValueField[string](sampleField(t, "Text"), pathHelper{}, sampleFields, r.add, nil).
					CheckWithMsg(&sampleModel.Label2, func(v, o string) bool { return v == o }, M("string.equal_field", "equal to %s"))
			},
			obj:  &sample{Text: "a", Label2: "b"},
			want: []Error{{Location: "Text", Message: "equal to Label2", Value: "a", Code: "string.equal_field", Params: map[string]any{"field": "Label2"}}},
		},
		{
			name: "slice length",
			setup: func(r *rules) {
				NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil).MinLen(2).MaxLen(0)
			},
			obj: &sample{Texts: []string{"a"}},
			want: []Error{
				{Location: "Texts", Message: "validation:slice:Cannot contain less than 2 elements", Value: 1, Code: "slice.min_len", Params: map[string]any{"min": 2}},
				{Location: "Texts", Message: "validation:slice:Cannot contain more than 0 elements", Value: 1, Code: "slice.max_len", Params: map[string]any{"max": 0}},
			},
		},
		{
			name: "slice required",
			setup: func(r *rules) {
				NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil).Required()
			},
			obj:  &sample{},
			want: []Error{{Location: "Texts", Message: "validation:slice:Should be fulfilled", Code: "slice.required"}},
		},
		{
			name: "custom of an element by a message",
			setup: func(r *rules) {
				NewSliceFieldConfigurator[string](sampleField(t, "Texts"), pathHelper{}, sampleFields, r.add, nil).Each(func(e *Field[string]) {
					e.Custom(func(ctx context.Context, h *FieldCustomHelper, v string) []Error {
						return []Error{h.ErrorMsg(ctx, v, M("tag.reserved", "reserved %v", P("tag", v)))}
					})
				})
			},
			obj:  &sample{Texts: []string{"go"}},
			want: []Error{{Location: "Texts[0]", Message: "reserved go", Value: "go", Code: "tag.reserved", Params: map[string]any{"tag": "go"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r rules
			tt.setup(&r)
			assert.Equal(t, tt.want, r.validateFull(tt.obj))
		})
	}
}

func TestMapMessages(t *testing.T) {
	var r rules
	newLabels(&r).Required().MinLen(2).MaxLen(0)
	assert.Equal(t, []Error{
		{Location: "Labels", Message: "validation:map:Cannot contain less than 2 elements", Value: 1, Code: "map.min_len", Params: map[string]any{"min": 2}},
		{Location: "Labels", Message: "validation:map:Cannot contain more than 0 elements", Value: 1, Code: "map.max_len", Params: map[string]any{"max": 0}},
	}, r.validateFull(&mapsSample{Labels: map[string]string{"a": "b"}}))

	var required rules
	newLabels(&required).Required()
	assert.Equal(t, []Error{{Location: "Labels", Message: "validation:map:Should be fulfilled", Code: "map.required"}}, required.validateFull(&mapsSample{}))
}

// paramsPathHelper is pathHelper that builds the messages of the named parameters.
type paramsPathHelper struct{ pathHelper }

func (paramsPathHelper) ErrorParams(_ context.Context, field fmap.Field, value any, key string, _ []any, params map[string]any) Error {
	return Error{Location: field.GetStructPath(), Message: fmt.Sprint(key, params), Value: value}
}

type errorPlanTestHelper struct {
	pathHelper
	locationCalls int
}

func (h *errorPlanTestHelper) FieldLocation(field fmap.Field) string {
	h.locationCalls++
	return field.GetStructPath()
}

type preparedErrorHelper struct {
	*errorPlanTestHelper
	prepared *translator.PreparedMessage
}

func (h *preparedErrorHelper) PrepareMessage(Msg) *translator.PreparedMessage {
	return h.prepared
}

func TestErrorPlan(t *testing.T) {
	h := &errorPlanTestHelper{}
	msg := M("string.max_len", "max %d", P("max", 3))
	plan := newErrorPlan[string](h, sampleField(t, "Text"), msg)
	want := Error{Location: "Text", Message: "max 3", Value: "abcd", Code: "string.max_len", Params: map[string]any{"max": 3}}
	assert.Equal(t, want, plan.build(context.Background(), ptr("abcd")))
	assert.Equal(t, want, plan.build(context.Background(), ptr("abcd")))
	assert.Equal(t, 1, h.locationCalls, "location must be computed with the plan")

	fallback := newErrorPlan[string](pathHelper{}, sampleField(t, "Text"), msg)
	assert.Equal(t, want, fallback.build(context.Background(), ptr("abcd")))

	withParams := newErrorPlan[string](paramsPathHelper{}, sampleField(t, "Text"), M("string.max_len", "max", P("max", 3)))
	wantParams := want
	wantParams.Message = "maxmap[max:3]"
	assert.Equal(t, wantParams, withParams.build(context.Background(), ptr("abcd")))

	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"max %d": "prepared %d"},
	}))
	tr := translator.New(translator.WithStorage(storage))
	ph := &preparedErrorHelper{
		errorPlanTestHelper: &errorPlanTestHelper{},
		prepared:            tr.(translator.Preparer).Prepare(msg.Key, msg.Args, msg.Params),
	}
	preparedPlan := newErrorPlan[string](ph, sampleField(t, "Text"), msg)
	wantPrepared := want
	wantPrepared.Message = "prepared 3"
	assert.Equal(t, wantPrepared, preparedPlan.build(context.Background(), ptr("abcd")))
}

type plainErrorTestHelper struct {
	*errorPlanTestHelper
	prepared *translator.PreparedMessage
	fields   ErrorFields
}

func (h *plainErrorTestHelper) FieldSet() ErrorFields {
	if h.fields != 0 {
		return h.fields
	}
	return PlainErrorFields
}

func (h *plainErrorTestHelper) PrepareMessage(Msg) *translator.PreparedMessage {
	return h.prepared
}

func (h *plainErrorTestHelper) MessageParams(_ context.Context, key string, args []any, _ map[string]any) string {
	return format(key, args...)
}

type plainFallbackHelper struct {
	pathHelper
}

func (plainFallbackHelper) FieldSet() ErrorFields {
	return PlainErrorFields
}

func TestPlainErrorPlan(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"max %d": "prepared %d"},
	}))
	tr := translator.New(translator.WithStorage(storage))
	msg := M("string.max_len", "max %d", P("max", 3))
	h := &plainErrorTestHelper{
		errorPlanTestHelper: &errorPlanTestHelper{},
		prepared:            tr.(translator.Preparer).Prepare(msg.Key, msg.Args, msg.Params),
	}
	plan := newErrorPlan[string](h, sampleField(t, "Text"), msg)
	assert.Equal(t, Error{Location: "Text", Message: "prepared 3"}, plan.build(context.Background(), ptr("abcd")))
	assert.Equal(t, 1, h.locationCalls, "plain errors compute location once")

	h.prepared = nil
	plan = newErrorPlan[string](h, sampleField(t, "Text"), msg)
	assert.Equal(t, Error{Location: "Text", Message: "max 3"}, plan.build(context.Background(), ptr("abcd")))

	fallback := newErrorPlan[string](plainFallbackHelper{}, sampleField(t, "Text"), msg)
	assert.Equal(t, Error{Location: "Text", Message: "max 3"}, fallback.build(context.Background(), ptr("abcd")))
}

func TestStructuredErrorPlan(t *testing.T) {
	h := &plainErrorTestHelper{errorPlanTestHelper: &errorPlanTestHelper{}, fields: StructuredErrorFields}
	msg := M("string.max_len", "max %d", P("max", 3))
	plan := newErrorPlan[string](h, sampleField(t, "Text"), msg)
	assert.Equal(t, Error{
		Location: "Text", Value: "abcd", Code: "string.max_len", Params: map[string]any{"max": 3},
	}, plan.build(context.Background(), ptr("abcd")))
}

type typedFieldSetHelper struct {
	pathHelper
}

func (typedFieldSetHelper) FieldSet() ErrorFields {
	return TypedErrorFields
}

func TestTypedErrorPlan(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"max %d": "prepared %d"},
	}))
	tr := translator.New(translator.WithStorage(storage))
	msg := M("string.max_len", "max %d", P("max", 3))
	h := &plainErrorTestHelper{
		errorPlanTestHelper: &errorPlanTestHelper{},
		fields:              TypedErrorFields,
		prepared:            tr.(translator.Preparer).Prepare(msg.Key, msg.Args, msg.Params),
	}
	want := Error{Location: "Text", Message: "prepared 3", Value: "abcd", Code: "string.max_len"}
	assert.Equal(t, want, newTypedErrorPlan[string](h, sampleField(t, "Text"), msg).build(context.Background(), ptr("abcd")))

	h.prepared = nil
	want.Message = "max 3"
	assert.Equal(t, want, newTypedErrorPlan[string](h, sampleField(t, "Text"), msg).build(context.Background(), ptr("abcd")))

	withParams := newTypedErrorPlan[string](paramsPathHelper{}, sampleField(t, "Text"), msg)
	want.Message = "max %dmap[max:3]"
	assert.Equal(t, want, withParams.build(context.Background(), ptr("abcd")))

	fallback := newErrorPlan[string](typedFieldSetHelper{}, sampleField(t, "Text"), msg)
	want.Message = "max 3"
	assert.Equal(t, want, fallback.build(context.Background(), ptr("abcd")))
}

func TestCustomErrorPlan(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"max %d": "prepared %d"},
	}))
	tr := translator.New(translator.WithStorage(storage))
	msg := M("string.max_len", "max %d", P("max", 3))
	h := &plainErrorTestHelper{
		errorPlanTestHelper: &errorPlanTestHelper{},
		prepared:            tr.(translator.Preparer).Prepare(msg.Key, msg.Args, msg.Params),
	}
	fields := ErrorMessage | ErrorLocation | ErrorCode | ErrorParams
	want := Error{Location: "Text", Message: "prepared 3", Code: "string.max_len", Params: map[string]any{"max": 3}}
	assert.Equal(t, want, newCustomErrorPlan[string](h, sampleField(t, "Text"), msg, fields).build(context.Background(), ptr("abcd")))

	h.prepared = nil
	want.Message = "max 3"
	assert.Equal(t, want, newCustomErrorPlan[string](h, sampleField(t, "Text"), msg, fields).build(context.Background(), ptr("abcd")))

	withParams := newCustomErrorPlan[string](paramsPathHelper{}, sampleField(t, "Text"), msg, fields)
	want.Message = "max %dmap[max:3]"
	assert.Equal(t, want, withParams.build(context.Background(), ptr("abcd")))

	fallback := newCustomErrorPlan[string](pathHelper{}, sampleField(t, "Text"), msg, fields)
	want.Message = "max 3"
	assert.Equal(t, want, fallback.build(context.Background(), ptr("abcd")))

	withoutMessage := newCustomErrorPlan[string](pathHelper{}, sampleField(t, "Text"), msg, ErrorLocation|ErrorCode)
	assert.Equal(t, Error{Location: "Text", Code: "string.max_len"}, withoutMessage.build(context.Background(), ptr("abcd")))
}

func TestMsgErrorParams(t *testing.T) {
	err := M("string.max_len", "max", P("max", 3)).Error(context.Background(), paramsPathHelper{}, sampleField(t, "Text"), "abcd")
	assert.Equal(t, Error{Location: "Text", Message: "maxmap[max:3]", Value: "abcd", Code: "string.max_len", Params: map[string]any{"max": 3}}, err)
}
