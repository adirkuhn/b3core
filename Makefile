.PHONY: check fmt-check tidy-check vet test vuln web-install web-check collector-test profitcollector winbot

check: fmt-check tidy-check vet test collector-test

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "Run gofmt on:"; echo "$$files"; exit 1; fi

tidy-check:
	go mod tidy -diff

vet:
	go vet ./...
	GOOS=windows go vet ./tools/profitcollector/
	GOOS=windows go vet ./tools/winbot/...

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
# The MetaTrader 5 collector runs on Windows; its tests need no terminal.
collector-test:
	python3 -I -m unittest discover -s tools/mt5collector -t tools/mt5collector
	python3 -I -m unittest discover -s tools/winbot/bridge -t tools/winbot/bridge

# The Profit collector, built for the Windows computer next to Profit.
profitcollector:
	GOOS=windows GOARCH=amd64 go build -trimpath -o bin/profitcollector.exe ./tools/profitcollector

# The trading bot, built for the Windows computer next to MetaTrader 5.
winbot:
	GOOS=windows GOARCH=amd64 go build -trimpath -o bin/winbot.exe ./tools/winbot

web-check:
	cd web && npm run check
