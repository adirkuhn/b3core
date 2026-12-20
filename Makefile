.PHONY: check fmt-check tidy-check vet test vuln

check: fmt-check tidy-check vet test

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "Run gofmt on:"; echo "$$files"; exit 1; fi

tidy-check:
	go mod tidy -diff

vet:
	go vet ./...

test:
	go test -race ./...

# Needs the network, so it is not part of check. CI runs both.
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
