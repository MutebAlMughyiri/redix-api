# REDIX's Go backend (redix-api #140, R22). Run from go-backend/; sqlc and Go must be on the path.

# encoding/json/v2, which the API writes its JSON with (internal/platform/encode), is an experiment in Go 1.27, so every build sets it
# (redix-api #125); redix-api #155 takes it away once Go publishes the package.
export GOEXPERIMENT := jsonv2

.PHONY: build sqlc migrate cover

# A Linux binary for the server, with no C toolchain: modernc's SQLite is pure Go.
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/redix-server ./cmd/server

# The store from every domain's queries, then two guards: sqlc's SQLite engine loses its place after a non-ASCII character in a query file,
# and leaves sqlc.arg unreplaced in an ORDER BY (G15); either would compile and fail at run time.
sqlc:
	sqlc generate
	@! grep -nP '[^\x00-\x7F]' internal/*/queries.sql || (echo 'a query file holds a non-ASCII character' && false)
	@! grep -rn 'sqlc.arg' internal/db/store || (echo 'sqlc left sqlc.arg in a query (G15)' && false)

# Brings the database named by REDIX_Database__Path up to date, and stops.
migrate:
	go run ./cmd/server migrate

# The share of the server's own statements the API and web suites ran (redix-app #117, redix-api #141): the counters its coverage build wrote in
# each directory COVERDIRS names, comma-separated, merged; the generated store and templ's generated pages left out. It prints each package and
# the total, writes coverage.html, and fails below the floor, which only rises, until it is 100.
FLOOR := 91.1
cover:
	go tool covdata textfmt -i=$(COVERDIRS) -o cover.out
	grep -v -E '/internal/db/store/|_templ\.go:' cover.out > cover.kept.out
	go tool cover -html=cover.kept.out -o coverage.html
	@printf '| Package | Covered | Of | %% |\n| --- | --- | --- | --- |\n'
	@awk -F'[: ,]' 'NR > 1 { p = $$1; sub("/[^/]*$$", "", p); sub(".*/go-backend/", "", p); all[p] += $$4; if ($$5 > 0) ran[p] += $$4 } \
		END { for (p in all) printf "| %s | %d | %d | %.1f |\n", p, ran[p], all[p], 100 * ran[p] / all[p] }' cover.kept.out | sort -t'|' -k5 -n
	@go tool cover -func=cover.kept.out | awk -v floor=$(FLOOR) '/^total:/ { sub("%", "", $$3); print "coverage " $$3 "%, floor " floor "%"; exit ($$3 + 0 < floor) }'
