# Slices

`b.Slice(&m.X)` returns the configurator of a `[]E` field with the rules of the slice itself. `Each` exposes every element as `*shared.Field[E]`, where `As` applies the converter of its type:

| Configurator    | Elements          | Rules on elements                                                                                                     |
| --------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------- |
| `b.Slice(&m.X)` | any `E`           | `Each` with `*shared.Field[E]`: `Check`, `Required`, `Modify`, `Custom`, `When`, and `As` to convert the element      |
| `.As(eq.Slice)` | comparable values | [equality rules](https://insei.github.io/valigo/dev/features/values/index.md), `Unique` and `OneOf` for every element |

Strings, numbers and times use the base `Each` with `valigo.String`, `valigo.Number` or `valigo.Time`; no specialized slice conversion is needed.

UUID and other 128-bit identifiers use the base `Each`: convert an element with `valigo.UUID` or `valigo.UUIDPtr` to apply their [rules](https://insei.github.io/valigo/dev/features/uuid/index.md).

A pointer to a slice, `*[]E`, is converted from its field: `b.Field(&m.Tags).As(shared.SlicePtr)`, a nil pointer is [absent](https://insei.github.io/valigo/dev/features/absent/index.md).

## The slice and its elements

The rules of the configurator check **the slice itself**, the rules inside `Each` check **every element**:

| Rule         | Fails when                           | Message                                   |
| ------------ | ------------------------------------ | ----------------------------------------- |
| `Required()` | the slice is absent or empty         | Should be fulfilled                       |
| `MinLen(n)`  | the slice has less than `n` elements | Cannot contain less than %d elements      |
| `MaxLen(n)`  | the slice has more than `n` elements | Cannot contain more than %d elements      |
| `Each(fn)`   | —                                    | `fn` configures the rules of the elements |

Rules such as `Trim`, `Regexp` and `Email` are applied inside `Each`. Any element of `b.Slice` can be converted: `e.As(valigo.NumberPtr).Max(100)` for `[]*int`.

```go
package main

import (
    "context"
    "fmt"

    "github.com/google/uuid"
    "github.com/insei/valigo"
    "github.com/insei/valigo/shared"
)

type Post struct {
    Tags       []string
    Editors    []*uuid.UUID
    Quantities []int
}

func main() {
    v := valigo.New()
    valigo.Configure[Post](v, func(b valigo.Configurator[Post], p *Post) {
        b.Slice(&p.Tags).Required().MaxLen(3).Each(func(tag *shared.Field[string]) {
            tag.As(valigo.String).Trim().Required().MaxLen(10)
        })
        b.Slice(&p.Editors).Each(func(id *shared.Field[*uuid.UUID]) {
            id.As(valigo.UUIDPtr).Required()
        })
        b.Slice(&p.Quantities).Each(func(q *shared.Field[int]) {
            q.Check(func(v int) bool { return v > 0 }, "Should be positive")
        })
    })

    editor := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
    post := &Post{
        Tags:       []string{"go", "  ", "validation-library"},
        Editors:    []*uuid.UUID{&editor, nil},
        Quantities: []int{1, 0},
    }
    for _, err := range v.Validate(context.Background(), post) {
        fmt.Println(err)
    }
}
```

Output:

```text
Should be fulfilled (Tags[1]: )
Cannot be longer than 10 characters (Tags[2]: validation-library)
Should be fulfilled (Editors[1])
Should be positive (Quantities[1]: 0)
```

The location of an element error has the index of the element, the errors of the slice itself have the location of the field. Nil elements of slices of pointers are [absent](https://insei.github.io/valigo/dev/features/absent/index.md): only `Required` fails on them.

## Custom and When

`Custom` and `When` of the slice configurators get the elements as `shared.Elems[E]`, a view over `[]E` and `[]*E` without copying:

```go
b.Slice(&p.Tags).Custom(func(ctx context.Context, h *shared.FieldCustomHelper, tags shared.Elems[string]) []shared.Error {
    seen := make(map[string]bool, tags.Len())
    for _, tag := range tags.All() { // tag is *string, nil for nil elements of []*string
        if tag != nil && seen[*tag] {
            return []shared.Error{h.ErrorT(ctx, *tag, "Tags should be unique")}
        }
        if tag != nil {
            seen[*tag] = true
        }
    }
    return nil
})
```

`Len()` returns the number of elements, `At(i)` the pointer to the element `i`, `All()` iterates over the indexes and the pointers.

## Slices of pointers

`Slice` works with the declared element type: for `[]*int` the element is `*int`. Convert the element to check the pointed values, nil elements are absent then:

```go
b.Slice(&p.Limits).Each(func(limit *shared.Field[*int]) {
    limit.As(valigo.NumberPtr).Required().Max(100)
})
```
