# Logsheet backend. Run from backend/ or with `make -C backend <target>`.

.PHONY: help db-init db-up db-down db-status db-psql run build test vet migrate migrate-status migrate-down seed create-admin backfill-reports

help:
	@echo "db-init       create the app's own local PostgreSQL server (once)"
	@echo "db-up/db-down start / stop that server (port 5434)"
	@echo "migrate       run migrations up      (migrate-status, migrate-down)"
	@echo "seed          run seed/*.sql"
	@echo "create-admin  make an admin: make create-admin U=admin"
	@echo "backfill-reports  fill report tables again from submitted entries"
	@echo "run           start the API on :8081"
	@echo "test          go test ./... (needs DATABASE_URL_TEST)"

db-init:   ; bash db/pg.sh init
db-up:     ; bash db/pg.sh start
db-down:   ; bash db/pg.sh stop
db-status: ; bash db/pg.sh status
db-psql:   ; bash db/pg.sh psql

run:            ; go run ./cmd/api serve
build:          ; go build -o bin/api ./cmd/api
test:           ; go test ./...
vet:            ; go vet ./...
migrate:        ; go run ./cmd/api migrate up
migrate-status: ; go run ./cmd/api migrate status
migrate-down:   ; go run ./cmd/api migrate down
seed:           ; go run ./cmd/api seed

U ?= admin
create-admin:   ; go run ./cmd/api create-admin $(U)
backfill-reports: ; go run ./cmd/api backfill-reports
