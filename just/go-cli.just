build-bin:
    go build -ldflags "-X main.Version=$(git describe --tags --always --dirty) -X main.Commit=$(git rev-parse --short HEAD) -X main.Date=$(date -u +%Y-%m-%d)" -o parity ./cmd/parity

install-browser:
    go run github.com/playwright-community/playwright-go/cmd/playwright install chromium

run *args:
    go run ./cmd/parity {{args}}

release-check:
    goreleaser check
