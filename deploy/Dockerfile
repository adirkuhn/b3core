# One image holds every program. Each service of compose.yaml picks its own.
# The compiler runs on the machine of the build and cross-compiles for each
# target, so no platform is emulated.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOOS=$TARGETOS GOARCH=$TARGETARCH
# The same goose version as go.mod, for the migrations. go install cannot
# cross-compile, so a module of its own builds it.
WORKDIR /goose
RUN go mod init goose && go get github.com/pressly/goose/v3/cmd/goose@v3.30.2 && \
    go build -ldflags="-s -w" -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' \
    -o /out/goose github.com/pressly/goose/v3/cmd/goose
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/admin ./cmd/ingest ./cmd/relay ./cmd/worker

# No shell and no package manager; certificates and time zones included.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/ /usr/local/bin/
COPY infrastructure/postgres/migrations /migrations
USER nonroot:nonroot
