package valigo

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/insei/valigo/rules/str"
	"github.com/insei/valigo/shared"
	"github.com/insei/valigo/translator"
)

type nonSnapshotStorage struct {
	translator.StorageRO
}

func TestPreparedValidationMessages(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"invalid": "Invalid"},
		"ru": {"invalid": "Неверно"},
	}))
	v := New(WithTranslator(translator.New(translator.WithStorage(storage))))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "invalid")
		b.Field(&m.Second).Check(func(string) bool { return false }, "invalid")
	})
	for _, lang := range []string{"en", "ru"} {
		errs := v.ValidateTyped(translator.ContextWithLanguages(context.Background(), lang), &validationModeModel{})
		want := map[string]string{"en": "Invalid", "ru": "Неверно"}[lang]
		if len(errs) != 2 || errs[0].Message != want || errs[1].Message != want {
			t.Errorf("%s errors = %+v, want %q", lang, errs, want)
		}
	}

	storage.Add("ru", map[string]string{"invalid": "Обновлено"})
	errs := v.ValidateTyped(translator.ContextWithLanguages(context.Background(), "ru"), &validationModeModel{})
	if len(errs) != 2 || errs[0].Message != "Обновлено" || errs[1].Message != "Обновлено" {
		t.Errorf("errors after a storage change = %+v", errs)
	}

	direct := New(WithTranslator(translator.New(translator.WithStorage(nonSnapshotStorage{storage}))))
	Configure[validationModeModel](direct, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "invalid")
	})
	errs = direct.ValidateTyped(translator.ContextWithLanguages(context.Background(), "ru"), &validationModeModel{})
	if len(errs) != 1 || errs[0].Message != "Обновлено" {
		t.Errorf("direct fallback = %+v", errs)
	}
}

func TestPreparedValidationMessagesParallel(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"invalid": "Invalid"},
		"ru": {"invalid": "Неверно"},
	}))
	v := New(WithTranslator(translator.New(translator.WithStorage(storage))))
	configureParallel(v, func(b Configurator[validationModeModel], m *validationModeModel) {
		b.Field(&m.First).Check(func(string) bool { return false }, "invalid")
		b.Field(&m.Second).Check(func(string) bool { return false }, "invalid")
	})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		lang := "en"
		if i%2 == 1 {
			lang = "ru"
		}
		wg.Go(func() {
			errs := v.ValidateTyped(translator.ContextWithLanguages(context.Background(), lang), &validationModeModel{})
			want := map[string]string{"en": "Invalid", "ru": "Неверно"}[lang]
			if len(errs) != 2 || errs[0].Message != want || errs[1].Message != want {
				t.Errorf("%s errors = %+v, want %q", lang, errs, want)
			}
		})
	}
	wg.Wait()
}

func requireFinalizedErrorValues(t *testing.T, errs []shared.Error, want ...any) {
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

func TestFinalizedErrorValues(t *testing.T) {
	t.Run("field modification", func(t *testing.T) {
		for name, fields := range map[string]ErrorFields{"typed": TypedErrorFields, "structured": StructuredErrorFields} {
			t.Run(name, func(t *testing.T) {
				v := New(WithErrorFields(fields))
				Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
					c.Field(&m.First).Check(func(string) bool { return false }, "first").
						Check(func(string) bool { return false }, "second").
						Modify(func(v *string) { *v = "modified" }).
						Check(func(string) bool { return false }, "third")
				})
				errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "original"})
				requireFinalizedErrorValues(t, errs, "original", "original", "modified")
			})
		}
	})

	t.Run("named conversion", func(t *testing.T) {
		type named string
		type model struct{ Value named }
		v := New()
		Configure[model](v, func(c Configurator[model], m *model) {
			f := c.Field(&m.Value)
			f.Check(func(named) bool { return false }, "base-before")
			shared.Retype[named, string](f).Check(func(string) bool { return false }, "converted")
			f.Check(func(named) bool { return false }, "base-after")
		})
		errs := v.ValidateTyped(context.Background(), &model{Value: "value"})
		requireFinalizedErrorValues(t, errs, named("value"), "value", named("value"))
	})

	t.Run("custom rule between checks", func(t *testing.T) {
		v := New()
		Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
			f := c.Field(&m.First)
			f.Check(func(string) bool { return false }, "first")
			f.Custom(func(ctx context.Context, h *shared.FieldCustomHelper, value string) []shared.Error {
				return []shared.Error{h.ErrorT(ctx, value, "custom")}
			})
			f.Check(func(string) bool { return false }, "second")
			f.Check(func(string) bool { return false }, "third")
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "value"})
		requireFinalizedErrorValues(t, errs, "value", "value", "value", "value")
		if errs[0].Code != "first" || errs[1].Code != "custom" || errs[2].Code != "second" || errs[3].Code != "third" {
			t.Errorf("error order = %+v", errs)
		}
	})

	t.Run("or between checks", func(t *testing.T) {
		v := New()
		Configure[validationModeModel](v, func(c Configurator[validationModeModel], m *validationModeModel) {
			f := c.Field(&m.First)
			f.Check(func(string) bool { return false }, "first")
			f.Or(func(alt *shared.Field[string]) {
				alt.Check(func(string) bool { return false }, "alternative")
			})
			f.Check(func(string) bool { return false }, "second")
			f.Check(func(string) bool { return false }, "third")
		})
		errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "value"})
		requireFinalizedErrorValues(t, errs, "value", "value", "value", "value")
	})
}

func TestFinalizedErrorValuesParallel(t *testing.T) {
	v := New()
	configureParallel(v, func(c Configurator[validationModeModel], m *validationModeModel) {
		for _, field := range []*shared.Field[string]{c.Field(&m.First), c.Field(&m.Second)} {
			field.Check(func(string) bool { return false }, "first").
				Check(func(string) bool { return false }, "second").
				Check(func(string) bool { return false }, "third")
		}
	})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			errs := v.ValidateTyped(context.Background(), &validationModeModel{First: "one", Second: "two"})
			requireFinalizedErrorValues(t, errs, "one", "one", "one", "two", "two", "two")
		})
	}
	wg.Wait()
}

func BenchmarkPreparedMessages(b *testing.B) {
	for _, count := range []int{1, 2, 4, 25} {
		b.Run(fmt.Sprintf("errors=%d", count), func(b *testing.B) {
			for _, prepared := range []bool{false, true} {
				name := "direct"
				if prepared {
					name = "prepared"
				}
				b.Run(name, func(b *testing.B) {
					for _, read := range []bool{false, true} {
						name := "validate"
						if read {
							name = "read"
						}
						b.Run(name, func(b *testing.B) {
							storage := translator.NewInMemStorage()
							var storageOption translator.Option = translator.WithStorage(storage)
							if !prepared {
								storageOption = translator.WithStorage(nonSnapshotStorage{storage})
							}
							v := New(WithTranslator(translator.New(storageOption)))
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
