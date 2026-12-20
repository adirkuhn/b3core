.PHONY: check fmt-check tidy-check vet test

check: fmt-check tidy-check vet test

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "Run gofmt on:"; echo "$$files"; exit 1; fi

tidy-check:
	go mod tidy -diff

vet:
	go vet ./...

test:
	go test -race ./...
