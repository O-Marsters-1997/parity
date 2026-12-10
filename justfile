import? 'just/go.just'
import? 'just/go-cli.just'
import? 'just/web.just'
import? 'just/postgres.just'
import? 'just/go-postgres.just'
import? 'just/go-service.just'

default:
    @just --list

check-conflicts:
    #!/usr/bin/env bash
    branch=$(git rev-parse --abbrev-ref HEAD)
    if [ "$branch" = "main" ]; then exit 0; fi
    git rev-parse --verify -q origin/main >/dev/null || exit 0
    if ! git merge-tree --write-tree HEAD origin/main >/dev/null 2>&1; then
        echo "error: branch has conflicts with origin/main" >&2 && exit 1
    fi

ci: check-conflicts build test test-e2e lint
