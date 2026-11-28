#!/usr/bin/env bash
# Run the project's hard policy gates. This is intentionally small: API,
# module, migration and browser checks are listed in docs/development-policy.md.
set -euo pipefail

cd "$(dirname "$0")/.."

echo "== gofmt"
unformatted="$(gofmt -l apps/server)"
if [[ -n "$unformatted" ]]; then
  echo "gofmt needed for:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "== go vet"
(cd apps/server && go vet ./...)

echo "== go test"
(cd apps/server && go test ./...)

echo "== golangci-lint"
if command -v golangci-lint >/dev/null 2>&1; then
  (cd apps/server && golangci-lint run)
else
  echo "golangci-lint not installed; skipped (CI runs it)" >&2
fi

echo "== npm lint"
npm run lint

echo "== npm test"
npm run test

echo "== npm build"
npm run build

echo "policy checks passed"
