.PHONY: check test lint generate sync-spec

# Everything CI runs. Run it before every push.
check: generate lint test
	git diff --exit-code -- events/zz_generated.go

test:
	go vet ./...
	go test -race -count=1 ./...

lint:
	golangci-lint run ./...

generate:
	go generate ./...

# make sync-spec SPEC=../anypay-spec REF="main@abc1234"
sync-spec:
	scripts/sync-spec.sh "$(SPEC)" "$(REF)"
