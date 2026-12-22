package str_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/insei/valigo"
	"github.com/insei/valigo/internal/testenv"
	"github.com/insei/valigo/rules/str"
	"github.com/insei/valigo/shared"
)

type status string

type texts struct {
	Repeat  string
	Name    string
	NamePtr *string
	Status  status
	Tags    []string
	TagPtrs []*string
	TagsPtr *[]string
}

func ptr[T any](v T) *T {
	return &v
}

func validate(t *testing.T, cfg func(c valigo.Configurator[texts], m *texts), obj *texts) []string {
	t.Helper()
	v := valigo.New()
	valigo.Configure[texts](v, cfg)
	var msgs []string
	for _, err := range v.ValidateTyped(context.Background(), obj) {
		msgs = append(msgs, err.Location+": "+err.Message)
	}
	return msgs
}

func TestRules(t *testing.T) {
	digits := regexp.MustCompile(`^\d+$`)
	tests := []struct {
		name string
		cfg  func(c valigo.Configurator[texts], m *texts)
		obj  *texts
		want []string
	}{
		{"max len", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MaxLen(2) }, &texts{Name: "abc"}, []string{"Name: Cannot be longer than 2 characters"}},
		{"min len", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MinLen(4) }, &texts{Name: "abc"}, []string{"Name: Cannot be shorter than 4 characters"}},
		{"len in bytes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MaxLen(2) }, &texts{Name: "яя"}, []string{"Name: Cannot be longer than 2 characters"}},
		{"required empty", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Required() }, &texts{}, []string{"Name: Should be fulfilled"}},
		{"required nil", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.NamePtr).As(str.Of).Required() }, &texts{}, []string{"NamePtr: Should be fulfilled"}},
		{"required empty pointer", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.NamePtr).As(str.Of).Required() }, &texts{NamePtr: ptr("")}, []string{"NamePtr: Should be fulfilled"}},
		{"any of", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Status).As(str.Of).AnyOf("on", "off") }, &texts{Status: "idle"}, []string{"Status: Only [on off] values is allowed"}},
		{"regexp", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Regexp(digits) }, &texts{Name: "12a"}, []string{"Name: Doesn't match required regexp pattern"}},
		{"regexp custom key", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Regexp(digits, str.WithRegexpLocaleKey("Only digits"))
		}, &texts{Name: "12a"}, []string{"Name: Only digits"}},
		{"regexp empty key keeps default", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Regexp(digits, str.WithRegexpLocaleKey(""))
		}, &texts{Name: "a"}, []string{"Name: Doesn't match required regexp pattern"}},
		{"email ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Email() }, &texts{Name: "user@mail.example.com"}, nil},
		{"email fail", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Email() }, &texts{Name: "user@"}, []string{"Name: Should be email address"}},
		{"url", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).URL() }, &texts{Name: "example.com"}, []string{"Name: Should be URL"}},
		{"url ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).URL() }, &texts{Name: "https://example.com"}, nil},
		{"ip", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).IP() }, &texts{Name: "1.2.3"}, []string{"Name: Should be IP address"}},
		{"ipv4", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).IPv4() }, &texts{Name: "::1"}, []string{"Name: Should be IPv4 address"}},
		{"ipv6", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).IPv6() }, &texts{Name: "127.0.0.1"}, []string{"Name: Should be IPv6 address"}},
		{"hostname", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Hostname() }, &texts{Name: "a_b"}, []string{"Name: Should be hostname"}},
		{"uuid", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).UUID() }, &texts{Name: "nope"}, []string{"Name: Should be UUID"}},
		{"alphanumeric", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Alphanumeric() }, &texts{Name: "a-b"}, []string{"Name: Should contain only letters and digits"}},
		{"excludes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Excludes("b") }, &texts{Name: "ab"}, []string{"Name: Cannot contain b"}},
		{"contains any", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).ContainsAny("xy") }, &texts{Name: "ab"}, []string{"Name: Should contain any of the characters xy"}},
		{"excludes any", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).ExcludesAny("xb") }, &texts{Name: "ab"}, []string{"Name: Cannot contain the characters xb"}},
		{"not prefix", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).NotPrefix("a") }, &texts{Name: "ab"}, []string{"Name: Cannot start with a"}},
		{"not suffix", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).NotSuffix("b") }, &texts{Name: "ab"}, []string{"Name: Cannot end with b"}},
		{"equal fold", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).EqualFold("abc") }, &texts{Name: "ab"}, []string{"Name: Should be equal to abc ignoring case"}},
		{"alpha", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Alpha() }, &texts{Name: "a1"}, []string{"Name: Should contain only letters"}},
		{"digits", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Digits() }, &texts{Name: "1a"}, []string{"Name: Should contain only digits"}},
		{"numeric", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Numeric() }, &texts{Name: "1."}, []string{"Name: Should be a number"}},
		{"hexadecimal", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Hexadecimal() }, &texts{Name: "0xg"}, []string{"Name: Should be hexadecimal"}},
		{"negative rules ok", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Excludes("x").ContainsAny("b").ExcludesAny("xy").NotPrefix("b").NotSuffix("a").EqualFold("AB").Alpha()
		}, &texts{Name: "ab"}, nil},
		{"number rules ok", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Digits().Numeric().Hexadecimal()
		}, &texts{Name: "0042"}, nil},
		{"signed numeric ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Numeric() }, &texts{Name: "-3.25"}, nil},
		{"hex prefix ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Hexadecimal() }, &texts{Name: "0xFF"}, nil},
		{"not equal field", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).NotEqualField(&m.Repeat) }, &texts{Name: "a", Repeat: "a"}, []string{"Name: Cannot be equal to Repeat"}},
		{"prefix", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Prefix("ab") }, &texts{Name: "ba"}, []string{"Name: Should start with ab"}},
		{"suffix", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Suffix("ab") }, &texts{Name: "ba"}, []string{"Name: Should end with ab"}},
		{"contains", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Contains("x") }, &texts{Name: "ba"}, []string{"Name: Should contain x"}},
		{"substring rules ok", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Prefix("a").Suffix("c").Contains("b")
		}, &texts{Name: "abc"}, nil},
		{"max runes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MaxRunes(2) }, &texts{Name: "яяя"}, []string{"Name: Cannot be longer than 2 characters"}},
		{"max runes counts runes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MaxRunes(2) }, &texts{Name: "яя"}, nil},
		{"min runes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MinRunes(3) }, &texts{Name: "яя"}, []string{"Name: Cannot be shorter than 3 characters"}},
		{"min runes exact", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MinRunes(3) }, &texts{Name: "яяя"}, nil},
		{"min runes short bytes", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MinRunes(3) }, &texts{Name: "я"}, []string{"Name: Cannot be shorter than 3 characters"}},
		{"min runes zero", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MinRunes(0) }, &texts{}, nil},
		{"max runes negative", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MaxRunes(-1) }, &texts{}, []string{"Name: Cannot be longer than -1 character"}},
		{"equal field", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).EqualField(&m.Repeat) }, &texts{Name: "a", Repeat: "b"}, []string{"Name: Should be equal to Repeat"}},
		{"equal field ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).EqualField(&m.Repeat) }, &texts{Name: "a", Repeat: "a"}, nil},
		{"base64", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Base64() }, &texts{Name: "x"}, []string{"Name: Should be base64 encoded"}},
		{"base64url", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Base64URL() }, &texts{Name: "+"}, []string{"Name: Should be base64url encoded"}},
		{"json", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).JSON() }, &texts{Name: "{"}, []string{"Name: Should be JSON"}},
		{"semver", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Semver() }, &texts{Name: "v1"}, []string{"Name: Should be semantic version"}},
		{"cidr", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).CIDR() }, &texts{Name: "1.2.3.4"}, []string{"Name: Should be CIDR"}},
		{"mac", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).MAC() }, &texts{Name: "00:11"}, []string{"Name: Should be MAC address"}},
		{"e164", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).E164() }, &texts{Name: "8900"}, []string{"Name: Should be E.164 phone number"}},
		{"hex color", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).HexColor() }, &texts{Name: "red"}, []string{"Name: Should be hex color"}},
		{"ascii", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).ASCII() }, &texts{Name: "яя"}, []string{"Name: Should contain only ASCII characters"}},
		{"lowercase", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Lowercase() }, &texts{Name: "Ab"}, []string{"Name: Should be lowercase"}},
		{"uppercase", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Uppercase() }, &texts{Name: "Ab"}, []string{"Name: Should be uppercase"}},
		{"datetime", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Datetime("2006-01-02") }, &texts{Name: "01.05.2026"}, []string{"Name: Should be date and time in 2006-01-02 format"}},
		{"country code", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).CountryCode() }, &texts{Name: "XX"}, []string{"Name: Should be ISO 3166-1 alpha-2 country code"}},
		{"currency code", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).CurrencyCode() }, &texts{Name: "ABC"}, []string{"Name: Should be ISO 4217 currency code"}},
		{"luhn", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Luhn() }, &texts{Name: "123"}, []string{"Name: Should have valid Luhn checksum"}},
		{"credit card", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).CreditCard() }, &texts{Name: "4111"}, []string{"Name: Should be credit card number"}},
		{"credit card ok", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).CreditCard().Luhn() }, &texts{Name: "4111111111111111"}, nil},
		{"nil pointer skipped", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.NamePtr).As(str.Of).MinLen(1).MaxLen(0).AnyOf("x").Regexp(digits).Email()
		}, &texts{}, nil},
		{"trim before checks", func(c valigo.Configurator[texts], m *texts) { c.Field(&m.Name).As(str.Of).Trim().Required() }, &texts{Name: "  "}, []string{"Name: Should be fulfilled"}},
		{"when", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).When(func(_ context.Context, v string) bool { return v != "" }).Email()
		}, &texts{}, nil},
		{"custom", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.Name).As(str.Of).Custom(func(ctx context.Context, h *shared.FieldCustomHelper, v string) []shared.Error {
				if v == "admin" {
					return []shared.Error{h.ErrorT(ctx, v, "Is reserved")}
				}
				return nil
			})
		}, &texts{Name: "admin"}, []string{"Name: Is reserved"}},

		{"slice length", func(c valigo.Configurator[texts], m *texts) { c.Slice(&m.Tags).MinLen(3).MaxLen(1) }, &texts{Tags: []string{"a", "b"}}, []string{
			"Tags: Cannot contain less than 3 elements", "Tags: Cannot contain more than 1 element",
		}},
		{"slice required", func(c valigo.Configurator[texts], m *texts) {
			c.Field(&m.TagsPtr).As(shared.SlicePtr).Required()
		}, &texts{}, []string{"TagsPtr: Should be fulfilled"}},
		{"slice each", func(c valigo.Configurator[texts], m *texts) {
			c.Slice(&m.TagPtrs).Each(func(e *shared.Field[*string]) { e.As(str.Of).Required().MaxLen(1) })
		}, &texts{TagPtrs: []*string{ptr("ab"), nil, ptr("c")}}, []string{
			"TagPtrs[0]: Cannot be longer than 1 character", "TagPtrs[1]: Should be fulfilled",
		}},
		{"slice regexp", func(c valigo.Configurator[texts], m *texts) {
			c.Slice(&m.Tags).Each(func(e *shared.Field[string]) { e.As(str.Of).Regexp(digits) })
		}, &texts{Tags: []string{"1", "a"}}, []string{
			"Tags[1]: Doesn't match required regexp pattern",
		}},
		{"slice email", func(c valigo.Configurator[texts], m *texts) {
			c.Slice(&m.Tags).Each(func(e *shared.Field[string]) { e.As(str.Of).Email() })
		}, &texts{Tags: []string{"a@b.cc", "a"}}, []string{
			"Tags[1]: Should be email address",
		}},
		{"slice custom", func(c valigo.Configurator[texts], m *texts) {
			c.Slice(&m.Tags).Custom(func(ctx context.Context, h *shared.FieldCustomHelper, v shared.Elems[string]) []shared.Error {
				if v.Len()%2 != 0 {
					return []shared.Error{h.ErrorT(ctx, v.Len(), "Should contain pairs")}
				}
				return nil
			})
		}, &texts{Tags: []string{"a"}}, []string{"Tags: Should contain pairs"}},
		{"slice when", func(c valigo.Configurator[texts], m *texts) {
			c.Slice(&m.Tags).When(func(_ context.Context, v shared.Elems[string]) bool { return v.Len() > 0 }).Each(func(e *shared.Field[string]) { e.As(str.Of).Email() })
		}, &texts{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, validate(t, tt.cfg, tt.obj))
		})
	}
}

func TestTrim(t *testing.T) {
	obj := &texts{Name: " a ", NamePtr: ptr(" b "), Tags: []string{" c "}, TagPtrs: []*string{ptr(" d "), nil}}
	assert.Empty(t, validate(t, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Name).As(str.Of).Trim()
		c.Field(&m.NamePtr).As(str.Of).Trim()
		c.Slice(&m.Tags).Each(func(e *shared.Field[string]) { e.As(str.Of).Trim() })
		c.Slice(&m.TagPtrs).Each(func(e *shared.Field[*string]) { e.As(str.Of).Trim() })
	}, obj))
	assert.Equal(t, "a", obj.Name)
	assert.Equal(t, "b", *obj.NamePtr)
	assert.Equal(t, []string{"c"}, obj.Tags)
	assert.Equal(t, "d", *obj.TagPtrs[0])
}

func TestFormatRulesDontAllocate(t *testing.T) {
	if testenv.RaceEnabled {
		t.Skip("allocations are not stable under the race detector")
	}
	v := valigo.New()
	valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Name).As(str.Of).URL().Prefix("https://").Contains("example").MaxRunes(100)
		c.Field(&m.NamePtr).As(str.Of).Hostname()
		c.Field(&m.Status).As(str.Of).UUID()
		c.Slice(&m.Tags).Each(func(e *shared.Field[string]) { e.As(str.Of).IP().Alphanumeric() })
	})
	obj := &texts{Name: "https://example.com", NamePtr: ptr("example.com"), Status: "6ba7b810-9dad-11d1-80b4-00c04fd430c8"}
	ctx := context.Background()
	assert.Nil(t, v.Validate(ctx, obj))
	assert.Zero(t, testing.AllocsPerRun(100, func() { v.Validate(ctx, obj) }))
}

func TestCodes(t *testing.T) {
	re := regexp.MustCompile(`^x$`)
	v := valigo.New(valigo.WithErrorFields(valigo.AllErrorFields))
	valigo.Configure[texts](v, func(c valigo.Configurator[texts], m *texts) {
		c.Field(&m.Name).As(str.Of).Required().MinLen(5).MaxLen(1).MinRunes(5).MaxRunes(1).AnyOf("x").Regexp(re).Email().URL().
			IP().IPv4().IPv6().Hostname().UUID().Alphanumeric().Prefix("x").Suffix("x").Contains("x").EqualField(&m.Repeat).
			Base64().Base64URL().JSON().Semver().CIDR().MAC().E164().HexColor().ASCII().Lowercase().Uppercase().Datetime("2006").
			CountryCode().CurrencyCode().Luhn().CreditCard().
			Excludes(" ").ContainsAny("xyz").ExcludesAny("ab").NotPrefix("a").NotSuffix("b").EqualFold("X").NotEqualField(&m.Name).
			Alpha().Digits().Numeric().Hexadecimal()
	})
	var codes []string
	params := map[string]map[string]any{}
	for _, err := range v.ValidateTyped(context.Background(), &texts{Name: "a b", Repeat: "c"}) {
		codes = append(codes, err.Code)
		params[err.Code] = err.Params
	}
	assert.Equal(t, []string{
		"string.min_len", "string.max_len", "string.min_runes", "string.max_runes", "string.any_of", "string.regexp",
		"string.email", "string.url", "string.ip", "string.ipv4", "string.ipv6", "string.hostname", "string.uuid",
		"string.alphanumeric", "string.prefix", "string.suffix", "string.contains", "string.equal_field",
		"string.base64", "string.base64url", "string.json", "string.semver", "string.cidr", "string.mac", "string.e164",
		"string.hex_color", "string.uppercase", "string.datetime",
		"string.country_code", "string.currency_code", "string.luhn", "string.credit_card",
		"string.excludes", "string.contains_any", "string.excludes_any", "string.not_prefix", "string.not_suffix",
		"string.equal_fold", "string.not_equal_field", "string.alpha", "string.digits", "string.numeric", "string.hexadecimal",
	}, codes)
	assert.Equal(t, map[string]any{"chars": "xyz"}, params["string.contains_any"])
	assert.Equal(t, map[string]any{"value": "X"}, params["string.equal_fold"])
	assert.Equal(t, map[string]any{"layout": "2006"}, params["string.datetime"])
	assert.Equal(t, map[string]any{"min": 5}, params["string.min_len"])
	assert.Equal(t, map[string]any{"values": []string{"x"}}, params["string.any_of"])
	assert.Equal(t, map[string]any{"substring": "x"}, params["string.contains"])
	assert.Equal(t, map[string]any{"field": "Repeat"}, params["string.equal_field"])

	required := v.ValidateTyped(context.Background(), &texts{})[0]
	assert.Equal(t, "string.required", required.Code)
}
