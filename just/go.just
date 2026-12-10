golangci_lint_version := "v2.11.3"

build:
    go build ./...

test:
    go test ./...

test-e2e:
    go test -tags=e2e ./e2e/...

lint:
    docker run --rm \
        -v "$(pwd):/app" \
        -v "$(basename "$(pwd)")-golangci-lint-cache:/root/.cache" \
        -v "$(basename "$(pwd)")-go-mod-cache:/root/go/pkg/mod" \
        -w /app \
        golangci/golangci-lint:{{golangci_lint_version}} \
        golangci-lint run ./...

fmt:
    go fmt ./...

tidy:
    go mod tidy

clean:
    go clean ./...
