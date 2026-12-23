# Go style

Two naming rules for hand-written Go, so the code reads without decoding. They are the one home for both rules: the
lint config, archtest and the review lens point here. Generated code (`internal/gen/`, sqlc's packages) is left as
its generator writes it.

## Names say what the value is

Name a variable, parameter or field for what it holds: `order`, `input`, `token`, `entry`, not `o`, `in`, `t`, `e`.

The short names every Go reader knows stay short:

| Name | Use |
|---|---|
| `ctx`, `err`, `ok` | the context, an error, a success or match flag (such as the second value of a map read, type assertion or channel receive) |
| `id` | an ID |
| `i`, `j` | loop indexes |
| `tx`, `db` | a database transaction, a database handle |
| `fn` | a function passed as a value |
| `mu`, `wg` | a `sync.Mutex`, a `sync.WaitGroup` |
| `ip` | an IP address |
| `w`, `r` | the `http.ResponseWriter` and `*http.Request` of an HTTP handler |
| `t`, `b`, `tb` | `*testing.T`, `*testing.B`, `testing.TB` |
| method receivers | `s` for a `*Service`, `h` for a `*handler` |
| type parameters | `T`, `K`, `V` |

Well-known abbreviations are fine: `req`, `res`/`resp`, `buf`, `msg`, `cfg`, `srv`, `dir`, `args`, `pkg`, `repo`,
`src`/`dst`, `env`, `tmp`, `addr`, `idx`, `conn`, `rec` (an `httptest` recorder), `fset` (a `token.FileSet`), `opts`. So are `got` and `want` in tests. A table test's loop variable
is `testCase`, not `tt`. Name a channel for what it carries (`results`), since `chan` is a keyword.

A name lint flags that really is clearer short can keep it with `//nolint:varnamelen // <why>`. The reason is
required, and review judges it.

## Every parameter has its own type

Write the type after each parameter, even when the next one has the same type:

```go
func (s *Service) Get(ctx context.Context, customerID uuid.UUID, orderID uuid.UUID) (Order, error)
```

not `customerID, orderID uuid.UUID`. The same goes for named results. Each name then reads with its type beside it,
and changing one parameter's type doesn't touch its neighbour. Type parameters keep Go's usual form:
`[K, V comparable]`.

## What checks them

What checks each rule, and what only review catches, is in [Guardrail status](../guardrails.md).
