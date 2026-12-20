package translator

import "context"

// PreparedMessage is an immutable set of translated messages for one configured rule.
// Get reads the set without writes, locks or retaining the request context.
type PreparedMessage struct {
	storage          SnapshotStorage
	revision         uint64
	messages         map[string]string
	defaultLang      string
	preferredLangsFn func(context.Context) []string
	translate        func(context.Context) string
}

// Get returns the prepared message for the languages of ctx.
// It reports false when the storage has changed or the message cannot be prepared.
func (p *PreparedMessage) Get(ctx context.Context) (string, bool) {
	if p.storage == nil || p.storage.Revision() != p.revision {
		return "", false
	}
	preferred := GetPreferredLanguagesFromContext(ctx)
	if p.preferredLangsFn != nil {
		preferred = p.preferredLangsFn(ctx)
	}
	for _, lang := range preferred {
		if message, ok := p.messages[lang]; ok {
			return message, true
		}
	}
	message, ok := p.messages[p.defaultLang]
	return message, ok
}

// Resolve returns a prepared message or translates directly when its storage has changed.
// It never writes to the prepared set.
func (p *PreparedMessage) Resolve(ctx context.Context) string {
	if message, ok := p.Get(ctx); ok {
		return message
	}
	if p.translate == nil {
		return ""
	}
	return p.translate(ctx)
}

// Prepare returns an immutable message set when the storage supports snapshots.
func (t *translator) Prepare(key string, args []any, params map[string]any) *PreparedMessage {
	storage, ok := t.storage.(SnapshotStorage)
	if !ok {
		return nil
	}
	revision := storage.Revision()
	languages := storage.Languages()
	if len(languages) == 0 {
		return nil
	}
	messages := make(map[string]string, len(languages)+1)
	for _, lang := range languages {
		preferred := []string{lang}
		if lang != t.defaultLang {
			preferred = append(preferred, t.defaultLang)
		}
		messages[lang] = t.prepareMessage(preferred, key, args, params)
	}
	if _, ok := messages[t.defaultLang]; !ok {
		messages[t.defaultLang] = t.prepareMessage([]string{t.defaultLang}, key, args, params)
	}
	if storage.Revision() != revision {
		return nil
	}
	return &PreparedMessage{
		storage:          storage,
		revision:         revision,
		messages:         messages,
		defaultLang:      t.defaultLang,
		preferredLangsFn: t.getPreferredLanguages,
		translate: func(ctx context.Context) string {
			return t.TParams(ctx, key, args, params)
		},
	}
}

func (t *translator) prepareMessage(preferred []string, key string, args []any, params map[string]any) string {
	if source, ok := t.storage.(paramsStorage); ok {
		return source.getParams(preferred, key, args, params)
	}
	return t.storage.Get(preferred, key, args...)
}
