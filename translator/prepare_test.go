package translator

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type directStorage struct{}

func (directStorage) Get(_ []string, format string, _ ...any) string {
	return format
}

type customSnapshotStorage struct {
	languages []string
}

func (customSnapshotStorage) Get(_ []string, format string, _ ...any) string {
	return format
}

func (s customSnapshotStorage) Languages() []string { return s.languages }
func (customSnapshotStorage) Revision() uint64      { return 1 }

type changingSnapshotStorage struct {
	customSnapshotStorage
	calls int
}

func (s *changingSnapshotStorage) Revision() uint64 {
	s.calls++
	return uint64(s.calls)
}

func TestPreparedMessage(t *testing.T) {
	storage := NewInMemStorage(WithInMemData(map[string]map[string]string{
		"en": {
			"greet":       "Hello, %s!",
			"items#one":   "%d item",
			"items#other": "%d items",
		},
		"ru": {"greet": "Привет, %s!"},
	}))
	tr := New(WithStorage(storage))
	preparer, ok := tr.(Preparer)
	require.True(t, ok)
	prepared := preparer.Prepare("greet", []any{"Ann"}, nil)
	require.NotNil(t, prepared)
	assert.Equal(t, "Hello, Ann!", mustPrepared(t, prepared, context.Background()))
	assert.Equal(t, "Hello, Ann!", prepared.Resolve(context.Background()))
	assert.Equal(t, "Привет, Ann!", mustPrepared(t, prepared, ContextWithLanguages(context.Background(), "ru")))
	assert.Equal(t, "Hello, Ann!", mustPrepared(t, prepared, ContextWithLanguages(context.Background(), "unknown")), "fallback to English")

	one := preparer.Prepare("items", []any{1}, map[string]any{"count": 1})
	assert.Equal(t, "1 item", mustPrepared(t, one, context.Background()))
	many := preparer.Prepare("items", []any{2}, map[string]any{"count": 2})
	assert.Equal(t, "2 items", mustPrepared(t, many, context.Background()))

	custom := New(WithStorage(storage), WithPreferredLanguagesFn(func(context.Context) []string { return []string{"ru"} }))
	prepared = custom.(Preparer).Prepare("greet", []any{"Ann"}, nil)
	assert.Equal(t, "Привет, Ann!", mustPrepared(t, prepared, context.Background()))
}

func mustPrepared(t *testing.T, message *PreparedMessage, ctx context.Context) string {
	t.Helper()
	text, ok := message.Get(ctx)
	require.True(t, ok)
	return text
}

func TestPreparedMessageRevision(t *testing.T) {
	storage := NewInMemStorage(WithInMemData(map[string]map[string]string{
		"en": {"greet": "Hello, %s!"},
	}))
	metadata, ok := storage.(SnapshotStorage)
	require.True(t, ok)
	assert.True(t, slices.IsSorted(metadata.Languages()))
	assert.Contains(t, metadata.Languages(), "en")

	tr := New(WithStorage(storage))
	prepared := tr.(Preparer).Prepare("greet", []any{"Ann"}, nil)
	require.NotNil(t, prepared)
	revision := metadata.Revision()
	storage.Add("en", map[string]string{"greet": "Updated, %s!"})
	assert.Greater(t, metadata.Revision(), revision)
	if _, ok := prepared.Get(context.Background()); ok {
		t.Error("a message from the previous storage revision was used")
	}
	assert.Equal(t, "Updated, Ann!", prepared.Resolve(context.Background()))
	assert.Equal(t, "Updated, Ann!", tr.T(context.Background(), "greet", "Ann"))

	fresh := tr.(Preparer).Prepare("greet", []any{"Ann"}, nil)
	assert.Equal(t, "Updated, Ann!", mustPrepared(t, fresh, context.Background()))
	storage.Merge(map[string]map[string]string{"ru": {"greet": "Привет, %s!"}})
	assert.Greater(t, metadata.Revision(), revision+1)
}

func TestPreparedMessageConcurrent(t *testing.T) {
	storage := NewInMemStorage(WithInMemData(map[string]map[string]string{
		"en": {"greet": "Hello"},
		"ru": {"greet": "Привет"},
	}))
	tr := New(WithStorage(storage))
	prepared := tr.(Preparer).Prepare("greet", nil, nil)
	require.NotNil(t, prepared)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		lang := "en"
		if i%2 == 1 {
			lang = "ru"
		}
		wg.Go(func() {
			ctx := ContextWithLanguages(context.Background(), lang)
			assert.Equal(t, map[string]string{"en": "Hello", "ru": "Привет"}[lang], mustPrepared(t, prepared, ctx))
		})
	}
	wg.Wait()
	var zero PreparedMessage
	if _, ok := zero.Get(context.Background()); ok {
		t.Error("a zero PreparedMessage must be unusable")
	}
	assert.Empty(t, zero.Resolve(context.Background()))
}

func TestPrepareFallbacks(t *testing.T) {
	tr := New(WithStorage(directStorage{}))
	assert.Nil(t, tr.(Preparer).Prepare("key", nil, nil))

	tr = New(WithStorage(customSnapshotStorage{}))
	assert.Nil(t, tr.(Preparer).Prepare("key", nil, nil), "storage without languages")

	tr = New(WithStorage(customSnapshotStorage{languages: []string{"ru"}}))
	prepared := tr.(Preparer).Prepare("key", nil, nil)
	assert.Equal(t, "key", mustPrepared(t, prepared, context.Background()), "prepare the missing default language too")

	tr = New(WithStorage(&changingSnapshotStorage{customSnapshotStorage: customSnapshotStorage{languages: []string{"en"}}}))
	assert.Nil(t, tr.(Preparer).Prepare("key", nil, nil), "the revision changed while preparing")
}
