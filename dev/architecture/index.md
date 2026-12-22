# How it works

This page is for the contributors and for those who want to know the cost of a rule.

## Configure: from pointers to fields

`Configure[T]` creates the *model*, a `*T` with all exported nested structs stored by pointer allocated (pointers to the types being allocated are left nil, so recursive types stop). The model gives every field a unique address, so a pointer `&u.Address.City` identifies the field: [fmap](https://github.com/Insei/fmap) finds the field descriptor by the address relative to the model.

The descriptor knows the offset of the field and the chain of the nested pointer structs, so it reads the field of any object of the type: `Address.City` of a `*User` follows the `Address` pointer and returns a typed nil pointer when it is nil. That's how [absent values](https://insei.github.io/valigo/dev/features/absent/index.md) appear.

## Typed rules

The configurator methods are generic: `Field[F any](p *F) *shared.Field[F]`, `Slice[E any](p *[]E)`. The type of the field becomes the type parameter of the base configurator. `As` is a generic method too, it takes a conversion with a type constraint, `valigo.String[S ~string | *string](f *shared.Field[S])`: the compiler checks the constraint against the type of the field, and the conversion fixes the types of the rule arguments.

Every typed configurator is a thin wrapper over one core type, `shared.Field[T]`. It has four primitives, all built-in rules are made of them:

| Primitive                 | Behavior                                                                   |
| ------------------------- | -------------------------------------------------------------------------- |
| `Check(ok, key, args...)` | an error with the key when `ok(value)` is false, absent values are skipped |
| `Required(ok, key)`       | an error when the value is absent or `ok(value)` is false                  |
| `Modify(fn)`              | changes the value in place, e.g. `Trim`                                    |
| `Custom(fn)`              | your function with the typed value and the field helper                    |

`When(cond)` wraps the next rules of the field with the condition. `MaxLen` of a string is `Check(func(v string) bool { return len(v) <= n }, ...)`.

`shared.Field[T]` doesn't know where the value comes from. For a struct field the source reads the field, for `Each` the source iterates over the elements of the slice and adds the index to the locations of the errors, for the keys and the values of a map it copies them to a pooled slot. All rules of a source share one read of the value. That's why the same string configurator validates a `Name string` field and every element of `Tags []*string`.

## Validate: the hot path

`Configure` registers one validation function per field source in the validator, keyed by the type `*T`. `Validate`:

1. finds the functions of the type of the object, a map lookup;
1. calls every function: it reads the field once through the descriptor, a pointer into the object, and runs the rules of the field;
1. a rule returns `nil` for a valid value, and builds a `shared.Error` with the translated message otherwise.

Nothing in this path allocates for valid objects: the values are read by pointers, the rules are closures created by `Configure`, the regexps are compiled once, the messages and their parameters are built by `shared.M` on the configuration, and the helper of struct `Custom` rules is pooled. A test of every package checks it with `testing.AllocsPerRun`.

The rules append their errors to one pooled buffer of the validation, and `Validate` copies it once: an invalid object allocates the copy, the translated messages and the boxed values of its errors.

## Packages

| Package                                                                              | Contents                                                                                                                                                                                                                     |
| ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `valigo`                                                                             | `Validator`, `Configure`, `Configurator` with `Field`, `Slice`, `Map`, `When`, `Custom` and `Tags`, options, the `valigo.String`/`Number`/`Time`/`Comparable`/`UUID` catalog of conversions                                  |
| `internal/zero`, `internal/helper`, `internal/tags`                                  | the allocation of the models of `Configure`, the helper of the errors with the translator and the locations, the rules of the tags                                                                                           |
| `shared`                                                                             | the rules core `Field[T]`, slice configurator and `Elems[E]`, `As` and the conversions `Deref`, `Retype`, `RetypeSlice`, `SlicePtr`, `SliceRules`, `Error`, helpers                                                          |
| `rules/str`, `rules/num`, `rules/timex`, `rules/eq`                                  | configurators of strings, numbers, times and comparable values built on `shared.Field[T]`, their conversions `str.Of`, `num.Of`, `num.Ptr`, `timex.Of`, `eq.Of`... and slice conversions; the root catalog delegates to them |
| `problem`                                                                            | the problem details of RFC 9457                                                                                                                                                                                              |
| `rules/uuid`                                                                         | generic rules of named `[16]byte` types, including the UUID types of google/uuid, gofrs/uuid and satori/go.uuid, without a dependency on those packages                                                                      |
| `github.com/insei/valigo/integrations/huma`, `integrations/gin`, `integrations/echo` | the separate modules of huma, gin and echo                                                                                                                                                                                   |
| `translator`                                                                         | translator, in-memory storage, built-in locales, `Accept-Language` middleware                                                                                                                                                |

## Contributing

- Commits follow [Conventional Commits](https://www.conventionalcommits.org/), the changelog is generated from them by git-cliff.
- `go test -race ./...` and the examples modules run in CI. Programs in the documentation and in the skill for AI agents are built and run by `scripts/check-examples.sh`.
- Fuzz tests check the formats of strings against the parsers of the standard library and the patterns of their JSON Schema, the reading of the fields by the offsets against the fields themselves, and that any tag either configures the rules or panics with its error. `scripts/fuzz.sh` runs every target for `FUZZTIME`, 30s in CI; a failing input is saved in `testdata/fuzz` of the package and stays a regression test.
- A release: `git-cliff --tag vX.Y.Z -o CHANGELOG.md` in a pull request, then the tag of the core pushed alone — GitHub doesn't run the workflows of the release and of the documentation for more than three tags in one push — then the tags of the modules, `integrations/huma/vX.Y.Z`, `integrations/gin/vX.Y.Z` and the other integrations. A module that needs the new core requires it in its `go.mod` before its tag: the users ignore the `replace` of the module, `scripts/check-modules.sh` checks in CI that the modules require a released core.
- A new rule of an existing type is a method of its configurator over `Check` or `Required`, with a locale key in `translator/locales/*/data.yaml`.
