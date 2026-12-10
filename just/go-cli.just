build-bin:
    go build -o parity ./cmd/parity

run *args:
    go run ./cmd/parity {{args}}

release-check:
    goreleaser check
