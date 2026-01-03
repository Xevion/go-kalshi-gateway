default:
    @just --list

dev:
    go run cmd/server/main.go

check:
    go vet ./...
