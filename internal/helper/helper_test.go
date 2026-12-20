package helper

import (
	"context"
	"testing"

	"github.com/insei/fmap/v3"
	"github.com/insei/valigo/shared"
)

type admin struct {
	Name string
	Age  int
}

func TestHelperErrorT(t *testing.T) {
	h := New()
	testAdmin := admin{
		Name: "John",
		Age:  33,
	}
	strg, _ := fmap.GetFrom(testAdmin)
	field := strg.MustFind("Name")
	value := "test value"
	localeKey := "test.key"
	args := []any{"arg1", "arg2"}

	err := h.ErrorT(context.Background(), field, value, localeKey, args...)
	if err.Error() == "" {
		t.Errorf("expected error, got %v", err.Message)
	}
}

func TestHelperFieldLocation(t *testing.T) {
	strg, _ := fmap.GetFrom(admin{})
	if got := New().FieldLocation(strg.MustFind("Name")); got != "Name" {
		t.Errorf("FieldLocation() = %q, want Name", got)
	}
}

func TestHelperMessageParams(t *testing.T) {
	h := New()
	if got := h.MessageParams(context.Background(), "validation:string:Cannot be longer than %d characters", []any{3}, map[string]any{"max": 3}); got != "Cannot be longer than 3 characters" {
		t.Errorf("MessageParams = %q", got)
	}
	h.Translator = plainTranslator{}
	if got := h.MessageParams(context.Background(), "key", nil, nil); got != "plain key" {
		t.Errorf("MessageParams = %q", got)
	}
}

func TestPrepareMessage(t *testing.T) {
	h := New()
	msg := shared.M("string.max_len", "validation:string:Cannot be longer than %d characters", shared.P("max", 3))
	prepared := h.PrepareMessage(msg)
	if prepared == nil {
		t.Fatal("the default translator must prepare messages")
	}
	if got := prepared.Resolve(context.Background()); got != "Cannot be longer than 3 characters" {
		t.Errorf("prepared message = %q", got)
	}
	h.Translator = plainTranslator{}
	if got := h.PrepareMessage(msg); got != nil {
		t.Error("a translator without Preparer must use the direct path")
	}
}

func TestHelperPlainErrors(t *testing.T) {
	h := New()
	if h.FieldSet() != shared.TypedErrorFields {
		t.Error("the default helper must use typed fields")
	}
	h.Fields = shared.PlainErrorFields
	if h.FieldSet() != shared.PlainErrorFields {
		t.Error("PlainErrorFields must select plain errors")
	}
	strg, _ := fmap.GetFrom(admin{})
	field := strg.MustFind("Name")
	key := "validation:string:Cannot be longer than %d characters"
	args := []any{3}
	params := map[string]any{"max": 3}
	for name, err := range map[string]shared.Error{
		"ErrorT":      h.ErrorT(context.Background(), field, "v", key, args...),
		"ErrorParams": h.ErrorParams(context.Background(), field, "v", key, args, params),
	} {
		wantLocation := "Name"
		if err.Message != "Cannot be longer than 3 characters" || err.Location != wantLocation || err.Value != nil || err.Code != "" {
			t.Errorf("%s returned metadata: %+v", name, err)
		}
	}
	h.Translator = plainTranslator{}
	if got := h.MessageParams(context.Background(), "key", nil, nil); got != "plain key" {
		t.Errorf("MessageParams = %q", got)
	}
}

// plainTranslator is a translator without the named parameters.
type plainTranslator struct{}

func (plainTranslator) ErrorT(_ context.Context, format string, _ ...any) error { return nil }
func (plainTranslator) T(_ context.Context, format string, _ ...any) string     { return "plain " + format }

func TestHelperErrorParams(t *testing.T) {
	strg, _ := fmap.GetFrom(admin{})
	field := strg.MustFind("Name")
	h := New()
	err := h.ErrorParams(context.Background(), field, "v", "validation:string:Cannot be longer than %d characters", []any{3}, map[string]any{"max": 3})
	if err.Message != "Cannot be longer than 3 characters" || err.Location != "Name" || err.Code != "validation:string:Cannot be longer than %d characters" {
		t.Errorf("ErrorParams: %+v", err)
	}
	h.Fields = shared.StructuredErrorFields
	err = h.ErrorParams(context.Background(), field, "v", "key", nil, map[string]any{"max": 3})
	if err.Message != "" || err.Location != "Name" || err.Value != "v" || err.Code != "key" || err.Params["max"] != 3 {
		t.Errorf("structured ErrorParams: %+v", err)
	}
	h.Fields = shared.TypedErrorFields
	h.Translator = plainTranslator{}
	if err := h.ErrorParams(context.Background(), field, "v", "k", nil, nil); err.Message != "plain k" {
		t.Errorf("ErrorParams of a translator without the parameters: %+v", err)
	}
}
