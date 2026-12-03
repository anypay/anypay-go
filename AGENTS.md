# Working on anypay-go

- The contract lives in [anypay-spec](https://github.com/anypay/anypay-spec). Never edit `events/schemas/`,
  `testdata/spec/` or `events/zz_generated.go` by hand: change the spec, then run `scripts/sync-spec.sh` and commit
  the result together with `SPEC.lock`.
- Green before push: run `make check` (generate, golangci-lint, vet, `go test -race`, staleness check) and push only
  when it passes. CI minutes cost money.
- A new spec operation fails `TestOpenAPICoverage` until it is wrapped or listed as skipped with a reason. A new
  vector fails the conformance tests until it has a driver.
- Money is `Decimal`, never a float. Requests send decimal strings; responses are read exactly.
- No tags, releases or publishing without Steven's explicit approval. Conventional commit prefixes in PR titles.
