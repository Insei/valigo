# Comparable values

`valigo.Comparable` converts a field of any `comparable` type — an enum of a named type, a `bool`, a number, a string — to the configurator of equality rules. `valigo.ComparablePtr` converts a pointer to such a field, `eq.Slice` — a slice of them:

```go
type Status string

const (
    Active  Status = "active"
    Blocked Status = "blocked"
)

b.Field(&u.Status).As(valigo.Comparable).Required().OneOf(Active, Blocked) // the arguments are Status
b.Field(&u.Agreed).As(valigo.Comparable).Equal(true)                        // a bool
b.Field(&u.Role).As(valigo.ComparablePtr).OneOf(Admin, Editor)                // a nil Role is skipped
b.Slice(&u.Roles).As(eq.Slice).Unique()
```

For strings and numbers [`valigo.String`](https://insei.github.io/valigo/0.3/features/strings/index.md) and [`valigo.Number`](https://insei.github.io/valigo/0.3/features/numbers/index.md) have more rules, `valigo.Comparable` is for the types without their own configurator. `valigo.Comparable` of a pointer field compares the pointers, use `valigo.ComparablePtr` to compare the values.

## Rules

| Rule                  | Fails when                                                                                                                                    | Message                                                                                                                                 |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `Required()`          | `valigo.Comparable`: the value is zero; `valigo.ComparablePtr`: the value is absent                                                           | Should be fulfilled                                                                                                                     |
| `OneOf(values...)`    | the value isn't one of `values`                                                                                                               | Only %v values is allowed                                                                                                               |
| `NotOneOf(values...)` | the value is one of `values`                                                                                                                  | Values %v are not allowed                                                                                                               |
| `Equal(v)`            | the value isn't `v`                                                                                                                           | Should be %v                                                                                                                            |
| `NotEqual(v)`         | the value is `v`                                                                                                                              | Cannot be %v                                                                                                                            |
| `EqualField(&m.X)`    | the value isn't equal to the value of the field `X`, see [Rules on other fields](https://insei.github.io/valigo/0.3/features/fields/index.md) | Should be equal to %s                                                                                                                   |
| `NotEqualField(&m.X)` | the value is equal to the value of the field `X`                                                                                              | Cannot be equal to %s                                                                                                                   |
| `Custom(fn)`          | `fn` returns errors                                                                                                                           | your messages, see [Custom rules](https://insei.github.io/valigo/0.3/features/custom/index.md)                                          |
| `When(fn)`            | —                                                                                                                                             | the next rules are applied only if `fn` returns true, see [Conditions](https://insei.github.io/valigo/0.3/features/conditions/index.md) |

`eq.Slice` has the rules of the [slice itself](https://insei.github.io/valigo/0.3/features/slices/index.md), `Each` with the rules above for the elements, `OneOf` for every element and `Unique`:

| Rule       | Fails when                                                               | Message                      |
| ---------- | ------------------------------------------------------------------------ | ---------------------------- |
| `Unique()` | the slice has duplicate elements, the error value is the first duplicate | Should contain unique values |

`Unique` compares the elements pairwise without allocations for slices up to 32 elements, and by a map for longer ones.

## Example

```go
package main

import (
    "context"
    "fmt"

    "github.com/insei/valigo"
    "github.com/insei/valigo/rules/eq"
)

type Plan string

const (
    Free Plan = "free"
    Pro  Plan = "pro"
)

type SignUp struct {
    Plan     Plan
    Terms    bool
    Features []string
}

func main() {
    v := valigo.New()
    valigo.Configure[SignUp](v, func(b valigo.Configurator[SignUp], s *SignUp) {
        b.Field(&s.Plan).As(valigo.Comparable).Required().OneOf(Free, Pro)
        b.Field(&s.Terms).As(valigo.Comparable).Equal(true)
        b.Slice(&s.Features).As(eq.Slice).MaxLen(5).Unique()
    })

    for _, err := range v.Validate(context.Background(), &SignUp{Plan: "gold", Features: []string{"sso", "api", "sso"}}) {
        fmt.Println(err)
    }
}
```

Output:

```text
Only [free pro] values is allowed (Plan: gold)
Should be true (Terms: false)
Should contain unique values (Features: sso)
```
