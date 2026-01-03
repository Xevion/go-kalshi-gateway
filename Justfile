default:
    @just --list

run:
    go build -o bin/server
    bin/server

dev:
    ENV=development go run cmd/server/main.go

check:
    go vet ./...
