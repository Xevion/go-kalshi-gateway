default:
    @just --list

dev:
    ENV=development go run cmd/server/main.go

check:
    go vet ./...
