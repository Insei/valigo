package translator

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
)

// inMemTranslatorStorage represents an in-memory storage for translations.
type inMemTranslatorStorage struct {
	translations map[string]map[string]string
	formats      map[string]map[string]translationFormat
	revision     atomic.Uint64
}

type translationFormat struct {
	plain string
	forms map[string]string
}

var noPluralForms = map[string]string{}

// NewInMemStorage creates a new in-memory translation storage.
// It loads initial data from the embedded locales YAML file.
// If an error occurs during loading, it panics.
func NewInMemStorage(opts ...InMemStorageOption) Storage {
	return newInMemStorage(EmbedFSLocalesYAML, opts...)
}

// newInMemStorage creates a new in-memory translation storage with the locales of fsys, it panics on invalid locales.
func newInMemStorage(fsys fs.FS, opts ...InMemStorageOption) Storage {
	storage := &inMemTranslatorStorage{formats: make(map[string]map[string]translationFormat)}
	err := readLocales(fsys, storage.indexTranslationData)
	if err != nil {
		panic(err)
	}
	for _, opt := range opts {
		opt.apply(storage)
	}
	if storage.translations != nil {
		storage.formats = make(map[string]map[string]translationFormat)
		for lang, translations := range storage.translations {
			storage.indexTranslations(lang, translations)
		}
		storage.translations = nil
	}
	return storage
}

func (t *inMemTranslatorStorage) formatsFor(lang string) map[string]translationFormat {
	if t.formats == nil {
		t.formats = make(map[string]map[string]translationFormat)
	}
	if t.formats[lang] == nil {
		t.formats[lang] = make(map[string]translationFormat)
	}
	return t.formats[lang]
}

func setTranslation(dest map[string]translationFormat, key, category, value string, plural bool) {
	indexed := dest[key]
	if !plural {
		indexed.plain, indexed.forms = value, noPluralForms
		dest[key] = indexed
		return
	}
	if indexed.forms != nil && len(indexed.forms) == 0 {
		return
	}
	if indexed.forms == nil {
		indexed.forms = make(map[string]string)
	}
	indexed.forms[category] = value
	dest[key] = indexed
}

func (t *inMemTranslatorStorage) indexTranslationData(lang string, data map[string]any) {
	dest := t.formatsFor(lang)
	walkMap(data, "", func(key, value string) {
		setTranslation(dest, key, "", value, false)
	}, func(key, category, value string) {
		setTranslation(dest, key, category, value, true)
	})
}

func (t *inMemTranslatorStorage) indexTranslations(lang string, translations map[string]string) {
	dest := t.formatsFor(lang)
	for key, value := range translations {
		format, category, plural := strings.Cut(key, "#")
		setTranslation(dest, format, category, value, plural)
	}
}

// Add adds new translations for a given language to the storage.
func (t *inMemTranslatorStorage) Add(lang string, data map[string]string) {
	if data == nil {
		return
	}
	t.indexTranslations(lang, data)
	t.revision.Add(1)
}

func (t *inMemTranslatorStorage) Merge(locales map[string]map[string]string) {
	if t.formats == nil && t.translations == nil {
		return
	}
	for lang, data := range locales {
		t.Add(lang, data)
	}
}

// Languages returns the sorted registered languages.
func (t *inMemTranslatorStorage) Languages() []string {
	return slices.Sorted(maps.Keys(t.formats))
}

// Revision returns the current revision of the translations.
func (t *inMemTranslatorStorage) Revision() uint64 {
	return t.revision.Load()
}

// Get returns the translated value for a given format and language preferences.
// A format with plural forms (format#one, format#few, format#many, format#other) is translated
// by the plural category of the first integer argument in the language.
func (t *inMemTranslatorStorage) Get(prefer []string, key string, args ...any) string {
	return t.getParams(prefer, key, args, nil)
}

// getParams is Get, the storage has no named placeholders.
func (t *inMemTranslatorStorage) getParams(prefer []string, key string, args []any, _ map[string]any) string {
	for _, lang := range prefer {
		if msg, ok := t.Translate(lang, key, args, nil); ok {
			return msg
		}
	}
	return format(key, args)
}

// Translate returns the translation of the key in the language, see Source.
func (t *inMemTranslatorStorage) Translate(lang, key string, args []any, _ map[string]any) (string, bool) {
	langFormat, ok := t.translate(lang, key, args)
	if !ok {
		return "", false
	}
	return format(langFormat, args), true
}

// translate returns the translation of format in lang, the plural form if the format has plural forms.
func (t *inMemTranslatorStorage) translate(lang, format string, args []any) (string, bool) {
	indexed, ok := t.formats[lang][format]
	if !ok {
		return "", false
	}
	if indexed.forms != nil && len(indexed.forms) == 0 {
		return indexed.plain, true
	}
	n, ok := pluralCount(args)
	if !ok {
		return "", false
	}
	if langFormat, ok := indexed.forms[pluralCategory(lang, n)]; ok {
		return langFormat, true
	}
	langFormat, ok := indexed.forms[pluralOther]
	return langFormat, ok
}
