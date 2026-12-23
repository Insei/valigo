package tags_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type unicodeTagStrings struct {
	Alpha      string            `validate:"alphaunicode"`
	Alphanum   string            `validate:"alphanumunicode"`
	Space      string            `validate:"alphaspace"`
	NumSpace   string            `validate:"alphanumspace"`
	Contains   string            `validate:"containsrune=☻"`
	Excludes   string            `validate:"excludesrune=☻"`
	Multibyte  string            `validate:"multibyte"`
	Print      string            `validate:"printascii"`
	Named      tagsStatus        `validate:"alphanumunicode"`
	Pointer    *string           `validate:"alphaunicode"`
	Elements   []string          `validate:"dive,alphanumspace"`
	Dictionary map[string]string `validate:"dive,keys,alphaunicode,endkeys,printascii"`
}

func TestUnicodeStrings(t *testing.T) {
	alpha := "Я"
	valid := &unicodeTagStrings{
		Alpha: "Привет", Alphanum: "１２abc", Space: "Hello World", NumSpace: "abc 123",
		Contains: "a☻", Excludes: "abc", Multibyte: "", Print: "hello ~", Named: "Ⅻ",
		Elements: []string{"abc 123"}, Dictionary: map[string]string{"Привет": "hello"},
	}
	assert.Empty(t, codes(t, valid), "a nil pointer is absent")
	valid.Pointer = &alpha
	assert.Empty(t, codes(t, valid))

	invalid := "abc1"
	assert.Equal(t, []string{
		"Alpha string.alpha_unicode", "Alphanum string.alphanum_unicode", "Space string.alpha_space",
		"NumSpace string.alphanum_space", "Contains string.contains_rune", "Excludes string.excludes_rune",
		"Multibyte string.multibyte", "Print string.print_ascii", "Named string.alphanum_unicode",
		"Pointer string.alpha_unicode", "Elements[1] string.alphanum_space", "Dictionary[abc1] string.alpha_unicode",
	}, codes(t, &unicodeTagStrings{
		Alpha: invalid, Alphanum: "abc ", Space: invalid, NumSpace: "abc-1", Contains: "abc", Excludes: "a☻",
		Multibyte: "abc", Print: "abc\n", Named: "abc ", Pointer: &invalid, Elements: []string{"abc", "a-1"},
		Dictionary: map[string]string{"abc1": "ok"},
	}))
}
