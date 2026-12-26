# make build checks every rule and test, then compiles. Any failure stops it.

LIB := $(CURDIR)/lib/ladybug-0.22.3
export GOFLAGS := -tags=system_ladybug
export CGO_CFLAGS := "-I$(LIB)"
# Go passes these once per package, and -w stops the linker warning about the repeats.
export CGO_LDFLAGS := "-L$(LIB)" "-Wl,-rpath,$(LIB)" -Wl,-w

LEAST_COVERAGE := 80
# go install puts the linter in Go's own folder, which a terminal may not search.
LINTER := $(shell PATH="$$PATH:$$(go env GOPATH)/bin" command -v golangci-lint)
# Go 1.26 cannot measure the coverage of a package without tests on its own.
WITH_TESTS = $(shell go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...)

# Homebrew keeps the PostgreSQL server out of PATH. Elsewhere, set POSTGRES_BIN.
export POSTGRES_BIN ?= $(shell brew --prefix postgresql@17 2>/dev/null)/bin

.PHONY: build lint test compile migrate

build: lint test compile

lint:
	@test -n "$(LINTER)" || { echo "install golangci-lint first: https://golangci-lint.run"; exit 1; }
	"$(LINTER)" run ./...

test:
	@test -x "$(POSTGRES_BIN)/initdb" || { echo "install PostgreSQL 17, or set POSTGRES_BIN to its bin folder"; exit 1; }
	@command -v flyway >/dev/null || { echo "install flyway first"; exit 1; }
	@mkdir -p build
	@# -count=1: Go cannot see that a migration changed, so it would show an old result.
	@go test -count=1 -coverpkg=./internal/... -coverprofile=build/coverage.out $(WITH_TESTS)
	@go tool cover -func=build/coverage.out | awk '/^total:/ { covered = $$3 + 0; \
		printf "coverage: %.1f%%, at least $(LEAST_COVERAGE)%% needed\n", covered; exit covered < $(LEAST_COVERAGE) }'

compile:
	go build -o build/ ./cmd/...

# Its own step with its own database user, never part of the engine. Needs FLYWAY_URL, FLYWAY_USER, FLYWAY_PASSWORD
# and FLYWAY_PLACEHOLDERS_ENGINE_ROLE, the user the engine connects as.
migrate:
	flyway -locations=filesystem:flyway migrate
