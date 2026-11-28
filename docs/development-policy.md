# Development policy — Samnak Chat

This policy applies to `apps/web`, `packages/core`, and `apps/server`. It is the short version of `CONTRIBUTING.md` plus the rules we learned from recent reviews. The existing task, architecture and module rules still apply.

## 1. Default: the smallest complete change

- Solve the named problem only. Do not add an option, endpoint, config flag, or abstraction “for later”.
- Add an abstraction only when there are at least two real callers. One implementation is not a reason to add a port, interface, helper, or config.
- Reuse what already exists before writing a new helper. Examples: `apps/web/src/task/view.ts`, `apps/web/src/helpdesk/format.ts`, `internal/platform/httpx`.
- Prefer deleting code over adding a wrapper.
- Split a file by job when it grows to several unrelated jobs: board state, card UI, and dialogs are different jobs. Do not split only to make a line count smaller.

## 2. Do

- Read `CONTRIBUTING.md`, `docs/architecture.md`, the task, and the tests before changing code.
- Write one failing test first for behaviour, a bug, a parser, permissions, money, or data writes.
- Keep module boundaries:
  - `internal/app` imports nothing from this project.
  - `internal/platform` does not import `internal/modules`.
  - A module imports only `api.go` and `events.go` from another module.
  - No module reads or writes another module's tables.
- Take `workspace_id` from `app.Principal`. Never from a request body.
- Use UUIDv7 and UTC `timestamptz`.
- For every changed function, check its callers and tests.
- Regenerate OpenAPI and the web types after an API change: `make openapi`.
- Run the checks in §5 before reporting done.
- Record a real decision or a lesson in `knowledge/` when it will help the next person.

## 3. Don't

- Do not add dead exports, unused fields, or unused interfaces. Grep every export before leaving it:
  `rg "projectKey|cardsKey" apps/web/src`
- Do not copy the same constant, status list, tone map, or generic helper into several files. Use one shared source.
- Do not create a speculative “custom columns” / “future mode” branch when no HTTP handler or caller sets it.
- Do not add a dependency, a linter rule, or a framework for a few lines. Ask first.
- Do not silence a check: no `//nolint`, no `test.skip`, no `it.only`, no weakened assertion, no deleted test without approval.
- Do not call a task “done” before the checks in §5 pass.
- Do not use a fake or local mock API in production code. Mock only in tests.
- Do not put secrets, tokens, or personal data in source, tests, logs, or docs.

## 4. Known cleanup before adding to these areas

These were found in the current code base. Do not copy the pattern; remove it when you touch the file.

| Area | Problem | Action |
|---|---|---|
| project/task/helpdesk HTTP adapters | `nullable[T]` is copied three times | Move one shared generic helper to `internal/platform/httpx` |
| `Board.tsx` | 799 lines: board, cards, and four dialogs in one file | Split by job before adding another board feature |
| `task/usecase/edit.go` | variadic `attachmentIDs ...[]string` is hard to read | Use a pointer or a small edit struct |

## 5. Checks (run these, not just tests)

```sh
# TypeScript: lint, tests, build/type-check
npm run lint
npm run test
npm run build

# Go: formatting, vet, lint, tests
cd apps/server
gofmt -l .                       # must print nothing
go vet ./...
golangci-lint run                # if installed
go test ./...

# One command for the project checks
make policy
```

Other required checks:

| Change | Command |
|---|---|
| API/schema | `make openapi` then `git diff --exit-code apps/server/api packages/core/src/api` |
| Module enable/disable | `bash scripts/check-modules.sh <MODULES> <OPTIONAL>` |
| Coverage | `bash scripts/coverage.sh 80` |
| Migrations | `make migrate` on a clean database |

`make policy` runs the lint/test/build gates. It does not replace the API, module, migration, or browser checks above.

## 6. What lint cannot catch

- Dead exports: use `rg`.
- Duplicate constants/maps: use `rg` and code review.
- A function that mixes jobs: code review; split by job.
- A 400/404 edge from a real API: use a test or browser run; lint will not see it.
- UI layout and scrolling: browser at desktop and 375px; lint will not see it.

When a check cannot catch a risk, say so in the report. Do not call it tested.
