# UUID and 128-bit identifiers

`valigo.UUID` supports `uuid.UUID` from `github.com/google/uuid`, `github.com/gofrs/uuid`, `github.com/satori/go.uuid` and user-defined named types based on `[16]byte`. The rules are included in the core module and don't depend on any of those packages. Use `valigo.UUIDPtr` for a pointer to the identifier.

```go
import (
    "github.com/google/uuid"
    "github.com/insei/valigo"
    "github.com/insei/valigo/shared"
)

type Comment struct {
    ID       uuid.UUID
    ParentID *uuid.UUID
    Mentions []uuid.UUID
}

b.Field(&c.ID).As(valigo.UUID).Required()
b.Field(&c.ParentID).Custom(notDeleted) // a nil ParentID is skipped
b.Slice(&c.Mentions).MaxLen(10).Each(func(id *shared.Field[uuid.UUID]) {
    id.As(valigo.UUID).AnyOf(allowed...)
})
```

The type constraint describes the representation, not the RFC version. `Required` and `AnyOf` work with UUID v1–v8 and other 128-bit identifiers. Rules specific to the type, for example a required UUID version, can be added with `Custom`.

## Rules

| Rule               | Fails when                            | Message                                                                                                                                 |
| ------------------ | ------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `Required()`       | the value is absent or all zero bytes | Should be fulfilled                                                                                                                     |
| `AnyOf(values...)` | the value isn't one of `values`       | Only %s values is allowed                                                                                                               |
| `Custom(fn)`       | `fn` returns errors                   | your messages, see [Custom rules](https://insei.github.io/valigo/dev/features/custom/index.md)                                          |
| `When(fn)`         | —                                     | the next rules are applied only if `fn` returns true, see [Conditions](https://insei.github.io/valigo/dev/features/conditions/index.md) |

For slices, the base `Slice` configurator provides `Required`, `MinLen`, `MaxLen`, `Custom`, `When` and `Each`. Convert each element with `valigo.UUID` or `valigo.UUIDPtr` when it needs the rules above.

## Example

```go
package main

import (
    "context"
    "fmt"

    "github.com/google/uuid"
    "github.com/insei/valigo"
    "github.com/insei/valigo/shared"
)

type Comment struct {
    ID       uuid.UUID
    ParentID *uuid.UUID
}

func main() {
    v := valigo.New()
    valigo.Configure[Comment](v, func(b valigo.Configurator[Comment], c *Comment) {
        b.Field(&c.ID).As(valigo.UUID).Required().Custom(func(ctx context.Context, h *shared.FieldCustomHelper, id uuid.UUID) []shared.Error {
            if id.Version() != 7 {
                return []shared.Error{h.ErrorT(ctx, id, "Should be UUID v7")}
            }
            return nil
        })
    })

    fmt.Println(v.Validate(context.Background(), &Comment{}))
    fmt.Println(v.Validate(context.Background(), &Comment{ID: uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")}))
}
```

Output:

```text
[Should be fulfilled (ID: 00000000-0000-0000-0000-000000000000) Should be UUID v7 (ID: 00000000-0000-0000-0000-000000000000)]
[Should be UUID v7 (ID: 6ba7b810-9dad-11d1-80b4-00c04fd430c8)]
```
