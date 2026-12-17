package translator

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"gopkg.in/yaml.v3"
)

// EmbedFSLocalesYAML is an embedded file system that contains the locale YAML files.
//
//go:embed locales/*/*.yaml
var EmbedFSLocalesYAML embed.FS

func walkMap(source map[string]any, prefix string, plain func(key, value string), plural func(key, category, value string)) {
	if len(prefix) > 0 {
		prefix += ":"
	}
	for k, v := range source {
		if recMap, ok := v.(map[string]any); ok && isPluralForms(recMap) {
			for category, form := range recMap {
				if strVal, ok := form.(string); ok {
					plural(prefix+k, category, strVal)
				}
			}
		} else if ok {
			walkMap(recMap, prefix+k, plain, plural)
		} else if strVal, ok := v.(string); ok {
			plain(prefix+k, strVal)
		}
	}
}

// fromMap recursively flattens a map of any type into a map of strings.
// It prefixes each key with the given prefix. A map of the plural categories of CLDR is the plural forms
// of the message of its key, they are stored as key#one, key#few, key#many and key#other.
func fromMap(source map[string]any, dest map[string]string, prefix string) {
	walkMap(source, prefix, func(key, value string) { dest[key] = value }, func(key, category, value string) {
		dest[key+"#"+category] = value
	})
}

func readLocales(fsys fs.FS, consume func(lang string, data map[string]any)) error {
	rootDir, err := fs.ReadDir(fsys, "locales")
	if err != nil {
		return fmt.Errorf("%w:%s", err, "can't read locales")
	}
	for _, locale := range rootDir {
		fileBytes, err := fs.ReadFile(fsys, fmt.Sprintf("locales/%s/data.yaml", locale.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w:%s", err, fmt.Sprintf("can't read locales/%s/data.yaml", locale.Name()))
		}
		localeData := make(map[string]any)
		err = yaml.Unmarshal(fileBytes, &localeData)
		if err != nil {
			return fmt.Errorf("%w:%s", err, fmt.Sprintf("can't parse locales/%s/data.yaml", locale.Name()))
		}
		consume(locale.Name(), localeData)
	}
	return nil
}

// LocalesFromFS reads the locale data from a file system and returns a map of locale data.
func LocalesFromFS(fsys fs.FS) (map[string]map[string]string, error) {
	langMap := make(map[string]map[string]string)
	err := readLocales(fsys, func(lang string, data map[string]any) {
		dest := make(map[string]string)
		fromMap(data, dest, "")
		langMap[lang] = dest
	})
	if err != nil {
		return nil, err
	}
	return langMap, nil
}
