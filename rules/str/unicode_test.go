package str_test

import (
	"context"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/insei/valigo"
	"github.com/insei/valigo/internal/testenv"
	"github.com/insei/valigo/rules/str"
)

func TestUnicodeRules(t *testing.T) {
	tests := []struct {
		name    string
		rule    func(*str.BaseConfigurator)
		message string
		valid   []string
		invalid []string
	}{
		{
			name: "alpha unicode", rule: func(c *str.BaseConfigurator) { c.AlphaUnicode() }, message: "Should contain only Unicode letters",
			valid:   []string{"abc", "这是一个测试字符串", "あいうえおfoobar", "ｶﾀｶﾅ", "ª"},
			invalid: []string{"", "this is a test string", "123", "<>@;.-=", "ひらがな・カタカナ、．漢字", "test＠example.com", "1234abcDE", "١", "\xff"},
		},
		{
			name: "alphanum unicode", rule: func(c *str.BaseConfigurator) { c.AlphanumUnicode() }, message: "Should contain only Unicode letters and numbers",
			valid:   []string{"abc", "这是一个测试字符串", "123", "あいうえおfoobar", "1234abcDE", "ｶﾀｶﾅ", "١", "Ⅻ", "½"},
			invalid: []string{"", "this is a test string", "<>@;.-=", "ひらがな・カタカナ、．漢字", "test＠example.com", "\xff"},
		},
		{
			name: "alpha space", rule: func(c *str.BaseConfigurator) { c.AlphaSpace() }, message: "Should contain only ASCII letters and spaces",
			valid:   []string{"abcd", "abc def", "  "},
			invalid: []string{"", "abc!", "abc1", "áçć", "abc\tdef", "abc\ndef", "\xff"},
		},
		{
			name: "alphanum space", rule: func(c *str.BaseConfigurator) { c.AlphanumSpace() }, message: "Should contain only ASCII letters, digits and spaces",
			valid:   []string{"abcd 123", "  ", "abc123", "123", "abc"},
			invalid: []string{"", "áçć 123", "日本 123", "abc!", "abc\t123", "abc\n123", "abc-123", "abc🙂123", "\xff"},
		},
		{
			name: "contains rune", rule: func(c *str.BaseConfigurator) { c.ContainsRune('☻') }, message: "Should contain the character ☻",
			valid: []string{"a☺b☻c☹d", "☻"}, invalid: []string{"abcd", "", "☺"},
		},
		{
			name: "contains replacement rune", rule: func(c *str.BaseConfigurator) { c.ContainsRune(utf8.RuneError) }, message: "Should contain the character " + string(utf8.RuneError),
			valid: []string{"\xff", "\uFFFD"}, invalid: []string{"abcd", ""},
		},
		{
			name: "excludes rune", rule: func(c *str.BaseConfigurator) { c.ExcludesRune('☻') }, message: "Cannot contain the character ☻",
			valid: []string{"abcd", "", "☺"}, invalid: []string{"a☺b☻c☹d", "☻"},
		},
		{
			name: "excludes replacement rune", rule: func(c *str.BaseConfigurator) { c.ExcludesRune(utf8.RuneError) }, message: "Cannot contain the character " + string(utf8.RuneError),
			valid: []string{"abcd", ""}, invalid: []string{"\xff", "\uFFFD"},
		},
		{
			name: "multibyte", rule: func(c *str.BaseConfigurator) { c.Multibyte() }, message: "Should contain a multibyte character",
			valid: []string{"", "ｶﾀｶﾅ", "123é", "\xff"}, invalid: []string{"1234feerf", "\x00\x7f"},
		},
		{
			name: "print ascii", rule: func(c *str.BaseConfigurator) { c.PrintASCII() }, message: "Should contain only printable ASCII characters",
			valid:   []string{"", "foobar", "0987654321", "test@example.com", "1234abcDEF", " ~"},
			invalid: []string{"ｆｏｏbar", "ｘｙｚ０９８", "１２３456", "ｶﾀｶﾅ", "newline\n", "\x19test\x7F", "\xff"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valigo.New()
			valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) { tt.rule(c.Field(&m.Name).As(str.Of)) })
			for _, value := range tt.valid {
				assert.Empty(t, v.ValidateTyped(context.Background(), &texts{Name: value}), "%q", value)
			}
			for _, value := range tt.invalid {
				errs := v.ValidateTyped(context.Background(), &texts{Name: value})
				if assert.Len(t, errs, 1, "%q", value) {
					assert.Equal(t, tt.message, errs[0].Message, "%q", value)
				}
			}
		})
	}
}

func TestUnicodeRulesTypes(t *testing.T) {
	v := valigo.New()
	valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Status).As(str.Of).AlphanumUnicode()
		c.Field(&m.NamePtr).As(str.Of).AlphaUnicode().AlphanumUnicode().AlphaSpace().AlphanumSpace().
			ContainsRune('x').ExcludesRune('y').Multibyte().PrintASCII()
	})
	assert.Empty(t, v.ValidateTyped(context.Background(), &texts{Status: "１２abc"}))
	assert.Empty(t, v.ValidateTyped(context.Background(), &texts{Status: "１２abc"}), "a nil pointer is absent")
}

func TestUnicodeRulesDontAllocate(t *testing.T) {
	if testenv.RaceEnabled {
		t.Skip("allocations are not stable under the race detector")
	}
	v := valigo.New()
	valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Name).As(str.Of).AlphaUnicode().ContainsRune('и').ExcludesRune('x').Multibyte()
		c.Field(&m.Repeat).As(str.Of).AlphanumUnicode()
		c.Field(&m.Status).As(str.Of).AlphaSpace()
		c.Field(&m.NamePtr).As(str.Of).AlphanumSpace().PrintASCII()
	})
	obj := &texts{Name: "Привет", Repeat: "１２abc", Status: "Hello World", NamePtr: ptr("abc 123")}
	ctx := context.Background()
	assert.Nil(t, v.Validate(ctx, obj))
	assert.Zero(t, testing.AllocsPerRun(100, func() { v.Validate(ctx, obj) }))
}

func TestUnicodeCodes(t *testing.T) {
	v := valigo.New(valigo.WithErrorFields(valigo.AllErrorFields))
	valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Name).As(str.Of).AlphaUnicode().AlphanumUnicode().AlphaSpace().AlphanumSpace().
			ContainsRune('☻').ExcludesRune('x').Multibyte().PrintASCII()
	})
	errs := v.ValidateTyped(context.Background(), &texts{Name: "x\n"})
	var codes []string
	params := map[string]map[string]any{}
	for _, err := range errs {
		codes = append(codes, err.Code)
		params[err.Code] = err.Params
	}
	assert.Equal(t, []string{
		"string.alpha_unicode", "string.alphanum_unicode", "string.alpha_space", "string.alphanum_space",
		"string.contains_rune", "string.excludes_rune", "string.multibyte", "string.print_ascii",
	}, codes)
	assert.Equal(t, map[string]any{"rune": "☻"}, params["string.contains_rune"])
	assert.Equal(t, map[string]any{"rune": "x"}, params["string.excludes_rune"])

	var patterns []any
	for _, constraint := range v.Constraints() {
		if constraint.Keyword == "pattern" {
			patterns = append(patterns, constraint.Value)
		}
	}
	assert.Equal(t, []any{
		`^[\p{L}]+$`, `^[\p{L}\p{N}]+$`, `^[a-zA-Z ]+$`, `^[a-zA-Z0-9 ]+$`, `☻`, `^$|[^\x00-\x7F]`, `^[\x20-\x7E]*$`,
	}, patterns)
}
