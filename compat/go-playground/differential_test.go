package playground_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	playground "github.com/go-playground/validator/v10"
	"github.com/insei/fmap/v3"

	"github.com/insei/valigo/internal/helper"
	"github.com/insei/valigo/internal/tags"
	"github.com/insei/valigo/internal/zero"
	"github.com/insei/valigo/shared"
)

type differentialCase struct {
	name       string
	rule       string
	tag        string
	typ        reflect.Type
	valid      any
	invalid    any
	difference string
}

func ruleName(tag string) string {
	name, _, _ := strings.Cut(tag, ",")
	name, _, _ = strings.Cut(name, "=")
	return name
}

func stringCase(tag, valid, invalid string) differentialCase {
	return differentialCase{name: tag + "/string", rule: ruleName(tag), tag: tag, typ: reflect.TypeFor[string](), valid: valid, invalid: invalid}
}

func intCase(tag string, valid, invalid int) differentialCase {
	return differentialCase{name: tag + "/int", rule: ruleName(tag), tag: tag, typ: reflect.TypeFor[int](), valid: valid, invalid: invalid}
}

func floatCase(tag string, valid, invalid float64) differentialCase {
	return differentialCase{name: tag + "/float64", rule: ruleName(tag), tag: tag, typ: reflect.TypeFor[float64](), valid: valid, invalid: invalid}
}

var emptyString string

var differentialCases = []differentialCase{
	stringCase("required", "x", ""),
	{
		name: "required/empty slice", rule: "required", tag: "required", typ: reflect.TypeFor[[]string](),
		valid: []string{}, invalid: []string(nil),
		difference: "go-playground accepts an empty non-nil slice, valigo requires a non-empty slice",
	},
	{
		name: "required/pointer to empty string", rule: "required", tag: "required", typ: reflect.TypeFor[*string](),
		valid: &emptyString, invalid: (*string)(nil),
		difference: "go-playground accepts a non-nil pointer to an empty string, valigo checks the pointed-to value",
	},
	{name: "required/bool", rule: "required", tag: "required", typ: reflect.TypeFor[bool](), valid: true, invalid: false},
	stringCase("omitempty,email", "", "invalid"),
	stringCase("min=2", "ab", "a"),
	stringCase("max=2", "ab", "abc"),
	stringCase("len=2", "ёя", "a"),
	intCase("gt=1", 2, 1),
	intCase("gte=1", 1, 0),
	intCase("lt=5", 4, 5),
	intCase("lte=5", 5, 6),
	stringCase("eq=x", "x", "y"),
	stringCase("ne=x", "y", "x"),
	stringCase("oneof=a b", "a", "c"),
	stringCase("contains=ell", "hello", "world"),
	stringCase("excludes=x", "hello", "x"),
	stringCase("startswith=he", "hello", "world"),
	stringCase("endswith=lo", "hello", "world"),
	stringCase("startsnotwith=ab", "ac", "abc"),
	stringCase("endsnotwith=ab", "ac", "cab"),
	stringCase("containsany=lo", "hello", "abc"),
	stringCase("excludesall=xyz", "abc", "x"),
	stringCase("containsrune=☻", "a☺b☻c☹d", "abcd"),
	stringCase("excludesrune=☻", "abcd", "a☺b☻c☹d"),
	stringCase("eq_ignore_case=Yes", "yes", "no"),
	stringCase("alpha", "abc", "a1"),
	stringCase("alphanum", "a1", "a-"),
	stringCase("alphaunicode", "这是一个测试字符串", "abc 123"),
	stringCase("alphanumunicode", "１２abc", "abc 123"),
	stringCase("alphaspace", "abc def", "abc!"),
	stringCase("alphanumspace", "abcd 123", "áçć 123"),
	stringCase("multibyte", "", "1234feerf"),
	stringCase("printascii", "foobar", "newline\n"),
	stringCase("number", "123", "1.5"),
	stringCase("numeric", "-1.5", "abc"),
	stringCase("hexadecimal", "ff", "zz"),
	stringCase("ascii", "abc", "ё"),
	stringCase("lowercase", "abc", "Abc"),
	stringCase("uppercase", "ABC", "ABc"),
	stringCase("email", "ann@example.com", "invalid"),
	stringCase("url", "https://example.com", "://"),
	func() differentialCase {
		test := stringCase("http_url", "http://example.com", "ftp://example.com")
		test.difference = "valigo applies the general URL rule and accepts non-HTTP schemes"
		return test
	}(),
	stringCase("uuid", "6ba7b810-9dad-11d1-80b4-00c04fd430c8", "invalid"),
	stringCase("ip", "192.0.2.1", "999.0.0.1"),
	stringCase("ipv4", "192.0.2.1", "::1"),
	stringCase("ipv6", "::1", "192.0.2.1"),
	stringCase("cidr", "192.0.2.0/24", "192.0.2.0/99"),
	stringCase("mac", "00:11:22:33:44:55", "invalid"),
	stringCase("hostname", "example.com", "-bad-.com"),
	stringCase("hostname_rfc1123", "example.com", "-bad-.com"),
	stringCase("e164", "+33123456789", "123"),
	stringCase("base64", "aGVsbG8=", "%%"),
	stringCase("base64url", "aGVsbG8=", "%%"),
	stringCase("json", `{"a":1}`, `{`),
	stringCase("semver", "1.2.3", "1.2"),
	stringCase("hexcolor", "#a1b2c3", "#xyz"),
	stringCase("datetime=2006-01-02", "2026-01-02", "02.01.2026"),
	stringCase("iso3166_1_alpha2", "US", "XX"),
	stringCase("iso4217", "USD", "ZZZ"),
	stringCase("credit_card", "4111111111111111", "4111111111111112"),
	stringCase("luhn_checksum", "4111111111111111", "4111111111111112"),
	floatCase("latitude", 45, 91),
	floatCase("longitude", 90, 181),
	{
		name: "unique/strings", rule: "unique", tag: "unique", typ: reflect.TypeFor[[]string](),
		valid: []string{"a", "b"}, invalid: []string{"a", "a"},
	},
	{
		name: "dive/required strings", rule: "dive", tag: "dive,required", typ: reflect.TypeFor[[]string](),
		valid: []string{"a"}, invalid: []string{""},
	},
	{
		name: "gt/future time", rule: "gt", tag: "gt", typ: reflect.TypeFor[time.Time](),
		valid: time.Now().Add(time.Hour), invalid: time.Now().Add(-time.Hour),
	},
}

func TestDifferential(t *testing.T) {
	upstream := playground.New()
	for _, test := range differentialCases {
		t.Run(test.name, func(t *testing.T) {
			mismatches := 0
			for _, fixture := range []struct {
				name  string
				value any
				valid bool
			}{{"valid", test.valid, true}, {"invalid", test.invalid, false}} {
				t.Run(fixture.name, func(t *testing.T) {
					typ := reflect.StructOf([]reflect.StructField{{
						Name: "Value", Type: test.typ, Tag: reflect.StructTag(`validate:"` + test.tag + `"`),
					}})
					obj := reflect.New(typ)
					obj.Elem().Field(0).Set(reflect.ValueOf(fixture.value))
					upstreamErr := upstream.Struct(obj.Interface())
					if upstreamValid := upstreamErr == nil; upstreamValid != fixture.valid {
						t.Fatalf("incorrect upstream fixture: valid=%v, error=%v", fixture.valid, upstreamErr)
					}
					valigoErrs := validateValigo(t, typ, obj)
					if (upstreamErr == nil) == (len(valigoErrs) == 0) {
						if test.difference != "" {
							t.Logf("documented difference is absent for this fixture: %s", test.difference)
						}
						return
					}
					mismatches++
					if test.difference == "" {
						t.Errorf("decisions differ: go-playground=%v, valigo=%v", upstreamErr, valigoErrs)
					}
				})
			}
			if test.difference != "" && mismatches == 0 {
				t.Fatalf("documented difference is stale: %s", test.difference)
			}
		})
	}
}

func validateValigo(t *testing.T, typ reflect.Type, obj reflect.Value) []shared.Error {
	t.Helper()
	model := reflect.New(typ).Interface()
	zero.Must(model)
	storage, err := fmap.GetFrom(model)
	if err != nil {
		t.Fatal(err)
	}
	var fns []shared.ValidationFn
	tags.Apply(tags.Struct{
		Storage: storage,
		Model:   model,
		Helper:  helper.New(),
		Fields: func(ptr any) fmap.Field {
			field, err := storage.GetFieldByPtr(model, ptr)
			if err != nil {
				t.Fatal(err)
			}
			return field
		},
		Add: func(fn shared.ValidationFn) { fns = append(fns, fn) },
	}, "validate")
	var errs []shared.Error
	for _, fn := range fns {
		errs = fn(context.Background(), helper.New(), obj.Interface(), errs)
	}
	return errs
}
