# Constraints

This is the quality bar for people and AI agents. Do not weaken it to make a change pass: tightening is silent, loosening needs the owner's explicit OK in the PR. How the code is cut is [ARCHITECTURE.md](ARCHITECTURE.md); how to write each part is [docs/conventions](docs/conventions/); [AGENTS.md](AGENTS.md) holds the Floor and says which of those to read for which change.

When you start a project from this template, put your name and the date on the line below, and fill in the Exceptions table as the project gets real ones.

Last reviewed: _(date)_ by _(owner)_.

## Floor (always enforced)

The Floor is in [AGENTS.md](AGENTS.md), so that every agent has it loaded from its first turn. It is part of this bar and is held to the same rule: it is not weakened in the same PR as the change that was failing.

## Enforced with numbers

| Dimension | Rule | Checked by | Runs at | Blocks |
|---|---|---|---|---|
| Build | The binary builds | `just build` | task end, CI | yes |
| Tests | All pass, race detector clean | `just test` (`go test -race ./...`; the HTTP tests drive the real server and a PostgreSQL from testcontainers) | task end, CI | yes |
| SQL | Generated code up to date, queries vetted | `just sqlc-verify` (regenerates `internal/external/db` and fails on a diff), `just sqlc-vet` | task end, CI | yes |
| API contract | Generated HTTP code up to date | `just api-verify` (regenerates every `api/*.openapi.yaml` and fails on a diff, untracked output included) | task end, CI | yes |
| Lint | No findings: errcheck, govet (`copylocks`, `lostcancel`), staticcheck, revive, gosec, errorlint, ineffassign, unused, bodyclose, sqlclosecheck, rowserrcheck, contextcheck, dupl (clones of 100 tokens or more; tests and generated code excluded), and goraph's ARC-021 and CON-008 in `commands` and `queries` | `just lint` (`golangci-lint custom` builds `./tmp/golangci-lint-goraph` from `.custom-gcl.yml`, then runs it with `.golangci.yml`) | task end, CI | yes |
| Go vulnerabilities | No called vulnerability | `just vuln` (`go tool govulncheck ./...`) | task end, CI | yes |
| Secrets | No findings, over the whole history | `just secrets` (gitleaks v8.30.1); a test fixture is ignored by fingerprint in `.gitleaksignore` | task end, CI | yes |
| Dependencies | No known vulnerability in `go.mod` | `just deps` (osv-scanner v2.7.0) | task end, CI | yes |
| Graph and architecture | Specs valid, generated files as generated, every package in a layer and every import and effect allowed | `just graph` (`goraph validate`, `generate --check`, `report`) | task end, CI | yes |

`just check` runs every row above. CI (`.github/workflows/ci.yml`) runs one named step per row, each even when an earlier one failed, so one run shows everything that is wrong. The scanners run pinned through `go run` and goraph, oapi-codegen, sqlc, air and govulncheck as `go tool`, so none of them has to be installed. Commands run through [just](https://github.com/casey/just) (`brew install just`), from the `justfile`.

## Exceptions

| ID | Rule | Path | Reason | Owner | Expires |
|---|---|---|---|---|---|
