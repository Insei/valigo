<h1>
  <img alt="valigo" src="docs/images/valigo-logo-dark.svg#gh-dark-mode-only" width="600">
  <img alt="valigo" src="docs/images/valigo-logo.svg#gh-light-mode-only" width="600">
</h1>

[![codecov](https://codecov.io/gh/Insei/valigo/graph/badge.svg?token=TK4XN3I2Q6)](https://codecov.io/gh/Insei/valigo)
[![build](https://github.com/Insei/valigo/actions/workflows/go.yml/badge.svg)](https://github.com/Insei/valigo/actions/workflows/go.yml)
[![Goreport](https://goreportcard.com/badge/github.com/insei/valigo)](https://goreportcard.com/report/github.com/insei/valigo)
[![GoDoc](https://godoc.org/github.com/insei/valigo?status.svg)](https://godoc.org/github.com/insei/valigo)
valigo is a performance-oriented struct validator for Go services that need compiler-checked rules, a zero-allocation success path and
localized, machine-readable errors. Validation plans are written in Go next to the model and built once at startup.

**[GoValidBench: best median ns/op in 51 of 55 workloads shared by all five Go libraries →](https://insei.github.io/valigo/latest/benchmarks/)**

```go
b.Field(&u.Email).As(valigo.String).Required().Email()
b.Field(&u.Age).As(valigo.Number).AnyOfInterval(18, 120) // the arguments are int: Max("120") doesn't compile
b.Field(&u.Name).As(valigo.Number)                       // doesn't compile: string does not satisfy num.Number
```

# Why valigo?

- **Compiler-checked rules.** Field pointers and generic conversions catch wrong fields and rule arguments at build time, instead of leaving tag mistakes to runtime.
- **Predictable performance.** Accessors and execution plans are built once: a valid object costs 0 B/op and 0 allocs/op. Collect every error, stop at the first failure or stop only the remaining rules of a failed field.
- **Custom rules without registration.** Add `Custom` directly to a field or the whole struct, with typed values, request context and the same translated, coded errors as built-in rules. No interfaces or tag registration are needed.
- **Errors ready for an API.** Every error has a translated message, location, value and stable `Code` by default. Select typed, plain or structured fields with `WithErrorFields`, including named `Params` when needed; RFC 9457 problem details and JSON Schema/OpenAPI export are included.
- **Easy to adopt and extend.** Mix code rules with existing go-playground/validator tags, integrate with gin, echo or huma, and add rules for domain types without changing the core.

# Performance
The same struct and rules, Intel Core i9-14900HX, Go 1.27.0, one CPU, the median of 6 runs. See [Performance](https://insei.github.io/valigo/latest/performance/) for the full comparison and reproduction command, or explore the [interactive benchmarks and version history](https://insei.github.io/valigo/latest/benchmarks/):

| | valid object | invalid object, 6 errors |
|---|---|---|
| hand-written code | 295 ns, 0 allocs | 567 ns, without messages |
| **valigo** | **382 ns, 0 allocs** | **1 334 ns, 11 allocs, translated messages** |
| go-playground/validator | 1 794 ns, 16 allocs | 4 135 ns, 69 allocs, with `Error()` |
| ozzo-validation | 2 891 ns, 38 allocs | 12 729 ns, 140 allocs, with `Error()` |

Documentation: [insei.github.io/valigo](https://insei.github.io/valigo/) — get started, [why valigo](https://insei.github.io/valigo/latest/why-valigo/), the rules of every type, [performance](https://insei.github.io/valigo/latest/performance/).

For AI agents: the [skill](skills/valigo/SKILL.md) with the current API, and the documentation as one file, [llms-full.txt](https://insei.github.io/valigo/latest/llms-full.txt).

# Installation
Go 1.27 or newer is required, the configurator uses generic methods.
```sh
go get github.com/insei/valigo@latest
```
Upgrading from v0.0.x: see [Upgrading](https://insei.github.io/valigo/latest/upgrading/).

# Example
```go
type User struct {
	Name     string
	Email    string
	Age      int
	Phone    *string
	Tags     []string
	StartsAt time.Time
	EndsAt   *time.Time
}

v := valigo.New()
valigo.Configure[User](v, func(b valigo.Configurator[User], u *User) {
	b.Field(&u.Name).As(valigo.String).Trim().Required().MaxRunes(64)
	b.Field(&u.Email).As(valigo.String).Required().Email()
	b.Field(&u.Age).As(valigo.Number).AnyOfInterval(18, 120)
	b.Field(&u.Phone).As(valigo.String).E164() // a nil phone is skipped
	b.Slice(&u.Tags).MaxLen(5).Each(func(tag *shared.Field[string]) {
		tag.As(valigo.String).Trim().Required().MaxLen(16)
	})
	b.Field(&u.EndsAt).As(valigo.Time).AfterField(&u.StartsAt) // a rule on another field
	b.Custom(func(ctx context.Context, h shared.StructCustomHelper, u *User) []shared.Error {
		if u.Name == "admin" {
			return []shared.Error{h.ErrorT(ctx, &u.Name, u.Name, "This name is reserved")}
		}
		return nil
	})
})

errs := v.ValidateTyped(ctx, &User{Name: "  Ann  ", Email: "ann.example.com", Age: 16, Tags: []string{"go", " "}})
// Should be email address (Email: ann.example.com)   code string.email
// Only interval[18 - 120] is allowed (Age: 16)       code number.interval
// Should be fulfilled (Tags[1]: )                    code string.required
```
More examples at [insei.github.io/valigo](https://insei.github.io/valigo/)
# Rules

The configurator has `Field`, `Slice` and `Map` for the fields. The root `valigo` package is a catalog of built-in conversions, so an IDE can suggest them after `valigo.`. `As` applies a conversion, and a conversion that doesn't fit the field doesn't compile:

| Conversion | Fields | Rules |
|---|---|---|
| `valigo.String` | `string`, `*string`, named strings | `Required`, lengths in bytes and runes, `AnyOf`, `Prefix`, `Suffix`, `Contains`, `Excludes`, `Alpha`, `Digits`, `Numeric`, `Hexadecimal`, `Regexp`, `Email`, `URL`, `IP`, `CIDR`, `MAC`, `Hostname`, `UUID`, `E164`, `Base64`, `JSON`, `Semver`, `HexColor`, `Datetime`, `CountryCode`, `CurrencyCode`, `CreditCard`, `Trim`... |
| `valigo.Number`, `valigo.NumberPtr` | integers, floats, named numbers, pointers to them | `Required`, `Min`, `Max`, `GreaterThan`, `LessThan`, `AnyOf`, `AnyOfInterval`, `Latitude`, `Longitude` |
| `valigo.Time` | `time.Time`, `*time.Time` | `Required`, `Before`, `After`, `Between`, `InPast`, `InFuture` |
| `valigo.Comparable`, `valigo.ComparablePtr` | any `comparable`: enums, bools | `Required`, `OneOf`, `NotOneOf`, `Equal`, `NotEqual` |
| `valigo.UUID`, `valigo.UUIDPtr` | named types based on `[16]byte` and pointers to them, including the main UUID packages | `Required`, `AnyOf` |
| `b.Slice(&m.X)` | slices, also of pointers | `Required`, `MinLen`, `MaxLen`, `Each`; convert elements with `valigo.String`, `Number`, `Time`, `UUID` or their pointer variants |
| `eq.Slice` | slices of comparable values | the slice rules, `Each`, `OneOf` for every element and `Unique` |
| `b.Map(&m.X)` | maps | `Required`, `MinLen`, `MaxLen`, `EachKey`, `EachValue` |

- **Rules on other fields** by their pointers: `AfterField`, `MinField`, `MaxField`, `EqualField`.
- **Conditions and custom rules**: `When` and `Custom` on fields and on the struct, closures with the context of the request — the limits can come from a database or the settings of a tenant.
- **Absent values**: nil pointers and the fields of nil nested structs are skipped by every rule except `Required`.
- **Your types**: a conversion function of a few lines, the core has no dependencies on uuid or other packages of types.
- **Tags of go-playground/validator**: `b.Tags("validate")` configures the rules of `validate:"required,max=64"` with the messages and the speed of valigo, a migration moves them to code one by one.

# Errors and translations
* Every error has the translated message, the location (`Tags[1]`, `address.city` with JSON paths), the value and a stable `Code` by default; named `Params` and other fields are selected with `WithErrorFields`, including plain and structured presets
* Messages in English, German, Spanish, French and Russian with plural forms, the language of every request from the context, an `Accept-Language` middleware
* Translations from a chain of sources: your catalogs of [go-i18n](https://github.com/nicksnyder/go-i18n) by `github.com/insei/valigo/integrations/goi18n`, the built-in YAML for the rest, or your own source
* `problem`: the errors as `application/problem+json` of RFC 9457 with JSON pointers
* The rules as the keywords of JSON Schema, `vhuma.OpenAPI` puts them into the OpenAPI document of huma: the clients see `maxLength`, `format`, `enum` of the rules
* `github.com/insei/valigo/integrations/huma`, `github.com/insei/valigo/integrations/gin`, `github.com/insei/valigo/integrations/echo`: the rules of valigo in [huma](https://huma.rocks), [gin](https://gin-gonic.com) and [echo](https://echo.labstack.com)

