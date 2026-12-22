package valigo

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/insei/valigo/rules/str"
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

func TestPreparedValidationMessagesConcurrent(t *testing.T) {
	storage := translator.NewInMemStorage(translator.WithInMemData(map[string]map[string]string{
		"en": {"invalid": "Invalid"},
		"ru": {"invalid": "Неверно"},
	}))
	v := New(WithTranslator(translator.New(translator.WithStorage(storage))))
	Configure[validationModeModel](v, func(b Configurator[validationModeModel], m *validationModeModel) {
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
