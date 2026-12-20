.PHONY: check fmt-check tidy-check vet test vuln web-install web-check

check: fmt-check tidy-check vet test

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "Run gofmt on:"; echo "$$files"; exit 1; fi

tidy-check:
	go mod tidy -diff

vet:
	go vet ./...

test:
	go test -race ./...

# Needs the network, so it is not part of check. CI runs both. The scanner must
# be built with the Go version of the project, or it cannot read its code.
vuln:
	GOTOOLCHAIN="$$(go env GOVERSION)" go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# No package may run scripts while it is installed.
web-install:
	cd web && npm ci --ignore-scripts

# Client generated from the contract, formatting, types, tests and build.
web-check:
	cd web && npm run check
