# Railnow repository guidance

## Project structure

- Go application code lives under `api`, `cmd`, `internal`, and `platform`.
- Templ source files live under `templates`. Generated `*_templ.go` files must stay in sync with their `.templ` sources.
- Browser assets live under `public` and source CSS lives under `assets/css`.
- Frontend unit tests are under `tests/frontend` and Playwright E2E tests are under `tests/e2e`.

## Validation

- Run `go test ./...` for Go changes.
- Run `npm run test:frontend` for browser JavaScript or CSS behavior changes.
- Run `npm run test:e2e` for end-to-end behavior changes when Playwright browsers are available.
- Run `git diff --check` before completing a change.

## UI conventions

- Preserve the existing mobile-first layout and visual language unless the task explicitly changes it.
- Prefer semantic HTML, visible labels, keyboard focus states, and native controls where they provide better browser and mobile support.
- Keep theme colors in semantic CSS variables or scoped theme selectors so text, surfaces, borders, and controls remain readable together.
- When editing a `.templ` file, regenerate its generated Go output when the templating tool is available. If generation is unavailable, keep the generated file synchronized manually and verify it with Go tests.
